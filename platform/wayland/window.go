//go:build linux

package wayland

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/platform"
	"github.com/FlameInTheDark/go-gpui/platform/internal/software"
	"github.com/FlameInTheDark/go-gpui/platform/internal/vulkan"
	"github.com/FlameInTheDark/go-gpui/render"
)

// SetCursor applies a system cursor shape (currently a no-op stub on
// Wayland: cursor-shape-v1 is not wired yet). gpui.Window sniff-installs
// it as the cursor applier, uniformly across platforms.
func (w *Window) SetCursor(style platform.MouseCursorStyle) {
	if w.p != nil {
		w.p.SetCursor(style)
	}
}

// ---------------------------------------------------------------------------
// Window
// ---------------------------------------------------------------------------

// Window is an xdg toplevel presenting Vulkan frames when a driver is
// available and software-rasterized wl_shm buffers otherwise.
type Window struct {
	p           *Platform
	surface     *wlObject
	xdgSurface  *wlObject
	toplevel    *wlObject
	size        geometry.Size[geometry.Pixels]
	scale       float32
	callbacks   platform.WindowCallbacks
	atlas       *render.Atlas
	title       string
	visible     bool
	active      bool
	closed      bool
	configured  bool
	pendingSize geometry.Size[geometry.Pixels]

	// shm buffer state (software path)
	poolFile   *os.File
	poolMapped []byte
	buffer     *wlObject
	bufW       int
	bufH       int
	bufferBusy bool

	// Presentation state
	lastScene    *render.Scene
	sceneVersion uint64
	softVersion  uint64
	softDirty    bool
	lastImage    *render.RenderImage
	framebuffer  software.Framebuffer
	gpu          *vulkan.Renderer
	gpuTried     bool

	lastPointer geometry.Point[geometry.Pixels]
	clickCount  int
	lastClickAt int64

	input platform.InputHandler
}

// ensureBuffer creates or resizes the shm pool and buffer.
func (w *Window) ensureBuffer(width, height int) error {
	if width <= 0 || height <= 0 {
		return nil
	}
	if w.poolFile != nil && w.bufW == width && w.bufH == height && w.buffer != nil {
		return nil
	}
	w.destroyBuffer()

	stride := width * 4
	size := stride * height

	// A temp file in the runtime dir is shm-backed.
	f, err := os.CreateTemp(os.Getenv("XDG_RUNTIME_DIR"), "go-gpui-shm-")
	if err != nil {
		return err
	}
	if err := f.Truncate(int64(size)); err != nil {
		f.Close()
		return err
	}
	fd := int(f.Fd())
	mapped, err := syscall.Mmap(fd, 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		f.Close()
		return err
	}
	// The descriptor keeps the storage alive after the name is gone; wl_shm
	// receives a duplicate through SCM_RIGHTS.
	_ = os.Remove(f.Name())

	c := w.p.conn
	// wl_shm.create_pool(new_id, fd, size)
	args := []wlArgument{{}, {}, {}}
	setUint(&args[0], 0)
	setInt(&args[1], int32(fd))
	setInt(&args[2], int32(size))
	pool := c.marshalNew(w.p.globals.shm.proxy, 0 /* create_pool */, ifaceShmPool, 1, args, nil)

	// wl_shm_pool.create_buffer(new_id, offset, w, h, stride, format)
	args = []wlArgument{{}, {}, {}, {}, {}, {}}
	setUint(&args[0], 0)
	setInt(&args[1], 0)
	setInt(&args[2], int32(width))
	setInt(&args[3], int32(height))
	setInt(&args[4], int32(stride))
	setUint(&args[5], 0) // ARGB8888
	buffer := c.marshalNew(pool, 0 /* create_buffer */, ifaceBuffer, 1, args, nil)

	// The descriptor travels with the pool request; send it before the file
	// can be closed. The pool proxy itself is no longer needed.
	c.flush()
	c.destroyProxy(pool, 1 /* destroy */)

	w.poolFile = f
	w.poolMapped = mapped
	w.bufW, w.bufH = width, height
	w.buffer = c.add(buffer, ifaceBuffer, w, cbBufferRelease)
	return nil
}

func (w *Window) destroyBuffer() {
	if w.poolMapped != nil {
		syscall.Munmap(w.poolMapped)
		w.poolMapped = nil
	}
	if w.buffer != nil {
		w.p.conn.destroy(w.buffer, 0 /* destroy */)
		w.buffer = nil
	}
	if w.poolFile != nil {
		w.poolFile.Close()
		w.poolFile = nil
	}
	w.bufW, w.bufH = 0, 0
	w.bufferBusy = false
}

