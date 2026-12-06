//go:build linux

package x11

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unsafe"

	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/platform"
	"github.com/ebitengine/purego"
)

// Native WebView hosting for X11 windows, via WebKitGTK (the same
// engine the Rust gpui-webview crate embeds on Linux): a WebKitWebView
// inside a GtkPlug attached to a child X11 window of the GPUI window.
// Libraries are loaded at runtime with purego (no cgo): if GTK or
// WebKitGTK is not installed, CreateWebView fails and callers use
// their fallback. Wayland is not supported (WebKitGTK embeds only
// into X11 windows, matching upstream; run under XWayland instead).
//
// All GTK/WebKit calls run on the platform UI thread: the X11 event
// loop pumps the GLib main context every iteration (pumpWebViews,
// called from Platform.Run), and the platform.WebView contract
// already requires UI-thread calls.

var _ platform.WebViewProvider = (*Window)(nil)

// --- runtime-loaded libraries (purego) ---

var (
	wvLibOnce sync.Once
	wvLibErr  error

	wvLibcMalloc func(size uintptr) uintptr
	wvLibcFree   func(ptr uintptr)

	wvGMainContextIteration func(ctx uintptr, blocking int32) int32
	wvGFree                 func(ptr uintptr)
	wvGSignalConnect        func(instance uintptr, signal uintptr, handler uintptr, data uintptr) uintptr

	wvGtkInit              func(argc *int32, argv uintptr)
	wvGtkPlugNewForDisplay func(display uintptr, xid uint32) uintptr
	wvGtkContainerAdd      func(container uintptr, widget uintptr)
	wvGtkWidgetShowAll     func(widget uintptr)
	wvGtkWidgetDestroy     func(widget uintptr)
	wvGtkWidgetSetVisible  func(widget uintptr, visible int32)
	wvGtkWidgetGrabFocus   func(widget uintptr)

	wvGdkX11DisplayOpen func(name uintptr) uintptr

	wvWebViewNew                            func() uintptr
	wvWebViewLoadURI                        func(view uintptr, uri uintptr)
	wvWebViewLoadHTML                       func(view uintptr, content uintptr, baseURI uintptr)
	wvWebViewGoBack                         func(view uintptr)
	wvWebViewGoForward                      func(view uintptr)
	wvWebViewReload                         func(view uintptr)
	wvWebViewCanGoBack                      func(view uintptr) int32
	wvWebViewCanGoForward                   func(view uintptr) int32
	wvWebViewGetURI                         func(view uintptr) uintptr
	wvWebViewGetTitle                       func(view uintptr) uintptr
	wvWebViewSetZoomLevel                   func(view uintptr, zoom float64)
	wvWebViewGetZoomLevel                   func(view uintptr) float64
	wvWebViewRunJavascript                  func(view uintptr, script uintptr, cancellable uintptr, callback uintptr, userData uintptr)
	wvWebViewRunJavascriptFinish            func(view uintptr, result uintptr, errorPtr uintptr) uintptr
	wvJavascriptResultGetJsValue            func(result uintptr) uintptr
	wvJavascriptResultUnref                 func(result uintptr) // optional
	wvWebViewGetUserContentManager          func(view uintptr) uintptr
	wvUserContentManagerAddScriptMsgHandler func(manager uintptr, name uintptr)
	wvUserScriptNew                         func(script uintptr, injectedFrames int32, injectionTime int32, whitelist uintptr, blacklist uintptr) uintptr
	wvUserContentManagerAddScript           func(manager uintptr, script uintptr)
	wvNavPolicyDecisionGetAction            func(decision uintptr) uintptr
	wvNewWindowPolicyDecisionGetAction      func(decision uintptr) uintptr // optional
	wvNavigationActionGetRequest            func(action uintptr) uintptr
	wvURIRequestGetURI                      func(request uintptr) uintptr
	wvPolicyDecisionIgnore                  func(decision uintptr)

	wvJSCValueToJSON func(value uintptr, indent uint32) uintptr

	wvXOpenDisplay        func(name uintptr) uintptr
	wvXCloseDisplay       func(display uintptr) int32
	wvXCreateSimpleWindow func(display uintptr, parent uintptr, x int32, y int32, width uint32, height uint32, borderWidth uint32, borderPixel uintptr, bgPixel uintptr) uint32
	wvXMapWindow          func(display uintptr, w uintptr) int32
	wvXMoveResizeWindow   func(display uintptr, w uintptr, x int32, y int32, width uint32, height uint32) int32
	wvXSync               func(display uintptr, discard int32) int32
	wvXSetErrorHandler    func(handler uintptr) uintptr // optional
)

