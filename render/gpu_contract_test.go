package render

import (
	"testing"

	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/geometry"
)

// Additional GPU-submission contract tests: batch coverage/cursor bases,
// frame-buffer reuse and the opaque pre-pass classification. The per-primitive
// instance packing and UV math are covered by gpu_test.go.

func contractQuad(x, y, w, h float32) Quad {
	return Quad{
		Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(x, y, w, h), 1),
		ContentMask: FullContentMask(),
		Background:  gc.SolidBackground(gc.RGB(0x18212f).Hsla()),
	}
}

func contractSprite(x, y float32) MonochromeSprite {
	return MonochromeSprite{
		Tile:        AtlasTile{Bounds: geometry.BoundsDevice(0, 0, 4, 4)},
		Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(x, y, 4, 4), 1),
		ContentMask: FullContentMask(),
		Color:       gc.White(),
	}
}

// TestBuildGpuFrameBatchCoverage pins the batch sequence: every instance is
// covered exactly once by a batch of its kind, and each non-quad batch runs at
// the fixed depth of the quad cursor at that point in painter's order.
func TestBuildGpuFrameBatchCoverage(t *testing.T) {
	scene := &Scene{}
	scene.InsertQuad(contractQuad(0, 0, 100, 50))
	scene.InsertShadow(Shadow{
		Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(0, 0, 100, 50), 1),
		ContentMask: FullContentMask(),
		ShapeBounds: geometry.ScaleBounds(geometry.BoundsPixels(0, 0, 100, 50), 1),
		Color:       gc.Black(),
	})
	scene.InsertMonoSprite(contractSprite(1, 1))
	scene.InsertQuad(contractQuad(0, 60, 100, 50))
	scene.InsertUnderline(Underline{
		Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(0, 120, 100, 2), 1),
		ContentMask: FullContentMask(),
		Color:       gc.White(),
		Thickness:   geometry.ScaledPx(1),
	})
	scene.InsertMonoSprite(contractSprite(2, 1))
	scene.InsertPolySprite(PolychromeSprite{
		Tile:        AtlasTile{Bounds: geometry.BoundsDevice(0, 0, 4, 4)},
		Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(3, 1, 4, 4), 1),
		ContentMask: FullContentMask(),
	})
	scene.Finish()

	var f GpuFrame
	BuildGpuFrameInto(&f, scene, nil)

	if f.QuadCount != 2 {
		t.Fatalf("QuadCount = %d, want 2", f.QuadCount)
	}
	counts := [7]int{}
	for _, b := range f.Batches {
		counts[b.Kind] += int(b.Count)
	}
	// quads, shadows, paths, underlines, mono, subpixels, poly
	want := [7]int{2, 1, 0, 1, 2, 0, 1}
	if counts != want {
		t.Fatalf("batch coverage = %v, want %v", counts, want)
	}
	// The interleaved kinds must not be merged into one batch.
	if len(f.Batches) != 7 {
		t.Fatalf("batches = %d, want 7 (one per contiguous kind run)", len(f.Batches))
	}

	quadCursor := 0
	for i, b := range f.Batches {
		if b.Kind == GpuBatchQuads {
			quadCursor += int(b.Count)
			continue
		}
		if got, want := b.Depth, quadDepth(uint32(quadCursor), f.DepthScale); got != want {
			t.Fatalf("batch %d (kind %d) depth = %v, want %v", i, b.Kind, got, want)
		}
	}
}

// TestBuildGpuFrameReuseDropsStaleInstances checks that reusing a GpuFrame for
// a smaller scene truncates every list (no stale instances or batches survive).
func TestBuildGpuFrameReuseDropsStaleInstances(t *testing.T) {
	large := &Scene{}
	for i := 0; i < 8; i++ {
		large.InsertMonoSprite(contractSprite(float32(i), 0))
	}
	small := &Scene{}
	small.InsertQuad(contractQuad(0, 0, 10, 10))
	large.Finish()
	small.Finish()

	var f GpuFrame
	BuildGpuFrameInto(&f, large, nil)
	BuildGpuFrameInto(&f, small, nil)
	if len(f.Mono) != 0 || len(f.Quads) != 1 || f.QuadCount != 1 {
		t.Fatalf("reuse kept stale instances: mono=%d quads=%d quadCount=%d", len(f.Mono), len(f.Quads), f.QuadCount)
	}
	if len(f.Batches) != 1 || f.Batches[0].Kind != GpuBatchQuads || f.Batches[0].Count != 1 {
		t.Fatalf("reuse kept stale batches: %+v", f.Batches)
	}
}

// TestOpaqueRectangleClassification pins which quads the opaque pre-pass may
// draw: solid, opaque, unrounded, borderless rectangles only.
func TestOpaqueRectangleClassification(t *testing.T) {
	q := contractQuad(0, 0, 10, 10)
	q.Background = gc.SolidBackground(gc.White())
	if !isOpaqueRectangle(q) {
		t.Fatal("solid opaque rectangle must use the opaque pre-pass")
	}
	q.CornerRadii.TopLeft = 2
	if isOpaqueRectangle(q) {
		t.Fatal("rounded quad must not use the opaque pre-pass")
	}
	q = contractQuad(0, 0, 10, 10)
	q.Background = gc.SolidBackground(gc.Hsla{A: 0.5})
	if isOpaqueRectangle(q) {
		t.Fatal("translucent quad must not use the opaque pre-pass")
	}
	q = contractQuad(0, 0, 10, 10)
	q.Background = gc.SolidBackground(gc.White())
	q.BorderWidths.Top = 2
	if isOpaqueRectangle(q) {
		t.Fatal("bordered quad must not use the opaque pre-pass")
	}
}
