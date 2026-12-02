package elements

import (
	"image"

	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/gpui"
	"github.com/FlameInTheDark/go-gpui/style"
)

// ImageFit selects how the source image maps onto the element bounds
// (ObjectFit).
type ImageFit int

const (
	// ImageFitFill stretches the image to the element bounds, ignoring the
	// aspect ratio.
	ImageFitFill ImageFit = iota
	// ImageFitContain scales the image as large as possible while fully
	// inside the bounds, preserving the aspect ratio. The leftover bands
	// show whatever is behind the element.
	ImageFitContain
	// ImageFitCover scales the image so it completely covers the bounds,
	// preserving the aspect ratio, and crops the overflow centered.
	ImageFitCover
)

// subImager is implemented by the stdlib rectangle-backed image types.
type subImager interface {
	SubImage(r image.Rectangle) image.Image
}

// Image is a leaf element that paints a raster image into its laid-out
// bounds. Like [Svg] it registers a layout node from its
// style refinement: size it with Width/Height/StyleRef (or let a sized
// parent stretch it), and set corner radii through the style — they clip
// the sprite at paint time. The fit math computes the painted rect (and,
// for [ImageFitCover], the centered source crop) here; the actual resampling
// happens in the rasterizer, which uploads the image
// tile and lets the GPU scale it.
type Image struct {
	st        *style.StyleRefinement
	src       image.Image
	fit       ImageFit
	grayscale bool
}

// NewImage creates an image element showing img. A nil image renders
// nothing.
func NewImage(img image.Image) *Image {
	return &Image{st: style.NewStyleRefinement(), src: img}
}

// Fit selects the scaling mode (default ImageFitFill).
func (i *Image) Fit(mode ImageFit) *Image {
	i.fit = mode
	return i
}

// Grayscale renders the image desaturated (img grayscale flag; the
// conversion happens at raster time).
func (i *Image) Grayscale(v bool) *Image {
	i.grayscale = v
	return i
}

// Width sets the element width.
func (i *Image) Width(l geometry.Length) *Image {
	i.st.W(l)
	return i
}

// Height sets the element height.
func (i *Image) Height(l geometry.Length) *Image {
	i.st.H(l)
	return i
}

// StyleRef returns the refinement.
func (i *Image) StyleRef() *style.StyleRefinement { return i.st }

// ElementID implements Element.
func (i *Image) ElementID() gpui.ElementId { return gpui.ElementId{} }

// RequestLayout implements Element: registers a layout node from the
// refinement (the same delegation Svg uses; the window walk then assigns
// this element its node and prepaint bounds).
func (i *Image) RequestLayout(w *gpui.Window) {
	st := style.DefaultStyle()
	st.Refine(i.st)
	w.RequestLayout(st, nil)
}

// Prepaint implements Element (bounds come from the window walk).
func (i *Image) Prepaint(w *gpui.Window, bounds geometry.Bounds[geometry.Pixels]) {}

// Paint implements Element.
func (i *Image) Paint(w *gpui.Window) {
	bounds := w.ElementBounds(i)
	bw := bounds.Size.Width.AsF32()
	bh := bounds.Size.Height.AsF32()
	if i.src == nil || bw <= 0 || bh <= 0 {
		return
	}
	srcRect := i.src.Bounds()
	iw, ih := float32(srcRect.Dx()), float32(srcRect.Dy())
	if iw <= 0 || ih <= 0 {
		return
	}

	st := style.DefaultStyle()
	st.Refine(i.st)
	radii := geometry.ClampCornerRadii(st.CornerRadii.ToPixels(w.RemSize()), bounds.Size)

	target := bounds
	src := i.src
	switch i.fit {
	case ImageFitContain:
		// Largest aspect-preserving rect inside the bounds, centered.
		s := minf(bw/iw, bh/ih)
		dw, dh := clampMin1(iw*s), clampMin1(ih*s)
		if dw > bw {
			dw = bw
		}
		if dh > bh {
			dh = bh
		}
		target = geometry.Bounds[geometry.Pixels]{
			Origin: geometry.Point[geometry.Pixels]{
				X: bounds.Origin.X + geometry.Px((bw-dw)/2),
				Y: bounds.Origin.Y + geometry.Px((bh-dh)/2),
			},
			Size: geometry.Size[geometry.Pixels]{Width: geometry.Px(dw), Height: geometry.Px(dh)},
		}
	case ImageFitCover:
		// Centered source crop whose aspect matches the bounds; the full
		// bounds stay the target.
		s := maxf(bw/iw, bh/ih)
		sw, sh := bw/s, bh/s
		if sw > iw {
			sw = iw
		}
		if sh > ih {
			sh = ih
		}
		sw, sh = clampMin1(sw), clampMin1(sh)
		sx := (iw - sw) / 2
		sy := (ih - sh) / 2
		crop := image.Rect(
			srcRect.Min.X+roundHalfUp(sx), srcRect.Min.Y+roundHalfUp(sy),
			srcRect.Min.X+roundHalfUp(sx+sw), srcRect.Min.Y+roundHalfUp(sy+sh))
		crop = crop.Intersect(srcRect)
		if crop.Empty() {
			return
		}
		if sub, ok := i.src.(subImager); ok {
			src = sub.SubImage(crop)
		} else {
			src = croppedCopy(i.src, crop)
		}
	default: // ImageFitFill
	}
	restore := opacityRestore(w, i.st)
	w.PaintImage(target, radii, src, i.grayscale)
	restore()
}

// croppedCopy copies a source sub-rectangle into a fresh RGBA for image
// types without SubImage (rare: non-rectangle-backed implementations).
func croppedCopy(src image.Image, r image.Rectangle) image.Image {
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := 0; y < r.Dy(); y++ {
		for x := 0; x < r.Dx(); x++ {
			out.Set(x, y, src.At(r.Min.X+x, r.Min.Y+y))
		}
	}
	return out
}

func roundHalfUp(v float32) int { return int(v + 0.5) }

func clampMin1(v float32) float32 {
	if v < 1 {
		return 1
	}
	return v
}