func wvOpenLib(names ...string) (uintptr, error) {
	var lastErr error
	for _, name := range names {
		lib, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err == nil {
			return lib, nil
		}
		lastErr = err
	}
	return 0, fmt.Errorf("webview: load %s: %w", strings.Join(names, " or "), lastErr)
}

func wvRegister(lib uintptr, name string, fn any) error {
	sym, err := purego.Dlsym(lib, name)
	if err != nil {
		return fmt.Errorf("webview: resolve %s: %w", name, err)
	}
	purego.RegisterFunc(fn, sym)
	return nil
}

func wvRegisterOpt(lib uintptr, name string, fn any) {
	sym, err := purego.Dlsym(lib, name)
	if err != nil {
		return
	}
	purego.RegisterFunc(fn, sym)
}

func loadWvLibs() error {
	wvLibOnce.Do(func() {
		wvLibErr = loadWvLibsInner()
	})
	return wvLibErr
}

func loadWvLibsInner() error {
	libc, err := wvOpenLib("libc.so.6")
	if err != nil {
		return err
	}
	if err := wvRegister(libc, "malloc", &wvLibcMalloc); err != nil {
		return err
	}
	if err := wvRegister(libc, "free", &wvLibcFree); err != nil {
		return err
	}

	glib, err := wvOpenLib("libglib-2.0.so.0")
	if err != nil {
		return err
	}
	if err := wvRegister(glib, "g_main_context_iteration", &wvGMainContextIteration); err != nil {
		return err
	}
	if err := wvRegister(glib, "g_free", &wvGFree); err != nil {
		return err
	}

	gobject, err := wvOpenLib("libgobject-2.0.so.0")
	if err != nil {
		return err
	}
	if err := wvRegister(gobject, "g_signal_connect", &wvGSignalConnect); err != nil {
		return err
	}

	gtk, err := wvOpenLib("libgtk-3.so.0")
	if err != nil {
		return err
	}
	for _, reg := range []struct {
		name string
		fn   any
	}{
		{"gtk_init", &wvGtkInit},
		{"gtk_plug_new_for_display", &wvGtkPlugNewForDisplay},
		{"gtk_container_add", &wvGtkContainerAdd},
		{"gtk_widget_show_all", &wvGtkWidgetShowAll},
		{"gtk_widget_destroy", &wvGtkWidgetDestroy},
		{"gtk_widget_set_visible", &wvGtkWidgetSetVisible},
		{"gtk_widget_grab_focus", &wvGtkWidgetGrabFocus},
	} {
		if err := wvRegister(gtk, reg.name, reg.fn); err != nil {
			return err
		}
	}

	gdk, err := wvOpenLib("libgdk-3.so.0")
	if err != nil {
		return err
	}
	if err := wvRegister(gdk, "gdk_x11_display_open", &wvGdkX11DisplayOpen); err != nil {
		return err
	}

	webkit, err := wvOpenLib("libwebkit2gtk-4.1.so.0", "libwebkit2gtk-4.0.so.0")
	if err != nil {
		return err
	}
	for _, reg := range []struct {
		name string
		fn   any
	}{
		{"webkit_web_view_new", &wvWebViewNew},
		{"webkit_web_view_load_uri", &wvWebViewLoadURI},
		{"webkit_web_view_load_html", &wvWebViewLoadHTML},
		{"webkit_web_view_go_back", &wvWebViewGoBack},
		{"webkit_web_view_go_forward", &wvWebViewGoForward},
		{"webkit_web_view_reload", &wvWebViewReload},
		{"webkit_web_view_can_go_back", &wvWebViewCanGoBack},
		{"webkit_web_view_can_go_forward", &wvWebViewCanGoForward},
		{"webkit_web_view_get_uri", &wvWebViewGetURI},
		{"webkit_web_view_get_title", &wvWebViewGetTitle},
		{"webkit_web_view_set_zoom_level", &wvWebViewSetZoomLevel},
		{"webkit_web_view_get_zoom_level", &wvWebViewGetZoomLevel},
		{"webkit_web_view_run_javascript", &wvWebViewRunJavascript},
		{"webkit_web_view_run_javascript_finish", &wvWebViewRunJavascriptFinish},
		{"webkit_javascript_result_get_js_value", &wvJavascriptResultGetJsValue},
		{"webkit_web_view_get_user_content_manager", &wvWebViewGetUserContentManager},
		{"webkit_user_content_manager_add_script_message_handler", &wvUserContentManagerAddScriptMsgHandler},
		{"webkit_user_script_new", &wvUserScriptNew},
		{"webkit_user_content_manager_add_script", &wvUserContentManagerAddScript},
		{"webkit_navigation_policy_decision_get_navigation_action", &wvNavPolicyDecisionGetAction},
		{"webkit_navigation_action_get_request", &wvNavigationActionGetRequest},
		{"webkit_uri_request_get_uri", &wvURIRequestGetURI},
		{"webkit_policy_decision_ignore", &wvPolicyDecisionIgnore},
	} {
		if err := wvRegister(webkit, reg.name, reg.fn); err != nil {
			return err
		}
	}
	wvRegisterOpt(webkit, "webkit_javascript_result_unref", &wvJavascriptResultUnref)
	wvRegisterOpt(webkit, "webkit_new_window_policy_decision_get_navigation_action", &wvNewWindowPolicyDecisionGetAction)

	jsc, err := wvOpenLib("libjavascriptcoregtk-4.1.so.0", "libjavascriptcoregtk-4.0.so.0")
	if err != nil {
		return err
	}
	if err := wvRegister(jsc, "jsc_value_to_json", &wvJSCValueToJSON); err != nil {
		return err
	}

	x11lib, err := wvOpenLib("libX11.so.6")
	if err != nil {
		return err
	}
	for _, reg := range []struct {
		name string
		fn   any
	}{
		{"XOpenDisplay", &wvXOpenDisplay},
		{"XCloseDisplay", &wvXCloseDisplay},
		{"XCreateSimpleWindow", &wvXCreateSimpleWindow},
		{"XMapWindow", &wvXMapWindow},
		{"XMoveResizeWindow", &wvXMoveResizeWindow},
		{"XSync", &wvXSync},
	} {
		if err := wvRegister(x11lib, reg.name, reg.fn); err != nil {
			return err
		}
	}
	wvRegisterOpt(x11lib, "XSetErrorHandler", &wvXSetErrorHandler)
	return nil
}

