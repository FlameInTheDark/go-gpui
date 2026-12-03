//go:build linux

package vulkan

import (
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
)

// Xlib is only needed to obtain a Display* for vkCreateXlibSurfaceKHR: the
// window itself is an X server XID created by the raw X11 client, and XIDs are
// global to the server, so a second Display connection can reference it.
var (
	xlibOnce sync.Once
	xlibErr  error

	xOpenDisplay  func(name *byte) uintptr
	xCloseDisplay func(display uintptr) int32
)

func loadXlib() error {
	xlibOnce.Do(func() {
		lib, err := purego.Dlopen("libX11.so.6", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			xlibErr = fmt.Errorf("vulkan: load libX11.so.6: %w", err)
			return
		}
		sym, err := purego.Dlsym(lib, "XOpenDisplay")
		if err != nil {
			xlibErr = fmt.Errorf("vulkan: resolve XOpenDisplay: %w", err)
			return
		}
		purego.RegisterFunc(&xOpenDisplay, sym)
		sym, err = purego.Dlsym(lib, "XCloseDisplay")
		if err != nil {
			xlibErr = fmt.Errorf("vulkan: resolve XCloseDisplay: %w", err)
			return
		}
		purego.RegisterFunc(&xCloseDisplay, sym)
	})
	return xlibErr
}

// openXDisplay opens the display named by $DISPLAY (or the default).
func openXDisplay() (uintptr, error) {
	if err := loadXlib(); err != nil {
		return 0, err
	}
	display := xOpenDisplay(nil)
	if display == 0 {
		return 0, fmt.Errorf("vulkan: XOpenDisplay failed (is $DISPLAY set?)")
	}
	return display, nil
}

func closeXDisplay(display uintptr) {
	if display != 0 && xCloseDisplay != nil {
		xCloseDisplay(display)
	}
}
