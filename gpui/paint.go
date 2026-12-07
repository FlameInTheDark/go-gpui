package gpui

import (
	"fmt"
	"image"
	"math"

	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/render"
	"github.com/FlameInTheDark/go-gpui/style"
	"github.com/FlameInTheDark/go-gpui/text"
)

// snapBoundsPx rounds each edge to device pixels (snap_bounds).
func snapBoundsPx(b geometry.Bounds[geometry.Pixels], scale float32) geometry.Bounds[geometry.Pixels] {
	x0 := geometry.RoundToDevicePixel(b.Origin.X.AsF32(), scale)
	y0 := geometry.RoundToDevicePixel(b.Origin.Y.AsF32(), scale)
	x1 := geometry.RoundToDevicePixel(b.Right().AsF32(), scale)
	y1 := geometry.RoundToDevicePixel(b.Bottom().AsF32(), scale)
	return geometry.Bounds[geometry.Pixels]{
		Origin: geometry.Point[geometry.Pixels]{X: geometry.Px(x0), Y: geometry.Px(y0)},
		Size:   geometry.Size[geometry.Pixels]{Width: geometry.Px(x1 - x0), Height: geometry.Px(y1 - y0)},
	}
}

// PaintQuad paints a quad primitive with device-pixel snapping and opacity
// handling.
func (w *Window) PaintQuad(quadStyle style.Style, bounds geometry.Bounds[geometry.Pixels]) {
	scale := w.ScaleFactor()
	b := snapBoundsPx(bounds, scale)
	if b.Size.Width.AsF32() <= 0 || b.Size.Height.AsF32() <= 0 {
		return
	}
	rem := w.RemSize()

	hasBackground := quadStyle.Background != nil && !quadStyle.Background.IsTransparent()
	hasBorder := quadStyle.IsBorderVisible(rem)
	if !hasBackground && !hasBorder {
		return
	}

	background := quadStyle.Background
	if background == nil {
		background = &gc.Background{}
		background.Tag = gc.BackgroundTagSolid
		background.Solid = gc.Hsla{A: 0}
	}

	borderWidths := geometry.Edges[geometry.ScaledPixels]{
		Top:    geometry.ScaledPx(geometry.RoundStrokeToDevicePixel(quadStyle.BorderWidths.Top.ToPixels(rem).AsF32(), scale) * scale),
		Right:  geometry.ScaledPx(geometry.RoundStrokeToDevicePixel(quadStyle.BorderWidths.Right.ToPixels(rem).AsF32(), scale) * scale),
		Bottom: geometry.ScaledPx(geometry.RoundStrokeToDevicePixel(quadStyle.BorderWidths.Bottom.ToPixels(rem).AsF32(), scale) * scale),
		Left:   geometry.ScaledPx(geometry.RoundStrokeToDevicePixel(quadStyle.BorderWidths.Left.ToPixels(rem).AsF32(), scale) * scale),
	}
	// Clamp the corner radii to half the shorter side (
	// clamp_radii_for_quad_size; rounded-full relies on this).
	cornerRadii := geometry.ScaleCorners(
		geometry.ClampCornerRadii(quadStyle.CornerRadii.ToPixels(rem), b.Size), scale)

	borderColor := gc.Hsla{A: 0}
	if quadStyle.BorderColor != nil {
		borderColor = *quadStyle.BorderColor
		borderColor.A *= w.elementOpacity
	}
	bg := background.Opacity(w.elementOpacity)

	w.nextFrame.scene.InsertQuad(render.Quad{
		Bounds:             geometry.ScaleBounds(b, scale),
		ContentMask:        w.ScaledContentMask(),
		Background:         bg,
		BorderColor:        borderColor,
		CornerRadii:        cornerRadii,
		BorderWidths:       borderWidths,
		BorderStyle:        uint8(quadStyle.BorderStyle),
		BorderDashedLength: quadStyle.BorderDashedLength,
		BorderDashedGap:    quadStyle.BorderDashedGap,
	})
}