var wvGtkOnce sync.Once

func wvEnsureGtk() {
	wvGtkOnce.Do(func() {
		arg0 := append([]byte("go-gpui"), 0)
		argv := []uintptr{uintptr(unsafe.Pointer(&arg0[0])), 0}
		argc := int32(1)
		wvGtkInit(&argc, uintptr(unsafe.Pointer(&argv[0])))
	})
}

// --- C string helpers ---

// wvPtr reinterprets a C pointer held as uintptr (go vet's unsafeptr
// check accepts the round-trip through a variable).
func wvPtr(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

func wvCString(s string) uintptr {
	p := wvLibcMalloc(uintptr(len(s) + 1))
	if p == 0 {
		return 0
	}
	b := unsafe.Slice((*byte)(wvPtr(p)), len(s)+1)
	copy(b, s)
	b[len(s)] = 0
	return p
}

func wvFreeCString(p uintptr) {
	if p != 0 {
		wvLibcFree(p)
	}
}

func wvGoString(p uintptr) string {
	if p == 0 {
		return ""
	}
	const maxScan = 1 << 20
	n := 0
	for n < maxScan && *(*byte)(wvPtr(p + uintptr(n))) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(wvPtr(p)), n))
}

// --- registry + GLib pump (called from Platform.Run) ---

