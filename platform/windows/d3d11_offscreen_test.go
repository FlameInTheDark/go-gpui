//go:build windows

package windows

import (
	"fmt"
	"testing"

	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/render"
)

// These tests exercise the real Direct3D 11 pipeline: device, shaders,
// instance buffers, atlas uploads and draw calls, rendered into an offscreen
// target and read back. Unlike the struct/vtable audits they fail on driver
// or shader regressions, and unlike a window test they need no desktop
// session. They skip when no D3D11 device (hardware or WARP) is available.

func newOffscreenRenderer(tb testing.TB, width, height int) *d3d11Renderer {
	tb.Helper()
	r, err := newOffscreenD3D11Renderer(width, height)
	if err != nil {
		tb.Skipf("Direct3D 11 offscreen renderer unavailable: %v", err)
	}
	tb.Cleanup(r.Close)
	return r
}

func testQuadScene(width, height int) *render.Scene {
	scene := &render.Scene{}
	bg := gc.RGB(0x18212f).Hsla()
	scene.InsertQuad(render.Quad{
		Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(0, 0, float32(width), float32(height)), 1),
		ContentMask: render.FullContentMask(),
		Background:  gc.SolidBackground(bg),
	})
	scene.InsertQuad(render.Quad{
		Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(8, 8, 16, 16), 1),
		ContentMask: render.FullContentMask(),
		Background:  gc.SolidBackground(gc.RGB(0xff0000).Hsla()),
	})
	scene.Finish()
	return scene
}

func TestD3D11OffscreenDrawsQuads(t *testing.T) {
	const w, h = 64, 64
	r := newOffscreenRenderer(t, w, h)
	scene := testQuadScene(w, h)
	if err := r.Render(scene, 1, render.NewAtlas(), w, h, false); err != nil {
		t.Fatalf("render: %v", err)
	}
	pixels, pw, ph, err := r.readPixels()
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if pw != w || ph != h {
		t.Fatalf("read back %dx%d, want %dx%d", pw, ph, w, h)
	}
	at := func(x, y int) (uint8, uint8, uint8, uint8) {
		i := (y*pw + x) * 4
		return pixels[i], pixels[i+1], pixels[i+2], pixels[i+3]
	}
	// The red quad covers (8,8)-(24,24): its center must be red.
	if cr, cg, cb, ca := at(16, 16); cr < 250 || cg > 5 || cb > 5 || ca < 250 {
		t.Fatalf("quad center = rgba(%d,%d,%d,%d), want opaque red", cr, cg, cb, ca)
	}
	// The background is opaque #18212f.
	if cr, cg, cb, ca := at(2, 2); cr != 0x18 || cg != 0x21 || cb != 0x2f || ca < 250 {
		t.Fatalf("background = rgba(%d,%d,%d,%d), want #18212f", cr, cg, cb, ca)
	}
	// Outside the quad, right of it, is background again.
	if cr, cg, cb, _ := at(40, 16); cr != 0x18 || cg != 0x21 || cb != 0x2f {
		t.Fatalf("right of quad = rgba(%d,%d,%d), want #18212f", cr, cg, cb)
	}
}

// TestD3D11OffscreenMatchesSoftware compares the GPU rasterization of a
// rounded, bordered, translucent quad against the software rasterizer that
// implements the same shader math. This is the only automated check that the
// two implementations agree.
func TestD3D11OffscreenMatchesSoftware(t *testing.T) {
	const w, h = 120, 90
	r := newOffscreenRenderer(t, w, h)
	scene := &render.Scene{}
	scene.InsertQuad(render.Quad{
		Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(0, 0, w, h), 1),
		ContentMask: render.FullContentMask(),
		Background:  gc.SolidBackground(gc.RGB(0xffffff).Hsla()),
	})
	scene.InsertQuad(render.Quad{
		Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(10, 10, 100, 70), 1),
		ContentMask: render.FullContentMask(),
		Background:  gc.SolidBackground(gc.Hsla{H: 210, S: 0.8, L: 0.5, A: 0.6}),
		CornerRadii: geometry.ScaleCorners(geometry.AllCorners(geometry.Px(12)), 1),
		BorderWidths: geometry.ScaleEdges(
			geometry.AllEdges(geometry.Px(3)), 1),
		BorderColor: gc.RGB(0x89b4fa).Hsla(),
	})
	scene.Finish()

	if err := r.Render(scene, 1, render.NewAtlas(), w, h, false); err != nil {
		t.Fatalf("gpu render: %v", err)
	}
	gpu, _, _, err := r.readPixels()
	if err != nil {
		t.Fatalf("read back: %v", err)
	}

	sr := render.NewRasterizer(w, h, nil)
	sr.PaintScene(scene)
	cpu := sr.Image()

	// Compare the quad's interior and edge ring; the outer 2px are excluded
	// (AA corners are allowed a small difference).
	var diff, count, maxDiff int
	for y := 8; y < h-8; y++ {
		for x := 8; x < w-8; x++ {
			i := (y*w + x) * 4
			for c := 0; c < 4; c++ {
				d := int(gpu[i+c]) - int(cpu.Pixels[i+c])
				if d < 0 {
					d = -d
				}
				diff += d
				count++
				if d > maxDiff {
					maxDiff = d
				}
			}
		}
	}
	mean := float64(diff) / float64(count)
	if mean > 1.5 || maxDiff > 12 {
		t.Fatalf("GPU vs software: mean channel diff %.2f, max %d (want mean<=1.5, max<=12)", mean, maxDiff)
	}
}

