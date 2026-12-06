//go:build windows

package windows

import (
	"testing"

	"github.com/FlameInTheDark/go-gpui/platform"
)

var procGetCursor = user32.NewProc("GetCursor")

func currentCursor() uintptr {
	h, _, _ := procGetCursor.Call()
	return h
}

// TestWindowSetCursorDelegates pins the applier wiring: gpui.Window
// sniff-installs SetCursor from the platform window, so the method must
// reach the platform's cursor state (previously only *Platform had it and
// hover cursors never reached the OS in apps that did not wire an applier
// manually).
func TestWindowSetCursorDelegates(t *testing.T) {
	w := registerTestWindow(t, false)
	w.SetCursor(platform.CursorPointingHand)
	w.p.mu.Lock()
	style, handle := w.p.cursorStyle, w.p.cursorHandle
	w.p.mu.Unlock()
	if style != platform.CursorPointingHand {
		t.Fatalf("platform cursor style = %v, want pointing hand", style)
	}
	if handle == 0 {
		t.Fatal("platform cursor handle = 0 after Window.SetCursor, want a loaded cursor")
	}
}

// TestApplyCursorFallbackArrow pins the sticky-resize regression: before
// any hover style is requested, reasserting the cursor must install the
// default arrow instead of leaving whatever the frame hit test set.
func TestApplyCursorFallbackArrow(t *testing.T) {
	p := &Platform{}
	p.applyCursor()
	p.mu.Lock()
	style, handle := p.cursorStyle, p.cursorHandle
	p.mu.Unlock()
	if handle == 0 {
		t.Fatal("applyCursor with no prior request left handle = 0, want the arrow loaded")
	}
	if style != platform.CursorDefault {
		t.Fatalf("applyCursor fallback style = %v, want default", style)
	}
}

// TestWndProcSetCursorClientArea pins WM_SETCURSOR handling: over the
// client area the app cursor is reasserted (and the message claimed);
// over a resize border the system keeps handling it (DefWindowProc sets
// the resize shape).
func TestWndProcSetCursorClientArea(t *testing.T) {
	w := registerTestWindow(t, false)
	w.SetCursor(platform.CursorPointingHand)
	w.p.mu.Lock()
	hand := w.p.cursorHandle
	w.p.mu.Unlock()
	if hand == 0 {
		t.Skip("no cursor available in this session")
	}
	sizeH, _, _ := procLoadCursorW.Call(0, IDC_SIZEWE)
	if sizeH == 0 {
		t.Skip("no stock cursors available in this session")
	}
	// Simulate the OS having set the resize cursor from the frame hit
	// test (entering the window at a corner).
	procSetCursor.Call(sizeH)
	if got := currentCursor(); got != sizeH {
		t.Skipf("SetCursor did not take effect in this session (got %#x, want %#x)", got, sizeH)
	}
	// Client area: claimed, app shape reasserted.
	if ret := wndProc(w.hwnd, WM_SETCURSOR, uintptr(w.hwnd), HTCLIENT); ret != 1 {
		t.Fatalf("WM_SETCURSOR/HTCLIENT ret = %d, want 1 (handled)", ret)
	}
	if got := currentCursor(); got != hand {
		t.Fatalf("cursor after HTCLIENT setcursor = %#x, want app cursor %#x", got, hand)
	}
	// Resize border: system handling applies (DefWindowProc sets its own
	// resize shape); the app cursor must not be reasserted over it.
	procSetCursor.Call(sizeH)
	wndProc(w.hwnd, WM_SETCURSOR, uintptr(w.hwnd), HTTOPLEFT)
	if got := currentCursor(); got == 0 || got == hand {
		t.Fatalf("cursor after HTTOPLEFT setcursor = %#x, want a system resize cursor (not app %#x)", got, hand)
	}
}