var wvRegistry struct {
	mu   sync.Mutex
	list []*linuxWebView
}

func wvRegisterView(v *linuxWebView) {
	wvRegistry.mu.Lock()
	wvRegistry.list = append(wvRegistry.list, v)
	wvRegistry.mu.Unlock()
}

func wvUnregisterView(v *linuxWebView) {
	wvRegistry.mu.Lock()
	for i, x := range wvRegistry.list {
		if x == v {
			wvRegistry.list = append(wvRegistry.list[:i], wvRegistry.list[i+1:]...)
			break
		}
	}
	wvRegistry.mu.Unlock()
}

// pumpWebViews drives the GLib main context so WebKitGTK signals,
// timers and IPC callbacks fire on the UI thread. It is a no-op when
// no webview is alive. Called once per Platform.Run iteration.
func pumpWebViews() {
	wvRegistry.mu.Lock()
	n := len(wvRegistry.list)
	wvRegistry.mu.Unlock()
	if n == 0 {
		return
	}
	for i := 0; i < 64; i++ {
		if wvGMainContextIteration(0, 0) == 0 {
			break
		}
	}
}

// --- WebKitGTK webview ---

type wvScriptBox struct {
	cb   func(result string, err error)
	cPtr uintptr
}

type wvScriptCall struct {
	fn  func(webView uintptr, result uintptr, userData uintptr)
	box *wvScriptBox
}

type linuxWebView struct {
	win      *Window
	view     uintptr
	plug     uintptr
	plugXID  uint32
	xDisplay uintptr

	closed bool
	zoom   float64

	navCb       func(url string, success bool)
	msgCb       func(message, source string)
	navStartCb  func(url string) bool
	newWindowCb func(url string) bool

	// C strings kept alive for the view's lifetime (signal names,
	// handler names): tiny, freed never (process-lifetime leak by
	// design; GLib may retain them).
	keepAlive []uintptr
	// C strings for loads in flight, freed when superseded/closed.
	transient []uintptr

	scriptBoxes map[uintptr]*wvScriptBox
	scriptCalls []*wvScriptCall

	sigLoadChanged  func(webView uintptr, event int32, userData uintptr)
	sigLoadFailed   func(webView uintptr, event int32, uri uintptr, gerr uintptr) int32
	sigDecidePolicy func(view uintptr, decision uintptr, policyType int32) int32
	sigCreate       func(webView uintptr, action uintptr, userData uintptr) uintptr
	sigScriptMsg    func(manager uintptr, jsValue uintptr, userData uintptr)
}

var errWebViewClosedLinux = errors.New("webview: closed")

