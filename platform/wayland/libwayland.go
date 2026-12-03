//go:build linux

package wayland

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// ---------------------------------------------------------------------------
// libwayland-client binding
//
// The package talks to libwayland-client instead of the wire protocol so that
// the wl_display* and wl_surface* it owns can be handed to Vulkan. All
// pointers are passed as uintptr; libwayland only stores them opaquely and the
// Go objects they reference are non-moving.
// ---------------------------------------------------------------------------

// wlInterface mirrors struct wl_interface from wayland-util.h.
type wlInterface struct {
	Name        uintptr
	Version     int32
	MethodCount int32
	Methods     uintptr
	EventCount  int32
	Events      uintptr
}

// wlMessage mirrors struct wl_message.
type wlMessage struct {
	Name      uintptr
	Signature uintptr
	Types     uintptr
}

// wlArgument mirrors union wl_argument. A machine word holds every member:
// uint32/int32/fixed at the low address, pointers directly.
type wlArgument struct {
	v uintptr
}

// wlAPI is the set of libwayland-client entry points this package calls.
type wlAPI struct {
	displayConnect    func(name uintptr) uintptr
	displayDisconnect func(display uintptr)
	displayFlush      func(display uintptr) int32
	dispatchPending   func(display uintptr) int32
	prepareRead       func(display uintptr) int32
	readEvents        func(display uintptr) int32
	cancelRead        func(display uintptr)
	roundtrip         func(display uintptr) int32
	displayGetFD      func(display uintptr) int32
	displayGetError   func(display uintptr) int32
	marshalArray      func(proxy uintptr, opcode uint32, args uintptr)
	marshalArrayCtor  func(proxy uintptr, opcode uint32, args uintptr, iface uintptr, version uint32) uintptr
	addListener       func(proxy uintptr, impl uintptr, data uintptr) int32
	proxyDestroy      func(proxy uintptr)
}

var (
	waylandOnce sync.Once
	waylandAPI  *wlAPI
	waylandErr  error

	ifaceCompositor *wlInterface
	ifaceSurface    *wlInterface
	ifaceRegistry   *wlInterface
	ifaceShm        *wlInterface
	ifaceShmPool    *wlInterface
	ifaceBuffer     *wlInterface
	ifaceSeat       *wlInterface
	ifacePointer    *wlInterface
	ifaceKeyboard   *wlInterface
	ifaceOutput     *wlInterface
)

// loadWayland opens libwayland-client and resolves the core interfaces.
func loadWayland() (*wlAPI, error) {
	waylandOnce.Do(func() {
		lib, err := purego.Dlopen("libwayland-client.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			waylandErr = fmt.Errorf("wayland: load libwayland-client.so.0: %w", err)
			return
		}
		api := &wlAPI{}
		bindings := []struct {
			name string
			dest any
		}{
			{"wl_display_connect", &api.displayConnect},
			{"wl_display_disconnect", &api.displayDisconnect},
			{"wl_display_flush", &api.displayFlush},
			{"wl_display_dispatch_pending", &api.dispatchPending},
			{"wl_display_prepare_read", &api.prepareRead},
			{"wl_display_read_events", &api.readEvents},
			{"wl_display_cancel_read", &api.cancelRead},
			{"wl_display_roundtrip", &api.roundtrip},
			{"wl_display_get_fd", &api.displayGetFD},
			{"wl_display_get_error", &api.displayGetError},
			{"wl_proxy_marshal_array", &api.marshalArray},
			{"wl_proxy_marshal_array_constructor_versioned", &api.marshalArrayCtor},
			{"wl_proxy_add_listener", &api.addListener},
			{"wl_proxy_destroy", &api.proxyDestroy},
		}
		for _, b := range bindings {
			sym, err := purego.Dlsym(lib, b.name)
			if err != nil {
				waylandErr = fmt.Errorf("wayland: resolve %s: %w", b.name, err)
				return
			}
			purego.RegisterFunc(b.dest, sym)
		}
		ifaces := []struct {
			name string
			dest **wlInterface
		}{
			{"wl_compositor_interface", &ifaceCompositor},
			{"wl_surface_interface", &ifaceSurface},
			{"wl_registry_interface", &ifaceRegistry},
			{"wl_shm_interface", &ifaceShm},
			{"wl_shm_pool_interface", &ifaceShmPool},
			{"wl_buffer_interface", &ifaceBuffer},
			{"wl_seat_interface", &ifaceSeat},
			{"wl_pointer_interface", &ifacePointer},
			{"wl_keyboard_interface", &ifaceKeyboard},
			{"wl_output_interface", &ifaceOutput},
		}
		for _, i := range ifaces {
			sym, err := purego.Dlsym(lib, i.name)
			if err != nil {
				waylandErr = fmt.Errorf("wayland: resolve %s: %w", i.name, err)
				return
			}
			*i.dest = (*wlInterface)(pointerAt(sym))
		}
		waylandAPI = api
	})
	if waylandErr != nil {
		return nil, waylandErr
	}
	return waylandAPI, nil
}

