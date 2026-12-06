//go:build freebsd || openbsd || netbsd

package x11

import (
	"errors"

	"github.com/FlameInTheDark/go-gpui/platform"
)

// On the BSDs there is no native webview backend (WebKitGTK embedding
// is Linux-only here); CreateWebView always fails so callers fall
// back to a rendered webview. See webview.go (linux) for the real
// implementation.

func pumpWebViews() {}

func (w *Window) closeWebViews() {
	for _, v := range w.webviews {
		v.Close()
	}
	w.webviews = nil
}

// CreateWebView implements platform.WebViewProvider (unavailable).
func (w *Window) CreateWebView() (platform.WebView, error) {
	return nil, errors.New("webview: native webviews are not available on this platform")
}
