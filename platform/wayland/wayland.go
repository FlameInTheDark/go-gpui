//go:build linux

// Package wayland implements the go-gpui platform as a Wayland client over
// libwayland-client. The client creates xdg-shell toplevels, receives input,
// and presents either with Vulkan (the same renderer the X11 backend uses) or
// with a wl_shm buffer when no GPU is available.
package wayland

import (
	"errors"
	"fmt"
	"image"
	"os"
	"sync"
	"time"

	"github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/keymap"
	"github.com/FlameInTheDark/go-gpui/platform"
	"github.com/FlameInTheDark/go-gpui/render"
	"github.com/FlameInTheDark/go-gpui/text"
)

// fixedToFloat converts a Wayland 24.8 fixed-point value.
func fixedToFloat(f int32) float32 { return float32(f) / 256.0 }

// ---------------------------------------------------------------------------
// Globals
// ---------------------------------------------------------------------------

// globals are the bound singletons this client needs.
type globals struct {
	compositor        *wlObject
	compositorVersion uint32
	shm               *wlObject
	seat              *wlObject
	wmBase            *wlObject
	seatCaps          uint32
}

// ---------------------------------------------------------------------------
// Platform
// ---------------------------------------------------------------------------

// Platform implements platform.Platform as a Wayland client.
type Platform struct {
	conn    *conn
	globals *globals
	mu      sync.Mutex
	windows map[uintptr]*Window
	quit    bool
	textSys *text.System
	// Workers enqueue callbacks; only the Run loop applies UI changes.
	dispatchQueue []func()
	seat          struct {
		pointer  *wlObject
		keyboard *wlObject
	}
	// pointerFocus / keyboardFocus track seat focus by wl_surface proxy.
	pointerFocus  uintptr
	keyboardFocus uintptr
	// depressedMods tracks the latest wl_keyboard.modifiers mask
	// (standard xkb group-1 positions: Shift 0, Caps 1, Ctrl 2, Alt 3,
	// Logo 6).
	depressedMods uint32
}

// NewPlatform connects to the compositor and binds globals.
func NewPlatform() (*Platform, error) {
	c, err := connectWayland()
	if err != nil {
		return nil, err
	}
	p := &Platform{
		conn:    c,
		globals: &globals{},
		windows: map[uintptr]*Window{},
	}
	if err := p.bindGlobals(); err != nil {
		c.close()
		return nil, err
	}
	return p, nil
}

// bindGlobals performs the startup registry dance: get_registry, a roundtrip
// to collect globals, then bind the required interfaces.
func (p *Platform) bindGlobals() error {
	c := p.conn
	args := []wlArgument{{}}
	registry := c.marshalNew(c.display, 1 /* get_registry */, ifaceRegistry, 1, args, nil)
	c.add(registry, ifaceRegistry, p, cbRegistryGlobal, cbRegistryGlobalRemove)
	if c.roundtrip() != 0 {
		return errors.New("wayland: registry roundtrip failed")
	}
	// Binds create new proxies; settle them and collect shm formats/seat caps.
	if c.roundtrip() != 0 {
		return errors.New("wayland: bind roundtrip failed")
	}
	if p.globals.compositor == nil || p.globals.shm == nil || p.globals.wmBase == nil {
		return errors.New("wayland: missing required globals (compositor/shm/xdg_wm_base)")
	}
	return nil
}

// bindGlobal binds one registry global.
func (p *Platform) bindGlobal(c *conn, registry uintptr, name uint32, ifaceName string, version uint32) {
	capVersion := func(v, max uint32) uint32 {
		if v > max {
			return max
		}
		return v
	}
	switch ifaceName {
	case "wl_compositor":
		if p.globals.compositor != nil {
			return
		}
		v := capVersion(version, 4) // damage_buffer
		proxy := c.bind(registry, name, ifaceCompositor, v)
		p.globals.compositor = c.add(proxy, ifaceCompositor, p)
		p.globals.compositorVersion = v
	case "wl_shm":
		if p.globals.shm != nil {
			return
		}
		v := capVersion(version, 1)
		proxy := c.bind(registry, name, ifaceShm, v)
		p.globals.shm = c.add(proxy, ifaceShm, p, cbShmFormat)
	case "wl_seat":
		if p.globals.seat != nil {
			return
		}
		v := capVersion(version, 1) // capabilities only; pointer/keyboard v1
		proxy := c.bind(registry, name, ifaceSeat, v)
		p.globals.seat = c.add(proxy, ifaceSeat, p, cbSeatCapabilities)
	case "xdg_wm_base":
		if p.globals.wmBase != nil {
			return
		}
		v := capVersion(version, 1)
		proxy := c.bind(registry, name, xdg().wmBase, v)
		p.globals.wmBase = c.add(proxy, xdg().wmBase, p, cbWmBasePing)
	}
}