// PaintDropShadow paints a drop shadow (paint_shadow).
func (w *Window) PaintDropShadow(sh style.BoxShadow, bounds geometry.Bounds[geometry.Pixels], radii geometry.Corners[geometry.Pixels], scale float32) {
	offset := geometry.Point[geometry.Pixels]{X: geometry.Px(sh.OffsetX), Y: geometry.Px(sh.OffsetY)}
	shapeBounds := bounds
	shapeBounds.Origin.X += offset.X
	shapeBounds.Origin.Y += offset.Y
	shapeBounds = shapeBounds.Dilate(geometry.Px(sh.SpreadRadius))
	cover := shapeBounds.Dilate(geometry.Px(sh.BlurRadius * 3))
	color := sh.Color.Opacity(w.elementOpacity)
	w.nextFrame.scene.InsertShadow(render.Shadow{
		BlurRadius:  geometry.ScaledPx(sh.BlurRadius * scale),
		Bounds:      geometry.ScaleBounds(cover, scale),
		CornerRadii: geometry.ScaleCorners(radii, scale),
		ContentMask: w.ScaledContentMask(),
		Color:       color,
		ShapeBounds: geometry.ScaleBounds(shapeBounds, scale),
		ShapeRadii:  geometry.ScaleCorners(radii, scale),
	})
}

// PaintInsetShadow paints an inner shadow.
func (w *Window) PaintInsetShadow(sh style.BoxShadow, bounds geometry.Bounds[geometry.Pixels], radii geometry.Corners[geometry.Pixels], scale float32) {
	offset := geometry.Point[geometry.Pixels]{X: geometry.Px(sh.OffsetX), Y: geometry.Px(sh.OffsetY)}
	hole := bounds
	hole.Origin.X += offset.X
	hole.Origin.Y += offset.Y
	hole = hole.Dilate(geometry.Px(-sh.SpreadRadius))
	clampedRadii := radii
	if sh.SpreadRadius > 0 {
		clampedRadii = geometry.ClampCornerRadii(radii, bounds.Size)
	}
	w.nextFrame.scene.InsertShadow(render.Shadow{
		BlurRadius:  geometry.ScaledPx(sh.BlurRadius * scale),
		Bounds:      geometry.ScaleBounds(bounds, scale),
		CornerRadii: geometry.ScaleCorners(clampedRadii, scale),
		ContentMask: w.ScaledContentMask(),
		Color:       sh.Color.Opacity(w.elementOpacity),
		ShapeBounds: geometry.ScaleBounds(hole, scale),
		ShapeRadii:  geometry.ScaleCorners(clampedRadii, scale),
		Inset:       true,
	})
}

// PaintStyle paints the box (background, borders, shadows) around a
// continuation (Style.paint ordering).
func (w *Window) PaintStyle(st style.Style, bounds geometry.Bounds[geometry.Pixels], continuation func()) {
	rem := w.RemSize()
	// The implementation clamps the radii once against the quad size and reuses them
	// for shadows and the quad.
	radii := geometry.ClampCornerRadii(st.CornerRadii.ToPixels(rem), bounds.Size)
	currentColor := st.Text.Color
	// Drop shadows, outer ring, background, inset ring, continuation, inset
	// shadows (the border is painted by PaintQuad).
	for _, sh := range st.BoxShadow {
		if !sh.Inset {
			w.PaintDropShadow(sh, bounds, radii, w.ScaleFactor())
		}
	}
	if st.Ring.IsVisible() {
		width := st.Ring.Width
		color := st.Ring.ResolveColor(currentColor)
		ringStyle := style.DefaultStyle()
		ringStyle.Background = nil
		ringStyle.BorderColor = &color
		ringStyle.BorderWidths = geometry.EdgesAbsolute{
			Top: geometry.PixelsLength(width), Right: geometry.PixelsLength(width),
			Bottom: geometry.PixelsLength(width), Left: geometry.PixelsLength(width),
		}
		ringStyle.CornerRadii = geometry.CornersAbsolute{
			TopLeft:     geometry.PixelsLength(radii.TopLeft.Add(width)),
			TopRight:    geometry.PixelsLength(radii.TopRight.Add(width)),
			BottomRight: geometry.PixelsLength(radii.BottomRight.Add(width)),
			BottomLeft:  geometry.PixelsLength(radii.BottomLeft.Add(width)),
		}
		w.PaintQuad(ringStyle, bounds.Dilate(width))
	}
	w.PaintBackdropFilter(bounds, radii, st.BackdropFilter)
	w.PaintQuad(st, bounds)
	if st.InsetRing.IsVisible() {
		w.PaintInsetShadow(style.BoxShadow{
			Color:        st.InsetRing.ResolveColor(currentColor),
			SpreadRadius: st.InsetRing.Width.AsF32(),
			Inset:        true,
		}, bounds, radii, w.ScaleFactor())
	}
	if continuation != nil {
		continuation()
	}
	for _, sh := range st.BoxShadow {
		if sh.Inset {
			w.PaintInsetShadow(sh, bounds, radii, w.ScaleFactor())
		}
	}
	// A content filter blurs the element's own box and children as one group
	// after they paint (with_filter_layer). The CPU path blurs the
	// framebuffer inside these bounds at this point, which is the same image
	// as an isolated group except that samples just outside the bounds come
	// from the backdrop.
	if len(st.Filter) > 0 {
		w.PaintBackdropFilter(bounds, radii, st.Filter)
	}
}

