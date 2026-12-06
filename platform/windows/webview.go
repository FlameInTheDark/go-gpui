//go:build windows

package windows

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/platform"
)

// Native WebView2 hosting for Windows windows, implemented in pure Go
// with hand-written COM vtable calls. No loader binary is shipped in
// this repository and nothing is downloaded: the environment factory
// is resolved at runtime (see webView2ClientProc) from a
// WebView2Loader.dll the application ships next to its executable.
// The Evergreen WebView2 Runtime itself is required (in-box on
// Windows 11); the loader is only a finder/forwarder shim for the
// client library inside the runtime.

var (
	webview2LoaderOnce sync.Once
	webview2LoaderProc *syscall.LazyProc
	webview2LoaderErr  error
)

// webView2ClientProc returns the function that creates a WebView2
// environment, resolved in this order:
//
//  1. $GO_GPUI_WEBVIEW2_CLIENT_DLL — explicit path to a
//     WebView2Loader.dll.
//  2. WebView2Loader.dll next to the host executable — the standard
//     Microsoft deployment for applications that choose to ship the
//     loader beside their binary (their packaging decision, not
//     this repository's: nothing is shipped in this repo and
//     nothing is downloaded at runtime).
//  3. $WEBVIEW2_BROWSER_EXECUTABLE_FOLDER\WebView2Loader.dll
//
// The loader is a shim that finds the installed Evergreen runtime
// (in-box on Windows 11) and forwards to its client library. With
// no loader found, CreateWebView fails and callers fall back to a
// rendered webview.
func webView2ClientProc() (*syscall.LazyProc, error) {
	webview2LoaderOnce.Do(func() {
		path, err := findWebView2Client()
		if err != nil {
			webview2LoaderErr = err
			return
		}
		dll := syscall.NewLazyDLL(path)
		if err := dll.Load(); err != nil {
			webview2LoaderErr = fmt.Errorf("webview: loading %s: %w", path, err)
			return
		}
		proc := dll.NewProc("CreateCoreWebView2EnvironmentWithOptions")
		if err := proc.Find(); err != nil {
			webview2LoaderErr = fmt.Errorf("webview: %s does not export CreateCoreWebView2EnvironmentWithOptions: %w", path, err)
			return
		}
		webview2LoaderProc = proc
	})
	return webview2LoaderProc, webview2LoaderErr
}

func findWebView2Client() (string, error) {
	exists := func(path string) bool {
		st, err := os.Stat(path)
		return err == nil && !st.IsDir()
	}
	if p := os.Getenv("GO_GPUI_WEBVIEW2_CLIENT_DLL"); p != "" {
		if exists(p) {
			return p, nil
		}
		return "", fmt.Errorf("webview: GO_GPUI_WEBVIEW2_CLIENT_DLL=%q does not exist", p)
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "WebView2Loader.dll")
		if exists(p) {
			return p, nil
		}
	}
	if folder := os.Getenv("WEBVIEW2_BROWSER_EXECUTABLE_FOLDER"); folder != "" {
		if p := filepath.Join(folder, "WebView2Loader.dll"); exists(p) {
			return p, nil
		}
	}
	return "", fmt.Errorf("webview: WebView2Loader.dll not found (looked in $GO_GPUI_WEBVIEW2_CLIENT_DLL, next to the executable, and in $WEBVIEW2_BROWSER_EXECUTABLE_FOLDER); ship Microsoft's WebView2Loader.dll next to your executable (see the WebView deployment docs) with the Evergreen WebView2 Runtime installed")
}

func webviewUserDataDir() (string, error) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cacheDir, "go-gpui", "WebView2Profile")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// --- COM plumbing (pure Go, syscall-based) ---

type wvGUID struct {
	a uint32
	b uint16
	c uint16
	d [8]byte
}

var wvIIDIUnknown = wvGUID{0x00000000, 0x0000, 0x0000, [8]byte{0xC0, 0, 0, 0, 0, 0, 0x46}}

const (
	wvSOK          = int32(0)
	wvENoInterface = int32(-2147467262) // 0x80004002
)

// wvENoInterfaceBits is wvENoInterface as an unsigned bit pattern, for
// the uintptr return of the QueryInterface callback stub.
const wvENoInterfaceBits = uint32(0x80004002)

