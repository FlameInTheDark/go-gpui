package gpui_test

import (
	"fmt"
	"testing"

	"github.com/FlameInTheDark/go-gpui/app"
	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/elements"
	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/gpui"
	"github.com/FlameInTheDark/go-gpui/platform"
	"github.com/FlameInTheDark/go-gpui/platform/headless"
	"github.com/FlameInTheDark/go-gpui/render"
)

// This file holds frame-level benchmarks: a full draw through the headless
// backend (layout + text + prepaint + paint + scene + software raster) and a
// core variant with presentation stubbed out, which isolates layout and scene
// building from rasterization.

var (
	benchBg     = gc.RGB(0x181825).Hsla()
	benchText   = gc.RGB(0xcdd6f4).Hsla()
	benchDim    = gc.RGB(0x6c7086).Hsla()
	benchAccent = gc.RGB(0x89b4fa).Hsla()
	benchRowAlt = gc.RGB(0x24243a).Hsla()
)

func benchLen(v float32) geometry.Length {
	return geometry.LengthFromPixels(geometry.Px(v))
}

func benchDef(v float32) geometry.DefiniteLength {
	return geometry.PixelsDefinite(geometry.Px(v))
}

// noRasterPlatform is a headless platform whose window skips rasterization
// and presentation, so a frame measures layout, text, prepaint, paint and
// scene building only.
type noRasterPlatform struct{ *headless.Platform }

func (p *noRasterPlatform) OpenWindow(opts platform.WindowOptions, cb platform.WindowCallbacks) (platform.PlatformWindow, error) {
	pw, err := p.Platform.OpenWindow(opts, cb)
	if err != nil {
		return nil, err
	}
	return noRasterWindow{pw.(*headless.Window)}, nil
}

type noRasterWindow struct{ *headless.Window }

func (noRasterWindow) Draw(*render.Scene) {}

func benchWindow(b *testing.B, p platform.Platform, renderFn func(*gpui.Window) gpui.Element) *gpui.Window {
	b.Helper()
	a := gpui.NewApplication(p)
	hnd, err := gpui.OpenView(a, platform.WindowOptions{Title: "bench"},
		func(w *gpui.Window, cx *app.Context[struct{}]) struct{} { return struct{}{} },
		func(_ *struct{}, w *gpui.Window, _ *app.Context[struct{}]) gpui.Element {
			return renderFn(w)
		},
	)
	if err != nil {
		b.Fatalf("open bench window: %v", err)
	}
	return hnd.Window
}

// codeFrame renders a 60-row editor-like pane: gutter, marker and three
// colored text runs per row.
func codeFrame(w *gpui.Window) gpui.Element {
	rows := make([]gpui.Element, 0, 60)
	for i := 0; i < 60; i++ {
		rows = append(rows, elements.NewDiv().Flex().ItemsCenter().H(benchLen(18)).Child(
			elements.NewDiv().W(benchLen(44)).Child(
				elements.NewText(fmt.Sprintf("%d", i+1)).WithTextColor(benchDim)),
		).Child(
			elements.NewDiv().Flex().Gap(benchDef(6)).Children(
				elements.NewText("func").WithTextColor(benchAccent),
				elements.NewText(fmt.Sprintf("renderPaneWidget%d", i)).WithTextColor(benchText),
				elements.NewText("() { // comment describing the row").WithTextColor(benchDim),
			),
		))
	}
	return elements.NewDiv().FlexCol().Size_Full().BgColor(benchBg).Children(rows...)
}

func newCodeWindow(b *testing.B, p platform.Platform) *gpui.Window {
	return benchWindow(b, p, codeFrame)
}

// listFrame renders the virtualized-list screen: 100k rows, only the visible
// ones are built.
func listFrame(w *gpui.Window) gpui.Element {
	list := elements.NewUniformList(100000, func(ix int, w *gpui.Window) gpui.Element {
		rowBg := benchBg
		if ix%2 == 1 {
			rowBg = benchRowAlt
		}
		return elements.NewDiv().Flex().ItemsCenter().Px(benchDef(12)).H(benchLen(28)).BgColor(rowBg).
			Child(elements.NewDiv().W(benchLen(8)).H(benchLen(8)).Rounded_Full().BgColor(benchAccent).Mr(benchLen(8))).
			Child(elements.NewText(fmt.Sprintf("Row %d", ix)).WithTextColor(benchText)).
			Child(elements.NewDiv().FlexGrow(1)).
			Child(elements.NewText(fmt.Sprintf("3x%d = %d", ix, 3*ix)).WithTextColor(benchDim))
	})
	return elements.NewDiv().Size_Full().BgColor(benchBg).Child(list)
}

// BenchmarkFrameCode is a full headless frame (includes the software
// rasterizer and the snapshot the headless backend keeps).
func BenchmarkFrameCode(b *testing.B) {
	w := newCodeWindow(b, headless.New(geometry.SizePixels(900, 620)))
	w.Draw()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.Draw()
	}
}

// BenchmarkFrameCodeCore is the same frame with presentation stubbed out.
func BenchmarkFrameCodeCore(b *testing.B) {
	w := newCodeWindow(b, &noRasterPlatform{headless.New(geometry.SizePixels(900, 620))})
	w.Draw()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.Draw()
	}
}

// BenchmarkFrameList is a full headless frame of the 100k-row virtualized
// list.
func BenchmarkFrameList(b *testing.B) {
	w := benchWindow(b, headless.New(geometry.SizePixels(480, 520)), listFrame)
	w.Draw()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.Draw()
	}
}

// BenchmarkFrameListCore is the virtualized list without presentation.
func BenchmarkFrameListCore(b *testing.B) {
	w := benchWindow(b, &noRasterPlatform{headless.New(geometry.SizePixels(480, 520))}, listFrame)
	w.Draw()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.Draw()
	}
}

// BenchmarkHitTest300 measures pointer hit testing against a frame with 300
// listener hitboxes.
func BenchmarkHitTest300(b *testing.B) {
	renderFn := func(w *gpui.Window) gpui.Element {
		children := make([]gpui.Element, 300)
		for i := range children {
			children[i] = elements.NewDiv().W(benchLen(10)).H(benchLen(10)).BgColor(benchText).
				OnClick(func(gpui.ClickEvent, *gpui.Window) {})
		}
		return elements.NewDiv().Flex().FlexWrap().Size_Full().Children(children...)
	}
	w := benchWindow(b, &noRasterPlatform{headless.New(geometry.SizePixels(900, 700))}, renderFn)
	w.Draw()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = w.HitTest(geometry.PointPixels(float32(i%880)+5, float32(i%680)+5))
	}
}
