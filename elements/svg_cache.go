package elements

import (
	"sync"

	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/render"
)

// Building a filled/stroked path out of an SVG document is expensive: the
// source is parsed, transforms applied, cubics flattened, strokes outlined and
// the resulting geometry scaled to device pixels. A UI redraws many icons
// unchanged from frame to frame, so the built result is cached here, keyed by
// everything that affects it (source bytes, target box, scale, colors).
//
// The SVG element rasterizes through the
// asset cache instead of rebuilding the path every frame.
//
// The cached *render.Path values are immutable and shared with the scene;
// renderers only read them.
type svgPathKey struct {
	fingerprint uint64 // FNV-1a of the source bytes
	x, y, w, h  float32
	scale       float32
	color       gc.Hsla
	recolor     gc.Hsla
	hasRecolor  bool
}

// svgCachedPaint is one resolved paint of the document: its parsed geometry
// (still needed for gradient bakes) plus the prebuilt draw operations.
type svgCachedPaint struct {
	pb  svgPaint
	ops []svgCachedOp // solid fill/stroke paths in paint order; empty for gradients
}

type svgCachedOp struct {
	path  *render.Path
	color gc.Hsla
}

type svgPathEntry struct {
	paints []svgCachedPaint
}

const svgPathCacheLimit = 4096

var svgPathCache = struct {
	mu      sync.Mutex
	entries map[svgPathKey]*svgPathEntry
}{entries: map[svgPathKey]*svgPathEntry{}}

func svgPathCacheGet(key svgPathKey) *svgPathEntry {
	svgPathCache.mu.Lock()
	e := svgPathCache.entries[key]
	svgPathCache.mu.Unlock()
	return e
}

func svgPathCachePut(key svgPathKey, e *svgPathEntry) {
	svgPathCache.mu.Lock()
	if len(svgPathCache.entries) >= svgPathCacheLimit {
		// Bulk reset (same strategy as the text layout cache): entries are
		// cheap to rebuild and the cap bounds memory under dynamic content.
		svgPathCache.entries = map[svgPathKey]*svgPathEntry{}
	}
	svgPathCache.entries[key] = e
	svgPathCache.mu.Unlock()
}

// fnvBytes is FNV-1a over a byte slice, the element-id hash.
func fnvBytes(b []byte) uint64 {
	const (
		offset uint64 = 14695981039346656037
		prime  uint64 = 1099511628211
	)
	h := offset
	for _, c := range b {
		h = (h ^ uint64(c)) * prime
	}
	return h
}

// buildSVGCachedPaint resolves one paint into ready-to-paint, device-scaled
// paths. This mirrors Svg.Paint's ordering exactly: stroke first, then fill.
func buildSVGCachedPaint(pb svgPaint, scale float32) svgCachedPaint {
	cp := svgCachedPaint{pb: pb}
	appendStroke := func(b *render.PathBuilder, color gc.Hsla) {
		if p, ok := b.Stroke(pb.width).Build(); ok {
			cp.ops = append(cp.ops, svgCachedOp{path: render.ScalePath(p, scale), color: color})
		}
	}
	appendFill := func(b *render.PathBuilder, color gc.Hsla) {
		if p, ok := b.Build(); ok {
			cp.ops = append(cp.ops, svgCachedOp{path: render.ScalePath(p, scale), color: color})
		}
	}
	if pb.stroke != nil && pb.width > 0 {
		// Dashed strokes split the flattened path by the dash pattern
		// before outlining (the SVG renderer dashing).
		if len(pb.dash) > 0 {
			for _, segs := range dashSegments(flattenSegments(pb.segments), pb.dash, pb.dashOffset) {
				b := render.NewPathBuilder()
				for _, seg := range segs {
					seg.apply(b)
				}
				appendStroke(b, *pb.stroke)
			}
		} else {
			b := render.NewPathBuilder()
			for _, seg := range pb.segments {
				seg.apply(b)
			}
			appendStroke(b, *pb.stroke)
		}
	}
	if pb.gradient != nil || pb.gradIsRadial || len(pb.gradientStops) > 0 {
		return cp
	}
	if pb.fill != nil {
		b := render.NewPathBuilder()
		for _, seg := range pb.segments {
			seg.apply(b)
		}
		appendFill(b, *pb.fill)
	}
	return cp
}

// svgPathKeyFor builds the cache key for a paint of src into bounds.
func svgPathKeyFor(src []byte, bounds geometry.Bounds[geometry.Pixels], scale float32, color gc.Hsla, recolor *gc.Hsla) svgPathKey {
	key := svgPathKey{
		fingerprint: fnvBytes(src),
		x:           bounds.Origin.X.AsF32(),
		y:           bounds.Origin.Y.AsF32(),
		w:           bounds.Size.Width.AsF32(),
		h:           bounds.Size.Height.AsF32(),
		scale:       scale,
		color:       color,
	}
	if recolor != nil {
		key.hasRecolor = true
		key.recolor = *recolor
	}
	return key
}
