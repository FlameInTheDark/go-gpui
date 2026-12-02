package elements

import (
	"image"
	"image/color"
	"testing"

	"github.com/FlameInTheDark/go-gpui/app"
	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/gpui"
	"github.com/FlameInTheDark/go-gpui/platform"
	"github.com/FlameInTheDark/go-gpui/platform/headless"
	"github.com/FlameInTheDark/go-gpui/render"
)

// openImageWindow opens a headless window of the given logical size and
// renders the element built by build (re-invoked every frame, like a view
// render). It returns the gpui window, the headless window for pixel
// assertions and the headless platform for scene assertions.
func openImageWindow(t *testing.T, width, height float32, build func(w *gpui.Window) gpui.Element) (*gpui.Window, *headless.Window, *headless.Platform) {
	t.Helper()
	hp := headless.New(geometry.SizePixels(width, height))
	appl := gpui.NewApplication(hp)
	handle, err := gpui.OpenWindow[struct{}](appl, platform.WindowOptions{}, func(w *gpui.Window, cx *app.Context[struct{}]) struct{} {
		return struct{}{}
	})
	if err != nil {
		t.Fatalf("open window: %v", err)
	}
	handle.Window.SetRootView(handle.View.ID(), func(w *gpui.Window, cx *app.App) gpui.Element {
		return build(w)
	})
	handle.Window.Draw()
	return handle.Window, hp.LastWindow(), hp
}

// pixelAt reads the RGBA8 pixel at (x, y) of the last headless frame.
func pixelAt(t *testing.T, hw *headless.Window, x, y int) color.RGBA {
	t.Helper()
	img := hw.Image()
	if img == nil {
		t.Fatal("no rendered frame")
	}
	if x < 0 || y < 0 || x >= img.Width || y >= img.Height {
		t.Fatalf("sample (%d,%d) outside %dx%d frame", x, y, img.Width, img.Height)
	}
	i := (y*img.Width + x) * 4
	return color.RGBA{R: img.Pixels[i], G: img.Pixels[i+1], B: img.Pixels[i+2], A: img.Pixels[i+3]}
}

func assertPixel(t *testing.T, name string, got, want color.RGBA) {
	t.Helper()
	const tol = 2
	if d := int(got.R) - int(want.R); d < -tol || d > tol {
		t.Fatalf("%s: r = %d, want %d (%v)", name, got.R, want.R, got)
	}
	if d := int(got.G) - int(want.G); d < -tol || d > tol {
		t.Fatalf("%s: g = %d, want %d (%v)", name, got.G, want.G, got)
	}
	if d := int(got.B) - int(want.B); d < -tol || d > tol {
		t.Fatalf("%s: b = %d, want %d (%v)", name, got.B, want.B, got)
	}
	if d := int(got.A) - int(want.A); d < -tol || d > tol {
		t.Fatalf("%s: a = %d, want %d (%v)", name, got.A, want.A, got)
	}
}

// twoByOne builds a 2x1 image: left half red, right half blue.
func twoByOne() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	img.SetRGBA(1, 0, color.RGBA{B: 255, A: 255})
	return img
}

// TestImageFillPaintsSourcePixels stretches a 2x1 red/blue image over a
// 20x10 element: the left half paints red, the right half blue. Samples sit
// at the source texel centers so the rasterizer's bilinear filtering does
// not blend the two.
func TestImageFillPaintsSourcePixels(t *testing.T) {
	_, hw, _ := openImageWindow(t, 60, 40, func(w *gpui.Window) gpui.Element {
		return NewDiv().Flex().Child(
			NewImage(twoByOne()).
				Fit(ImageFitFill).
				Width(pxLen(20)).
				Height(pxLen(10)))
	})
	assertPixel(t, "fill left", pixelAt(t, hw, 2, 5), color.RGBA{R: 255, A: 255})
	assertPixel(t, "fill right", pixelAt(t, hw, 17, 5), color.RGBA{B: 255, A: 255})
}

// TestImageContainLetterboxes a 2x1 image inside a 40x10 element: the image
// scales to 20x10 centered at x=10..30, and the leftover bands stay
// transparent (nothing paints there).
func TestImageContainLetterboxes(t *testing.T) {
	_, hw, _ := openImageWindow(t, 60, 40, func(w *gpui.Window) gpui.Element {
		return NewDiv().Flex().Child(
			NewImage(twoByOne()).
				Fit(ImageFitContain).
				Width(pxLen(40)).
				Height(pxLen(10)))
	})
	assertPixel(t, "letterbox left", pixelAt(t, hw, 5, 5), color.RGBA{})
	assertPixel(t, "letterbox right", pixelAt(t, hw, 35, 5), color.RGBA{})
	assertPixel(t, "contain left", pixelAt(t, hw, 12, 5), color.RGBA{R: 255, A: 255})
	assertPixel(t, "contain right", pixelAt(t, hw, 28, 5), color.RGBA{B: 255, A: 255})
}

