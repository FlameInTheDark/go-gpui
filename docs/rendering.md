# Rendering

go-gpui builds a `render.Scene` every frame. A scene is a flat list of
primitives — rounded quads, shadows, paths, glyphs, images and underlines —
sorted by paint order. The platform backend presents that scene, either
through a GPU or through the built-in software rasterizer.

Most applications never touch the scene. Elements paint themselves. This page is
for custom drawing: charts, canvases, diagrams, images and backend work.

## The pipeline

```
elements → layout → prepaint → scene primitives → backend → pixels
```

- **Prepaint** measures and registers hitboxes, and may record work that must
  happen before painting, such as resolving an image.
- **Paint** appends primitives to the scene in paint order.
- **Present** hands the finished scene to the platform.

Each primitive carries a content mask (what it is clipped to) and an order.
The scene sorts primitives at the end of the frame; a later insert paints on
top of an earlier one with the same order.

`w.Scene()` returns the scene being built. `w.RenderedScene()` returns the
scene from the last completed frame, which is what tests inspect.

## Canvas

`elements.NewCanvas` runs custom drawing with a bounds rectangle:

```go
canvas := elements.NewCanvas(nil, func(bounds geometry.Bounds[geometry.Pixels], w *core.Window) {
	// Paint into bounds using w.Paint* helpers.
}).W(geometry.LengthFromPixels(geometry.Px(240))).H(geometry.LengthFromPixels(geometry.Px(120)))

func drawBar(bounds geometry.Bounds[geometry.Pixels], w *core.Window, value float32) {
	fill := geometry.BoundsPixels(
		bounds.Origin.X.AsF32(),
		bounds.Origin.Y.AsF32(),
		bounds.Size.Width.AsF32()*value,
		bounds.Size.Height.AsF32(),
	)
	st := style.DefaultStyle()
	bg := gc.SolidBackground(accent)
	st.Background = &bg
	w.PaintQuad(st, fill)
}
```

The prepaint callback is the place to compute expensive geometry, measure text
or cache a path. The paint callback must only append primitives; it should be
cheap because it runs every frame.

`Canvas` is styled with the same builder methods as any element. Give it an
explicit size, or let a parent stretch it, and add `OverflowHidden()` when the
drawing must be clipped to the canvas.

## Paint helpers

| Helper | Draws |
| --- | --- |
| `PaintQuad(style, bounds)` | A filled, optionally bordered and rounded rectangle. |
| `PaintPath(builder, bounds, color)` | A filled path in logical pixels. |
| `PaintScaledPath(path, bounds, color)` | A pre-scaled device-pixel path. |
| `PaintScaledPathTransformed(path, bounds, color, matrix)` | A transformed path. |
| `PaintDropShadow(shadow, bounds, radii, scale)` | A shadow behind the bounds. |
| `PaintInsetShadow(shadow, bounds, radii, scale)` | A shadow inside the bounds. |
| `PaintUnderline(origin, width, thickness, style)` | A text underline. |
| `PaintStrikethrough(origin, width, thickness, style)` | A text strikethrough. |
| `PaintGlyph(origin, fontID, glyphID, size, color)` | One glyph from the atlas. |
| `PaintImage(bounds, radii, image, grayscale)` | An image, scaled into bounds. |
| `PaintBackdropFilter(bounds, radii, filters)` | A blur behind the bounds. |

All bounds and origins are logical pixels relative to the window's client area.
The backend scales them at present time. `w.ElementBounds(e)` returns the
bounds of a laid-out element; canvas callbacks receive theirs directly.

### Paths

`render.PathBuilder` builds fills with line, quadratic, cubic, arc and shape
commands:

```go
b := render.NewPathBuilder()
b.MoveTo(geometry.NewPoint(bounds.Origin.X.AsF32(), bounds.Origin.Y.AsF32()))
b.LineTo(geometry.NewPoint(bounds.Origin.X.AsF32()+bounds.Size.Width.AsF32(),
	bounds.Origin.Y.AsF32()))
b.Close()
w.PaintPath(b, bounds, accent)
```

