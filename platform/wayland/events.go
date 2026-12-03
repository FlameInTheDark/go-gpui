//go:build linux

package wayland

import (
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/keymap"
	"github.com/FlameInTheDark/go-gpui/platform"
)

// ---------------------------------------------------------------------------
// Listener callbacks
//
// Every callback receives the callbackData pointer libwayland stored for the
// proxy, then the proxy itself, then the event arguments.
// ---------------------------------------------------------------------------

var (
	noopCallback = purego.NewCallback(func(unsafe.Pointer, uintptr) {})

	cbRegistryGlobal       = purego.NewCallback(onRegistryGlobal)
	cbRegistryGlobalRemove = purego.NewCallback(onRegistryGlobalRemove)
	cbShmFormat            = purego.NewCallback(onShmFormat)
	cbSeatCapabilities     = purego.NewCallback(onSeatCapabilities)
	cbSurfaceEnter         = purego.NewCallback(onSurfaceEnter)
	cbSurfaceLeave         = purego.NewCallback(onSurfaceLeave)
	cbBufferRelease        = purego.NewCallback(onBufferRelease)
	cbWmBasePing           = purego.NewCallback(onWmBasePing)
	cbXdgSurfaceConfigure  = purego.NewCallback(onXdgSurfaceConfigure)
	cbXdgToplevelConfigure = purego.NewCallback(onXdgToplevelConfigure)
	cbXdgToplevelClose     = purego.NewCallback(onXdgToplevelClose)

	cbPointerEnter  = purego.NewCallback(onPointerEnter)
	cbPointerLeave  = purego.NewCallback(onPointerLeave)
	cbPointerMotion = purego.NewCallback(onPointerMotion)
	cbPointerButton = purego.NewCallback(onPointerButton)
	cbPointerAxis   = purego.NewCallback(onPointerAxis)

	cbKeyboardKeymap    = purego.NewCallback(onKeyboardKeymap)
	cbKeyboardEnter     = purego.NewCallback(onKeyboardEnter)
	cbKeyboardLeave     = purego.NewCallback(onKeyboardLeave)
	cbKeyboardKey       = purego.NewCallback(onKeyboardKey)
	cbKeyboardModifiers = purego.NewCallback(onKeyboardModifiers)
)

func callbackObject(data unsafe.Pointer) *wlObject {
	if data == nil {
		return nil
	}
	return (*callbackData)(data).obj
}

func onRegistryGlobal(data unsafe.Pointer, registry uintptr, name uint32, ifaceName *byte, version uint32) {
	if data == nil {
		return
	}
	cd := (*callbackData)(data)
	p, _ := cd.obj.owner.(*Platform)
	if p != nil {
		p.bindGlobal(cd.conn, registry, name, goString(ifaceName), version)
	}
}

func onRegistryGlobalRemove(data unsafe.Pointer, _ uintptr, _ uint32) {}

func onShmFormat(data unsafe.Pointer, _ uintptr, _ uint32) {}

func onSeatCapabilities(data unsafe.Pointer, seat uintptr, caps uint32) {
	obj := callbackObject(data)
	if obj == nil {
		return
	}
	p, _ := obj.owner.(*Platform)
	if p == nil {
		return
	}
	p.mu.Lock()
	p.globals.seatCaps = caps
	p.mu.Unlock()
	if caps&1 != 0 {
		p.ensurePointer(seat)
	}
	if caps&2 != 0 {
		p.ensureKeyboard(seat)
	}
}

func onSurfaceEnter(unsafe.Pointer, uintptr, uintptr) {}
func onSurfaceLeave(unsafe.Pointer, uintptr, uintptr) {}

func onBufferRelease(data unsafe.Pointer, _ uintptr) {
	obj := callbackObject(data)
	if obj == nil {
		return
	}
	if w, _ := obj.owner.(*Window); w != nil {
		// The Run loop presents the latest frame on its next tick; a frame
		// produced while the buffer was busy is still marked dirty.
		w.bufferBusy = false
	}
}