// TestD3D11OffscreenTextSprite renders a monochrome sprite from a real atlas
// tile, covering the atlas upload, sampler and sprite pipeline.
func TestD3D11OffscreenTextSprite(t *testing.T) {
	const w, h = 64, 64
	r := newOffscreenRenderer(t, w, h)
	atlas := render.NewAtlas()
	const tw, th = 11, 17
	mask := make([]uint8, tw*th)
	for i := range mask {
		mask[i] = uint8(i * 37)
	}
	tile, err := atlas.GetOrInsert(render.AtlasKey{Kind: render.AtlasMonochrome, ImageKey: "test-glyph"}, func() (render.TileContent, error) {
		return render.TileContent{Size: geometry.SizeDevice(tw, th), Pixels: mask}, nil
	})
	if err != nil {
		t.Fatalf("insert tile: %v", err)
	}
	scene := &render.Scene{}
	scene.InsertQuad(render.Quad{
		Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(0, 0, w, h), 1),
		ContentMask: render.FullContentMask(),
		Background:  gc.SolidBackground(gc.Black()),
	})
	scene.InsertMonoSprite(render.MonochromeSprite{
		Tile:        tile,
		Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(20, 20, tw, th), 1),
		ContentMask: render.FullContentMask(),
		Color:       gc.RGB(0xffffff).Hsla(),
	})
	scene.Finish()

	if err := r.Render(scene, 1, atlas, w, h, false); err != nil {
		t.Fatalf("render: %v", err)
	}
	gpu, _, _, err := r.readPixels()
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	// Some pixel inside the sprite must carry ink (non-grey coverage from the
	// synthetic mask), and the region outside must stay black.
	ink := false
	for y := 20; y < 20+th; y++ {
		for x := 20; x < 20+tw; x++ {
			i := (y*w + x) * 4
			if gpu[i] > 20 {
				ink = true
			}
		}
	}
	if !ink {
		t.Fatal("sprite pipeline produced no ink")
	}
	if gpu[(2*w+2)*4] > 8 {
		t.Fatalf("outside the sprite is not black: %d", gpu[(2*w+2)*4])
	}
}

func offscreenBenchScene(n int) *render.Scene {
	scene := &render.Scene{}
	scene.InsertQuad(render.Quad{
		Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(0, 0, 640, 480), 1),
		ContentMask: render.FullContentMask(),
		Background:  gc.SolidBackground(gc.RGB(0x181825).Hsla()),
	})
	for i := 0; i < n; i++ {
		x := float32(i%40) * 15
		y := float32(i/40) * 18
		scene.InsertQuad(render.Quad{
			Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(x+1, y+1, 13, 16), 1),
			ContentMask: render.FullContentMask(),
			Background:  gc.SolidBackground(gc.RGB(0x89b4fa).Hsla()),
		})
	}
	scene.Finish()
	return scene
}

// BenchmarkD3D11RenderSubmission measures recording + upload + draw-call
// submission for a 1000-quad frame (no readback; GPU work may still be in
// flight when the timer stops).
func BenchmarkD3D11RenderSubmission(b *testing.B) {
	const w, h = 640, 480
	r := newOffscreenRenderer(b, w, h)
	scene := offscreenBenchScene(1000)
	atlas := render.NewAtlas()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := r.Render(scene, uint64(i+1), atlas, w, h, false); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkD3D11RenderReadback measures submission plus GPU completion and
// readback (the frame is fully executed and copied to CPU memory).
func BenchmarkD3D11RenderReadback(b *testing.B) {
	const w, h = 640, 480
	r := newOffscreenRenderer(b, w, h)
	scene := offscreenBenchScene(1000)
	atlas := render.NewAtlas()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := r.Render(scene, uint64(i+1), atlas, w, h, false); err != nil {
			b.Fatal(err)
		}
		if _, _, _, err := r.readPixels(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkD3D11RecordReuse(b *testing.B) {
	const w, h = 640, 480
	r := newOffscreenRenderer(b, w, h)
	scene := offscreenBenchScene(1000)
	atlas := render.NewAtlas()
	if err := r.Render(scene, 1, atlas, w, h, false); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Same version: record() is skipped, isolating draw submission.
		if err := r.Render(scene, 1, atlas, w, h, false); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkD3D11RenderBatches measures a frame shaped like a virtualized
// list: alternating quad and sprite batches, each batch paying one frame
// constant-buffer Map/Unmap in Render.
func BenchmarkD3D11RenderBatches(b *testing.B) {
	const w, h = 640, 480
	r := newOffscreenRenderer(b, w, h)
	atlas := render.NewAtlas()
	const tw, th = 11, 17
	mask := make([]uint8, tw*th)
	for i := range mask {
		mask[i] = uint8(i * 37)
	}
	scene := &render.Scene{}
	for row := 0; row < 20; row++ {
		tile, err := atlas.GetOrInsert(render.AtlasKey{Kind: render.AtlasMonochrome, ImageKey: "bench"}, func() (render.TileContent, error) {
			return render.TileContent{Size: geometry.SizeDevice(tw, th), Pixels: mask}, nil
		})
		if err != nil {
			b.Fatal(err)
		}
		scene.InsertQuad(render.Quad{
			Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(0, float32(row*24), 640, 24), 1),
			ContentMask: render.FullContentMask(),
			Background:  gc.SolidBackground(gc.RGB(0x24243a).Hsla()),
		})
		for g := 0; g < 10; g++ {
			scene.InsertMonoSprite(render.MonochromeSprite{
				Tile:        tile,
				Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(float32(g*60+4), float32(row*24+4), tw, th), 1),
				ContentMask: render.FullContentMask(),
				Color:       gc.RGB(0xcdd6f4).Hsla(),
			})
		}
	}
	scene.Finish()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := r.Render(scene, uint64(i+1), atlas, w, h, false); err != nil {
			b.Fatal(err)
		}
	}
}

var _ = fmt.Sprintf