// PaintBackdropFilter records a backdrop blur over bounds (
// paint_backdrop_filter / CSS backdrop-filter). Elements then paint their
// translucent background on top, tinting the blurred content. Filters that
// produce no visible blur are dropped.
func (w *Window) PaintBackdropFilter(bounds geometry.Bounds[geometry.Pixels], radii geometry.Corners[geometry.Pixels], filters []style.Filter) {
	var radius float32
	for _, f := range filters {
		if float32(f.Blur) > radius {
			radius = float32(f.Blur)
		}
	}
	if radius <= 0 {
		return
	}
	scale := w.ScaleFactor()
	if scale <= 0 {
		return
	}
	b := snapBoundsPx(bounds, scale)
	if b.Size.Width.AsF32() <= 0 || b.Size.Height.AsF32() <= 0 {
		return
	}
	w.nextFrame.scene.InsertBackdropFilter(render.BackdropFilter{
		Bounds:      geometry.ScaleBounds(b, scale),
		ContentMask: w.ScaledContentMask(),
		CornerRadii: geometry.ScaleCorners(geometry.ClampCornerRadii(radii, bounds.Size), scale),
		BlurRadius:  geometry.ScaledPx(radius * scale),
	})
}

// PaintUnderline paints an underline primitive.
func (w *Window) PaintUnderline(origin geometry.Point[geometry.Pixels], width, thickness geometry.Pixels, underStyle style.UnderlineStyle) {
	scale := w.ScaleFactor()
	h := thickness
	if underStyle.Wavy {
		h = thickness.MulScalar(3)
	}
	b := geometry.Bounds[geometry.Pixels]{
		Origin: origin,
		Size:   geometry.Size[geometry.Pixels]{Width: width, Height: h},
	}
	w.nextFrame.scene.InsertUnderline(render.Underline{
		Bounds:      geometry.ScaleBounds(snapBoundsPx(b, scale), scale),
		ContentMask: w.ScaledContentMask(),
		Color:       underStyle.Color.Opacity(w.elementOpacity),
		Thickness:   geometry.ScaledPx(thickness.AsF32() * scale),
		Wavy:        underStyle.Wavy,
	})
}

// PaintGlyph paints a single glyph through the atlas (paint_glyph
// with 1/4px x-subpixel quantization).
func (w *Window) PaintGlyph(origin geometry.Point[geometry.Pixels], fontID text.FontID, glyphID uint32, fontSize geometry.Pixels, color gc.Hsla) {
	w.PaintGlyphScaled(origin, fontID, glyphID, fontSize, color, 1)
}

// glyphCacheSize is the per-window glyph tile cache size (power of two for
// mask indexing). Text painting resolves one tile per glyph; the atlas
// map+mutex lookup cost several percent of every text-heavy frame.
const glyphCacheSize = 1024

