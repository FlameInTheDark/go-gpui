//go:build !linux

package vulkan

import (
	"errors"

	"github.com/FlameInTheDark/go-gpui/render"
)

// The Vulkan renderer is Linux-only. Other platforms keep the package
// buildable so the X11 backend (which prefers Vulkan but does not require it)
// can compile there and fall back to software.

var errUnsupported = errors.New("vulkan: only available on Linux")

// Renderer is a placeholder that never renders.
type Renderer struct{}

// NewRenderer always fails on this platform.
func NewRenderer(window uintptr, width, height int) (*Renderer, error) {
	return nil, errUnsupported
}

// NewWaylandRenderer always fails on this platform.
func NewWaylandRenderer(display, surface uintptr, width, height int) (*Renderer, error) {
	return nil, errUnsupported
}

// Render always fails on this platform.
func (r *Renderer) Render(scene *render.Scene, version uint64, atlas *render.Atlas, width, height int) error {
	return errUnsupported
}

// Close is a no-op.
func (r *Renderer) Close() {}
