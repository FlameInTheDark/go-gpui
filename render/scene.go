// Package render implements go-gpui's scene primitives, sprite atlas, path
// and gradient support, and a pure-Go software rasterizer. A Scene collects
// primitives for presentation by a platform backend. Most applications use
// the window and elements packages rather than creating scenes directly;
// this package is useful for custom renderers and backend implementations.
package render

import (
	"sort"

	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/geometry"
)

// ContentMask is the clip rectangle every primitive intersects with.
type ContentMask struct {
	Bounds geometry.Bounds[geometry.ScaledPixels]
}

// FullContentMask covers everything.
func FullContentMask() ContentMask {
	return ContentMask{Bounds: geometry.Bounds[geometry.ScaledPixels]{
		Origin: geometry.Point[geometry.ScaledPixels]{X: 0, Y: 0},
		Size:   geometry.Size[geometry.ScaledPixels]{Width: geometry.ScaledPx(1e9), Height: geometry.ScaledPx(1e9)},
	}}
}

// Quad is a filled, optionally rounded and bordered rectangle.
type Quad struct {
	Order        uint32
	Bounds       geometry.Bounds[geometry.ScaledPixels]
	ContentMask  ContentMask
	Background   gc.Background
	BorderColor  gc.Hsla
	CornerRadii  geometry.Corners[geometry.ScaledPixels]
	BorderWidths geometry.Edges[geometry.ScaledPixels]
	BorderStyle  uint8 // 0 solid, 1 dashed
	// BorderDashedLength and BorderDashedGap are the dash length and gap as
	// multiples of the border width (Quad.border_dashed_length /
	// border_dashed_gap; defaults 2 and 1 when zero).
	BorderDashedLength float32
	BorderDashedGap    float32
}

// Shadow is a (possibly blurred, possibly inset) rounded-rect shadow.
type Shadow struct {
	Order       uint32
	BlurRadius  geometry.ScaledPixels
	Bounds      geometry.Bounds[geometry.ScaledPixels] // painted extent
	CornerRadii geometry.Corners[geometry.ScaledPixels]
	ContentMask ContentMask
	Color       gc.Hsla
	ShapeBounds geometry.Bounds[geometry.ScaledPixels]
	ShapeRadii  geometry.Corners[geometry.ScaledPixels]
	Inset       bool
}

// BackdropFilter blurs the content already painted behind Bounds and
// composites the result back inside the rounded rectangle (CSS
// backdrop-filter). Filters with no visible
// blur are not recorded at all.
type BackdropFilter struct {
	Order           uint32
	Bounds          geometry.Bounds[geometry.ScaledPixels]
	ContentMask     ContentMask
	CornerRadii     geometry.Corners[geometry.ScaledPixels]
	CornerSmoothing float32
	BlurRadius      geometry.ScaledPixels
}

// Underline is a straight or wavy text decoration.
type Underline struct {
	Order       uint32
	Bounds      geometry.Bounds[geometry.ScaledPixels]
	ContentMask ContentMask
	Color       gc.Hsla
	Thickness   geometry.ScaledPixels
	Wavy        bool
}

// AtlasTile identifies a tile in the sprite atlas. Offset is the content
// offset (glyph bearing) in device pixels, stored so cache hits keep it
// (AtlasTile.offset).
type AtlasTile struct {
	TextureIndex uint32
	TileID       uint32
	Bounds       geometry.Bounds[geometry.DevicePixels]
	Offset       geometry.Point[geometry.DevicePixels]
}

// MonochromeSprite is an alpha-mask sprite tinted with a color (glyphs,
// SVG masks).
type MonochromeSprite struct {
	Order       uint32
	Tile        AtlasTile
	Bounds      geometry.Bounds[geometry.ScaledPixels]
	ContentMask ContentMask
	Color       gc.Hsla
	Transform   geometry.TransformationMatrix
}

// SubpixelSprite is an RGB-coverage sprite (ClearType). The software
// renderer falls back to using its average as coverage.
type SubpixelSprite struct {
	Order       uint32
	Tile        AtlasTile
	Bounds      geometry.Bounds[geometry.ScaledPixels]
	ContentMask ContentMask
	Color       gc.Hsla
}

// PolychromeSprite is an RGBA sprite (images, emoji).
type PolychromeSprite struct {
	Order       uint32
	Tile        AtlasTile
	Grayscale   bool
	Opacity     float32
	Bounds      geometry.Bounds[geometry.ScaledPixels]
	ContentMask ContentMask
	CornerRadii geometry.Corners[geometry.ScaledPixels]
}