// glyphCacheEntry is one direct-mapped glyph tile cache slot. Entries are
// validated by the atlas generation: a prune remap or removal bumps it and
// every entry goes stale at once.
type glyphCacheEntry struct {
	gen   uint64
	key   render.AtlasKey
	tile  render.AtlasTile
	valid bool
}

func glyphCacheIndex(k render.AtlasKey) int {
	h := uint64(k.FontID+1) * 0x9E3779B97F4A7C15
	h ^= uint64(k.GlyphID) * 0xC2B2AE3D27D4EB4F
	h ^= uint64(math.Float32bits(k.FontSize)) * 0x165667B19E3779F9
	h ^= uint64(math.Float32bits(k.ScaleFactor)) * 0x85EBCA77C2B2AE63
	h ^= uint64(k.SubpixelX) | uint64(k.SubpixelY)<<8
	h ^= h >> 29
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 32
	return int(h & (glyphCacheSize - 1))
}

func (w *Window) glyphTileLookup(key render.AtlasKey) (render.AtlasTile, bool) {
	e := &w.glyphCache[glyphCacheIndex(key)]
	if e.valid && e.gen == w.atlas.Generation() && e.key == key {
		return e.tile, true
	}
	return render.AtlasTile{}, false
}

func (w *Window) glyphTileStore(key render.AtlasKey, tile render.AtlasTile) {
	e := &w.glyphCache[glyphCacheIndex(key)]
	*e = glyphCacheEntry{gen: w.atlas.Generation(), key: key, tile: tile, valid: true}
}

// PaintGlyphScaled paints a glyph with its horizontal extent multiplied by
// scaleX. It implements the width part of font-stretch/FontWidth: the glyph
// bitmap is stretched horizontally, while advance widths are scaled in the
// shaper. scaleX <= 0 is treated as 1.
func (w *Window) PaintGlyphScaled(origin geometry.Point[geometry.Pixels], fontID text.FontID, glyphID uint32, fontSize geometry.Pixels, color gc.Hsla, scaleX float32) {
	if w.text == nil {
		return
	}
	scale := w.ScaleFactor()
	glyphOriginScaled := geometry.ScalePoint(origin, scale)
	// Quantize x to 1/4 px.
	qx := geometry.RoundHalfTowardZero(glyphOriginScaled.X.AsF32()*4) / 4
	integerOriginX := float32(int(qx))
	subpixelX := qx - integerOriginX
	integerOriginY := float32(int(glyphOriginScaled.Y.AsF32()))

	tileKey := render.AtlasKey{
		Kind:        render.AtlasMonochrome,
		FontID:      int(fontID),
		GlyphID:     glyphID,
		FontSize:    fontSize.AsF32(),
		SubpixelX:   uint8(subpixelX * 4),
		ScaleFactor: scale,
	}
	tile, ok := w.glyphTileLookup(tileKey)
	if !ok {
		face := w.text.Face(fontID)
		if face == nil {
			return
		}
		var err error
		tile, err = w.atlas.GetOrInsert(tileKey, func() (render.TileContent, error) {
			px := fontSize.AsF32() * scale
			gw, gh, bx, by, mask := text.RasterizeGlyph(face, uint16(glyphID), px, subpixelX)
			if gw == 0 || gh == 0 {
				return render.TileContent{Size: geometry.SizeDevice(0, 0)}, nil
			}
			// Bearing is stored on the tile so cache hits keep it
			// (AtlasTile.offset).
			return render.TileContent{
				Size:   geometry.SizeDevice(int32(gw), int32(gh)),
				Pixels: mask,
				Offset: geometry.Point[geometry.DevicePixels]{
					X: geometry.DevicePx(int32(bx)),
					Y: geometry.DevicePx(int32(by)),
				},
			}, nil
		})
		if err != nil || tile.Bounds.Size.Width.AsI32() == 0 {
			return
		}
		w.glyphTileStore(tileKey, tile)
	}
	var bearingX, bearingY float32
	if scaleX <= 0 {
		scaleX = 1
	}
	bearingX = float32(tile.Offset.X.AsI32()) * scaleX
	bearingY = float32(tile.Offset.Y.AsI32())
	_ = integerOriginY
	bounds := geometry.Bounds[geometry.ScaledPixels]{
		Origin: geometry.Point[geometry.ScaledPixels]{
			X: geometry.ScaledPx(integerOriginX + bearingX),
			Y: geometry.ScaledPx(float32(int(glyphOriginScaled.Y.AsF32())) + bearingY),
		},
		Size: geometry.Size[geometry.ScaledPixels]{
			Width:  geometry.ScaledPx(float32(tile.Bounds.Size.Width.AsI32()) * scaleX),
			Height: geometry.ScaledPx(float32(tile.Bounds.Size.Height.AsI32())),
		},
	}
	w.nextFrame.scene.InsertMonoSprite(render.MonochromeSprite{
		Tile:        tile,
		Bounds:      bounds,
		ContentMask: w.ScaledContentMask(),
		Color:       color.Opacity(w.elementOpacity),
	})
}