// wvCall invokes a WebView2 COM interface method by vtable slot, via
// the package's comCall helper (which dereferences the object to its
// vtable; indexing the object memory directly would call garbage).
//
//go:uintptrescapes
func wvCall(obj unsafe.Pointer, slot int, args ...uintptr) uintptr {
	if obj == nil {
		return uintptr(uint32(wvENoInterfaceBits))
	}
	return comCall(uintptr(obj), slot, args...)
}

func wvCheck(obj unsafe.Pointer, slot int, args ...uintptr) error {
	if r := wvCall(obj, slot, args...); int32(r) != wvSOK {
		return fmt.Errorf("webview2: HRESULT 0x%08x (slot %d)", uint32(r), slot)
	}
	return nil
}

func wvRelease(obj unsafe.Pointer) {
	if obj != nil {
		comRelease(uintptr(obj))
	}
}

// wvRetain retains a COM interface pointer. Completion handlers receive
// interface pointers carrying a reference owned by the caller side of
// the callback: retaining one past the callback requires an AddRef
// during the callback, or the runtime releases it on return and the
// object (environment, controller) is destroyed under us.
func wvRetain(obj unsafe.Pointer) {
	if obj != nil {
		comCall(uintptr(obj), 1) // IUnknown.AddRef
	}
}

func wvFreeString(p *uint16) string {
	if p == nil {
		return ""
	}
	s := wvUTF16PtrToString(p)
	procCoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
	return s
}

func wvUTF16PtrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*uint16)(unsafe.Pointer(uintptr(unsafe.Pointer(p)) + uintptr(n*2))) != 0 {
		n++
	}
	if n == 0 {
		return ""
	}
	u16 := unsafe.Slice(p, n)
	return string(utf16.Decode(u16))
}

// Handler interface IDs (from Microsoft.Web.WebView2 SDK WebView2.h).
// The runtime QueryInterfaces our handler objects for their specific
// IID when we pass them in — answering only IUnknown makes the
// direct runtime-client path fail with E_NOINTERFACE.
var (
	wvIIDEnvCompleted    = wvGUID{0x4e8a3389, 0xc9d8, 0x4bd2, [8]byte{0xb6, 0xb5, 0x12, 0x4f, 0xee, 0x6c, 0xc1, 0x4d}}
	wvIIDCtrlCompleted   = wvGUID{0x6c4819f3, 0xc9b7, 0x4260, [8]byte{0x81, 0x27, 0xc9, 0xf5, 0xbd, 0xe7, 0xf6, 0x8c}}
	wvIIDNavCompleted    = wvGUID{0xd33a35bf, 0x1c49, 0x4f98, [8]byte{0x93, 0xab, 0x00, 0x6e, 0x05, 0x33, 0xfe, 0x1c}}
	wvIIDWebMessage      = wvGUID{0x57213f19, 0x00e6, 0x49fa, [8]byte{0x8e, 0x07, 0x89, 0x8e, 0xa0, 0x1e, 0xcb, 0xd2}}
	wvIIDNavStarting     = wvGUID{0x9adbe429, 0xf36d, 0x432b, [8]byte{0x9d, 0xdc, 0xf8, 0x88, 0x1f, 0xbd, 0x76, 0xe3}}
	wvIIDNewWindow       = wvGUID{0xd4c185fe, 0xc81c, 0x4989, [8]byte{0x97, 0xaf, 0x2d, 0x3f, 0xa7, 0xab, 0x56, 0x51}}
	wvIIDExecuteScript   = wvGUID{0x49511172, 0xcc67, 0x4bca, [8]byte{0x99, 0x23, 0x13, 0x71, 0x12, 0xf4, 0xc4, 0xcc}}
	wvIIDAddScriptCreate = wvGUID{0xb99369f3, 0x9b11, 0x47b5, [8]byte{0xbc, 0x6f, 0x8e, 0x78, 0x95, 0xfc, 0xea, 0x17}}
)

// wvHandlerBase is the shared COM object header for callback objects.
type wvHandlerBase struct {
	vtblPtr unsafe.Pointer
	refs    atomic.Int32
	iid     wvGUID
}