// Path is a filled path built from xy-monotone quadratic curves.
type Path struct {
	Curves  []PathCurve
	EvenOdd bool
}

// PathCurve is one monotone quadratic segment. Points are in scaled
// (device) pixels for rasterization.
type PathCurve struct {
	// P0, P1 are endpoints with P0.y <= P1.y.
	P0, P1 geometry.Point[float32]
	// A, B are quadratic coefficients: point(t) = a*t*t + b*t + p0.
	A, B geometry.Point[float32]
	// Sign is -1 if the curve was flipped to make it downward.
	Sign float32
}

// PaintedPath is a Path prepared for painting with a fill.
type PaintedPath struct {
	Order       uint32
	Bounds      geometry.Bounds[geometry.ScaledPixels]
	ContentMask ContentMask
	Path        *Path
	Color       gc.Background
}

// primitiveKind orders batches: Shadow < BackdropFilter < Quad < Path <
// Underline < MonochromeSprite < SubpixelSprite < PolychromeSprite.
type primitiveKind uint8

const (
	kindShadow   primitiveKind = 0
	kindBackdrop primitiveKind = 1
	kindQuad     primitiveKind = 2
	kindPath     primitiveKind = 3
	kindUnder    primitiveKind = 4
	kindMono     primitiveKind = 5
	kindSub      primitiveKind = 6
	kindPoly     primitiveKind = 7
)

// Scene accumulates primitives for one frame. Insert order is z-order;
// layers hoist their contents above earlier siblings.
type Scene struct {
	// Shadows, BackdropFilters, Quads, etc. are the primitive lists, sorted by
	// (order, kind) after Finish.
	Shadows         []Shadow
	BackdropFilters []BackdropFilter
	Quads           []Quad
	Paths           []PaintedPath
	Underlines      []Underline
	MonoSprites     []MonochromeSprite
	SubpixelSprites []SubpixelSprite
	PolySprites     []PolychromeSprite

	nextOrder   uint32
	layerStack  []*layerState
	layerStarts []int // primitive counts at PushLayer

	// sortedScratch backs SortedIndices (reused across frames).
	sortedScratch []orderIndex
}

type layerState struct {
	order uint32
}

type orderIndex struct {
	order uint32
	kind  primitiveKind
	index int
}

// PushLayer opens a paint layer: everything painted until the matching
// PopLayer draws above primitives painted before the layer opened.
func (s *Scene) PushLayer() {
	s.layerStack = append(s.layerStack, &layerState{})
}

// PopLayer closes the innermost layer.
func (s *Scene) PopLayer() {
	if len(s.layerStack) == 0 {
		return
	}
	s.layerStack = s.layerStack[:len(s.layerStack)-1]
}

// InsertShadow adds a shadow primitive.
func (s *Scene) InsertShadow(sh Shadow) { sh.Order = s.takeOrder(); s.Shadows = append(s.Shadows, sh) }

// InsertBackdropFilter adds a backdrop blur primitive.
func (s *Scene) InsertBackdropFilter(f BackdropFilter) {
	f.Order = s.takeOrder()
	s.BackdropFilters = append(s.BackdropFilters, f)
}

// InsertQuad adds a quad primitive.
func (s *Scene) InsertQuad(q Quad) { q.Order = s.takeOrder(); s.Quads = append(s.Quads, q) }

// InsertPath adds a filled path.
func (s *Scene) InsertPath(p PaintedPath) { p.Order = s.takeOrder(); s.Paths = append(s.Paths, p) }

// InsertUnderline adds an underline.
func (s *Scene) InsertUnderline(u Underline) {
	u.Order = s.takeOrder()
	s.Underlines = append(s.Underlines, u)
}

// InsertMonoSprite adds a monochrome sprite.
func (s *Scene) InsertMonoSprite(sp MonochromeSprite) {
	sp.Order = s.takeOrder()
	s.MonoSprites = append(s.MonoSprites, sp)
}

// InsertSubpixelSprite adds a subpixel sprite.
func (s *Scene) InsertSubpixelSprite(sp SubpixelSprite) {
	sp.Order = s.takeOrder()
	s.SubpixelSprites = append(s.SubpixelSprites, sp)
}