| Method | Adds |
| --- | --- |
| `MoveTo(p)`, `LineTo(p)` | A new subpath or a straight segment. |
| `QuadTo(ctrl, to)` | A quadratic curve. |
| `CubicTo(c1, c2, to)` | A cubic curve. |
| `ArcTo(radii, rotation, largeArc, sweep, to)` | An SVG-style arc. |
| `AddCircle(center, r)`, `AddEllipse(center, rx, ry)` | A closed shape. |
| `AddPolygon(points, closed)` | A polygon. |
| `Close()` | Close the current subpath. |
| `Stroke(width)` | Build the outline of a stroked path. |
| `WithDash(pattern)` | Dash pattern for a stroke. |

`Build()` returns a fill path; `BuildEvenOdd()` uses the even-odd fill rule.
`render.ScalePath` and `render.TransformPath` convert a logical path for
caching. `render.PathBounds` reports the device-pixel extent.

A ring:

```go
b := render.NewPathBuilder()
b.AddCircle(center, outer)
b.AddCircle(center, inner)
w.PaintPath(b, bounds, accent) // even-odd produces the hole
```

Use `BuildEvenOdd` when the path has holes. A nonzero fill of two concentric
circles paints a disc, not a ring.

### Shadows

`style.NewBoxShadow(offsetX, offsetY, color)` builds a shadow; chain
`WithBlurRadius`, `WithSpreadRadius` and `WithInset`:

```go
sh := style.NewBoxShadow(0, 6, gc.RGBA(0x00000066).Hsla()).
	WithBlurRadius(18).
	WithSpreadRadius(-2)

radii := geometry.AllCorners(geometry.Px(8))
w.PaintDropShadow(sh, bounds, radii, w.ScaleFactor())
```

The scale argument converts the logical shadow geometry to device pixels; pass
`w.ScaleFactor()` unless you are drawing in a custom coordinate space.

### Layers

Most painting appends in order. When a subtree must paint above later siblings,
open a layer:

```go
pop := w.PaintLayer()
pop()
```

Everything painted between the two calls is hoisted above primitives inserted
before the layer. Layers are the primitive-level equivalent of a z-index.
`Deferred` and `Anchored` elements use the same mechanism to paint tooltips,
menus and popovers above the normal tree.