// CreateWebView implements platform.WebViewProvider for X11 windows.
func (w *Window) CreateWebView() (platform.WebView, error) {
	if err := loadWvLibs(); err != nil {
		return nil, err
	}
	wvEnsureGtk()

	gdkDisplay := wvGdkX11DisplayOpen(0)
	if gdkDisplay == 0 {
		return nil, errors.New("webview: gdk_x11_display_open failed (is $DISPLAY set to an X11 display?)")
	}
	xDisplay := wvXOpenDisplay(0)
	if xDisplay == 0 {
		return nil, errors.New("webview: XOpenDisplay failed")
	}
	if wvXSetErrorHandler != nil {
		var handler func(display uintptr, event uintptr) int32
		handler = func(display uintptr, event uintptr) int32 { return 0 }
		wvXSetErrorHandler(purego.NewCallback(handler))
	}

	// Child X11 window under our window; the GtkPlug attaches to it.
	child := wvXCreateSimpleWindow(xDisplay, uintptr(w.xid), 0, 0, 16, 16, 0, 0, 0)
	if child == 0 {
		wvXCloseDisplay(xDisplay)
		return nil, errors.New("webview: XCreateSimpleWindow failed")
	}
	plug := wvGtkPlugNewForDisplay(gdkDisplay, child)
	if plug == 0 {
		wvXCloseDisplay(xDisplay)
		return nil, errors.New("webview: gtk_plug_new_for_display failed")
	}
	view := wvWebViewNew()
	if view == 0 {
		wvGtkWidgetDestroy(plug)
		wvXCloseDisplay(xDisplay)
		return nil, errors.New("webview: webkit_web_view_new failed")
	}

	v := &linuxWebView{
		win:         w,
		view:        view,
		plug:        plug,
		plugXID:     child,
		xDisplay:    xDisplay,
		zoom:        1,
		scriptBoxes: map[uintptr]*wvScriptBox{},
	}
	wvGtkContainerAdd(plug, view)

	// window.ipc bridge + message handler, mirroring wry's shim.
	manager := wvWebViewGetUserContentManager(view)
	if manager != 0 {
		namePtr := wvCString("ipc")
		v.keepAlive = append(v.keepAlive, namePtr)
		wvUserContentManagerAddScriptMsgHandler(manager, namePtr)
		scriptPtr := wvCString(`Object.defineProperty(window, 'ipc', { value: Object.freeze({ postMessage: s => window.webkit.messageHandlers.ipc.postMessage(s) }) });`)
		userScript := wvUserScriptNew(scriptPtr, 0, 0, 0, 0)
		wvFreeCString(scriptPtr)
		if userScript != 0 {
			wvUserContentManagerAddScript(manager, userScript)
		}
	}

	v.sigLoadChanged = func(webView uintptr, event int32, userData uintptr) {
		if event == 2 && v.navCb != nil && !v.closed { // WEBKIT_LOAD_FINISHED
			v.navCb(v.source(), true)
		}
	}
	v.sigLoadFailed = func(webView uintptr, event int32, uri uintptr, gerr uintptr) int32 {
		if v.navCb != nil && !v.closed {
			v.navCb(wvGoString(uri), false)
		}
		return 0
	}
	v.sigDecidePolicy = func(view uintptr, decision uintptr, policyType int32) int32 {
		uri := v.policyURI(decision, policyType)
		switch policyType {
		case 0: // navigation action
			if v.navStartCb != nil && !v.navStartCb(uri) {
				wvPolicyDecisionIgnore(decision)
				return 1
			}
			return 0
		case 1: // new window action: same-view navigation or block
			allowed := uri != "" && (v.navStartCb == nil || v.navStartCb(uri))
			wvPolicyDecisionIgnore(decision)
			if allowed {
				if v.newWindowCb != nil {
					v.newWindowCb(uri)
				} else {
					_ = v.Navigate(uri)
				}
			}
			return 1
		}
		return 0
	}
	v.sigCreate = func(webView uintptr, action uintptr, userData uintptr) uintptr {
		return 0 // no extra browser windows; decide-policy handles new-window
	}
	v.sigScriptMsg = func(manager uintptr, jsValue uintptr, userData uintptr) {
		if v.msgCb == nil || v.closed {
			return
		}
		jsonPtr := wvJSCValueToJSON(jsValue, 0)
		raw := wvGoString(jsonPtr)
		if jsonPtr != 0 {
			wvGFree(jsonPtr)
		}
		message := raw
		var decoded string
		if err := json.Unmarshal([]byte(raw), &decoded); err == nil {
			message = decoded
		}
		v.msgCb(message, v.source())
	}

	v.connectSignal(view, "load-changed", purego.NewCallback(v.sigLoadChanged))
	v.connectSignal(view, "load-failed", purego.NewCallback(v.sigLoadFailed))
	v.connectSignal(view, "decide-policy", purego.NewCallback(v.sigDecidePolicy))
	v.connectSignal(view, "create", purego.NewCallback(v.sigCreate))
	if manager != 0 {
		v.connectSignal(manager, "script-message-received", purego.NewCallback(v.sigScriptMsg))
	}

	wvGtkWidgetShowAll(plug)
	wvXMapWindow(xDisplay, uintptr(child))
	wvXSync(xDisplay, 0)

	w.webviews = append(w.webviews, v)
	wvRegisterView(v)
	return v, nil
}

func (v *linuxWebView) connectSignal(instance uintptr, name string, handler uintptr) {
	namePtr := wvCString(name)
	v.keepAlive = append(v.keepAlive, namePtr)
	wvGSignalConnect(instance, namePtr, handler, 0)
}