// InsertPolySprite adds a polychrome sprite.
func (s *Scene) InsertPolySprite(sp PolychromeSprite) {
	sp.Order = s.takeOrder()
	s.PolySprites = append(s.PolySprites, sp)
}

// takeOrder assigns a draw order. Inside a layer, all primitives share the
// layer's order (assigned when the layer opened), preserving inner order via
// list position. Layers themselves get monotonically increasing orders, so
// later layers (and post-layer primitives) draw on top.
func (s *Scene) takeOrder() uint32 {
	if len(s.layerStack) > 0 {
		st := s.layerStack[len(s.layerStack)-1]
		if st.order == 0 {
			s.nextOrder++
			st.order = s.nextOrder
		}
		return st.order
	}
	s.nextOrder++
	return s.nextOrder
}

// Empty reports whether the scene has no primitives.
func (s *Scene) Empty() bool {
	return len(s.Shadows)+len(s.BackdropFilters)+len(s.Quads)+len(s.Paths)+len(s.Underlines)+
		len(s.MonoSprites)+len(s.SubpixelSprites)+len(s.PolySprites) == 0
}

// Finish prepares the primitive lists for painting. Insert order is draw
// order, and takeOrder only ever issues non-decreasing orders (a layer hands
// its single order to everything painted inside it), so each list is already
// sorted by Order. The sorts performed are therefore no-ops here; we
// only re-sort a list that was mutated out of order by direct slice access.
// This runs on every frame, and sorting ~10k primitives (plus the closures)
// was measurable overhead.
func (s *Scene) Finish() {
	if !ordersAscending(s.Shadows, func(q Shadow) uint32 { return q.Order }) {
		sort.SliceStable(s.Shadows, func(a, b int) bool { return s.Shadows[a].Order < s.Shadows[b].Order })
	}
	if !ordersAscending(s.BackdropFilters, func(f BackdropFilter) uint32 { return f.Order }) {
		sort.SliceStable(s.BackdropFilters, func(a, b int) bool { return s.BackdropFilters[a].Order < s.BackdropFilters[b].Order })
	}
	if !ordersAscending(s.Quads, func(q Quad) uint32 { return q.Order }) {
		sort.SliceStable(s.Quads, func(a, b int) bool { return s.Quads[a].Order < s.Quads[b].Order })
	}
	if !ordersAscending(s.Paths, func(p PaintedPath) uint32 { return p.Order }) {
		sort.SliceStable(s.Paths, func(a, b int) bool { return s.Paths[a].Order < s.Paths[b].Order })
	}
	if !ordersAscending(s.Underlines, func(u Underline) uint32 { return u.Order }) {
		sort.SliceStable(s.Underlines, func(a, b int) bool { return s.Underlines[a].Order < s.Underlines[b].Order })
	}
	if !ordersAscending(s.MonoSprites, func(sp MonochromeSprite) uint32 { return sp.Order }) {
		sort.SliceStable(s.MonoSprites, func(a, b int) bool { return s.MonoSprites[a].Order < s.MonoSprites[b].Order })
	}
	if !ordersAscending(s.SubpixelSprites, func(sp SubpixelSprite) uint32 { return sp.Order }) {
		sort.SliceStable(s.SubpixelSprites, func(a, b int) bool { return s.SubpixelSprites[a].Order < s.SubpixelSprites[b].Order })
	}
	if !ordersAscending(s.PolySprites, func(sp PolychromeSprite) uint32 { return sp.Order }) {
		sort.SliceStable(s.PolySprites, func(a, b int) bool { return s.PolySprites[a].Order < s.PolySprites[b].Order })
	}
}

func ordersAscending[T any](list []T, order func(T) uint32) bool {
	for i := 1; i < len(list); i++ {
		if order(list[i]) < order(list[i-1]) {
			return false
		}
	}
	return true
}

