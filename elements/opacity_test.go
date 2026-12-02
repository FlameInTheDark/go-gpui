package elements

import (
	"image"
	"image/color"
	"testing"

	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/gpui"
	"github.com/FlameInTheDark/go-gpui/style"
)

// TestDivOpacityBlendsContent locks in Style.Opacity being applied to the
// element and its descendants at paint time (
// via PushElementOpacity).
func TestDivOpacityBlendsContent(t *testing.T) {
	white := gc.RGB(0xffffff).Hsla()
	red := gc.RGB(0xff0000).Hsla()
	_, hw, _ := openImageWindow(t, 40, 40, func(w *gpui.Window) gpui.Element {
		child := NewDiv().W(pxLen(40)).H(pxLen(40))
		child.StyleRef().SetOpacity(0.5).BgColor(red)
		return NewDiv().W(pxLen(40)).H(pxLen(40)).BgColor(white).Child(child)
	})
	got := pixelAt(t, hw, 20, 20)
	assertPixel(t, "half-opacity red over white", got, color.RGBA{R: 255, G: 128, B: 128, A: 255})
}

// TestImageOpacityBlendsContent checks style opacity on a leaf image element.
func TestImageOpacityBlendsContent(t *testing.T) {
	white := gc.RGB(0xffffff).Hsla()
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			src.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	img := NewImage(src).Fit(ImageFitFill).Width(pxLen(40)).Height(pxLen(40))
	img.StyleRef().SetOpacity(0.5)
	_, hw, _ := openImageWindow(t, 40, 40, func(w *gpui.Window) gpui.Element {
		return NewDiv().W(pxLen(40)).H(pxLen(40)).BgColor(white).Child(img)
	})
	assertPixel(t, "half-opacity image over white", pixelAt(t, hw, 20, 20), color.RGBA{R: 255, G: 128, B: 128, A: 255})
}

// TestBackdropFilterBlursContentBehind checks that Style.BackdropFilter blurs
// the content already painted behind the element before its translucent
// background is composited on top (paint_backdrop_filter).
func TestBackdropFilterBlursContentBehind(t *testing.T) {
	red := gc.RGB(0xff0000).Hsla()
	blue := gc.RGB(0x0000ff).Hsla()
	frost := func(blur bool) gpui.Element {
		overlay := NewDiv().Absolute().Top(pxLen(0)).Left(pxLen(30)).
			W(pxLen(20)).H(pxLen(40)).
			BgColor(gc.RGB(0xffffff).Hsla().Opacity(0.5))
		if blur {
			overlay.StyleRef().BackdropBlur(geometry.Px(10))
		}
		return NewDiv().W(pxLen(80)).H(pxLen(40)).Flex().FlexRow().Children(
			NewDiv().W(pxLen(40)).H(pxLen(40)).BgColor(red),
			NewDiv().W(pxLen(40)).H(pxLen(40)).BgColor(blue),
			overlay,
		)
	}
	_, hw, _ := openImageWindow(t, 80, 40, func(w *gpui.Window) gpui.Element { return frost(true) })
	got := pixelAt(t, hw, 35, 20)
	// Left of the boundary the pixel used to be a red/white blend; the blur
	// pulls blue into it, so red drops and blue rises.
	if got.B <= 140 {
		t.Fatalf("backdrop blur did not mix the blue side in: %+v", got)
	}
	if got.R < got.B {
		t.Fatalf("backdrop blur over-blurred: %+v", got)
	}
	// Outside the filter bounds nothing changes.
	outside := pixelAt(t, hw, 20, 20)
	assertPixel(t, "outside backdrop filter", outside, color.RGBA{R: 255, A: 255})

	// Without the filter the same pixel is a plain half-white red.
	_, plainHW, _ := openImageWindow(t, 80, 40, func(w *gpui.Window) gpui.Element { return frost(false) })
	plain := pixelAt(t, plainHW, 35, 20)
	if plain.B >= 140 {
		t.Fatalf("baseline without backdrop filter already mixed: %+v", plain)
	}
}

// TestContentFilterBlursElement checks that Style.Filter blurs the element's
// own background and children after they paint (with_filter_layer).
func TestContentFilterBlursElement(t *testing.T) {
	red := gc.RGB(0xff0000).Hsla()
	white := gc.RGB(0xffffff).Hsla()
	build := func(blur bool) gpui.Element {
		outer := NewDiv().W(pxLen(40)).H(pxLen(40)).BgColor(white)
		if blur {
			outer.StyleRef().FilterBlur(geometry.Px(10))
		}
		child := NewDiv().Absolute().Top(pxLen(10)).Left(pxLen(10)).W(pxLen(20)).H(pxLen(20)).BgColor(red)
		return outer.Child(child)
	}
	_, hw, _ := openImageWindow(t, 40, 40, func(w *gpui.Window) gpui.Element { return build(true) })
	got := pixelAt(t, hw, 7, 20)
	if got.R <= got.G+8 {
		t.Fatalf("content filter did not bleed the red child outwards: %+v", got)
	}
	_, plainHW, _ := openImageWindow(t, 40, 40, func(w *gpui.Window) gpui.Element { return build(false) })
	assertPixel(t, "outside unfiltered child", pixelAt(t, plainHW, 7, 20), color.RGBA{R: 255, G: 255, B: 255, A: 255})
}

func TestResolveTransitionOpacity(t *testing.T) {
	o := float32(0.25)
	st := &style.Style{Opacity: &o}
	got := resolveTransColors(st, style.TransitionOpacity)
	if !got.opacityOn || got.opacity != 0.25 {
		t.Fatalf("opacity channel = %+v", got)
	}
	if other := resolveTransColors(st, style.TransitionColor); other.opacityOn {
		t.Fatal("opacity channel enabled without its transition property")
	}
}
