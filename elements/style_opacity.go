package elements

import (
	"github.com/FlameInTheDark/go-gpui/gpui"
	"github.com/FlameInTheDark/go-gpui/style"
)

// opacityRestore applies a style refinement's opacity to the window and
// returns the function that restores the enclosing opacity. Non-style leaf
// elements (image, svg, img) call it around their paint so Style.Opacity
// affects them the way it affects a div subtree (
// via PushElementOpacity). The returned no-op is a static function value, so
// the opaque path does not allocate.
func opacityRestore(w *gpui.Window, st *style.StyleRefinement) func() {
	if st == nil || st.Opacity == nil {
		return func() {}
	}
	o := *st.Opacity
	if o >= 1 {
		return func() {}
	}
	if o < 0 {
		o = 0
	}
	return w.PushElementOpacity(o)
}
