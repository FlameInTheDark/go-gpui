# Performance

Frame cost is the sum of layout, text shaping, element construction and
painting, plus whatever the backend spends presenting. Most slow interfaces are
slow in one of those stages; measure before optimizing.

This page covers where time goes, the tools for measuring it and the changes
that usually help.

## Measure the right thing

Three measurements answer different questions:

| Measurement | Tells you |
| --- | --- |
| Headless frame draw | Layout, shaping, scene building and software rasterization. |
| Native window draw | The same plus GPU upload and presentation. |
| Input-to-pixel latency | Responsiveness, including the platform event loop. |

A headless benchmark is deterministic and good for comparing code changes. It
does not include GPU work, vsync or the compositor, so it cannot predict a real
window's frames per second.

The built-in benchmarks:

```sh
# Frame phases: full headless draw vs. the same frame with presentation
# stubbed out (layout + text + prepaint + paint + scene only).
go test ./gpui -run '^$' -bench 'BenchmarkFrame' -benchmem

# Element construction and style setters (the per-frame tree rebuild).
go test ./elements -run '^$' -bench 'BenchmarkDiv|BenchmarkText' -benchmem
go test ./style -run '^$' -bench 'BenchmarkStyle' -benchmem

# Layout algorithms, including the nested-flex scaling curve.
go test ./layout -run '^$' -bench 'BenchmarkFlex' -benchmem

# Software rasterizer and GPU instance packing (scene -> batches).
go test ./render -run '^$' -bench 'BenchmarkSoftware|BenchmarkBuildGpuFrame' -benchmem

# Text shaping, cache hits and misses (uses the system fonts on every OS).
go test ./text -run '^$' -bench 'BenchmarkLayoutLine|BenchmarkWorkspaceFrame' -benchmem

# Real Direct3D 11 execution: offscreen target, readback, parity with software.
# Skips when no D3D11 device (hardware or WARP) is available.
go test ./platform/windows -run 'TestD3D11Offscreen' -v
go test ./platform/windows -run '^$' -bench 'BenchmarkD3D11' -benchmem
```

Use `-count=3` or more, and record `B/op` and `allocs/op` alongside time. A
change that trades time for allocations can look better in one run and worse in
a real application.

`BenchmarkFrame*` comes in two forms: the plain one draws through the headless
backend (software rasterization included) and the `Core` one stubs out
presentation, which is how you tell a layout/text regression from a rasterizer
regression. The headless backend materializes its image lazily, so a draw that
is never read back (`Image`/`PNG`) no longer pays the full-buffer conversion.

For a profile of your own UI:

```sh
go test ./... -run '^$' -bench 'BenchmarkYourFrame' \
	-benchtime=3s -cpuprofile=cpu.out -memprofile=mem.out
go tool pprof -top cpu.out
go tool pprof -top -sample_index=alloc_space mem.out
go tool pprof -top -sample_index=alloc_objects mem.out
```

## The debug overlay

```go
w.SetDebugOverlay(true)
```

or launch an example with `--debug` / `GPUI_DEBUG=1`. The overlay paints the
active presentation path, frame time, rolling FPS, element count and primitive
counts above the UI. It is the fastest way to answer:

- Which renderer is presenting (Vulkan, Direct3D 11, software)?
- Is the window drawing at all when idle?
- Did the last change increase quads or sprites?
- Is the frame time spiky or steady?

`w.DebugSummaryLines()` exposes the same numbers for tests and logs.
`w.DrawCount()` counts frames; a continuously increasing count on an idle
window means something is scheduling frames it does not need.

## Where frames go

### Element construction

Building the tree allocates slices and small structs every frame. This is by
design: a fresh tree avoids stale state. Keep per-frame construction cheap:

- Do not allocate large maps or slices in render. Keep them on the view.
- Do not parse or reshape text in render; let the text element cache.
- Do not create a new `motion.Animated` every frame.
- Prefer `elements.NewDiv()` and builder methods over a custom element unless
  you need a new primitive.

A list of 10,000 rows must not build 10,000 elements. Use a virtualized list.

### Layout

The layout pass walks the tree and resolves constraints. It is memoized per
pass, so an unchanged subtree is cheaper than a changed one, but every frame
still walks the structure.

- Avoid deep nesting for large lists; a flat row is cheaper than five nested
  containers.
- Prefer fixed sizes for rows in a virtualized list so scroll math is O(1).
- Size text containers explicitly. Unbounded text forces intrinsic measurement
  across a long string.
- Changing width reflows wrapped text; changing only color does not.

### Text shaping

Shaping is cached per line, font and size. The cache reports its behaviour:

```go
hits, misses, size := w.TextSystem().LayoutCacheStats()
```

A high miss rate during scrolling usually means the text is being rebuilt with
different font descriptors each frame, or that every row creates a unique
string. Keep font values stable and avoid concatenating labels in ways that
change identity unnecessarily.

Shaping is the dominant cost in text-heavy interfaces. Shape only visible
lines; a virtualized list is the intended pattern for long documents.

Glyph tiles are cached per window (`PaintGlyphScaled` keeps a direct-mapped
cache keyed by font, glyph, size and subpixel offset, validated against the
atlas generation), so steady-state text costs a cache probe per glyph rather
than an atlas map lookup and lock. The cache invalidates wholesale when the
atlas prunes pages (`render.Atlas.Generation`).

### Scene building

Paint appends primitives. This is usually cheap compared with layout and text,
but a few patterns are expensive:

