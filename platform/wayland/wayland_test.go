//go:build linux

package wayland

import (
	"testing"
	"unsafe"
)

func cstringAt(addr uintptr) string { return goString((*byte)(pointerAt(addr))) }

func messagesAt(addr uintptr, n int32) []wlMessage {
	return unsafe.Slice((*wlMessage)(pointerAt(addr)), n)
}

// TestFixed checks the 24.8 fixed-point conversion.
func TestFixed(t *testing.T) {
	if f := fixedToFloat(256); f != 1 {
		t.Fatalf("fixedToFloat(256) = %v, want 1", f)
	}
	if f := fixedToFloat(128); f != 0.5 {
		t.Fatalf("fixedToFloat(128) = %v, want 0.5", f)
	}
}

// TestArgumentEncoding checks the union slots the marshaller fills.
func TestArgumentEncoding(t *testing.T) {
	var a wlArgument
	setUint(&a, 0xdeadbeef)
	if got := *(*uint32)(unsafe.Pointer(&a.v)); got != 0xdeadbeef {
		t.Fatalf("uint arg = %#x, want 0xdeadbeef", got)
	}
	setInt(&a, -5)
	if got := *(*int32)(unsafe.Pointer(&a.v)); got != -5 {
		t.Fatalf("int arg = %d, want -5", got)
	}
	setPtr(&a, 0x1234)
	if a.v != 0x1234 {
		t.Fatalf("pointer arg = %#x, want 0x1234", a.v)
	}
}

// TestGoString checks decoding of interface names.
func TestGoString(t *testing.T) {
	b := []byte("xdg_wm_base\x00")
	if got := goString(&b[0]); got != "xdg_wm_base" {
		t.Fatalf("goString = %q, want xdg_wm_base", got)
	}
}

// TestLayouts pins the C struct layouts libwayland reads.
func TestLayouts(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("C layout check assumes 64-bit")
	}
	if got := unsafe.Sizeof(wlInterface{}); got != 40 {
		t.Fatalf("wlInterface size = %d, want 40", got)
	}
	if got := unsafe.Sizeof(wlMessage{}); got != 24 {
		t.Fatalf("wlMessage size = %d, want 24", got)
	}
	if got := unsafe.Sizeof(wlArgument{}); got != 8 {
		t.Fatalf("wlArgument size = %d, want 8", got)
	}
	// Name at 0, Version at 8, MethodCount at 12, Methods at 16,
	// EventCount at 24, Events at 32 (the pointer realigns).
	var i wlInterface
	base := uintptr(unsafe.Pointer(&i))
	if got := uintptr(unsafe.Pointer(&i.Methods)) - base; got != 16 {
		t.Fatalf("Methods offset = %d, want 16", got)
	}
	if got := uintptr(unsafe.Pointer(&i.Events)) - base; got != 32 {
		t.Fatalf("Events offset = %d, want 32", got)
	}
}

// TestLoadLibwayland verifies the purego binding resolves the client library
// and its core data symbols. It skips on machines without libwayland-client.
func TestLoadLibwayland(t *testing.T) {
	api, err := loadWayland()
	if err != nil {
		t.Skipf("libwayland-client unavailable: %v", err)
	}
	if api.displayConnect == nil || api.marshalArray == nil ||
		api.marshalArrayCtor == nil || api.addListener == nil || api.proxyDestroy == nil {
		t.Fatal("required libwayland entry points were not resolved")
	}
	interfaces := map[string]*wlInterface{
		"wl_compositor": ifaceCompositor,
		"wl_surface":    ifaceSurface,
		"wl_registry":   ifaceRegistry,
		"wl_shm":        ifaceShm,
		"wl_shm_pool":   ifaceShmPool,
		"wl_buffer":     ifaceBuffer,
		"wl_seat":       ifaceSeat,
		"wl_pointer":    ifacePointer,
		"wl_keyboard":   ifaceKeyboard,
		"wl_output":     ifaceOutput,
	}
	for name, iface := range interfaces {
		if iface == nil || iface.Name == 0 {
			t.Errorf("%s interface was not resolved", name)
		}
	}
}

// TestXDGInterfaceTables verifies the hand-built xdg-shell interfaces.
func TestXDGInterfaceTables(t *testing.T) {
	s := xdg()
	cases := []struct {
		iface           *wlInterface
		name            string
		methods, events int32
		first, last     string
	}{
		{s.wmBase, "xdg_wm_base", 4, 1, "destroy", "pong"},
		{s.surface, "xdg_surface", 5, 1, "destroy", "ack_configure"},
		{s.toplevel, "xdg_toplevel", 14, 2, "destroy", "set_minimized"},
		{s.positioner, "xdg_positioner", 7, 0, "destroy", "set_offset"},
		{s.popup, "xdg_popup", 2, 2, "destroy", "grab"},
	}
	for _, c := range cases {
		if got := cstringAt(c.iface.Name); got != c.name {
			t.Errorf("interface name = %q, want %q", got, c.name)
		}
		if c.iface.Version != 1 {
			t.Errorf("%s version = %d, want 1", c.name, c.iface.Version)
		}
		if c.iface.MethodCount != c.methods {
			t.Errorf("%s method count = %d, want %d", c.name, c.iface.MethodCount, c.methods)
		}
		if c.iface.EventCount != c.events {
			t.Errorf("%s event count = %d, want %d", c.name, c.iface.EventCount, c.events)
		}
		reqs := messagesAt(c.iface.Methods, c.iface.MethodCount)
		if got := cstringAt(reqs[0].Name); got != c.first {
			t.Errorf("%s first request = %q, want %q", c.name, got, c.first)
		}
		last := reqs[len(reqs)-1]
		if got := cstringAt(last.Name); got != c.last {
			t.Errorf("%s last request = %q, want %q", c.name, got, c.last)
		}
	}
	// Signatures that involve new ids must stay exact.
	reqs := messagesAt(s.wmBase.Methods, s.wmBase.MethodCount)
	if got := cstringAt(reqs[2].Signature); got != "no" {
		t.Fatalf("get_xdg_surface signature = %q, want no", got)
	}
	evs := messagesAt(s.toplevel.Events, s.toplevel.EventCount)
	if got := cstringAt(evs[0].Signature); got != "iia" {
		t.Fatalf("toplevel configure signature = %q, want iia", got)
	}
}