var wvQI = syscall.NewCallback(func(self *wvHandlerBase, riid *wvGUID, ppv uintptr) uintptr {
	if ppv == 0 {
		return uintptr(wvENoInterfaceBits)
	}
	out := (*unsafe.Pointer)(ptrFromUintptr(ppv))
	if riid != nil && (*riid == wvIIDIUnknown || *riid == self.iid) {
		*out = ptrFromUintptr(uintptr(unsafe.Pointer(self)))
		self.refs.Add(1)
		return uintptr(wvSOK)
	}
	*out = nil
	return uintptr(wvENoInterfaceBits)
})

var wvAddRef = syscall.NewCallback(func(self *wvHandlerBase) uintptr {
	return uintptr(self.refs.Add(1))
})

var wvReleaseCb = syscall.NewCallback(func(self *wvHandlerBase) uintptr {
	return uintptr(self.refs.Add(-1))
})

func wvInitHandler(base *wvHandlerBase, vtbl *[4]unsafe.Pointer, invoke uintptr, iid wvGUID) {
	vtbl[0] = ptrFromUintptr(wvQI)
	vtbl[1] = ptrFromUintptr(wvAddRef)
	vtbl[2] = ptrFromUintptr(wvReleaseCb)
	vtbl[3] = ptrFromUintptr(invoke)
	base.vtblPtr = unsafe.Pointer(&vtbl[0])
	base.refs.Store(1)
	base.iid = iid
}

// --- callback handler objects (one per interface kind) ---

type wvEnvHandler struct {
	base wvHandlerBase
	vtbl [4]unsafe.Pointer
	cb   func(hr int32, env unsafe.Pointer)
}

var wvEnvInvoke = syscall.NewCallback(func(self *wvEnvHandler, hr int32, env unsafe.Pointer) uintptr {
	self.cb(hr, env)
	return 0
})

func newWvEnvHandler(cb func(hr int32, env unsafe.Pointer)) *wvEnvHandler {
	h := &wvEnvHandler{cb: cb}
	wvInitHandler(&h.base, &h.vtbl, wvEnvInvoke, wvIIDEnvCompleted)
	return h
}

type wvCtrlHandler struct {
	base wvHandlerBase
	vtbl [4]unsafe.Pointer
	cb   func(hr int32, ctrl unsafe.Pointer)
}

var wvCtrlInvoke = syscall.NewCallback(func(self *wvCtrlHandler, hr int32, ctrl unsafe.Pointer) uintptr {
	self.cb(hr, ctrl)
	return 0
})

func newWvCtrlHandler(cb func(hr int32, ctrl unsafe.Pointer)) *wvCtrlHandler {
	h := &wvCtrlHandler{cb: cb}
	wvInitHandler(&h.base, &h.vtbl, wvCtrlInvoke, wvIIDCtrlCompleted)
	return h
}

type wvNavHandler struct {
	base wvHandlerBase
	vtbl [4]unsafe.Pointer
	cb   func(sender, args unsafe.Pointer)
}

var wvNavInvoke = syscall.NewCallback(func(self *wvNavHandler, sender, args unsafe.Pointer) uintptr {
	self.cb(sender, args)
	return 0
})

func newWvNavHandler(cb func(sender, args unsafe.Pointer)) *wvNavHandler {
	h := &wvNavHandler{cb: cb}
	wvInitHandler(&h.base, &h.vtbl, wvNavInvoke, wvIIDNavCompleted)
	return h
}

type wvMsgHandler struct {
	base wvHandlerBase
	vtbl [4]unsafe.Pointer
	cb   func(sender, args unsafe.Pointer)
}

var wvMsgInvoke = syscall.NewCallback(func(self *wvMsgHandler, sender, args unsafe.Pointer) uintptr {
	self.cb(sender, args)
	return 0
})

func newWvMsgHandler(cb func(sender, args unsafe.Pointer)) *wvMsgHandler {
	h := &wvMsgHandler{cb: cb}
	wvInitHandler(&h.base, &h.vtbl, wvMsgInvoke, wvIIDWebMessage)
	return h
}

type wvNavStartHandler struct {
	base wvHandlerBase
	vtbl [4]unsafe.Pointer
	cb   func(sender, args unsafe.Pointer)
}

