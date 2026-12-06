//go:build windows

package windows

import (
	"testing"
	"unsafe"

	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/platform"
)

// TestDPIChangedIgnoresWebView2Placeholders pins the WM_DPICHANGED
// validation: a WebView2 controller in the window sends bogus
// placeholder messages (creation: wParam=1; context menu on
// right-click: wParam=0x204 with a packed-point lParam that is not a
// RECT*). Dereferencing that lParam faulted the process; these must
// be ignored with the scale untouched, while genuine system messages
// (same DPI in both words) still apply scale and suggested rect.
func TestDPIChangedIgnoresWebView2Placeholders(t *testing.T) {
	w := registerTestWindow(t, false)
	w.scale = 1
	w.callbacks = platform.WindowCallbacks{
		OnResize: func(geometry.Size[geometry.Pixels], float32) {},
	}

	cases := []struct {
		name   string
		wParam uintptr
		lParam uintptr
		want   float32
	}{
		{"creation-placeholder", 1, 0x1234, 1},
		{"context-menu-placeholder", 0x204, 0x1730246, 1},
		{"zero", 0, 0, 1},
	}
	for _, tc := range cases {
		w.scale = 1
		ret := wndProc(w.hwnd, WM_DPICHANGED, tc.wParam, tc.lParam)
		if ret != 0 {
			t.Fatalf("%s: WM_DPICHANGED ret = %d, want 0", tc.name, ret)
		}
		if w.scale != tc.want {
			t.Fatalf("%s: scale = %v, want %v (message must be ignored)", tc.name, w.scale, tc.want)
		}
	}
}

// TestDPIChangedLegitimateMessageAppliesScale covers the genuine
// system message: DPI packed in both words. The suggested rect is
// applied only when readable (the synthetic hwnd makes SetWindowPos
// fail harmlessly); a bogus rect pointer still updates the scale
// without faulting.
func TestDPIChangedLegitimateMessageAppliesScale(t *testing.T) {
	w := registerTestWindow(t, false)
	w.scale = 1
	w.callbacks = platform.WindowCallbacks{
		OnResize: func(geometry.Size[geometry.Pixels], float32) {},
	}
	packed120 := uintptr((120 << 16) | 120)

	// Legitimate DPI, bogus lParam: scale applies, rect skipped.
	ret := wndProc(w.hwnd, WM_DPICHANGED, packed120, 0x1730246)
	if ret != 0 {
		t.Fatalf("legit/bogus-rect: ret = %d, want 0", ret)
	}
	if w.scale != 1.25 {
		t.Fatalf("legit/bogus-rect: scale = %v, want 1.25", w.scale)
	}

	// Legitimate DPI + real suggested rect.
	w.scale = 1
	rect := RECT{Left: 0, Top: 0, Right: 800, Bottom: 600}
	ret = wndProc(w.hwnd, WM_DPICHANGED, packed120, uintptr(unsafe.Pointer(&rect)))
	if ret != 0 {
		t.Fatalf("legit/real-rect: ret = %d, want 0", ret)
	}
	if w.scale != 1.25 {
		t.Fatalf("legit/real-rect: scale = %v, want 1.25", w.scale)
	}
}