func onWmBasePing(data unsafe.Pointer, wmBase uintptr, serial uint32) {
	obj := callbackObject(data)
	if obj == nil {
		return
	}
	if p, _ := obj.owner.(*Platform); p != nil {
		args := []wlArgument{{}}
		setUint(&args[0], serial)
		p.conn.marshal(wmBase, 3, args, nil)
	}
}

func onXdgSurfaceConfigure(data unsafe.Pointer, xdgSurface uintptr, serial uint32) {
	obj := callbackObject(data)
	if obj == nil {
		return
	}
	w, _ := obj.owner.(*Window)
	if w == nil {
		return
	}
	w.p.conn.sendArgs(xdgSurface, 4 /* ack_configure */, serial)
	first := !w.configured
	w.configured = true
	size := w.pendingSize
	w.pendingSize = geometry.Size[geometry.Pixels]{}
	if size.Width > 0 && size.Height > 0 && size != w.size {
		// Apply the size only after ack_configure; OnResize draws the
		// resized frame, which must not commit before the ack.
		w.size = size
		w.callbacks.OnResize(size, w.scale)
		return
	}
	if first && w.lastScene != nil {
		// The first Draw happened before the compositor configured the
		// surface; paint it now that a buffer may be attached.
		w.paint()
	}
}

func onXdgToplevelConfigure(data unsafe.Pointer, _ uintptr, width, height int32, _ uintptr) {
	obj := callbackObject(data)
	if obj == nil {
		return
	}
	w, _ := obj.owner.(*Window)
	if w == nil || width <= 0 || height <= 0 {
		return
	}
	w.pendingSize = geometry.SizePixels(float32(width), float32(height))
}

func onXdgToplevelClose(data unsafe.Pointer, _ uintptr) {
	obj := callbackObject(data)
	if obj == nil {
		return
	}
	w, _ := obj.owner.(*Window)
	if w == nil {
		return
	}
	// Close tears down the proxies (including the one dispatching this
	// event) and invokes OnClose once.
	w.Close()
}

// ---------------------------------------------------------------------------
// Pointer
// ---------------------------------------------------------------------------

func onPointerEnter(data unsafe.Pointer, _ uintptr, _ uint32, surface uintptr, sx, sy int32) {
	obj := callbackObject(data)
	if obj == nil {
		return
	}
	p, _ := obj.owner.(*Platform)
	if p == nil {
		return
	}
	p.mu.Lock()
	p.pointerFocus = surface
	p.mu.Unlock()
	if w := p.windowForSurface(surface); w != nil {
		w.dispatchMotion(fixedToFloat(sx), fixedToFloat(sy))
	}
}

func onPointerLeave(data unsafe.Pointer, _ uintptr, _ uint32, _ uintptr) {
	obj := callbackObject(data)
	if obj == nil {
		return
	}
	if p, _ := obj.owner.(*Platform); p != nil {
		p.mu.Lock()
		p.pointerFocus = 0
		p.mu.Unlock()
	}
}

func onPointerMotion(data unsafe.Pointer, _ uintptr, _ uint32, sx, sy int32) {
	obj := callbackObject(data)
	if obj == nil {
		return
	}
	p, _ := obj.owner.(*Platform)
	if p == nil {
		return
	}
	p.mu.Lock()
	focus := p.pointerFocus
	p.mu.Unlock()
	if w := p.windowForSurface(focus); w != nil {
		w.dispatchMotion(fixedToFloat(sx), fixedToFloat(sy))
	}
}