// policyURI extracts the request URI from a policy decision.
func (v *linuxWebView) policyURI(decision uintptr, policyType int32) string {
	var action uintptr
	if policyType == 1 {
		if wvNewWindowPolicyDecisionGetAction == nil {
			return ""
		}
		action = wvNewWindowPolicyDecisionGetAction(decision)
	} else {
		action = wvNavPolicyDecisionGetAction(decision)
	}
	if action == 0 {
		return ""
	}
	req := wvNavigationActionGetRequest(action)
	if req == 0 {
		return ""
	}
	return wvGoString(wvURIRequestGetURI(req))
}

func (v *linuxWebView) source() string {
	if v.view == 0 {
		return ""
	}
	return wvGoString(wvWebViewGetURI(v.view))
}

func (v *linuxWebView) freeTransient() {
	for _, p := range v.transient {
		wvFreeCString(p)
	}
	v.transient = v.transient[:0]
}

func (v *linuxWebView) Navigate(url string) error {
	if v.closed {
		return errWebViewClosedLinux
	}
	v.freeTransient()
	ptr := wvCString(url)
	v.transient = append(v.transient, ptr)
	wvWebViewLoadURI(v.view, ptr)
	return nil
}

func (v *linuxWebView) NavigateToString(html string) error {
	if v.closed {
		return errWebViewClosedLinux
	}
	v.freeTransient()
	content := wvCString(html)
	v.transient = append(v.transient, content)
	base := wvCString("")
	v.transient = append(v.transient, base)
	wvWebViewLoadHTML(v.view, content, base)
	return nil
}

func (v *linuxWebView) Focus() error {
	if v.closed {
		return errWebViewClosedLinux
	}
	wvGtkWidgetGrabFocus(v.view)
	return nil
}

func (v *linuxWebView) GoBack() error {
	if !v.closed {
		wvWebViewGoBack(v.view)
	}
	return nil
}

func (v *linuxWebView) GoForward() error {
	if !v.closed {
		wvWebViewGoForward(v.view)
	}
	return nil
}

func (v *linuxWebView) Reload() error {
	if !v.closed {
		wvWebViewReload(v.view)
	}
	return nil
}

func (v *linuxWebView) SetBounds(bounds geometry.Bounds[geometry.Pixels], scale float32) {
	if v.closed || v.xDisplay == 0 || v.plugXID == 0 {
		return
	}
	x := int32(bounds.Origin.X.AsF32() * scale)
	y := int32(bounds.Origin.Y.AsF32() * scale)
	width := uint32(bounds.Size.Width.AsF32() * scale)
	height := uint32(bounds.Size.Height.AsF32() * scale)
	if width == 0 {
		width = 1
	}
	if height == 0 {
		height = 1
	}
	wvXMoveResizeWindow(v.xDisplay, uintptr(v.plugXID), x, y, width, height)
	wvXSync(v.xDisplay, 0)
}

func (v *linuxWebView) SetVisible(vis bool) {
	if v.closed || v.plug == 0 {
		return
	}
	b := int32(0)
	if vis {
		b = 1
	}
	wvGtkWidgetSetVisible(v.plug, b)
	if vis {
		wvXMapWindow(v.xDisplay, uintptr(v.plugXID))
		wvXSync(v.xDisplay, 0)
	}
}

func (v *linuxWebView) SetZoom(zoom float64) error {
	v.zoom = zoom
	if !v.closed {
		wvWebViewSetZoomLevel(v.view, zoom)
	}
	return nil
}

func (v *linuxWebView) Zoom() float64 {
	if v.closed || v.view == 0 {
		return v.zoom
	}
	return wvWebViewGetZoomLevel(v.view)
}

func (v *linuxWebView) Source() (string, error) {
	if v.closed {
		return "", errWebViewClosedLinux
	}
	return v.source(), nil
}

func (v *linuxWebView) Title() (string, error) {
	if v.closed || v.view == 0 {
		return "", errWebViewClosedLinux
	}
	return wvGoString(wvWebViewGetTitle(v.view)), nil
}

func (v *linuxWebView) CanGoBack() (bool, error) {
	if v.closed || v.view == 0 {
		return false, errWebViewClosedLinux
	}
	return wvWebViewCanGoBack(v.view) != 0, nil
}