// Draw renders the scene and presents it. Before the first configure the
// scene is only recorded; the configure handler paints it.
func (w *Window) Draw(scene *render.Scene) {
	if w.closed {
		return
	}
	w.lastScene = scene
	w.sceneVersion++
	if !w.configured {
		return
	}
	w.paint()
}

// paint renders the latest scene with the GPU when available, else with the
// software rasterizer.
func (w *Window) paint() {
	dev := geometry.SizeToDevicePixels(w.size, w.scale)
	width := int(dev.Width.AsI32())
	height := int(dev.Height.AsI32())
	if w.lastScene == nil || width <= 0 || height <= 0 {
		return
	}
	if !w.gpuTried {
		w.gpuTried = true
		if !gpuRendererDisabled() {
			gpu, err := vulkan.NewWaylandRenderer(w.p.conn.display, w.surface.proxy, width, height)
			if err != nil {
				fmt.Fprintf(os.Stderr, "go-gpui: Vulkan unavailable (%v); using software rendering\n", err)
			} else if w.closed {
				gpu.Close()
				return
			} else {
				w.gpu = gpu
			}
		}
	}
	if w.gpu != nil {
		if err := w.gpu.Render(w.lastScene, w.sceneVersion, w.atlas, width, height); err != nil {
			fmt.Fprintf(os.Stderr, "go-gpui: Vulkan rendering failed (%v); using software rendering\n", err)
			w.gpu.Close()
			w.gpu = nil
		} else {
			w.softDirty = false
			return
		}
	}
	if w.softVersion != w.sceneVersion || w.lastImage == nil {
		w.lastImage = w.framebuffer.Draw(w.lastScene, w.atlas, width, height)
		w.softVersion = w.sceneVersion
	}
	w.softDirty = true
	w.presentPending()
}

// presentPending attaches the latest software frame and commits it.
func (w *Window) presentPending() {
	if w.closed || !w.configured || w.gpu != nil || !w.softDirty || w.lastImage == nil {
		return
	}
	img := w.lastImage
	if w.bufferBusy {
		return // a resize waits for wl_buffer.release too
	}
	if err := w.ensureBuffer(img.Width, img.Height); err != nil {
		fmt.Fprintf(os.Stderr, "wayland present: %v\n", err)
		return
	}
	if w.poolMapped == nil || w.buffer == nil {
		return
	}

	// ARGB8888: premultiplied, little-endian B, G, R, A byte order.
	src := img.Pixels
	dst := w.poolMapped
	n := len(dst)
	if len(src) < n {
		n = len(src)
	}
	for i := 0; i+4 <= n; i += 4 {
		r8, g8, b8, a8 := src[i], src[i+1], src[i+2], src[i+3]
		dst[i] = uint8(uint16(b8) * uint16(a8) / 255)
		dst[i+1] = uint8(uint16(g8) * uint16(a8) / 255)
		dst[i+2] = uint8(uint16(r8) * uint16(a8) / 255)
		dst[i+3] = a8
	}

	c := w.p.conn
	// wl_surface.attach(buffer, 0, 0)
	args := []wlArgument{{}, {}, {}}
	setPtr(&args[0], w.buffer.proxy)
	setInt(&args[1], 0)
	setInt(&args[2], 0)
	c.marshal(w.surface.proxy, 1 /* attach */, args, nil)

	if w.p.globals.compositorVersion >= 4 {
		// wl_surface.damage_buffer(0, 0, w, h)
		args = []wlArgument{{}, {}, {}, {}}
		setInt(&args[0], 0)
		setInt(&args[1], 0)
		setInt(&args[2], int32(img.Width))
		setInt(&args[3], int32(img.Height))
		c.marshal(w.surface.proxy, 9 /* damage_buffer */, args, nil)
	} else {
		// wl_surface.damage(0, 0, w, h) in surface coordinates.
		args = []wlArgument{{}, {}, {}, {}}
		setInt(&args[0], 0)
		setInt(&args[1], 0)
		setInt(&args[2], int32(img.Width))
		setInt(&args[3], int32(img.Height))
		c.marshal(w.surface.proxy, 2 /* damage */, args, nil)
	}

	// wl_surface.commit
	c.sendArgs(w.surface.proxy, 6)
	c.flush()
	w.bufferBusy = true
	w.softDirty = false
}

