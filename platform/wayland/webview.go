//go:build linux

package wayland

import (
	"errors"

	"github.com/FlameInTheDark/go-gpui/platform"
)

// Native webviews are not available on Wayland: WebKitGTK embeds
// only into X11 windows (GtkPlug/X11 foreign windows), and Wayland
// has no cross-client surface embedding. Use the X11 backend instead
// (under XWayland on Wayland desktops, which the auto backend
// prefers), or the rendered fallback. This stub exists so the
// failure is explicit rather than a missing capability.

var _ platform.WebViewProvider = (*Window)(nil)

// CreateWebView implements platform.WebViewProvider (unavailable).
func (w *Window) CreateWebView() (platform.WebView, error) {
	return nil, errors.New("webview: native webviews are not available on Wayland (WebKitGTK embeds only into X11 windows); use the X11 backend under XWayland, or a rendered fallback")
}