// PaintImage paints an image with an object fit (paint_image).
// The image is rasterized into the atlas once; the cache key is derived
// from the backing pixel buffer's identity, so repeated frames hit the
// atlas instead of re-copying the pixels every frame.
func (w *Window) PaintImage(bounds geometry.Bounds[geometry.Pixels], cornerRadii geometry.Corners[geometry.Pixels], img image.Image, grayscale bool) {
	scale := w.ScaleFactor()
	b := img.Bounds()
	key := render.AtlasKey{Kind: render.AtlasPolychrome, ImageKey: imageKeyOf(img)}
	tile, err := w.atlas.GetOrInsert(key, func() (render.TileContent, error) {
		px := make([]uint8, b.Dx()*b.Dy()*4)
		i := 0
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, g, bl, a := img.At(x, y).RGBA()
				px[i] = uint8(r >> 8)
				px[i+1] = uint8(g >> 8)
				px[i+2] = uint8(bl >> 8)
				px[i+3] = uint8(a >> 8)
				i += 4
			}
		}
		return render.TileContent{Size: geometry.SizeDevice(int32(b.Dx()), int32(b.Dy())), Pixels: px}, nil
	})
	if err != nil {
		return
	}
	w.nextFrame.scene.InsertPolySprite(render.PolychromeSprite{
		Tile:        tile,
		Grayscale:   grayscale,
		Opacity:     w.elementOpacity,
		Bounds:      geometry.ScaleBounds(bounds, scale),
		ContentMask: w.ScaledContentMask(),
		CornerRadii: geometry.ScaleCorners(cornerRadii, scale),
	})
}

// imageKeyCounter disambiguates images whose backing buffer identity cannot
// be derived (rare: non-standard image.Image implementations).
var imageKeyCounter uint64

// maxHashedImageBytes bounds content hashing. Images up to this size (256 KiB,
// e.g. 256x256 RGBA) are keyed by their pixel content so that a regenerated
// buffer cannot alias an atlas entry through allocator pointer reuse. Larger
// images keep the pointer key (hashing megabytes every frame is too costly).
const maxHashedImageBytes = 1 << 18

// imageKeyOf derives a stable atlas key from an image. Callers that regenerate
// pixel content in place (gradients, color maps) can implement ImageKey to
// supply an explicit content version; otherwise standard library images are
// content-hashed when small enough, falling back to buffer identity.
func imageKeyOf(img image.Image) string {
	if keyed, ok := img.(interface{ ImageKey() string }); ok {
		if key := keyed.ImageKey(); key != "" {
			return "img-key-" + key
		}
	}
	switch v := img.(type) {
	case *image.RGBA:
		return fmtImageKey(v.Pix, v.Stride, v.Bounds())
	case *image.NRGBA:
		return fmtImageKey(v.Pix, v.Stride, v.Bounds())
	case *image.Gray:
		return fmtImageKey(v.Pix, v.Stride, v.Bounds())
	case *image.YCbCr:
		if len(v.Y) == 0 {
			return fmt.Sprintf("img-empty-%dx%d", v.Bounds().Dx(), v.Bounds().Dy())
		}
		return fmt.Sprintf("img-%p-%d-%dx%d", &v.Y[0], len(v.Y), v.Bounds().Dx(), v.Bounds().Dy())
	case *image.Uniform:
		r, _, _, _ := v.At(0, 0).RGBA()
		return fmt.Sprintf("img-uniform-%08x-%dx%d", uint32(r>>16)&0xffffff, v.Bounds().Dx(), v.Bounds().Dy())
	}
	// Unknown implementation: one key per object (address-stable while
	// the element holds a reference).
	imageKeyCounter++
	return fmt.Sprintf("img-object-%d", imageKeyCounter)
}