var wvNavStartInvoke = syscall.NewCallback(func(self *wvNavStartHandler, sender, args unsafe.Pointer) uintptr {
	self.cb(sender, args)
	return 0
})

func newWvNavStartHandler(cb func(sender, args unsafe.Pointer)) *wvNavStartHandler {
	h := &wvNavStartHandler{cb: cb}
	wvInitHandler(&h.base, &h.vtbl, wvNavStartInvoke, wvIIDNavStarting)
	return h
}

type wvNewWindowHandler struct {
	base wvHandlerBase
	vtbl [4]unsafe.Pointer
	cb   func(sender, args unsafe.Pointer)
}

var wvNewWindowInvoke = syscall.NewCallback(func(self *wvNewWindowHandler, sender, args unsafe.Pointer) uintptr {
	self.cb(sender, args)
	return 0
})

func newWvNewWindowHandler(cb func(sender, args unsafe.Pointer)) *wvNewWindowHandler {
	h := &wvNewWindowHandler{cb: cb}
	wvInitHandler(&h.base, &h.vtbl, wvNewWindowInvoke, wvIIDNewWindow)
	return h
}

type wvScriptHandler struct {
	base wvHandlerBase
	vtbl [4]unsafe.Pointer
	cb   func(hr int32, result *uint16)
}

var wvScriptInvoke = syscall.NewCallback(func(self *wvScriptHandler, hr int32, result *uint16) uintptr {
	self.cb(hr, result)
	return 0
})

func newWvScriptHandler(cb func(hr int32, result *uint16), iid wvGUID) *wvScriptHandler {
	h := &wvScriptHandler{cb: cb}
	wvInitHandler(&h.base, &h.vtbl, wvScriptInvoke, iid)
	return h
}

// --- WebView2 controller ---

type wvRECT struct {
	Left, Top, Right, Bottom int32
}

type webView2 struct {
	win *Window

	mu               sync.Mutex
	env              unsafe.Pointer
	controller       unsafe.Pointer
	core             unsafe.Pointer
	ready            bool
	closed           bool
	createErr        error
	pendingURL       string
	pendingHTML      string
	bounds           geometry.Bounds[geometry.Pixels]
	scale            float32
	visible          bool
	zoom             float64
	navCb            func(url string, success bool)
	msgCb            func(message, source string)
	navStartCb       func(url string) bool
	newWindowCb      func(url string) bool
	envHandler       *wvEnvHandler
	ctrlHandler      *wvCtrlHandler
	navHandler       *wvNavHandler
	msgHandler       *wvMsgHandler
	navStartHandler  *wvNavStartHandler
	newWindowHandler *wvNewWindowHandler
	addScriptHandler *wvScriptHandler
	scriptHandles    []*wvScriptHandler
	navToken         uintptr
	msgToken         uintptr
	navStartToken    uintptr
	newWindowToken   uintptr
}

var _ platform.WebViewProvider = (*Window)(nil)

// closeWebViews tears down every webview hosted in the window. Called
// from the WM_DESTROY handler, before the window's close callback runs.
func (w *Window) closeWebViews() {
	for _, v := range w.webviews {
		v.Close()
	}
	w.webviews = nil
}

// CreateWebView implements platform.WebViewProvider for windows.
func (w *Window) CreateWebView() (platform.WebView, error) {
	proc, err := webView2ClientProc()
	if err != nil {
		return nil, fmt.Errorf("webview2: client library unavailable: %w", err)
	}
	v := &webView2{win: w, zoom: 1, scale: 1}
	if w.scale > 0 {
		v.scale = w.scale
	}
	w.webviews = append(w.webviews, v)
	v.envHandler = newWvEnvHandler(func(hr int32, env unsafe.Pointer) {
		v.onEnvCreated(hr, env)
	})
	userData, err := webviewUserDataDir()
	if err != nil {
		return nil, err
	}
	// WebView2 requires COM initialized (STA) on the creating thread.
	// The result is deliberately not balanced with an uninit: the UI
	// thread keeps its apartment for the process lifetime, matching the
	// file-dialog path in this package.
	procCoInitializeEx.Call(0, COINIT_APARTMENTTHREADED)
	udPtr := utf16Ptr(userData)
	r, _, _ := proc.Call(0, uintptr(unsafe.Pointer(udPtr)), 0, uintptr(unsafe.Pointer(v.envHandler)))
	if int32(r) != wvSOK {
		return nil, fmt.Errorf("webview2: CreateCoreWebView2EnvironmentWithOptions HRESULT 0x%08x", uint32(r))
	}
	return v, nil
}

