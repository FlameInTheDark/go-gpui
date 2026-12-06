package elements

import (
	"errors"

	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/gpui"
	"github.com/FlameInTheDark/go-gpui/platform"
	"github.com/FlameInTheDark/go-gpui/style"
)

// WebView is a leaf element hosting a native webview (platform.WebView)
// inside the window. It participates in layout like any element: size it
// with StyleRef (for example Size_Full inside a flex container). During
// prepaint it creates the native controller (when the platform window
// implements platform.WebViewProvider), syncs the controller bounds to
// the element's painted bounds intersected with the content mask, and
// toggles native visibility accordingly. Painting is a no-op: the native
// child window paints itself.
//
// Navigation calls made before the controller is ready are queued (the
// latest URL wins) and applied once creation completes.
type WebView struct {
	st         *style.StyleRefinement
	controller platform.WebView
	failed     bool
	// creating is set while the native controller is being created:
	// creation can re-enter Prepaint (the controller creation sends
	// messages to the parent window that may draw again), and a second
	// concurrent creation would leak a duplicate controller.
	creating bool
	err      error

	pendingURL  string
	pendingHTML string
	zoom        float64
	visible     bool
	bounds      geometry.Bounds[geometry.Pixels]

	navCb       func(url string, success bool)
	msgCb       func(message, source string)
	navStartCb  func(url string) bool
	newWindowCb func(url string) bool
}

// NewWebView creates an empty native webview element.
func NewWebView() *WebView {
	return &WebView{st: style.NewStyleRefinement(), zoom: 1, visible: true}
}

// StyleRef returns the refinement.
func (v *WebView) StyleRef() *style.StyleRefinement { return v.st }

// ElementID implements Element.
func (v *WebView) ElementID() gpui.ElementId { return gpui.ElementId{} }

// Err returns the creation error if the native webview is unavailable on
// this platform (or failed to create).
func (v *WebView) Err() error { return v.err }

// Available reports whether a native controller exists.
func (v *WebView) Available() bool { return v.controller != nil }

// RequestLayout implements Element.
func (v *WebView) RequestLayout(w *gpui.Window) {
	st := style.DefaultStyle()
	st.Refine(v.st)
	w.RequestLayout(st, nil)
}

// Prepaint implements Element: create the controller on first paint and
// sync bounds/visibility from the painted bounds intersected with the
// content mask.
func (v *WebView) Prepaint(w *gpui.Window, bounds geometry.Bounds[geometry.Pixels]) {
	v.bounds = bounds
	if v.controller == nil && !v.failed && !v.creating {
		v.create(w)
	}
	if v.controller == nil {
		return
	}
	if !v.visible {
		v.controller.SetVisible(false)
		return
	}
	mask := w.ContentMask()
	inter := geometry.IntersectBounds(bounds, mask)
	if inter.Size.Width.AsF32() <= 0 || inter.Size.Height.AsF32() <= 0 {
		v.controller.SetVisible(false)
		return
	}
	v.controller.SetVisible(true)
	v.controller.SetBounds(inter, w.ScaleFactor())
}

// Bounds returns the element bounds from the most recent prepaint (the
// zero bounds before the first frame).
func (v *WebView) Bounds() geometry.Bounds[geometry.Pixels] { return v.bounds }

// SetVisible sets the desired native visibility. A hidden webview keeps
// its loaded page and history; it is restored by SetVisible(true). Note
// the element must call this (or be prepainted out of view) when it
// leaves the tree: a native child window is not clipped away by GPUI
// painting alone.
func (v *WebView) SetVisible(visible bool) {
	v.visible = visible
	if v.controller != nil {
		v.controller.SetVisible(visible)
	}
}

// Visible reports the desired visibility set with SetVisible.
func (v *WebView) Visible() bool { return v.visible }

func (v *WebView) create(w *gpui.Window) {
	v.creating = true
	defer func() { v.creating = false }()
	pw := w.PlatformWindow()
	provider, ok := pw.(platform.WebViewProvider)
	if !ok {
		v.failed = true
		v.err = errors.New("webview: platform window does not support native webviews")
		return
	}
	ctrl, err := provider.CreateWebView()
	if err != nil {
		v.failed = true
		v.err = err
		return
	}
	v.controller = ctrl
	if v.navCb != nil {
		ctrl.SetNavigationCompletedHandler(v.navCb)
	}
	if v.msgCb != nil {
		ctrl.SetWebMessageHandler(v.msgCb)
	}
	if v.navStartCb != nil {
		ctrl.SetNavigationStartingHandler(v.navStartCb)
	}
	if v.newWindowCb != nil {
		ctrl.SetNewWindowHandler(v.newWindowCb)
	}
	if v.zoom != 1 {
		_ = ctrl.SetZoom(v.zoom)
	}
	ctrl.SetVisible(v.visible)
	if v.pendingHTML != "" {
		_ = ctrl.NavigateToString(v.pendingHTML)
		v.pendingHTML = ""
	} else if v.pendingURL != "" {
		_ = ctrl.Navigate(v.pendingURL)
		v.pendingURL = ""
	}
}

