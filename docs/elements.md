# Elements

Elements are the nodes of the UI tree. Each one knows how to take part in
layout, register interaction regions and paint itself. Trees are built from
scratch every frame, so an element value is short-lived; do not cache elements
between frames.

Every element implements:

```go
type Element interface {
	ElementID() ElementId
	RequestLayout(w *Window)
	Prepaint(w *Window, bounds geometry.Bounds[geometry.Pixels])
	Paint(w *Window)
}
```

Application code rarely implements this interface. The built-in elements cover
most UI, and `Canvas` covers custom drawing. The section
[Custom elements](#custom-elements) shows the full contract when you need one.

## Element catalogue

| Element | Constructor | Purpose |
| --- | --- | --- |
| `Div` | `elements.NewDiv()` | Container, layout box, styling and interaction. |
| `Text` | `elements.NewText(s)` | Styled, shaped text. |
| `StyledText` | `elements.NewStyledText(s)` | Text with runs, highlights and family overrides. |
| `InteractiveText` | `elements.NewInteractiveText(id, s)` | Text with hover/click listeners. |
| `Image` | `elements.NewImage(img)` | Draw an `image.Image`. |
| `Img` | `elements.NewImg(img)` | Image element with loading, URI and tint support. |
| `NewImgFromPath` | `elements.NewImgFromPath(path)` | Image loaded from the asset source. |
| `Svg` | `elements.NewSvg(path)` | SVG from the asset source. |
| `SvgFromData` | `elements.NewSvgFromData(data)` | SVG from bytes. |
| `Surface` | `elements.NewSurface(img)` | Low-level image surface (object fit, grayscale). |
| `Canvas` | `elements.NewCanvas(prepaint, paint)` | Custom drawing callbacks. |
| `WebView` | `elements.NewWebView()` | Native webview leaf (WebView2/WebKitGTK where the backend provides one). |
| `List` | `elements.NewList(n, render)` | Variable-height virtualized list. |
| `UniformList` | `elements.NewUniformList(n, render)` | Fixed-height virtualized list. |
| `Anchored` | `elements.NewAnchored(child)` | Position a child relative to an anchor or the pointer. |
| `Deferred` | `elements.NewDeferred(child)` | Paint a subtree above the normal order. |
| `Tooltip` | `elements.NewTooltip(text)` | Tooltip layer (usually set through `Div.Tooltip`). |
| `MenuBar` | `elements.NewMenuBar()` | Renders the window's application menu. |
| `ContainerQuery` | `elements.NewContainerQuery(fn)` | Render based on the container's resolved size. |

## Div

`Div` is the workhorse. It is a flex container by default (`display: flex`,
direction row), and it carries styling, interaction and accessibility. Switch
to a vertical stack with `FlexCol`, or to document flow with `Block`:

```go
card := elements.NewDiv().
	Flex().FlexCol().Gap_2().
	P_4().Rounded_Lg().
	BgColor(surface).
	Border_1().BorderColor(border).
	Child(elements.NewText("Title")).
	Child(elements.NewText("Body text"))
```

### Children and identity

```go
d := elements.NewDiv().
	ID(elements.ButtonID("save")).
	Child(header).
	Children(body, footer)
```

- `Child` appends one element; `Children` appends a slice.
- Give an element an explicit `ID` when it has handlers, focus or state that
  must survive reordering. `elements.ButtonID(name)` is the conventional helper
  for buttons.
- Without an id, the window derives one from the element's position. That is
  fine for static decoration, but a derived id changes when siblings move, so a
  list that reorders should use stable ids.

### Interaction

| Method | Effect |
| --- | --- |
| `OnClick(f)` | Left click (press and release on the element). |
| `OnMouseDown`, `OnMouseUp`, `OnMouseMove` | Raw pointer events. |
| `OnMouseDownCapture` | Capture-phase press. |
| `OnRightDown`, `OnAnyMouseDown`, `OnAnyMouseUp` | Other buttons and phases. |
| `OnHover(f)` | Hover starts and ends. |
| `OnScroll(f)` | Wheel and trackpad scroll. |
| `OnPinch(f)` | Trackpad pinch. |
| `OnKeyDown(f)` | Key press while the element is focused. |
| `OnDrag(f)` | Pointer drag deltas. |
| `Drag(start)`, `OnDragStart(f)`, `OnDrop(f)` | Drag-and-drop source and target. |
| `CursorPointer()`, `CursorText()`, ... | Mouse cursor. |
| `Disabled(bool)`, `DisabledStyle(f)` | Disabled state and styling. |
| `Tooltip(text)`, `TooltipShowDelay(ms)` | Hover tooltip. |

All handlers receive the window, so they can refresh, focus, stop propagation or
open a prompt. The event surface is documented in [Events and input](events.md).

### State styles

```go
button := elements.NewDiv().
	ID(elements.ButtonID("primary")).
	Px_4().Py_2().Rounded_Md().
	BgColor(blue).
	Hover(func(s *style.StyleRefinement) { s.BgColor(blueLight) }).
	Active(func(s *style.StyleRefinement) { s.BgColor(blueDark) }).
	FocusStyle(func(s *style.StyleRefinement) { s.Border_2().BorderColor(white) }).
	DisabledStyle(func(s *style.StyleRefinement) { s.Opacity(0.5) }).
	CursorPointer().
	Child(elements.NewText("Save"))
```

Styles are refinements, not replacements: `Hover` can change only the
background and leave everything else inherited. See [Styling](styling.md).

### Groups

Group styles let a parent react to a child's state:

```go
row := elements.NewDiv().
	Group("row").
	BgColor(surface).
	Hover(func(s *style.StyleRefinement) { s.BgColor(hover) }).
	Child(elements.NewDiv().
		GroupHover("row", func(s *style.StyleRefinement) { s.TextColor(accent) }).
		Child(elements.NewText("Reveal actions on hover")))
```

`GroupHover`, `GroupActive` and `GroupDragOver` apply while any member of the
named group is in that state.

### Accessibility

`Div` records an accessibility node from its annotations:

```go
elements.NewDiv().
	A11y(core.AccessibilityButton, "Save document").
	AriaKeyshortcuts("ctrl+s").
	Disabled(!canSave).
	Child(elements.NewText("Save"))
```

The generic `A11y(role, label)` sets the role and accessible name. Specialized
`Aria*` methods set states such as `AriaExpanded`, `AriaSelected`,
`AriaDisabled`, `AriaLevel`, `AriaValue` and `AriaLive`. Custom actions can be
registered with `OnA11yAction`.

The recorded tree is available through `w.RecordedAccessibility()` for tests and
bridges. Exposing it to OS assistive technology depends on the backend; see
[Platforms](platform.md).

## Text

`elements.NewText(value)` creates a text element. Text inherits font, size,
weight, color, line height and wrapping from the surrounding container style.
`WithTextColor` overrides the color for one element.

```go
elements.NewDiv().
	TextSize(geometry.PixelsLength(geometry.Px(16))).
	LineHeight(geometry.RelativeDefinite(1.4)).
	TextColor(text).
	Child(elements.NewText("Inherited body text")).
	Child(elements.NewText("Accent").WithTextColor(accent))
```

Text-specific features:

| Method | Effect |
| --- | --- |
| `WithTextColor(c)` | Override the text color. |
| `WithRuns(runs)` | Explicit styled spans (font, color, decorations). |
| `WithDefaultHighlights(base, ranges)` | Build runs from a base style plus range overlays. |
| `WithCaret(byteIndex, color)` | Paint a caret at a byte offset. |
| `WithMarkedRange(marked, selected)` | IME preedit and selection highlighting. |
| `WithWidth(px)` | Give wrapped text a definite layout width. |
| `TextLayout()` | Read the measured layout after prepaint. |
| `Layout()` | Read the shaped `text.LineLayout` after paint. |

### Rich text with runs

Runs are indexed by UTF-8 byte length. The lengths must cover the string exactly.

```go
value := "Error: file not found"
runs := []text.TextRun{
	{Len: 6, Font: uiFont.Bold(), Color: red},
	{Len: len(value) - 6, Font: uiFont, Color: text},
}
elements.NewText(value).WithRuns(runs)
```

`TextRun` carries `Len`, `Font`, `Color`, `BackgroundColor`, `Underline`,
`Strikethrough` and `LetterSpacing`.

### Highlights

`TextHighlight` overlays styles on byte ranges without rebuilding runs:

```go
elements.NewText(source).WithDefaultHighlights(
	style.DefaultTextStyle(),
	[]elements.TextHighlight{
		{Start: 0, End: 5, Style: style.HighlightStyle{
			BackgroundColor: &selection,
		}},
	},
)
```

### Wrapping, truncation and alignment

Set these on the container so they inherit:

```go
elements.NewDiv().
	W(geometry.LengthFromPixels(geometry.Px(240))).
	WhitespaceNormal(). // wrap
	TextOverflow(style.TextOverflow{
		Kind: style.TextOverflowTruncate,
	}).
	TextAlignCenter().
	Child(elements.NewText("A long label that wraps and truncates"))
```

`WhitespaceNowrap`, `Truncate`, `TextEllipsis`, `TextEllipsisStart`,
`TextEllipsisMiddle` and `LineClamp(n)` are shorthands. The ellipsis variants
select `TextOverflowTruncate`, `TextOverflowTruncateStart` or
`TextOverflowTruncateMiddle` and use the default ellipsis rune.

## StyledText

`StyledText` wraps `Text` with an explicit style surface:

```go
elements.NewStyledText("mixed text").
	WithRuns(runs).
	WithHighlights(highlights).
	WithFontFamilyOverrides([]elements.FontFamilyOverride{
		{Start: 0, End: 5, Family: "Inter"},
	}).
	WithTextColor(text)
```

Use it when the content itself owns its styling, such as a code editor or a
rich-text viewer. `TextLayout()` exposes the shaped result for hit testing and
caret placement.

## Images

### `Img`

`Img` is the general image element. It loads from bytes, a path, a URI or a
callback, and supports loading and fallback views.

```go
// From an image.Image already in memory.
elements.NewImg(img).ObjectFit(style.ObjectFitCover)

// From the window's asset source.
elements.NewImgFromPath("images/logo.png").
	ObjectFit(style.ObjectFitContain).
	WithLoading(func() core.Element {
		return elements.NewText("Loading...")
	}).
	WithFallback(func() core.Element {
		return elements.NewText("Missing image")
	})
```

| Method | Effect |
| --- | --- |
| `ObjectFit(fit)` | `Fill`, `Contain`, `Cover`, `ScaleDown`, `None`. |
| `Grayscale(bool)` | Desaturate. |
| `Tint(c)` | Multiply by a color. |
| `SourcePath(path)`, `SourceURI(uri)`, `SourceLoader(fn)` | Change the source. |
| `WithLoading(fn)`, `WithFallback(fn)` | Views for load states. |
| `Extensions()` | Extensions considered image files. |

Remote URIs use the platform HTTP client, and decoding is asynchronous. The
element repaints when the image becomes available. `InvalidateImageCache(w)`
clears the decoded-image cache after changing files on disk.

### `Image`

`elements.NewImage(img)` is the simpler, synchronous image element. It supports
`Fit(mode)`, `Grayscale(bool)`, `Width` and `Height`, and is useful when the
image is already decoded and never changes.

### SVG

```go
elements.NewSvg("icons/check.svg").
	W(geometry.LengthFromPixels(geometry.Px(18))).
	H(geometry.LengthFromPixels(geometry.Px(18))).
	Recolor(accent)

elements.NewSvgFromData([]byte(svgSource)).
	W(geometry.LengthFromPixels(geometry.Px(24))).
	H(geometry.LengthFromPixels(geometry.Px(24)))
```

`Recolor` replaces the SVG's fill color, `Transformation` applies scale,
translation and rotation, and the style methods size and position the result.
SVG loading goes through the window's asset source.

## Canvas

`Canvas` hands you the element's bounds before and after layout:

```go
elements.NewCanvas(
	func(bounds geometry.Bounds[geometry.Pixels], w *core.Window) {
		// Prepaint: measure, prepare data, register hitboxes.
	},
	func(bounds geometry.Bounds[geometry.Pixels], w *core.Window) {
		w.PaintQuad(
			style.Style{Background: &background},
			bounds,
		)
	},
)
```

The paint callback can emit primitives directly through the window:
`PaintQuad`, `PaintPath`, `PaintImage`, `PaintGlyph`, `PaintDropShadow`, or draw
into `w.Scene()`. This is the supported escape hatch for charts, waveform views
and other custom visuals. See [Rendering](rendering.md).

## WebView

`WebView` is a stateful leaf element hosting a native webview
controller inside the window (WebView2 on Windows, WebKitGTK on
Linux/X11). Create one element per webview, reuse it across frames,
size it with `StyleRef` (for example `Size_Full()` inside a flex
container), and call its navigation methods whenever needed:

```go
web := elements.NewWebView()
web.StyleRef().Size_Full()
_ = web.Navigate("https://example.com") // queued until the controller exists
web.SetNavigationCompletedHandler(func(url string, success bool) { /* loaded */ })
web.SetWebMessageHandler(func(message, source string) {
	// window.ipc.postMessage(text) from the page
})
```

During prepaint the element creates the controller (when the
platform window implements `platform.WebViewProvider`), syncs its
bounds to the painted bounds intersected with the content mask, and
toggles visibility with them; painting is a no-op because the native
child window paints itself above GPUI content. `Err()` reports why
no native view is available on this platform and `Available()`
whether a controller exists; `Close()` tears it down. Deployment
requirements per OS (loader DLL next to your executable on Windows,
GTK/WebKitGTK packages on Linux, Wayland falling back to XWayland)
are covered in [Platforms](platform.md#native-webviews).

## Lists

`List` virtualizes variable-height items; `UniformList` virtualizes fixed-height
items and is faster for long logs and tables.

```go
list := elements.NewUniformList(1000, func(ix int, w *core.Window) core.Element {
	return elements.NewDiv().
		Flex().ItemsCenter().H(geometry.LengthFromPixels(geometry.Px(28))).
		Px_3().
		Child(elements.NewText(fmt.Sprintf("Row %d", ix)))
})

elements.NewDiv().
	Flex1().
	Child(list)
```

Only visible items are laid out and painted, so a million-row list is practical
as long as the item height is fixed.

### List controls

| Element | Method | Effect |
| --- | --- | --- |
| `List` | `ScrollTo(ix)` | Scroll an item into view. |
| `List` | `ScrollToStrategy(ix, strategy)` | Choose the alignment strategy. |
| `List` | `FollowBottom()` / `Unfollow()` | Tail-follow mode for logs. |
| `List` | `WithScrollbar()` | Draw a scrollbar. |
| `List` | `OnScrollHandler(f)` | Observe logical scroll offsets. |
| `UniformList` | `TrackScroll(handle)` | Drive scrolling externally. |
| `UniformList` | `Overdraw(n)` | Render extra rows outside the viewport. |
| `UniformList` | `YFlipped(bool)` | Anchor the list at the bottom. |
| `UniformList` | `AddDecoration(d)` | Paint custom decorations. |
| `UniformList` | `VisibleRange()` | Read the visible index range. |

### External list state

`ListState` keeps item heights and scroll position outside the element, which is
useful when the list must survive tree rebuilds or be controlled by buttons:

```go
state := elements.NewListState(1000, elements.ListAlignmentTop, geometry.Px(200))
list := elements.NewListWithState(state, func(ix int, w *core.Window) core.Element {
	return row(ix)
})

// Later, from a handler:
state.ScrollToEnd()
state.Splice(start, end, count) // items changed
state.SetFollowMode(elements.FollowTail)
```

`UniformListScrollHandle` is the equivalent for uniform lists:

```go
scroll := elements.NewUniformListScrollHandle()
list := elements.NewUniformList(1000, row).TrackScroll(scroll)

scroll.ScrollToItem(500, elements.ScrollCenter)
```

### Scroll containers

A plain `Div` can scroll its overflow. Track the offset with a `ScrollHandle`:

```go
scroll := elements.NewScrollHandle()

pane := elements.NewDiv().
	ID(elements.ButtonID("pane")).
	OverflowYScroll().
	TrackScroll(scroll).
	Child(longContent)

// Later:
scroll.ScrollToBottom()
```

## Overlays

### Anchored

`Anchored` positions a child relative to another element's bounds, a window
corner or a point:

```go
elements.NewAnchored(menu).
	AnchorCorner(style.AnchorCornerBottomLeft).
	Attach(buttonBounds, style.AnchorCornerBottomLeft).
	Offset(geometry.PointPixels(0, 4))
```

`RegisterAnchor(w, id, element)` records an element so `Anchor(id)` can refer to
it by key. `SnapToWindow(true)` keeps the overlay inside the window.

### Deferred

`Deferred` paints a subtree after the normal tree, which is how tooltips,
dropdowns and drag previews stay above siblings without reordering the tree:

```go
elements.NewDeferred(popover).WithPriority(10)
```

Higher priorities paint later. `AutoDeferredPriority()` picks a value that keeps
the child above its ancestors.

### Tooltips

The simplest tooltip is a `Div` method:

```go
elements.NewDiv().
	Tooltip("Save the document").
	TooltipShowDelay(300).
	Child(elements.NewText("Save"))
```

For custom content, use `TooltipBuilder(func(w) core.Element)` or the standalone
`elements.NewTooltip(text)` element.

## ContainerQuery

`ContainerQuery` defers rendering until the container size is known, which is how
you build responsive layouts without media queries:

```go
elements.NewContainerQuery(func(size geometry.Size[geometry.Pixels], w *core.Window) core.Element {
	if size.Width < geometry.Px(600) {
		return compactLayout()
	}
	return wideLayout()
})
```

The element fills its parent by default. Use `q.StyleRef().W(...)` and
`H(...)` to size it differently. The callback receives the resolved size in
logical pixels and runs after layout, during prepaint, because the contents
cannot influence the size that is being measured.

## MenuBar

`elements.NewMenuBar()` renders the window's current application menu:

```go
w.SetAppMenu([]core.Menu{
	core.NewMenu("File", core.MenuHandler("Quit", func(w *core.Window) { w.PlatformWindow().Close() })),
})

elements.NewDiv().
	Flex().FlexCol().Size_Full().
	Child(elements.NewMenuBar()).
	Child(content)
```

See [Applications and windows](windows.md#application-menus) for the menu model.

## Custom elements

Implement the four methods when a built-in element cannot express a visual or an
interaction. `RequestLayout` registers the layout node; `Prepaint` receives the
resolved bounds; `Paint` emits primitives.

```go
type gauge struct {
	id    core.ElementId
	value float32
}

func NewGauge(name string, value float32) *gauge {
	return &gauge{id: core.NameElementId("gauge-" + name), value: value}
}

func (g *gauge) ElementID() core.ElementId { return g.id }

func (g *gauge) RequestLayout(w *core.Window) {
	w.RequestMeasuredLayout(style.DefaultStyle(),
		func(layout.SizeDimension, layout.AvailableSpace) layout.SizeResult {
			return layout.SizeResult{Width: 160, Height: 8}
		})
}

func (g *gauge) Prepaint(w *core.Window, bounds geometry.Bounds[geometry.Pixels]) {}

func (g *gauge) Paint(w *core.Window) {
	b := w.ElementBounds(g)

	trackBG := gc.SolidBackground(track)
	barBG := gc.SolidBackground(bar)

	trackStyle := style.DefaultStyle()
	trackStyle.Background = &trackBG
	barStyle := style.DefaultStyle()
	barStyle.Background = &barBG

	fill := b
	fill.Size.Width = geometry.Px(float32(b.Size.Width) * g.value)
	w.PaintQuad(trackStyle, b)
	w.PaintQuad(barStyle, fill)
}
```

Give each instance a unique id; a named id shared by two elements makes them
the same element for state, hit testing and animation. `layout.SizeResult`,
`layout.SizeDimension` and `layout.AvailableSpace` are low-level. Most custom
visuals are better served by `Canvas`, which avoids implementing layout. A
custom element is appropriate when the element itself must be a layout
participant with intrinsic sizing; implement `layout.Measured` as well when the
measurement should live on the element instead of in a closure.

## Next steps

- [Layout](layout.md): the full sizing and flexbox surface.
- [Styling](styling.md): every visual property.
- [Events and input](events.md): handler semantics and propagation.
- [Rendering](rendering.md): paint primitives and scenes.