func (v *webView2) onEnvCreated(hr int32, env unsafe.Pointer) {
	if hr != wvSOK || env == nil {
		v.mu.Lock()
		v.createErr = fmt.Errorf("webview2: environment creation failed 0x%08x", uint32(hr))
		v.mu.Unlock()
		return
	}
	v.mu.Lock()
	if v.closed {
		v.mu.Unlock()
		wvRelease(env)
		return
	}
	wvRetain(env)
	v.env = env
	v.mu.Unlock()
	v.ctrlHandler = newWvCtrlHandler(func(hr int32, ctrl unsafe.Pointer) {
		v.onCtrlCreated(hr, ctrl)
	})
	if err := wvCheck(env, 3, uintptr(v.win.hwnd), uintptr(unsafe.Pointer(v.ctrlHandler))); err != nil {
		v.mu.Lock()
		v.createErr = err
		v.mu.Unlock()
	}
}

func (v *webView2) onCtrlCreated(hr int32, ctrl unsafe.Pointer) {
	if hr != wvSOK || ctrl == nil {
		v.mu.Lock()
		v.createErr = fmt.Errorf("webview2: controller creation failed 0x%08x", uint32(hr))
		v.mu.Unlock()
		return
	}
	v.mu.Lock()
	if v.closed {
		// The window went away while the controller was being created:
		// hand the ownership straight back instead of going live.
		v.mu.Unlock()
		wvRelease(ctrl)
		return
	}
	wvRetain(ctrl)
	v.controller = ctrl
	v.mu.Unlock()

	var core unsafe.Pointer
	if err := wvCheck(ctrl, 25, uintptr(unsafe.Pointer(&core))); err != nil {
		v.mu.Lock()
		v.createErr = err
		v.mu.Unlock()
		return
	}
	v.mu.Lock()
	v.core = core
	v.navHandler = newWvNavHandler(func(sender, args unsafe.Pointer) {
		v.onNavCompleted(args)
	})
	v.msgHandler = newWvMsgHandler(func(sender, args unsafe.Pointer) {
		v.onWebMessage(args)
	})
	v.navStartHandler = newWvNavStartHandler(func(sender, args unsafe.Pointer) {
		v.onNavigationStarting(args)
	})
	v.newWindowHandler = newWvNewWindowHandler(func(sender, args unsafe.Pointer) {
		v.onNewWindowRequested(args)
	})
	bounds, scale, visible, zoom, pending := v.bounds, v.scale, v.visible, v.zoom, v.pendingURL
	pendingHTML := v.pendingHTML
	v.pendingURL, v.pendingHTML = "", ""
	v.ready = true
	v.mu.Unlock()

	// Event registrations (ICoreWebView2 slots): NavigationCompleted 15,
	// WebMessageReceived 34, NavigationStarting 7, NewWindowRequested 44.
	// Tokens are kept so Close can deregister before teardown.
	_ = wvCheck(core, 15, uintptr(unsafe.Pointer(v.navHandler)), uintptr(unsafe.Pointer(&v.navToken)))
	_ = wvCheck(core, 34, uintptr(unsafe.Pointer(v.msgHandler)), uintptr(unsafe.Pointer(&v.msgToken)))
	_ = wvCheck(core, 7, uintptr(unsafe.Pointer(v.navStartHandler)), uintptr(unsafe.Pointer(&v.navStartToken)))
	_ = wvCheck(core, 44, uintptr(unsafe.Pointer(v.newWindowHandler)), uintptr(unsafe.Pointer(&v.newWindowToken)))

	// Settings: enable the web-message bridge (ICoreWebView2Settings
	// put_IsWebMessageEnabled is slot 6).
	var settings unsafe.Pointer
	if err := wvCheck(core, 3, uintptr(unsafe.Pointer(&settings))); err == nil && settings != nil {
		_ = wvCheck(settings, 6, uintptr(1))
		wvRelease(settings)
	}

	// window.ipc.postMessage shim, the same bridge wry installs: pages
	// post strings that arrive through the WebMessageReceived handler.
	v.addScriptHandler = newWvScriptHandler(func(hr int32, id *uint16) {}, wvIIDAddScriptCreate)
	ipcPtr := utf16Ptr(`Object.defineProperty(window, 'ipc', { value: Object.freeze({ postMessage: s => window.chrome.webview.postMessage(s) }) });`)
	_ = wvCheck(core, 27, uintptr(unsafe.Pointer(ipcPtr)), uintptr(unsafe.Pointer(v.addScriptHandler)))

	v.SetZoom(zoom)
	v.SetBounds(bounds, scale)
	v.SetVisible(visible)
	if pendingHTML != "" {
		_ = v.NavigateToString(pendingHTML)
	} else if pending != "" {
		_ = v.Navigate(pending)
	}
}