// ---------------------------------------------------------------------------
// Connection and object bookkeeping
// ---------------------------------------------------------------------------

// callbackData is the opaque data pointer libwayland hands back to a listener.
type callbackData struct {
	conn *conn
	obj  *wlObject
}

// wlObject tracks one proxy and its listener implementation table.
type wlObject struct {
	proxy uintptr
	owner any
	impl  []uintptr
	data  *callbackData
	id    uintptr
}

// conn owns the wl_display connection and the proxies created on it. objects
// keeps each proxy's listener table and callback data alive for libwayland.
type conn struct {
	api     *wlAPI
	display uintptr
	objects map[uintptr]*wlObject
	nextID  uintptr
}

// connectWayland opens the display named by $WAYLAND_DISPLAY (libwayland
// applies the usual default-socket rules when the variable is unset).
func connectWayland() (*conn, error) {
	api, err := loadWayland()
	if err != nil {
		return nil, err
	}
	display := api.displayConnect(0)
	if display == 0 {
		return nil, errors.New("wayland: wl_display_connect failed (is $WAYLAND_DISPLAY set?)")
	}
	return &conn{
		api:     api,
		display: display,
		objects: map[uintptr]*wlObject{},
	}, nil
}

func (c *conn) close() {
	if c.display != 0 {
		c.api.displayDisconnect(c.display)
		c.display = 0
	}
	c.objects = map[uintptr]*wlObject{}
}

// add registers a listener table for proxy and returns the tracked object.
// callbacks must be ordered by wayland event opcode; missing entries are
// filled with a no-op so libwayland never calls a nil slot.
func (c *conn) add(proxy uintptr, iface *wlInterface, owner any, callbacks ...uintptr) *wlObject {
	obj := &wlObject{proxy: proxy, owner: owner}
	count := int(iface.EventCount)
	obj.impl = make([]uintptr, count)
	for i := range obj.impl {
		obj.impl[i] = noopCallback
	}
	copy(obj.impl, callbacks)
	c.nextID++
	obj.id = c.nextID
	obj.data = &callbackData{conn: c, obj: obj}
	c.objects[obj.id] = obj
	if count > 0 {
		c.api.addListener(proxy, uintptr(unsafe.Pointer(&obj.impl[0])), uintptr(unsafe.Pointer(obj.data)))
	}
	return obj
}

// marshal emits a request. keep must hold any byte slices whose pointers are
// stored in args so the GC cannot collect them before the call returns.
func (c *conn) marshal(proxy uintptr, opcode uint32, args []wlArgument, keep any) {
	var p uintptr
	if len(args) > 0 {
		p = uintptr(unsafe.Pointer(&args[0]))
	}
	c.api.marshalArray(proxy, opcode, p)
	runtime.KeepAlive(args)
	runtime.KeepAlive(keep)
}

// marshalNew emits a request that creates a new proxy and sets its version.
func (c *conn) marshalNew(proxy uintptr, opcode uint32, iface *wlInterface, version uint32, args []wlArgument, keep any) uintptr {
	var p uintptr
	if len(args) > 0 {
		p = uintptr(unsafe.Pointer(&args[0]))
	}
	ret := c.api.marshalArrayCtor(proxy, opcode, p, uintptr(unsafe.Pointer(iface)), version)
	runtime.KeepAlive(args)
	runtime.KeepAlive(keep)
	return ret
}