func fmtImageKey(pix []uint8, stride int, b image.Rectangle) string {
	if len(pix) == 0 {
		return fmt.Sprintf("img-empty-%dx%d", b.Dx(), b.Dy())
	}
	dw, dh := b.Dx(), b.Dy()
	if len(pix) <= maxHashedImageBytes {
		return fmt.Sprintf("img-h-%016x-%dx%d-%d", hashPixels(pix), dw, dh, stride)
	}
	return fmt.Sprintf("img-%p-%d-%dx%d", &pix[0], len(pix), dw, dh)
}

// hashPixels is FNV-1a over the backing bytes. A hand-rolled loop avoids
// hash.Hash allocations on the per-frame paint path.
func hashPixels(pix []uint8) uint64 {
	const offset = 14695981039346656037
	const prime = 1099511628211
	h := uint64(offset)
	for _, c := range pix {
		h ^= uint64(c)
		h *= prime
	}
	return h
}

func fmtUint(v uint64) string {
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

// PaintPath paints a filled path given in logical pixels. The curves are
// scaled to device pixels here so they land in the same space as the
// scaled Bounds and content mask (the rasterizer treats all three
// uniformly - see render.ScalePath).
func (w *Window) PaintPath(builder *render.PathBuilder, bounds geometry.Bounds[geometry.Pixels], color gc.Hsla) {
	path, ok := builder.Build()
	if !ok {
		return
	}
	w.PaintScaledPath(render.ScalePath(path, w.ScaleFactor()), bounds, color)
}

// PaintScaledPath paints a path whose curve coordinates are already in device
// pixels (the form cached by callers that build a path once and reuse it
// across frames, e.g. SVG icons). The path is treated as immutable and may be
// shared; renderers never write through it.
func (w *Window) PaintScaledPath(path *render.Path, bounds geometry.Bounds[geometry.Pixels], color gc.Hsla) {
	if path == nil || len(path.Curves) == 0 {
		return
	}
	w.nextFrame.scene.InsertPath(render.PaintedPath{
		Path:        path,
		Bounds:      geometry.ScaleBounds(bounds, w.ScaleFactor()),
		ContentMask: w.ScaledContentMask(),
		Color:       gc.SolidBackground(color.Opacity(w.elementOpacity)),
	})
}

// PaintScaledPathTransformed paints a device-pixel path after applying a
// device-pixel affine transform (SVG scale/translate/rotate). The path is
// transformed into a fresh path; callers that need to repaint the same
// transform across frames should cache the result.
func (w *Window) PaintScaledPathTransformed(path *render.Path, bounds geometry.Bounds[geometry.Pixels], color gc.Hsla, matrix geometry.TransformationMatrix) {
	if path == nil || len(path.Curves) == 0 {
		return
	}
	transformed := render.TransformPath(path, matrix)
	if transformed == nil || len(transformed.Curves) == 0 {
		return
	}
	scaled := geometry.ScaleBounds(bounds, w.ScaleFactor())
	scaled = matrix.TransformBounds(scaled)
	w.nextFrame.scene.InsertPath(render.PaintedPath{
		Path:        transformed,
		Bounds:      scaled,
		ContentMask: w.ScaledContentMask(),
		Color:       gc.SolidBackground(color.Opacity(w.elementOpacity)),
	})
}