func shadowOrderAt(l []Shadow, i int) uint32 {
	if i < len(l) {
		return l[i].Order
	}
	return ^uint32(0)
}
func backdropOrderAt(l []BackdropFilter, i int) uint32 {
	if i < len(l) {
		return l[i].Order
	}
	return ^uint32(0)
}
func quadOrderAt(l []Quad, i int) uint32 {
	if i < len(l) {
		return l[i].Order
	}
	return ^uint32(0)
}
func pathOrderAt(l []PaintedPath, i int) uint32 {
	if i < len(l) {
		return l[i].Order
	}
	return ^uint32(0)
}
func underlineOrderAt(l []Underline, i int) uint32 {
	if i < len(l) {
		return l[i].Order
	}
	return ^uint32(0)
}
func monoOrderAt(l []MonochromeSprite, i int) uint32 {
	if i < len(l) {
		return l[i].Order
	}
	return ^uint32(0)
}
func subpixelOrderAt(l []SubpixelSprite, i int) uint32 {
	if i < len(l) {
		return l[i].Order
	}
	return ^uint32(0)
}
func polyOrderAt(l []PolychromeSprite, i int) uint32 {
	if i < len(l) {
		return l[i].Order
	}
	return ^uint32(0)
}

// SortedIndices returns all primitives as an interleaved, globally sorted
// draw list (order, then kind, then insertion). This is what a software
// renderer paints back to front. The scratch slice is reused across
// calls (a full-window repaint runs this every frame; without reuse
// each frame allocated a fresh list).
//
// Every list is already sorted by Order (see Finish), so this merges the
// eight lists instead of re-sorting the concatenation.
func (s *Scene) SortedIndices() []orderIndex {
	n := len(s.Shadows) + len(s.BackdropFilters) + len(s.Quads) + len(s.Paths) + len(s.Underlines) +
		len(s.MonoSprites) + len(s.SubpixelSprites) + len(s.PolySprites)
	all := s.sortedScratch[:0]
	if cap(all) < n {
		all = make([]orderIndex, 0, n)
	}
	s.sortedScratch = all

	var cursor [8]int
	var head [8]uint32 // next unmerged Order per kind; ^0 when exhausted
	head[0] = shadowOrderAt(s.Shadows, 0)
	head[1] = backdropOrderAt(s.BackdropFilters, 0)
	head[2] = quadOrderAt(s.Quads, 0)
	head[3] = pathOrderAt(s.Paths, 0)
	head[4] = underlineOrderAt(s.Underlines, 0)
	head[5] = monoOrderAt(s.MonoSprites, 0)
	head[6] = subpixelOrderAt(s.SubpixelSprites, 0)
	head[7] = polyOrderAt(s.PolySprites, 0)

	for len(all) < n {
		kind := -1
		minOrder := ^uint32(0)
		for k := 0; k < 8; k++ {
			if head[k] < minOrder {
				minOrder = head[k]
				kind = k
			}
		}
		if kind < 0 {
			break
		}
		all = append(all, orderIndex{minOrder, primitiveKind(kind), cursor[kind]})
		cursor[kind]++
		switch kind {
		case 0:
			head[0] = shadowOrderAt(s.Shadows, cursor[0])
		case 1:
			head[1] = backdropOrderAt(s.BackdropFilters, cursor[1])
		case 2:
			head[2] = quadOrderAt(s.Quads, cursor[2])
		case 3:
			head[3] = pathOrderAt(s.Paths, cursor[3])
		case 4:
			head[4] = underlineOrderAt(s.Underlines, cursor[4])
		case 5:
			head[5] = monoOrderAt(s.MonoSprites, cursor[5])
		case 6:
			head[6] = subpixelOrderAt(s.SubpixelSprites, cursor[6])
		case 7:
			head[7] = polyOrderAt(s.PolySprites, cursor[7])
		}
	}
	return all
}

// IsEmpty reports an empty scene.
func (s *Scene) IsEmpty() bool { return s.Empty() }

// Reset clears the scene for reuse.
func (s *Scene) Reset() {
	s.Shadows = s.Shadows[:0]
	s.BackdropFilters = s.BackdropFilters[:0]
	s.Quads = s.Quads[:0]
	s.Paths = s.Paths[:0]
	s.Underlines = s.Underlines[:0]
	s.MonoSprites = s.MonoSprites[:0]
	s.SubpixelSprites = s.SubpixelSprites[:0]
	s.PolySprites = s.PolySprites[:0]
	s.nextOrder = 0
	s.layerStack = s.layerStack[:0]
	s.layerStarts = s.layerStarts[:0]

	if s.sortedScratch != nil {
		s.sortedScratch = s.sortedScratch[:0]
	}
}

// RenderImage is a CPU frame: 8-bit RGBA (non-premultiplied is fine for
// atlas sources; frame buffers are composited in place).
type RenderImage struct {
	Width, Height int
	Pixels        []uint8 // RGBA, row-major, len = 4*w*h
	ScaleFactor   float32
}