// dispatchMotion reports pointer motion in logical pixels.
func (w *Window) dispatchMotion(x, y float32) {
	w.lastPointer = geometry.PointPixels(x, y)
	w.callbacks.OnInput(platform.MouseMoveEvent{Position: w.lastPointer})
}

// nextClickCount implements the 1-2-3 click cadence.
func (w *Window) nextClickCount() int {
	now := time.Now().UnixMilli()
	if now-w.lastClickAt < 500 {
		w.clickCount++
	} else {
		w.clickCount = 1
	}
	if w.clickCount > 3 {
		w.clickCount = 1
	}
	w.lastClickAt = now
	return w.clickCount
}

func (w *Window) setAppID(id string) {
	if w.toplevel != nil {
		w.p.conn.sendString(w.toplevel.proxy, 3 /* set_app_id */, id)
	}
}

// RendererInfo reports the active presentation path for the debug overlay.
func (w *Window) RendererInfo() string {
	if w.gpu != nil {
		return "Vulkan (Wayland)"
	}
	if w.gpuTried {
		return "software (wl_shm)"
	}
	return "pending (Wayland)"
}

// gpuRendererDisabled reports GPUI_RENDERER=software/cpu/gdi/none/off.
func gpuRendererDisabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GPUI_RENDERER"))) {
	case "software", "cpu", "gdi", "none", "off", "0":
		return true
	}
	return false
}

// ---------------------------------------------------------------------------
// PlatformWindow interface
// ---------------------------------------------------------------------------

func (w *Window) SetTitle(title string) {
	w.title = title
	if w.toplevel != nil {
		w.p.conn.sendString(w.toplevel.proxy, 2 /* set_title */, title)
	}
}

func (w *Window) Title() string { return w.title }

func (w *Window) Resize(size geometry.Size[geometry.Pixels]) {
	w.size = size
}

func (w *Window) Bounds() geometry.Bounds[geometry.Pixels] {
	return geometry.BoundsPixels(0, 0, w.size.Width.AsF32(), w.size.Height.AsF32())
}

func (w *Window) ContentSize() geometry.Size[geometry.Pixels] { return w.size }

func (w *Window) ScaleFactor() float32 { return w.scale }

func (w *Window) Appearance() color.WindowAppearance { return color.WindowAppearanceLight }

func (w *Window) BackgroundAppearance() platform.WindowBackgroundAppearance {
	return platform.BackgroundOpaque
}

func (w *Window) IsMaximized() bool { return false }

func (w *Window) ToggleFullscreen() {
	if w.toplevel != nil {
		w.p.conn.sendArgs(w.toplevel.proxy, 11 /* set_fullscreen */, 0)
	}
}

func (w *Window) IsFullscreen() bool { return false }

func (w *Window) Minimize() {
	if w.toplevel != nil {
		w.p.conn.sendArgs(w.toplevel.proxy, 13 /* set_minimized */)
	}
}

func (w *Window) Activate() { w.active = true }

func (w *Window) IsActive() bool { return w.active }

func (w *Window) IsVisible() bool { return w.visible }

func (w *Window) Show() { w.visible = true }

func (w *Window) Hide() { w.visible = false }

func (w *Window) Close() {
	if w.closed {
		return
	}
	w.closed = true
	if w.gpu != nil {
		w.gpu.Close()
		w.gpu = nil
	}
	w.destroyBuffer()
	c := w.p.conn
	w.p.removeWindow(w)
	if w.toplevel != nil {
		c.destroy(w.toplevel, 0 /* destroy */)
		w.toplevel = nil
	}
	if w.xdgSurface != nil {
		c.destroy(w.xdgSurface, 0 /* destroy */)
		w.xdgSurface = nil
	}
	if w.surface != nil {
		c.destroy(w.surface, 0 /* destroy */)
		w.surface = nil
	}
	c.flush()
	w.callbacks.OnClose()
}

func (w *Window) SpriteAtlas() *render.Atlas { return w.atlas }

func (w *Window) RequestFrame(opts platform.RequestFrameOptions) {
	w.callbacks.OnRequestFrame(opts)
}

func (w *Window) SetInputHandler(handler platform.InputHandler) { w.input = handler }

func (w *Window) TakeInputHandler() platform.InputHandler { return w.input }

func (w *Window) InvalidateCharacterCoordinates(bounds geometry.Bounds[geometry.Pixels]) {}

