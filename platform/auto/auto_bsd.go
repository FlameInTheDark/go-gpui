//go:build freebsd || openbsd || netbsd

package auto

import (
	"errors"
	"os"

	"github.com/FlameInTheDark/go-gpui/platform"
	"github.com/FlameInTheDark/go-gpui/platform/x11"
)

// New returns the native BSD platform. The X11 backend runs on the BSDs; the
// Wayland backend is Linux-only.
func New() (platform.Platform, error) {
	if os.Getenv("DISPLAY") != "" {
		return x11.NewPlatform()
	}
	return nil, errors.New("auto: no X11 display found ($DISPLAY is not set); " +
		"run under Xvfb or use --headless to render to PNGs")
}