func (v *webView2) onNavCompleted(args unsafe.Pointer) {
	var ok int32
	_ = wvCheck(args, 3, uintptr(unsafe.Pointer(&ok)))
	url, _ := v.Source()
	v.mu.Lock()
	closed := v.closed
	cb := v.navCb
	v.mu.Unlock()
	if cb != nil && !closed {
		cb(url, ok != 0)
	}
}

// onNavigationStarting applies the navigation policy hook. Event args:
// get_Uri is slot 3, put_Cancel is slot 8.
func (v *webView2) onNavigationStarting(args unsafe.Pointer) {
	var uriPtr *uint16
	_ = wvCheck(args, 3, uintptr(unsafe.Pointer(&uriPtr)))
	uri := wvFreeString(uriPtr)
	v.mu.Lock()
	closed := v.closed
	cb := v.navStartCb
	v.mu.Unlock()
	if closed || cb == nil {
		return
	}
	if !cb(uri) {
		_ = wvCheck(args, 8, uintptr(1))
	}
}

// onNewWindowRequested applies the window.open hook. Event args:
// get_URI is slot 3, put_Handled is slot 6, get_Deferral is slot 9;
// the deferral's Complete method is slot 3 on its own interface.
func (v *webView2) onNewWindowRequested(args unsafe.Pointer) {
	var uriPtr *uint16
	_ = wvCheck(args, 3, uintptr(unsafe.Pointer(&uriPtr)))
	uri := wvFreeString(uriPtr)
	v.mu.Lock()
	closed := v.closed
	cb := v.newWindowCb
	v.mu.Unlock()
	if closed || cb == nil {
		return
	}
	var deferral unsafe.Pointer
	hasDeferral := wvCheck(args, 9, uintptr(unsafe.Pointer(&deferral))) == nil && deferral != nil
	if cb(uri) {
		_ = wvCheck(args, 6, uintptr(1))
	}
	if hasDeferral {
		_ = wvCheck(deferral, 3)
		wvRelease(deferral)
	}
}

func (v *webView2) onWebMessage(args unsafe.Pointer) {
	var srcPtr, jsonPtr *uint16
	_ = wvCheck(args, 3, uintptr(unsafe.Pointer(&srcPtr)))
	_ = wvCheck(args, 4, uintptr(unsafe.Pointer(&jsonPtr)))
	source := wvFreeString(srcPtr)
	raw := wvFreeString(jsonPtr)
	message := raw
	var decoded string
	if err := json.Unmarshal([]byte(raw), &decoded); err == nil {
		message = decoded
	}
	v.mu.Lock()
	closed := v.closed
	cb := v.msgCb
	v.mu.Unlock()
	if cb != nil && !closed {
		cb(message, source)
	}
}

func (v *webView2) Navigate(url string) error {
	v.mu.Lock()
	if v.closed {
		v.mu.Unlock()
		return fmt.Errorf("webview2: closed")
	}
	if !v.ready {
		v.pendingURL = url
		v.pendingHTML = ""
		v.mu.Unlock()
		return nil
	}
	core := v.core
	v.mu.Unlock()
	// utf16Ptr memory is Go-owned: keep it referenced for the call (the
	// callee copies synchronously) and never CoTaskMemFree it. Only
	// strings WebView2 hands back are CoTaskMemFree'd (see wvFreeString).
	p := utf16Ptr(url)
	return wvCheck(core, 5, uintptr(unsafe.Pointer(p)))
}

