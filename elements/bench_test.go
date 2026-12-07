package elements

import (
	"testing"

	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/gpui"
)

// benchElementSink keeps constructed elements alive so the compiler cannot
// stack-allocate them and hide the real construction cost.
var benchElementSink gpui.Element

func benchLen(v float32) geometry.Length {
	return geometry.LengthFromPixels(geometry.Px(v))
}

func benchDef(v float32) geometry.DefiniteLength {
	return geometry.PixelsDefinite(geometry.Px(v))
}

func benchAbs(v float32) geometry.AbsoluteLength {
	return geometry.PixelsLength(geometry.Px(v))
}

// BenchmarkDivBuild measures building one styled container with 1,000 styled
// children and no layout. Element construction runs every frame; its
// allocation count is a direct frame cost.
func BenchmarkDivBuild(b *testing.B) {
	bg := gc.RGB(0x181825).Hsla()
	fg := gc.RGB(0xcdd6f4).Hsla()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		parent := NewDiv().Flex().FlexCol().Gap(benchDef(4)).P(benchDef(8))
		for j := 0; j < 1000; j++ {
			parent.Child(NewDiv().
				W(benchLen(float32(j % 40))).
				H(benchLen(20)).
				P(benchDef(2)).
				Rounded(benchAbs(3)).
				BgColor(bg).
				TextColor(fg))
		}
	}
}

// BenchmarkTextBuild measures constructing a text element with a color
// override and explicit runs (the shape of a syntax-highlighted span).
func BenchmarkTextBuild(b *testing.B) {
	fg := gc.RGB(0xcdd6f4).Hsla()
	text := "func (ws *Workspace) Render(handle *WindowHandle[Workspace]) Element {"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		benchElementSink = NewText(text).WithTextColor(fg)
	}
}
