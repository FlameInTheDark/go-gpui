package elements

import (
	"errors"
	"image"
	"image/color"
	"testing"
	"time"

	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/gpui"
)

func TestImgExtensions(t *testing.T) {
	want := map[string]bool{"png": true, "jpg": true, "jpeg": true, "gif": true}
	got := NewImg(nil).Extensions()
	if len(got) != len(want) {
		t.Fatalf("extensions = %v", got)
	}
	for _, ext := range got {
		if !want[ext] {
			t.Fatalf("unexpected extension %q in %v", ext, got)
		}
	}
	if len(ImgExtensions) != len(got) {
		t.Fatal("ImgExtensions and Extensions disagree")
	}
}

// TestImgFallbackView checks that a failing custom source renders the
// fallback view in place of the image (with_fallback).
func TestImgFallbackView(t *testing.T) {
	green := gc.RGB(0x00ff00).Hsla()
	img := NewImg(nil).
		SourceLoader(func() (image.Image, error) { return nil, errors.New("boom") }).
		WithFallback(func() gpui.Element {
			return NewDiv().W(pxLen(40)).H(pxLen(40)).BgColor(green)
		}).
		W(pxLen(40)).
		H(pxLen(40))
	_, hw, _ := openImageWindow(t, 40, 40, func(w *gpui.Window) gpui.Element { return img })
	if img.IsLoading() {
		// IsLoading stays true only while the load is pending; a failure is
		// finished loading.
		t.Fatal("failed load should not report loading")
	}
	assertPixel(t, "fallback view", pixelAt(t, hw, 20, 20), color.RGBA{G: 255, A: 255})
}

// TestImgLoadingViewShownAfterDelay checks that a pending custom source
// renders the loading view once ImgLoadingDelay has elapsed.
func TestImgLoadingViewShownAfterDelay(t *testing.T) {
	blue := gc.RGB(0x0000ff).Hsla()
	img := NewImg(nil).
		SourceLoader(func() (image.Image, error) { return nil, nil }).
		WithLoading(func() gpui.Element {
			return NewDiv().W(pxLen(40)).H(pxLen(40)).BgColor(blue)
		}).
		W(pxLen(40)).
		H(pxLen(40))
	// Pretend the load has already been pending for a second.
	img.firstSeen = time.Now().Add(-time.Second)
	_, hw, _ := openImageWindow(t, 40, 40, func(w *gpui.Window) gpui.Element { return img })
	if !img.IsLoading() {
		t.Fatal("pending custom source should report loading")
	}
	assertPixel(t, "loading view", pixelAt(t, hw, 20, 20), color.RGBA{B: 255, A: 255})
}

// TestImgLoadingDelaySuppressesEarlyView checks that nothing (not the loading
// view) is drawn during the first ImgLoadingDelay of a pending load.
func TestImgLoadingDelaySuppressesEarlyView(t *testing.T) {
	blue := gc.RGB(0x0000ff).Hsla()
	img := NewImg(nil).
		SourceLoader(func() (image.Image, error) { return nil, nil }).
		WithLoading(func() gpui.Element {
			return NewDiv().W(pxLen(40)).H(pxLen(40)).BgColor(blue)
		}).
		W(pxLen(40)).
		H(pxLen(40))
	_, hw, _ := openImageWindow(t, 40, 40, func(w *gpui.Window) gpui.Element { return img })
	if got := pixelAt(t, hw, 20, 20); got.A != 0 || got.B != 0 {
		t.Fatalf("early loading view should not paint: %v", got)
	}
}

// TestImgCustomSourcePaints checks the success path of a custom source.
func TestImgCustomSourcePaints(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			src.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	img := NewImg(nil).
		SourceLoader(func() (image.Image, error) { return src, nil }).
		W(pxLen(40)).
		H(pxLen(40))
	_, hw, _ := openImageWindow(t, 40, 40, func(w *gpui.Window) gpui.Element { return img })
	if img.IsLoading() {
		t.Fatal("resolved custom source should not report loading")
	}
	assertPixel(t, "custom source", pixelAt(t, hw, 20, 20), color.RGBA{R: 255, A: 255})
}