func (v *webView2) NavigateToString(html string) error {
	v.mu.Lock()
	if v.closed {
		v.mu.Unlock()
		return fmt.Errorf("webview2: closed")
	}
	if !v.ready {
		v.pendingHTML = html
		v.pendingURL = ""
		v.mu.Unlock()
		return nil
	}
	core := v.core
	v.mu.Unlock()
	p := utf16Ptr(html)
	return wvCheck(core, 6, uintptr(unsafe.Pointer(p)))
}

func (v *webView2) Focus() error {
	v.mu.Lock()
	ctrl, ready := v.controller, v.ready
	v.mu.Unlock()
	if !ready || ctrl == nil {
		return nil
	}
	// ICoreWebView2Controller::MoveFocus (slot 12) with
	// COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC (0).
	return wvCheck(ctrl, 12, uintptr(0))
}

func (v *webView2) GoBack() error {
	v.mu.Lock()
	core, ready := v.core, v.ready
	v.mu.Unlock()
	if !ready {
		return nil
	}
	return wvCheck(core, 40)
}

func (v *webView2) GoForward() error {
	v.mu.Lock()
	core, ready := v.core, v.ready
	v.mu.Unlock()
	if !ready {
		return nil
	}
	return wvCheck(core, 41)
}

func (v *webView2) Reload() error {
	v.mu.Lock()
	core, ready := v.core, v.ready
	v.mu.Unlock()
	if !ready {
		return nil
	}
	return wvCheck(core, 31)
}

func (v *webView2) SetBounds(bounds geometry.Bounds[geometry.Pixels], scale float32) {
	if scale <= 0 {
		scale = 1
	}
	v.mu.Lock()
	v.bounds = bounds
	v.scale = scale
	ctrl := v.controller
	v.mu.Unlock()
	if ctrl == nil {
		return
	}
	rect := wvRECT{
		Left:   int32(bounds.Origin.X.AsF32() * scale),
		Top:    int32(bounds.Origin.Y.AsF32() * scale),
		Right:  int32((bounds.Origin.X.AsF32() + bounds.Size.Width.AsF32()) * scale),
		Bottom: int32((bounds.Origin.Y.AsF32() + bounds.Size.Height.AsF32()) * scale),
	}
	_ = wvCheck(ctrl, 6, uintptr(unsafe.Pointer(&rect)))
}

func (v *webView2) SetVisible(vis bool) {
	v.mu.Lock()
	v.visible = vis
	ctrl := v.controller
	v.mu.Unlock()
	if ctrl == nil {
		return
	}
	var b int32
	if vis {
		b = 1
	}
	_ = wvCheck(ctrl, 4, uintptr(b))
}

func (v *webView2) SetZoom(zoom float64) error {
	v.mu.Lock()
	v.zoom = zoom
	ctrl := v.controller
	ready := v.ready
	v.mu.Unlock()
	if !ready || ctrl == nil {
		return nil
	}
	return wvCheck(ctrl, 8, uintptr(math.Float64bits(zoom)))
}

func (v *webView2) Zoom() float64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.controller != nil {
		var z float64
		if wvCheck(v.controller, 7, uintptr(unsafe.Pointer(&z))) == nil {
			return z
		}
	}
	return v.zoom
}

func (v *webView2) getStringProp(slot int) (string, error) {
	v.mu.Lock()
	core := v.core
	v.mu.Unlock()
	if core == nil {
		return "", fmt.Errorf("webview2: not ready")
	}
	var p *uint16
	if err := wvCheck(core, slot, uintptr(unsafe.Pointer(&p))); err != nil {
		return "", err
	}
	return wvFreeString(p), nil
}

func (v *webView2) Source() (string, error) { return v.getStringProp(4) }

func (v *webView2) Title() (string, error) { return v.getStringProp(48) }