// ensurePointer creates the pointer proxy when the seat advertises one.
func (p *Platform) ensurePointer(seat uintptr) {
	p.mu.Lock()
	if p.seat.pointer != nil {
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()
	args := []wlArgument{{}}
	proxy := p.conn.marshalNew(seat, 0 /* get_pointer */, ifacePointer, 1, args, nil)
	obj := p.conn.add(proxy, ifacePointer, p,
		cbPointerEnter, cbPointerLeave, cbPointerMotion, cbPointerButton, cbPointerAxis)
	p.mu.Lock()
	p.seat.pointer = obj
	p.mu.Unlock()
}

// ensureKeyboard creates the keyboard proxy when the seat advertises one.
func (p *Platform) ensureKeyboard(seat uintptr) {
	p.mu.Lock()
	if p.seat.keyboard != nil {
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()
	args := []wlArgument{{}}
	proxy := p.conn.marshalNew(seat, 1 /* get_keyboard */, ifaceKeyboard, 1, args, nil)
	obj := p.conn.add(proxy, ifaceKeyboard, p,
		cbKeyboardKeymap, cbKeyboardEnter, cbKeyboardLeave, cbKeyboardKey, cbKeyboardModifiers)
	p.mu.Lock()
	p.seat.keyboard = obj
	p.mu.Unlock()
}

// Run processes Wayland events until Quit.
func (p *Platform) Run(onFinish func()) {
	onFinish()
	for !p.quitting() {
		p.conn.pump(16 * time.Millisecond)
		if err := p.conn.displayError(); err != nil {
			fmt.Fprintf(os.Stderr, "go-gpui: %v\n", err)
			break
		}
		p.runDispatch()
		p.presentDirty()
	}
	p.runDispatch()
}

func (p *Platform) quitting() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.quit
}

// Quit stops the event loop.
func (p *Platform) Quit() {
	p.mu.Lock()
	p.quit = true
	p.mu.Unlock()
}

// Displays returns a single logical display.
func (p *Platform) Displays() []platform.Display {
	return []platform.Display{{
		ID:          1,
		Bounds:      geometry.BoundsPixels(0, 0, 1920, 1080),
		ScaleFactor: 1,
	}}
}

// PrimaryDisplay returns the logical display.
func (p *Platform) PrimaryDisplay() (platform.Display, bool) { return p.Displays()[0], true }

// Appearance reports light (no xdg-decoration dark detection).
func (p *Platform) Appearance() color.WindowAppearance { return color.WindowAppearanceLight }

// ReadClipboard is not supported by the core protocol (needs wp-primary/
// data-control extensions).
func (p *Platform) ReadClipboard() (platform.ClipboardItem, bool) {
	return platform.ClipboardItem{}, false
}

// WriteClipboard is not supported by the core protocol.
func (p *Platform) WriteClipboard(item platform.ClipboardItem) {}

// DispatchOnMainThread queues f for the Run loop (thread-safe).
func (p *Platform) DispatchOnMainThread(f func()) {
	p.mu.Lock()
	p.dispatchQueue = append(p.dispatchQueue, f)
	p.mu.Unlock()
}

func (p *Platform) runDispatch() {
	p.mu.Lock()
	queue := p.dispatchQueue
	p.dispatchQueue = nil
	p.mu.Unlock()
	for _, f := range queue {
		f()
	}
}

// Now returns the wall clock.
func (p *Platform) Now() time.Time { return time.Now() }

// RunsEventLoop reports that the Wayland Run loop delivers dispatched
// callbacks asynchronously (platform.EventLoopBackend).
func (p *Platform) RunsEventLoop() bool { return true }

// TextSystem builds the system text system.
func (p *Platform) TextSystem() platform.TextSystem {
	if p.textSys == nil {
		p.textSys = text.NewSystemWithSystemFonts()
	}
	return p.textSys
}

// OpenWindow creates an xdg toplevel surface.
func (p *Platform) OpenWindow(options platform.WindowOptions, callbacks platform.WindowCallbacks) (platform.PlatformWindow, error) {
	if p.globals.compositor == nil || p.globals.wmBase == nil {
		return nil, errors.New("wayland: platform is not connected")
	}
	size := geometry.SizePixels(800, 600)
	if options.WindowBounds != nil {
		size = options.WindowBounds.Bounds.Size
	}
	w := &Window{
		p:         p,
		size:      size,
		scale:     1,
		callbacks: callbacks,
		atlas:     render.NewAtlas(),
		title:     options.Title,
		visible:   true,
		active:    true,
	}

	c := p.conn
	args := []wlArgument{{}}
	surface := c.marshalNew(p.globals.compositor.proxy, 0 /* create_surface */, ifaceSurface, p.globals.compositorVersion, args, nil)
	w.surface = c.add(surface, ifaceSurface, w, cbSurfaceEnter, cbSurfaceLeave)

	args = []wlArgument{{}, {}}
	setPtr(&args[1], surface)
	xdgSurface := c.marshalNew(p.globals.wmBase.proxy, 2 /* get_xdg_surface */, xdg().surface, 1, args, nil)
	w.xdgSurface = c.add(xdgSurface, xdg().surface, w, cbXdgSurfaceConfigure)

	args = []wlArgument{{}}
	toplevel := c.marshalNew(xdgSurface, 1 /* get_toplevel */, xdg().toplevel, 1, args, nil)
	w.toplevel = c.add(toplevel, xdg().toplevel, w, cbXdgToplevelConfigure, cbXdgToplevelClose)

	p.mu.Lock()
	p.windows[surface] = w
	p.mu.Unlock()

	if options.Title != "" {
		w.SetTitle(options.Title)
	}
	w.setAppID("go-gpui")

	// The initial commit with no buffer starts the configure dance.
	c.sendArgs(w.surface.proxy, 6 /* commit */)
	c.flush()
	callbacks.OnResize(size, w.scale)
	callbacks.OnActiveStatus(true)
	callbacks.OnVisibility(true)
	return w, nil
}

func (p *Platform) removeWindow(w *Window) {
	if w.surface == nil {
		return
	}
	p.mu.Lock()
	delete(p.windows, w.surface.proxy)
	p.mu.Unlock()
}

func (p *Platform) presentDirty() {
	p.mu.Lock()
	ws := make([]*Window, 0, len(p.windows))
	for _, w := range p.windows {
		ws = append(ws, w)
	}
	p.mu.Unlock()
	for _, w := range ws {
		w.presentPending()
	}
}

// windowForSurface finds the window that should receive pointer/keyboard
// events.
func (p *Platform) windowForSurface(proxy uintptr) *Window {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.windows[proxy]
}

// currentModifiers maps the latest xkb modifier mask (group 1, standard
// positions) to gpui modifiers.
func (p *Platform) currentModifiers() keymap.Modifiers {
	m := p.depressedMods
	return keymap.Modifiers{
		Shift:    m&(1<<0) != 0,
		Control:  m&(1<<2) != 0,
		Alt:      m&(1<<3) != 0,
		Platform: m&(1<<6) != 0,
	}
}

func pointerButton(code uint32) (platform.MouseButton, bool) {
	switch code {
	case 0x110:
		return platform.ButtonLeft, true
	case 0x111:
		return platform.ButtonRight, true
	case 0x112:
		return platform.ButtonMiddle, true
	case 0x113:
		return platform.ButtonNavigate, true
	case 0x114:
		return platform.ButtonNavigate, true
	}
	return 0, false
}

// ---------------------------------------------------------------------------
// Facilities not wired on Wayland yet (uses the XDG desktop
// portal for dialogs; cursor-shape-v1 for cursors).
// ---------------------------------------------------------------------------

// PromptForPaths is not implemented on Wayland: always fails (
// prompt_for_paths goes through the XDG portal).
func (p *Platform) PromptForPaths(options platform.FileDialogOptions) ([]string, bool) {
	return nil, false
}

// PromptForPath is not implemented on Wayland (prompt_for_new_path).
func (p *Platform) PromptForPath(options platform.FileDialogOptions) (string, bool) {
	return "", false
}

// OpenURL is not implemented on Wayland (open_url via portal).
func (p *Platform) OpenURL(url string) error { return nil }

// SendNotification is not implemented on Wayland (notify via portal).
func (p *Platform) SendNotification(notification platform.Notification) error { return nil }

// CaptureDisplay is not implemented on Wayland.
func (p *Platform) CaptureDisplay(displayID uint32) (image.Image, bool) {
	return nil, false
}

// SetCursor is a stub: Wayland cursor shaping (cursor-shape-v1) is not
// wired yet.
func (p *Platform) SetCursor(style platform.MouseCursorStyle) {}