func (v *linuxWebView) CanGoForward() (bool, error) {
	if v.closed || v.view == 0 {
		return false, errWebViewClosedLinux
	}
	return wvWebViewCanGoForward(v.view) != 0, nil
}

type wvGError struct {
	Domain  uint32
	Code    int32
	Message uintptr
}

func (v *linuxWebView) ExecuteScript(script string, cb func(result string, err error)) {
	if v.closed {
		if cb != nil {
			cb("", errWebViewClosedLinux)
		}
		return
	}
	box := &wvScriptBox{cb: cb}
	scriptPtr := wvCString(script)
	box.cPtr = scriptPtr
	boxKey := uintptr(unsafe.Pointer(box))
	v.scriptBoxes[boxKey] = box

	var callback func(webView uintptr, result uintptr, userData uintptr)
	callback = func(webView uintptr, result uintptr, userData uintptr) {
		b := (*wvScriptBox)(wvPtr(userData))
		delete(v.scriptBoxes, userData)
		for i, c := range v.scriptCalls {
			if c.box == b {
				v.scriptCalls = append(v.scriptCalls[:i], v.scriptCalls[i+1:]...)
				break
			}
		}
		if b != nil {
			wvFreeCString(b.cPtr)
		}
		var gerrPtr uintptr
		jsResult := wvWebViewRunJavascriptFinish(webView, result, uintptr(unsafe.Pointer(&gerrPtr)))
		if jsResult == 0 {
			msg := "webview: javascript evaluation failed"
			if gerrPtr != 0 {
				ge := (*wvGError)(wvPtr(gerrPtr))
				if m := wvGoString(ge.Message); m != "" {
					msg = m
				}
				wvGFree(gerrPtr)
			}
			if b != nil && b.cb != nil {
				b.cb("", errors.New(msg))
			}
			return
		}
		value := wvJavascriptResultGetJsValue(jsResult)
		jsonPtr := wvJSCValueToJSON(value, 0)
		s := wvGoString(jsonPtr)
		if jsonPtr != 0 {
			wvGFree(jsonPtr)
		}
		if wvJavascriptResultUnref != nil {
			wvJavascriptResultUnref(jsResult)
		}
		if b != nil && b.cb != nil {
			b.cb(s, nil)
		}
	}
	v.scriptCalls = append(v.scriptCalls, &wvScriptCall{fn: callback, box: box})
	wvWebViewRunJavascript(v.view, scriptPtr, 0, purego.NewCallback(callback), boxKey)
}

func (v *linuxWebView) PostMessage(text string) error {
	if v.closed {
		return errWebViewClosedLinux
	}
	js, _ := json.Marshal(text)
	v.ExecuteScript("window.dispatchEvent(new MessageEvent('message',{data:"+string(js)+"}))", nil)
	return nil
}

func (v *linuxWebView) SetNavigationCompletedHandler(f func(url string, success bool)) {
	v.navCb = f
}

func (v *linuxWebView) SetWebMessageHandler(f func(message, source string)) {
	v.msgCb = f
}

func (v *linuxWebView) SetNavigationStartingHandler(f func(url string) bool) {
	v.navStartCb = f
}

func (v *linuxWebView) SetNewWindowHandler(f func(url string) bool) {
	v.newWindowCb = f
}

func (v *linuxWebView) Close() {
	if v.closed {
		return
	}
	v.closed = true
	wvUnregisterView(v)
	if v.plug != 0 {
		wvGtkWidgetDestroy(v.plug)
		v.plug = 0
	}
	v.freeTransient()
	for _, b := range v.scriptBoxes {
		wvFreeCString(b.cPtr)
	}
	v.scriptBoxes = map[uintptr]*wvScriptBox{}
	v.scriptCalls = nil
	if v.xDisplay != 0 {
		wvXCloseDisplay(v.xDisplay)
		v.xDisplay = 0
	}
	v.view = 0
}

// closeWebViews tears down every webview hosted in the window.
func (w *Window) closeWebViews() {
	for _, v := range w.webviews {
		v.Close()
	}
	w.webviews = nil
}