func (v *webView2) getBoolProp(slot int) (bool, error) {
	v.mu.Lock()
	core := v.core
	v.mu.Unlock()
	if core == nil {
		return false, fmt.Errorf("webview2: not ready")
	}
	var b int32
	if err := wvCheck(core, slot, uintptr(unsafe.Pointer(&b))); err != nil {
		return false, err
	}
	return b != 0, nil
}

func (v *webView2) CanGoBack() (bool, error)    { return v.getBoolProp(38) }
func (v *webView2) CanGoForward() (bool, error) { return v.getBoolProp(39) }

func (v *webView2) ExecuteScript(script string, cb func(result string, err error)) {
	v.mu.Lock()
	core, ready := v.core, v.ready
	v.mu.Unlock()
	if !ready {
		if cb != nil {
			cb("", fmt.Errorf("webview2: not ready"))
		}
		return
	}
	removeHandle := func(h *wvScriptHandler) {
		v.mu.Lock()
		for i, x := range v.scriptHandles {
			if x == h {
				v.scriptHandles = append(v.scriptHandles[:i], v.scriptHandles[i+1:]...)
				break
			}
		}
		v.mu.Unlock()
	}
	var h *wvScriptHandler
	h = newWvScriptHandler(func(hr int32, result *uint16) {
		text := ""
		if result != nil {
			text = wvUTF16PtrToString(result)
		}
		removeHandle(h)
		if cb != nil {
			if hr != wvSOK {
				cb("", fmt.Errorf("webview2: ExecuteScript failed 0x%08x", uint32(hr)))
			} else {
				cb(text, nil)
			}
		}
	}, wvIIDExecuteScript)
	v.mu.Lock()
	v.scriptHandles = append(v.scriptHandles, h)
	v.mu.Unlock()
	p := utf16Ptr(script)
	r := wvCall(core, 29, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(h)))
	if int32(r) != wvSOK {
		removeHandle(h)
		if cb != nil {
			cb("", fmt.Errorf("webview2: ExecuteScript HRESULT 0x%08x", uint32(r)))
		}
	}
}

func (v *webView2) PostMessage(text string) error {
	v.mu.Lock()
	core, ready := v.core, v.ready
	v.mu.Unlock()
	if !ready {
		return fmt.Errorf("webview2: not ready")
	}
	p := utf16Ptr(text)
	return wvCheck(core, 33, uintptr(unsafe.Pointer(p)))
}

func (v *webView2) SetNavigationCompletedHandler(f func(url string, success bool)) {
	v.mu.Lock()
	v.navCb = f
	v.mu.Unlock()
}

func (v *webView2) SetWebMessageHandler(f func(message, source string)) {
	v.mu.Lock()
	v.msgCb = f
	v.mu.Unlock()
}

func (v *webView2) SetNavigationStartingHandler(f func(url string) bool) {
	v.mu.Lock()
	v.navStartCb = f
	v.mu.Unlock()
}

func (v *webView2) SetNewWindowHandler(f func(url string) bool) {
	v.mu.Lock()
	v.newWindowCb = f
	v.mu.Unlock()
}

func (v *webView2) Close() {
	v.mu.Lock()
	if v.closed {
		v.mu.Unlock()
		return
	}
	v.closed = true
	ctrl, core, env := v.controller, v.core, v.env
	v.controller, v.core, v.env = nil, nil, nil
	v.mu.Unlock()
	// Deregister event handlers first (remove slots: NavigationCompleted
	// 16, WebMessageReceived 35, NavigationStarting 8, NewWindowRequested
	// 45) so no callback can land while the controller is being torn down.
	// Callbacks also check the closed flag as a second guard.
	if core != nil {
		_ = wvCheck(core, 16, uintptr(v.navToken))
		_ = wvCheck(core, 35, uintptr(v.msgToken))
		_ = wvCheck(core, 8, uintptr(v.navStartToken))
		_ = wvCheck(core, 45, uintptr(v.newWindowToken))
	}
	if ctrl != nil {
		_ = wvCheck(ctrl, 24) // Close
		wvRelease(ctrl)
	}
	wvRelease(core)
	wvRelease(env)
	v.mu.Lock()
	v.navHandler, v.msgHandler = nil, nil
	v.navStartHandler, v.newWindowHandler = nil, nil
	v.addScriptHandler = nil
	v.scriptHandles = nil
	v.mu.Unlock()
}