func onPointerButton(data unsafe.Pointer, _ uintptr, _ uint32, _ uint32, button, state uint32) {
	obj := callbackObject(data)
	if obj == nil {
		return
	}
	p, _ := obj.owner.(*Platform)
	if p == nil {
		return
	}
	p.mu.Lock()
	focus := p.pointerFocus
	p.mu.Unlock()
	w := p.windowForSurface(focus)
	if w == nil {
		return
	}
	btn, ok := pointerButton(button)
	if !ok {
		return
	}
	mods := p.currentModifiers()
	if state == 1 {
		w.clickCount = w.nextClickCount()
		w.callbacks.OnInput(platform.MouseDownEvent{
			Button: btn, Position: w.lastPointer, Modifiers: mods, ClickCount: w.clickCount,
		})
	} else {
		w.callbacks.OnInput(platform.MouseUpEvent{
			Button: btn, Position: w.lastPointer, Modifiers: mods, ClickCount: w.clickCount,
		})
	}
}

func onPointerAxis(data unsafe.Pointer, _ uintptr, _ uint32, axis uint32, value int32) {
	obj := callbackObject(data)
	if obj == nil {
		return
	}
	p, _ := obj.owner.(*Platform)
	if p == nil {
		return
	}
	p.mu.Lock()
	focus := p.pointerFocus
	p.mu.Unlock()
	w := p.windowForSurface(focus)
	if w == nil {
		return
	}
	notches := fixedToFloat(value) / 10
	var dx, dy float32
	if axis == 0 {
		dy = -notches * 3
	} else {
		dx = notches * 3
	}
	w.callbacks.OnInput(platform.ScrollEvent{
		Position:  w.lastPointer,
		Delta:     platform.ScrollDeltaLines(dx, dy),
		Modifiers: p.currentModifiers(),
		Source:    platform.ScrollSourcePointer,
	})
}

// ---------------------------------------------------------------------------
// Keyboard
// ---------------------------------------------------------------------------

func onKeyboardKeymap(data unsafe.Pointer, _ uintptr, _ uint32, fd int32, _ uint32) {
	// The pure-Go build does not parse xkb keymaps; key events use the
	// built-in evdev table. The descriptor is ours to close.
	if fd >= 0 {
		syscall.Close(int(fd))
	}
}

func onKeyboardEnter(data unsafe.Pointer, _ uintptr, _ uint32, surface uintptr, _ uintptr) {
	obj := callbackObject(data)
	if obj == nil {
		return
	}
	if p, _ := obj.owner.(*Platform); p != nil {
		p.mu.Lock()
		p.keyboardFocus = surface
		p.mu.Unlock()
	}
}

func onKeyboardLeave(data unsafe.Pointer, _ uintptr, _ uint32, _ uintptr) {
	obj := callbackObject(data)
	if obj == nil {
		return
	}
	if p, _ := obj.owner.(*Platform); p != nil {
		p.mu.Lock()
		p.keyboardFocus = 0
		p.mu.Unlock()
	}
}

func onKeyboardKey(data unsafe.Pointer, _ uintptr, _ uint32, _ uint32, key, state uint32) {
	obj := callbackObject(data)
	if obj == nil {
		return
	}
	p, _ := obj.owner.(*Platform)
	if p == nil {
		return
	}
	p.mu.Lock()
	focus := p.keyboardFocus
	p.mu.Unlock()
	w := p.windowForSurface(focus)
	if w == nil {
		return
	}
	name, ok := keycodeToKey[key]
	if !ok {
		return
	}
	mods := p.currentModifiers()
	stroke := keymap.Keystroke{Key: name, Modifiers: mods}
	if len(name) == 1 && !mods.Control && !mods.Alt && !mods.Platform {
		if mods.Shift {
			stroke.KeyChar = shiftedKey(name)
		} else {
			stroke.KeyChar = name
		}
	}
	if state == 1 {
		w.callbacks.OnInput(platform.KeyDownEvent{Keystroke: stroke})
	} else {
		w.callbacks.OnInput(platform.KeyUpEvent{Keystroke: stroke})
	}
}

func onKeyboardModifiers(data unsafe.Pointer, _ uintptr, _ uint32, depressed, _, _, _ uint32) {
	obj := callbackObject(data)
	if obj == nil {
		return
	}
	if p, _ := obj.owner.(*Platform); p != nil {
		p.mu.Lock()
		p.depressedMods = depressed
		p.mu.Unlock()
	}
}