func (w *Window) WriteClipboard(item platform.ClipboardItem) {}

func (w *Window) ReadClipboard() (platform.ClipboardItem, bool) {
	return platform.ClipboardItem{}, false
}

func (w *Window) ShowWindowMenu(position geometry.Point[geometry.Pixels]) {}

// ---------------------------------------------------------------------------
// Keycodes (Linux evdev, as delivered by wl_keyboard.key)
// ---------------------------------------------------------------------------

// keycodeToKey maps evdev keycodes to gpui key names.
var keycodeToKey = map[uint32]string{
	1:  "escape",
	12: "-", 13: "=", 14: "backspace", 15: "tab",
	16: "q", 17: "w", 18: "e", 19: "r", 20: "t", 21: "y", 22: "u",
	23: "i", 24: "o", 25: "p", 26: "[", 27: "]", 28: "enter", 29: "control",
	30: "a", 31: "s", 32: "d", 33: "f", 34: "g", 35: "h", 36: "j", 37: "k",
	38: "l", 39: ";", 40: "'", 41: "`", 42: "shift", 43: "\\", 44: "z",
	45: "x", 46: "c", 47: "v", 48: "b", 49: "n", 50: "m", 51: ",", 52: ".",
	53: "/", 54: "shift", 55: "numpad*", 56: "alt", 57: "space", 58: "capslock",
	59: "f1", 60: "f2", 61: "f3", 62: "f4", 63: "f5", 64: "f6", 65: "f7",
	66: "f8", 67: "f9", 68: "f10", 87: "f11", 88: "f12",
	96: "enter", 97: "control", 98: "numpad/", 99: "sysreq", 100: "alt",
	102: "home", 103: "up", 104: "pageup", 105: "left", 106: "right",
	107: "end", 108: "down", 109: "pagedown", 110: "insert", 111: "delete",
	125: "platform", 126: "platform",
}

// shiftedKey returns the shifted character of a single-char key.
func shiftedKey(key string) string {
	if len(key) != 1 {
		return key
	}
	switch key[0] {
	case 'a':
		return "A"
	case 'b':
		return "B"
	case 'c':
		return "C"
	case 'd':
		return "D"
	case 'e':
		return "E"
	case 'f':
		return "F"
	case 'g':
		return "G"
	case 'h':
		return "H"
	case 'i':
		return "I"
	case 'j':
		return "J"
	case 'k':
		return "K"
	case 'l':
		return "L"
	case 'm':
		return "M"
	case 'n':
		return "N"
	case 'o':
		return "O"
	case 'p':
		return "P"
	case 'q':
		return "Q"
	case 'r':
		return "R"
	case 's':
		return "S"
	case 't':
		return "T"
	case 'u':
		return "U"
	case 'v':
		return "V"
	case 'w':
		return "W"
	case 'x':
		return "X"
	case 'y':
		return "Y"
	case 'z':
		return "Z"
	case '1':
		return "!"
	case '2':
		return "@"
	case '3':
		return "#"
	case '4':
		return "$"
	case '5':
		return "%"
	case '6':
		return "^"
	case '7':
		return "&"
	case '8':
		return "*"
	case '9':
		return "("
	case '0':
		return ")"
	case ';':
		return ":"
	case '\'':
		return "\""
	case '`':
		return "~"
	case '\\':
		return "|"
	case ',':
		return "<"
	case '.':
		return ">"
	case '/':
		return "?"
	case '[':
		return "{"
	case ']':
		return "}"
	case '=':
		return "+"
	case '-':
		return "_"
	}
	return key
}

// SupportsCustomDecorations reports client-side decorations; the Wayland
// implementation keeps the compositor's frame.
func (w *Window) SupportsCustomDecorations() bool { return false }

// Decorations implements platform.DecorationsQuerier (the compositor's
// frame is always server-side on this backend today).
func (w *Window) Decorations() platform.WindowDecorations {
	return platform.DecorationsServer
}

// WindowControls implements platform.WindowControlsQuerier.
func (w *Window) WindowControls() platform.WindowControls {
	return platform.WindowControls{Minimize: true, Maximize: true, Fullscreen: true, WindowMenu: true}
}

// StartWindowDrag is a no-op (the compositor frame owns dragging).
func (w *Window) StartWindowDrag() {}

// ToggleMaximize is a no-op on the Wayland backend.
func (w *Window) ToggleMaximize() {}
