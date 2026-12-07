package style

import (
	"testing"

	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/geometry"
)

func benchLen(v float32) geometry.Length {
	return geometry.LengthFromPixels(geometry.Px(v))
}

func benchDef(v float32) geometry.DefiniteLength {
	return geometry.PixelsDefinite(geometry.Px(v))
}

func benchAbs(v float32) geometry.AbsoluteLength {
	return geometry.PixelsLength(geometry.Px(v))
}

// BenchmarkStyleSetters measures one element's style-refinement chain. A Div
// applies a chain like this per element per frame; the refinement is built
// from scratch each frame, so setter allocations dominate element
// construction cost.
func BenchmarkStyleSetters(b *testing.B) {
	bg := gc.RGB(0x181825).Hsla()
	fg := gc.RGB(0xcdd6f4).Hsla()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r := NewStyleRefinement()
		r.Flex()
		r.FlexCol()
		r.ItemsCenter()
		r.SetGap(benchDef(4))
		r.P(benchDef(8))
		r.W(benchLen(240))
		r.H(benchLen(32))
		r.Rounded(benchAbs(6))
		r.BgColor(bg)
		r.TextColor(fg)
		_ = r
	}
}

// BenchmarkStyleRefine measures folding a refinement into a resolved Style
// (the per-element cascade step in RequestLayout/Prepaint/Paint).
func BenchmarkStyleRefine(b *testing.B) {
	r := NewStyleRefinement()
	r.Flex()
	r.FlexCol()
	r.SetGap(benchDef(4))
	r.P(benchDef(8))
	r.W(benchLen(240))
	r.H(benchLen(32))
	base := DefaultStyle()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := base
		s.Refine(r)
		_ = s
	}
}