`w.DeferDraw(element, offset, priority)` queues an element for the deferred
pass. Higher priorities paint later. Application code usually reaches this
through `elements.NewDeferred`; see [Elements](elements.md#overlays).

## Images

There are two image elements:

| Element | Best for |
| --- | --- |
| `elements.Image` | A decoded `image.Image` with fit, radius and grayscale. |
| `elements.Img` | A richer element with loading, URI/path sources and tinting. |

```go
img, err := png.Decode(bytes.NewReader(data))
if err != nil {
	return elements.NewDiv()
}

elements.NewImage(img).
	Fit(elements.ImageFitCover).
	Width(geometry.LengthFromPixels(geometry.Px(320))).
	Height(geometry.LengthFromPixels(geometry.Px(180)))
```

`Image.Fit` accepts `ImageFitFill`, `ImageFitContain` and `ImageFitCover`.
`Width` and `Height` take a `geometry.Length`; use
`geometry.LengthFromPixels(...)`. Fields that take an absolute length, such as
font size, use `geometry.PixelsLength(...)`.

`elements.Img` loads asynchronously from a path or URI:

```go
w.SetAssetSource(func(path string) ([]byte, bool) {
	data, err := os.ReadFile(filepath.Join("assets", path))
	return data, err == nil
})

logo := elements.NewImgFromPath("logo.png").
	W(geometry.LengthFromPixels(geometry.Px(48))).
	H(geometry.LengthFromPixels(geometry.Px(48)))
```

`NewImgFromURI` accepts an `http(s)` URL and decodes it on a worker. While
loading, the element paints nothing; when the decode completes it schedules a
repaint. `NewImgFromPNG(data)` decodes bytes up front and returns an error for
invalid data.

`elements.Surface` paints a decoded frame with object-fit semantics. It is the
portable form of a platform video surface: the backend supplies pixels, and the
element maps them into its bounds.

### SVG

```go
elements.NewSvg("icons/check.svg").
	W(geometry.LengthFromPixels(geometry.Px(16))).
	H(geometry.LengthFromPixels(geometry.Px(16)))
```

`NewSvg` loads through the asset source; `NewSvgFromData([]byte)` parses bytes
directly. The supported subset is paths, basic shapes, fills, strokes, groups
with transforms, `<use>`/`<defs>` references, linear gradients and `viewBox`.
SVG is parsed into `render.Path` values and cached, so repeated frames do not
re-parse.

## Text painting

Custom text drawing uses the text system and glyph helper:

```go
sys := w.TextSystem()
id, ok := sys.FontID(font.New("Inter"))
if !ok {
	return
}
line := sys.LayoutLine("Hello", geometry.Px(16), []text.FontRun{{Len: 5, FontID: id}})

origin := bounds.Origin
for _, run := range line.Runs {
	for _, g := range run.Glyphs {
		w.PaintGlyph(
			geometry.PointPixels(
				origin.X.AsF32()+g.Position.X.AsF32(),
				origin.Y.AsF32()+g.Position.Y.AsF32()+line.Ascent.AsF32(),
			),
			run.FontID, g.ID, geometry.Px(16), color,
		)
	}
}
```

Shaped glyph positions are relative to the line origin, with y measured from
the baseline. See [Text and fonts](text.md) for `LineLayout`, runs and
`WrappedLineLayout`.

In practice, use `elements.Text`, which already handles shaping, wrapping,
highlights, carets and underlines.

## Capturing a frame

`w.RenderToImage()` rasterizes the current scene to RGBA:

```go
frame := w.RenderToImage()
// frame.Width, frame.Height, frame.Pixels (RGBA, row-major)
```

On the headless backend, the window also offers PNG encoding:

```go
pngBytes, err := headlessWindow.PNG()
if err == nil {
	os.WriteFile("frame.png", pngBytes, 0o644)
}
```

This is how the examples self-verify and how visual tests assert pixels. See
[Testing](testing.md).

## The scene type

For a custom backend, or to inspect what was painted:

```go
scene := w.RenderedScene()
scene.Quads        // filled/bordered rectangles
scene.Shadows      // drop and inset shadows
scene.Paths        // filled paths
scene.MonoSprites  // monochrome glyph masks
scene.PolySprites  // color glyph masks
scene.Underlines   // text decorations
scene.BackdropFilters
```

`scene.Empty()` reports whether anything was painted. `render.BuildGpuFrame`
converts a scene plus atlas into GPU batches for a hardware backend;
`render.NewRasterizer` draws it on the CPU. Both consume the same primitives,
which is why a headless snapshot matches a real window.

`w.PaintedQuads()` and `w.PaintedUnderlines()` are test-friendly views of the
last frame's primitives.

## Coordinates and scale

- Layout and paint coordinates are **logical** pixels.
- The window scale factor maps logical to **device** pixels at present time.
- `w.ContentMask()` is the current logical clip; `w.ScaledContentMask()` is
  the device-pixel form used by primitives.
- `w.ElementBounds(e)` is window-relative.
- `w.WithContentMask(bounds, func(){...})` narrows the clip for a subtree.
- `w.WithElementOffset(delta, func(){...})` shifts painting without moving
  layout, which is how scrolled content is drawn.

Do not mix the two spaces. A path built from logical coordinates goes through
`PaintPath`; a path cached in device pixels goes through `PaintScaledPath`.
Images and glyphs are scaled by the backend from their logical bounds.

## Performance notes

- Build paths and decode images once, then cache them on the view or an
  entity. `PathBuilder` allocates; per-frame construction shows up quickly.
- Painting is cheap; layout and text shaping dominate most frames. Keep paint
  callbacks free of measurement.
- Images enter the atlas once per backing pixel buffer. Reusing the same
  `image.Image` across frames is a cache hit; decoding a new image each frame
  is not.
- `w.PaintLayer()` is not free. Use layers for genuine overlays, not for every
  card.
- The debug overlay (`w.SetDebugOverlay(true)`) shows the active renderer,
  primitive counts and frame timings; see [Performance](performance.md).

## Next steps

- [Animation](animation.md): time-based values and animated elements.
- [Text and fonts](text.md): shaped lines and glyphs.
- [Platforms](platform.md): presenters and the headless backend.