// TestImageCoverCropsCenter a 4x1 image into a square 10x10 element: the
// scale is dominated by the height, so a centered 1px-wide source column
// (texel 2, blue) fills the whole element.
func TestImageCoverCropsCenter(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 1))
	src.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	src.SetRGBA(1, 0, color.RGBA{G: 255, A: 255})
	src.SetRGBA(2, 0, color.RGBA{B: 255, A: 255})
	src.SetRGBA(3, 0, color.RGBA{R: 255, G: 255, A: 255})
	_, hw, _ := openImageWindow(t, 60, 40, func(w *gpui.Window) gpui.Element {
		return NewDiv().Flex().Child(
			NewImage(src).
				Fit(ImageFitCover).
				Width(pxLen(10)).
				Height(pxLen(10)))
	})
	assertPixel(t, "cover center", pixelAt(t, hw, 5, 5), color.RGBA{B: 255, A: 255})
}

// TestImageNilRendersNothing: a nil source must not panic and must not
// emit any sprite (and, with no other styling, no quad either).
func TestImageNilRendersNothing(t *testing.T) {
	_, hw, hp := openImageWindow(t, 60, 40, func(w *gpui.Window) gpui.Element {
		return NewDiv().Flex().Child(
			NewImage(nil).
				Fit(ImageFitFill).
				Width(pxLen(20)).
				Height(pxLen(10)))
	})
	assertPixel(t, "nil image", pixelAt(t, hw, 5, 5), color.RGBA{})
	scene := hp.LastScene()
	if scene == nil {
		t.Fatal("no scene")
	}
	if len(scene.PolySprites) != 0 {
		t.Fatalf("poly sprites = %d, want 0", len(scene.PolySprites))
	}
	if len(scene.Quads) != 0 {
		t.Fatalf("quads = %d, want 0", len(scene.Quads))
	}
}

// TestImageGrayscaleRendersDesaturated: with Grayscale(true) the rasterizer
// converts the sprite to luminance, so red and blue become two distinct
// grays (r = g = b).
func TestImageGrayscaleRendersDesaturated(t *testing.T) {
	_, hw, _ := openImageWindow(t, 60, 40, func(w *gpui.Window) gpui.Element {
		return NewDiv().Flex().Child(
			NewImage(twoByOne()).
				Fit(ImageFitFill).
				Grayscale(true).
				Width(pxLen(20)).
				Height(pxLen(10)))
	})
	left := pixelAt(t, hw, 2, 5)
	right := pixelAt(t, hw, 17, 5)
	if left.R != left.G || left.G != left.B {
		t.Fatalf("grayscale left not gray: %v", left)
	}
	if right.R != right.G || right.G != right.B {
		t.Fatalf("grayscale right not gray: %v", right)
	}
	if left.A != 255 || right.A != 255 {
		t.Fatalf("grayscale alpha = %d / %d, want 255", left.A, right.A)
	}
	if left.R <= right.R {
		t.Fatalf("red luminance %d should exceed blue luminance %d", left.R, right.R)
	}
}

// TestImageCornerRadiiClip: corner radii read from the style refinement
// clip the sprite like a rounded quad.
func TestImageCornerRadiiClip(t *testing.T) {
	_, hw, _ := openImageWindow(t, 60, 40, func(w *gpui.Window) gpui.Element {
		img := NewImage(twoByOne()).Fit(ImageFitFill).Width(pxLen(20)).Height(pxLen(10))
		img.StyleRef().Rounded(geometry.PixelsLength(geometry.Px(5)))
		return NewDiv().Flex().Child(img)
	})
	corner := pixelAt(t, hw, 0, 0)
	if corner.A != 0 {
		t.Fatalf("rounded corner pixel = %v, want fully transparent", corner)
	}
	// Sample deep inside the left half (the exact midpoint x=10 sits on the
	// red/blue texel boundary of the stretched 2x1 source and legitimately
	// blends): x=4 is unambiguously left-half red under the rounded clip.
	inside := pixelAt(t, hw, 4, 5)
	assertPixel(t, "inside below radius", inside, color.RGBA{R: 255, A: 255})
}

var _ = render.RenderImage{}