// Paint implements Element: the native child window paints itself.
func (v *WebView) Paint(w *gpui.Window) {}

// Navigate loads url in the webview (queued until the controller is ready).
func (v *WebView) Navigate(url string) error {
	v.pendingHTML = ""
	if v.controller != nil {
		return v.controller.Navigate(url)
	}
	v.pendingURL = url
	return v.err
}

// NavigateToString loads html as the page document (queued until ready).
func (v *WebView) NavigateToString(html string) error {
	v.pendingURL = ""
	if v.controller != nil {
		return v.controller.NavigateToString(html)
	}
	v.pendingHTML = html
	return v.err
}

// Focus gives the page keyboard focus.
func (v *WebView) Focus() error {
	if v.controller == nil {
		return v.err
	}
	return v.controller.Focus()
}

// GoBack navigates back in the webview history.
func (v *WebView) GoBack() error {
	if v.controller == nil {
		return v.err
	}
	return v.controller.GoBack()
}

// GoForward navigates forward in the webview history.
func (v *WebView) GoForward() error {
	if v.controller == nil {
		return v.err
	}
	return v.controller.GoForward()
}

// Reload reloads the current page.
func (v *WebView) Reload() error {
	if v.controller == nil {
		return v.err
	}
	return v.controller.Reload()
}

// SetZoom sets the page zoom factor (1 is natural size).
func (v *WebView) SetZoom(zoom float64) {
	v.zoom = zoom
	if v.controller != nil {
		_ = v.controller.SetZoom(zoom)
	}
}

// Zoom returns the current zoom factor.
func (v *WebView) Zoom() float64 {
	if v.controller != nil {
		return v.controller.Zoom()
	}
	return v.zoom
}

// Source returns the current page URL.
func (v *WebView) Source() (string, error) {
	if v.controller == nil {
		return v.pendingURL, v.err
	}
	return v.controller.Source()
}

// Title returns the current page title.
func (v *WebView) Title() (string, error) {
	if v.controller == nil {
		return "", v.err
	}
	return v.controller.Title()
}

// CanGoBack reports whether the webview can go back.
func (v *WebView) CanGoBack() (bool, error) {
	if v.controller == nil {
		return false, v.err
	}
	return v.controller.CanGoBack()
}

// CanGoForward reports whether the webview can go forward.
func (v *WebView) CanGoForward() (bool, error) {
	if v.controller == nil {
		return false, v.err
	}
	return v.controller.CanGoForward()
}

// ExecuteScript runs script in the page; cb receives the JSON-encoded
// result (or an error) when evaluation completes.
func (v *WebView) ExecuteScript(script string, cb func(result string, err error)) {
	if v.controller == nil {
		if cb != nil {
			cb("", v.err)
		}
		return
	}
	v.controller.ExecuteScript(script, cb)
}

// PostMessage sends text to the page's window.ipc.postMessage handlers
// (delivered as WebMessageReceived on the page side via
// window.chrome.webview.postMessage in the WebView2 bridge; the native
// PostWebMessageAsString API is used here).
func (v *WebView) PostMessage(text string) error {
	if v.controller == nil {
		return v.err
	}
	return v.controller.PostMessage(text)
}

// SetNavigationCompletedHandler registers the load-completed handler.
func (v *WebView) SetNavigationCompletedHandler(f func(url string, success bool)) {
	v.navCb = f
	if v.controller != nil {
		v.controller.SetNavigationCompletedHandler(f)
	}
}

// SetWebMessageHandler registers the page-message handler.
func (v *WebView) SetWebMessageHandler(f func(message, source string)) {
	v.msgCb = f
	if v.controller != nil {
		v.controller.SetWebMessageHandler(f)
	}
}

// SetNavigationStartingHandler registers the navigation policy hook:
// returning false cancels the navigation.
func (v *WebView) SetNavigationStartingHandler(f func(url string) bool) {
	v.navStartCb = f
	if v.controller != nil {
		v.controller.SetNavigationStartingHandler(f)
	}
}

// SetNewWindowHandler registers the window.open hook: returning true
// handles the request (no new browser window is opened by the engine).
func (v *WebView) SetNewWindowHandler(f func(url string) bool) {
	v.newWindowCb = f
	if v.controller != nil {
		v.controller.SetNewWindowHandler(f)
	}
}

// Close tears down the native webview.
func (v *WebView) Close() {
	if v.controller != nil {
		v.controller.Close()
		v.controller = nil
	}
}