// destroy sends a destructor request and frees the proxy.
func (c *conn) destroy(obj *wlObject, opcode uint32) {
	if obj == nil || obj.proxy == 0 {
		return
	}
	c.marshal(obj.proxy, opcode, nil, nil)
	c.api.proxyDestroy(obj.proxy)
	delete(c.objects, obj.id)
	obj.proxy = 0
}

// bind returns a new proxy for a registry global.
func (c *conn) bind(registry uintptr, name uint32, iface *wlInterface, version uint32) uintptr {
	args := []wlArgument{{}, {}, {}, {}}
	setUint(&args[0], name)
	args[1].v = iface.Name
	setUint(&args[2], version)
	return c.marshalNew(registry, 0, iface, version, args, nil)
}

func (c *conn) flush() { c.api.displayFlush(c.display) }

// sendString emits a request with a single string argument.
func (c *conn) sendString(proxy uintptr, opcode uint32, s string) {
	b := append([]byte(s), 0)
	args := []wlArgument{{}}
	setPtr(&args[0], uintptr(unsafe.Pointer(&b[0])))
	c.marshal(proxy, opcode, args, b)
}

// destroyProxy sends a destructor request for a proxy that was never tracked.
func (c *conn) destroyProxy(proxy uintptr, opcode uint32) {
	c.marshal(proxy, opcode, nil, nil)
	c.api.proxyDestroy(proxy)
}

// sendArgs emits a request whose arguments are all uint32.
func (c *conn) sendArgs(proxy uintptr, opcode uint32, values ...uint32) {
	args := make([]wlArgument, len(values))
	for i, v := range values {
		setUint(&args[i], v)
	}
	c.marshal(proxy, opcode, args, nil)
}

func (c *conn) roundtrip() int32 { return c.api.roundtrip(c.display) }

// pump waits up to timeout for events and dispatches whatever is ready.
func (c *conn) pump(timeout time.Duration) {
	if c.display == 0 {
		return
	}
	if c.api.prepareRead(c.display) != 0 {
		// Events are already queued inside libwayland.
		c.api.dispatchPending(c.display)
		c.flush()
		return
	}
	c.flush()
	fd := int(c.api.displayGetFD(c.display))
	waitReadable(fd, timeout)
	if socketReadable(fd) {
		c.api.readEvents(c.display)
	} else {
		c.api.cancelRead(c.display)
	}
	c.api.dispatchPending(c.display)
}

// displayError reports a fatal libwayland connection error.
func (c *conn) displayError() error {
	if c.display == 0 {
		return nil
	}
	if errno := c.api.displayGetError(c.display); errno != 0 {
		return fmt.Errorf("wayland: display error: %s", syscall.Errno(errno))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Argument helpers
// ---------------------------------------------------------------------------

func setUint(a *wlArgument, v uint32) { *(*uint32)(unsafe.Pointer(&a.v)) = v }
func setInt(a *wlArgument, v int32)   { *(*int32)(unsafe.Pointer(&a.v)) = v }
func setPtr(a *wlArgument, v uintptr) { a.v = v }

// pointerAt converts an address obtained from dlsym into a pointer.
func pointerAt(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

// goString copies a NUL-terminated C string.
func goString(p *byte) string {
	if p == nil {
		return ""
	}
	n := 0
	base := unsafe.Pointer(p)
	for *(*byte)(unsafe.Add(base, n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

// cstr allocates a NUL-terminated C string and records it so it stays alive.
func cstr(s string, keep *[][]byte) uintptr {
	b := append([]byte(s), 0)
	*keep = append(*keep, b)
	return uintptr(unsafe.Pointer(&b[0]))
}

// ---------------------------------------------------------------------------
// Event pump helpers
// ---------------------------------------------------------------------------

func fdSet(set *syscall.FdSet, fd int) {
	b := unsafe.Slice((*byte)(unsafe.Pointer(set)), int(unsafe.Sizeof(*set)))
	if fd/8 < len(b) {
		b[fd/8] |= 1 << (uint(fd) % 8)
	}
}

// socketReadable peeks the display socket without consuming anything.
func socketReadable(fd int) bool {
	var b [1]byte
	for {
		n, _, err := syscall.Recvfrom(fd, b[:], syscall.MSG_PEEK|syscall.MSG_DONTWAIT)
		if err == syscall.EINTR {
			continue
		}
		if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
			return false
		}
		if err != nil {
			return true // let libwayland report the real error
		}
		return n >= 0
	}
}
