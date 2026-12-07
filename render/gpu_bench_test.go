package render

import (
	"testing"

	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/geometry"
)

// benchGlyphScene builds a scene shaped like a text-heavy frame: one
// background quad plus `n` monochrome glyph sprites painted left to right in
// rows.
func benchGlyphScene(n int) *Scene {
	atlas := NewAtlas()
	const tw, th = 11, 17
	pixels := make([]uint8, tw*th)
	for i := range pixels {
		pixels[i] = uint8(i * 37)
	}
	tile, _ := atlas.GetOrInsert(AtlasKey{Kind: AtlasMonochrome, ImageKey: "gpu-bench"}, func() (TileContent, error) {
		return TileContent{Size: geometry.SizeDevice(tw, th), Pixels: pixels}, nil
	})
	scene := &Scene{}
	scene.InsertQuad(Quad{
		Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(0, 0, 900, 620), 1),
		ContentMask: FullContentMask(),
		Background:  gc.SolidBackground(gc.RGB(0x181825).Hsla()),
	})
	perRow := 60
	for i := 0; i < n; i++ {
		x := float32(i%perRow)*14 + 2
		y := float32(i/perRow)*18 + 2
		scene.InsertMonoSprite(MonochromeSprite{
			Tile:        tile,
			Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(x, y, tw, th), 1),
			ContentMask: FullContentMask(),
			Color:       gc.RGB(0xcdd6f4).Hsla(),
		})
	}
	scene.Finish()
	return scene
}

// BenchmarkBuildGpuFrameGlyphs measures the CPU-side GPU submission cost of a
// text-heavy frame: Scene -> GpuFrame instance packing and batching, with the
// output buffers reused across iterations. This runs on every native frame
// and on every platform, so it belongs in the shared render benchmarks.
func BenchmarkBuildGpuFrameGlyphs(b *testing.B) {
	scene := benchGlyphScene(3500)
	var f GpuFrame
	BuildGpuFrameInto(&f, scene, NewAtlas())
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		BuildGpuFrameInto(&f, scene, nil)
	}
}

// BenchmarkBuildGpuFrameBatches measures batch construction: alternating
// quads and sprites produce many small batches (list rows, buttons).
func BenchmarkBuildGpuFrameBatches(b *testing.B) {
	scene := &Scene{}
	tile := AtlasTile{TextureIndex: 0, Bounds: geometry.BoundsDevice(0, 0, 11, 17)}
	for i := 0; i < 20; i++ {
		scene.InsertQuad(Quad{
			Bounds:      geometry.ScaleBounds(geometry.BoundsPixels(0, float32(i)*28, 480, 28), 1),
			ContentMask: FullContentMask(),
			Background:  gc.SolidBackground(gc.RGB(0x24243a).Hsla()),
		})
		scene.InsertMonoSprite(MonochromeSprite{
			Tile: tile, Bounds: geometry.ScaleBounds(geometry.BoundsPixels(16, float32(i)*28+6, 11, 17), 1),
			ContentMask: FullContentMask(), Color: gc.RGB(0xcdd6f4).Hsla(),
		})
		scene.InsertMonoSprite(MonochromeSprite{
			Tile: tile, Bounds: geometry.ScaleBounds(geometry.BoundsPixels(120, float32(i)*28+6, 11, 17), 1),
			ContentMask: FullContentMask(), Color: gc.RGB(0x6c7086).Hsla(),
		})
	}
	scene.Finish()
	var f GpuFrame
	BuildGpuFrameInto(&f, scene, nil)
	if got, want := len(f.Batches), 40; got != want {
		b.Fatalf("batch count = %d, want %d", got, want)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		BuildGpuFrameInto(&f, scene, nil)
	}
}