- Building a `PathBuilder` every frame for a static shape.
- Painting a large blurred backdrop every frame.
- Thousands of tiny quads instead of one larger quad.
- Layers (`PaintLayer`) around large subtrees, which forces sorting and
  hoisting.

Cache static paths and decoded images. Reuse the same `image.Image` value so the
atlas sees a cache hit instead of a new upload.

### Presentation

On Windows the backend presents through Direct3D 11 and falls back to software
when the GPU path is unavailable. `GPUI_RENDERER=gdi` forces software, which is
useful for diagnosing a driver problem but not for performance. `GPUI_VSYNC=0`
presents without waiting for vblank; use it only for measurement.

On X11 the choice is automatic too: Vulkan presents the frame when the loader
and a driver are available, and a `PutImage` blit takes over otherwise.
`GPUI_RENDERER=software` forces the blit path, and `GPUI_VSYNC=0` disables the
FIFO present mode there as well.

On Wayland the choice is automatic in the same way: Vulkan presents the frame
when the loader and a driver are available, and `wl_shm` software buffers take
over otherwise. `GPUI_RENDERER=software` forces the shared-memory path, and
`GPUI_VSYNC=0` disables the FIFO present mode there as well.

### The GPU path

The GPU submission layer is backend-independent: `render.BuildGpuFrameInto`
turns a scene into per-kind instance lists and batches, and the backends only
upload and draw them. `BenchmarkBuildGpuFrame*` measures that CPU cost (it runs
everywhere, with zero allocations after warm-up). Batch counts, cursor bases,
depth assignment, instance rows and sprite UVs are pinned by
`render/gpu_test.go`.

On Windows the actual Direct3D 11 pipeline can be exercised without a window:
`newOffscreenD3D11Renderer` creates a device, renders the same scene into a
texture and reads it back. `TestD3D11Offscreen*` checks solid quads, atlas
sprite sampling and GPU-vs-software agreement; `BenchmarkD3D11*` separates
recording/upload/draw submission from GPU execution plus readback. These skip
when no device (hardware or WARP) is available, so they are safe in CI.

```sh
go test ./platform/windows -run 'TestD3D11Offscreen' -v
go test ./platform/windows -run '^$' -bench 'BenchmarkD3D11' -benchmem
```

If a GPU frame looks wrong but the software frame is correct, run the parity
test first: it compares the two implementations of the shader math on the same
scene and reports the mean and maximum channel difference.

## Lists and large content

Scrolling a long list is the most common performance problem.

```go
list := elements.NewUniformList(rowCount, func(index int, w *core.Window) core.Element {
	return renderRow(index, w)
}).TrackScroll(scroll)
```

`UniformList` assumes every row has the same height, which makes offset math
constant time. `List` supports variable heights and measures rows as they
appear. Both build only the visible rows plus a small overscan.

Rules:

- Never build every row and hide the rest with `Hidden`; that still pays layout.
- Keep row heights stable. A row that changes height forces remeasurement of
  the rows below it.
- Avoid nested scroll containers. One scrolling axis per region is easier for
  the user and the layout engine.
- Use `ScrollHandle` to jump to a position instead of rendering everything and
  scrolling.

## Allocation hot spots

Allocations cost time in the collector and in cache pressure. Common sources:

| Source | Fix |
| --- | --- |
| A new slice/map per render | Store it on the view. |
| String formatting every frame | Cache the formatted value, or format only when state changes. |
| New `PathBuilder` per frame | Build once and cache the `*render.Path`. |
| Decoding an image per frame | Decode once; reuse the `image.Image`. |
| New fonts per frame | Build `font.Font` values once (they are cache keys). |
| Event closures capturing large values | Capture the minimum needed. |

A closure per element is normal and cheap; capturing a large struct by value is
not. Capture the updater and IDs, not the whole view.

## Invalidating less

A window draws when it is dirty. Two things make it dirty:

- An entity read by the window notified.
- Code called `w.Refresh()`.

Draw only when something visible changed. A timer that calls `Refresh` every
16 ms keeps the window at full speed even when nothing moves. Schedule a frame
only while an animation is active, and stop when it settles.

`w.IsDirty()` reports the pending state. The debug overlay's frame count is the
quick check for accidental continuous redraws.

## Virtualize expensive subtrees

For a large document, shape and lay out only the visible region. The pattern:

1. A scroll container with a known content height.
2. A spacer or offset that positions the visible slice.
3. Rows built only for the visible range.

`List` and `UniformList` implement this. A custom view can use the same idea
with `OverflowYScroll`, `ScrollHandle` and a computed offset.

## Profile a real interaction

Benchmarks measure a synthetic loop. Real performance questions are specific:

- **Typing.** Profile a frame while a key is held; shaping and layout of the
  edited line dominate.
- **Scrolling.** Profile a wheel event; element construction and text shaping
  dominate.
- **Resizing.** Profile a resize; layout and wrapping dominate.
- **Startup.** Profile the first frame separately; font registration and asset
  loading are one-time costs that should not repeat.

Use the platform's own tools for presentation: GPUView or PresentMon on
Windows, and the compositor's frame timings on Linux. Compare input-to-present
latency, not only average frame time.

## A checklist

1. Enable the debug overlay and confirm the window idles.
2. Measure a headless frame to separate layout/paint from presentation.
3. Profile the slow interaction with `pprof`.
4. Fix the largest single cost, then re-measure with the same settings.
5. Check allocations as well as time.
6. Verify on a real window at the target scale factor.

## Next steps

- [Architecture](architecture.md): the phases a frame goes through.
- [Rendering](rendering.md): primitives, caching and paint helpers.
- [Testing](testing.md): writing a frame benchmark.
