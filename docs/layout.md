# Layout

Every visible thing is a box. Layout decides where each box goes and how large
it is. go-gpui gives you one box, `Div`, and a set of layout properties on it:
flexbox for most screens, grid for two-dimensional arrangements, block flow for
documents, and absolute positioning for overlays.

This page covers the layout model, the units, and the builder methods that
control it. Styling is covered in [Styling](styling.md); text layout in
[Text and fonts](text.md).

## The layout model

The window lays out the element tree top-down. A parent proposes a size to each
child, the child chooses a size, and the parent places it. Three things happen
during that pass:

1. **Intrinsic measurement.** Text and other measured leaves report a minimum
   and maximum content size.
2. **Constraint resolution.** Width and height are resolved from lengths,
   percentages, minimum and maximum bounds, aspect ratio and flex rules.
3. **Placement.** The parent positions children according to its display mode,
   alignment and gap.

The result is a rectangle per element in logical pixels. Paint and hit testing
use those rectangles.

## Units

Lengths are typed, which prevents accidental mixing of logical pixels, rems and
fractions.

| Unit | Type | Constructor | Meaning |
| --- | --- | --- | --- |
| Logical pixel | `geometry.Pixels` | `geometry.Px(12)` | One device-independent pixel. |
| rem | `geometry.Rems` | `geometry.RemsFrom(1.5)` | A multiple of the window rem size, 16 px by default. |
| Fraction | `geometry.DefiniteLength` | `geometry.RelativeDefinite(0.5)` | A fraction of the parent's size. |
| Percentage | `geometry.Percentage` | `geometry.PercentageFrom(50)` | Same idea, expressed in percent. |
| Auto | `geometry.Length` | `geometry.AutoLength()` | Let layout decide. |
| Device pixel | `geometry.DevicePixels` | `geometry.DevicePx(2)` | Physical pixels, mostly for backend code. |

Convert an absolute value into a style length with `LengthFromPixels` or
`LengthFromRems`; wrap a definite value with `LengthFromDefinite`:

```go
w := geometry.LengthFromPixels(geometry.Px(240))       // 240 px
h := geometry.LengthFromRems(geometry.RemsFrom(10))    // 10 rem
```

### The numeric scale

Most layout properties have Tailwind-style numeric methods. The suffix is a
multiple of 0.25 rem, so `_4` is 1 rem and, with the default 16 px rem, 16 px:

| Method | Value |
| --- | --- |
| `P_1` | 4 px |
| `P_2` | 8 px |
| `P_4` | 16 px |
| `P_8` | 32 px |
| `Px_4` | 16 px horizontal padding |
| `Px_1` | 4 px horizontal padding |
| `Gap_3` | 12 px gap |

The `p` suffix means a fractional value: `P_2p5` is 10 px, `H_3p5` is 14 px.
The `Px_` family is the horizontal-axis variant of the same scale, not a pixel
value: `Px_4` is 1 rem of horizontal padding, while `P_4` is 1 rem on every
side. The single-pixel shorthands are spelled `W_Px()`, `H_Px()` and `Px_Px()`,
and the raw constructor is `Px(n)`.

Raw forms take a typed length, so they are not limited to the scale:

```go
elements.NewDiv().P(geometry.RemsDefinite(geometry.RemsFrom(1))).W(geometry.LengthFromPixels(geometry.Px(320)))
```

Prefer the scale for consistency and the raw form for computed values.

### rem and the window

One rem is `Window.RemSize()`, 16 logical pixels unless changed. The base can be
set on the window or scoped:

```go
w.SetRemSize(geometry.Px(14))          // dense UI
w.WithRemSize(geometry.Px(18), func() {
	// Elements built inside this callback use 18 px as 1 rem.
})
```

All numeric methods resolve against the rem size of the window doing layout, so
a user interface can scale without rewriting every style.

## Display

`Div` renders as a flex container by default: `display: flex`, direction row.
Switch modes explicitly when you mean something else.

| Method | Display |
| --- | --- |
| `Flex()` | Flex container. The default. |
| `Block()` | Block flow: children stack vertically, normal document flow. |
| `Grid()` | Grid container. |
| `Hidden()` | Removed from layout and paint. |
| `Invisible()` | Keeps its layout box, paints nothing. |

`Hidden` and `Invisible` answer different questions. Use `Hidden` when the
element should not occupy space, for example a collapsible section. Use
`Invisible` when the space must stay reserved, for example to avoid a layout
shift while a popover loads.

## Sizing

### Width and height

```go
elements.NewDiv().
	W(geometry.LengthFromPixels(geometry.Px(320))).
	H(geometry.LengthFromPixels(geometry.Px(200))).
	MinH(geometry.LengthFromPixels(geometry.Px(48))).
	MaxW(geometry.LengthFromDefinite(geometry.RelativeDefinite(0.8)))
```

| Method | Meaning |
| --- | --- |
| `W(l)`, `H(l)` | Preferred width and height. |
| `MinW(l)`, `MinH(l)` | Minimum size. |
| `MaxW(l)`, `MaxH(l)` | Maximum size. |
| `Size_Full()` | Width and height 100% of the parent. |
| `W_Full()`, `H_Full()` | One axis at 100%. |
| `Size_Auto()` | Content-based size on both axes. |
| `W_Px()`, `H_Px()` | One logical pixel. |
| `AspectSquare()` | Width equal to height. |
| `AspectRatio(16.0/9.0)` | Preferred ratio. |

Auto is the default for both axes. In a row, an auto-width child is sized by its
content; width is not stretched by default. `W_Full()` and `Size_Full()` opt
into filling the parent.

### Percentage and fraction lengths

`W_1_2`, `W_1_3`, `W_2_3`, `W_1_4`, `W_3_4` and the rest of the fractional
scale are fractions of the parent's content box. For a computed fraction use
`geometry.LengthFromDefinite(geometry.RelativeDefinite(0.5))`.

Percentages resolve at layout time. If the parent size is indefinite, a
percentage cannot resolve and layout falls back to the child's content size.

## Flexbox

A flex container distributes children along one axis.

```go
toolbar := elements.NewDiv().
	Flex().ItemsCenter().JustifyBetween().Gap_2().
	Px_4().Py_2().
	Child(elements.NewText("Project")).
	Child(actions)
```

### Direction

| Method | Main axis |
| --- | --- |
| `FlexRow()` / `Flex()` | Left to right. The default. |
| `FlexCol()` | Top to bottom. |
| `FlexRowReverse()` | Right to left. |
| `FlexColReverse()` | Bottom to top. |

`Row(...)` and `Column(...)` from the root package are shorthands that also set
the direction.

### Main-axis distribution

| Method | Effect |
| --- | --- |
| `JustifyStart()` | Pack at the start. |
| `JustifyEnd()` | Pack at the end. |
| `JustifyCenter()` | Center the group. |
| `JustifyBetween()` | First and last at the edges, equal gaps between. |
| `JustifyAround()` | Equal space around each child. |
| `JustifyEvenly()` | Equal space between and around. |

### Cross-axis alignment

| Method | Effect |
| --- | --- |
| `ItemsStart()`, `ItemsCenter()`, `ItemsEnd()` | Align children on the cross axis. |
| `ItemsStretch()` | Stretch children to fill the cross axis. This is the flex default. |
| `ItemsBaseline()` | Align text baselines where supported. |
| `SelfStart()`, `SelfCenter()`, `SelfEnd()`, `SelfStretch()` | Override alignment for one child. |

### Grow, shrink and basis

A flex item starts at `FlexBasis` (auto by default), then absorbs free space
according to `FlexGrow` and gives up space according to `FlexShrink`.

```go
sidebar := elements.NewDiv().W(geometry.LengthFromPixels(geometry.Px(220))).FlexShrink0()
content := elements.NewDiv().Flex1()
```

| Method | CSS equivalent |
| --- | --- |
| `FlexGrow(1)` | `flex-grow: 1` |
| `FlexGrow0()`, `FlexGrow1()` | Common values. |
| `FlexShrink(0)`, `FlexShrink0()` | Do not shrink below the preferred size. |
| `FlexBasis(l)` | Initial main size. |
| `Flex1()` | `flex: 1 1 0` — grow to fill, ignore content size for the base. |
| `FlexAuto()` | `flex: 1 1 auto` — grow from the content size. |
| `FlexInitial()` | `flex: 0 1 auto`. |
| `FlexNone()` | `flex: none` — fixed at the preferred size. |

`Flex1()` is the usual way to make the middle pane fill the remaining space.

### Wrapping

`FlexWrap()` allows children to move onto new lines; `FlexWrapReverse()` adds
lines in the reverse cross direction; `FlexNowrap()` is the default.

## Gap

`Gap(n)` sets both axes. `GapX(n)` and `GapY(n)` set one axis. Gap is spacing
between children only; it does not add padding around the container. Use `P_*`
for that.

```go
elements.NewDiv().Flex().FlexCol().Gap_3().P_4()
```

## Padding and margin

Padding is inside the border. Margin is outside it.

| Family | Methods |
| --- | --- |
| All sides | `P_4`, `M_4` |
| Horizontal | `Px_4`, `Mx_4` |
| Vertical | `Py_4`, `My_4` |
| Individual | `Pt_4`, `Pr_4`, `Pb_4`, `Pl_4` and `Mt_4`, `Mr_4`, `Mb_4`, `Ml_4` |
| Negative margin | `M_Neg_2`, `Mt_Neg_4` |
| Auto margin | `M_Auto`, `Mx_Auto` |

Auto margins absorb free space and are a compact way to push a child to one
side:

```go
header := elements.NewDiv().
	Flex().ItemsCenter().Px_4().
	Child(title).
	Child(elements.NewDiv().Ml_Auto().Child(actions))
```

## Position

Elements are relative-positioned in flow by default. `Absolute()` removes an
element from flow and places it against its containing block.

```go
badge := elements.NewDiv().
	Absolute().Top(geometry.LengthFromPixels(geometry.Px(8))).Right(geometry.LengthFromPixels(geometry.Px(8))).
	W(geometry.LengthFromPixels(geometry.Px(8))).
	H(geometry.LengthFromPixels(geometry.Px(8))).
	Rounded_Full()
```

| Method | Meaning |
| --- | --- |
| `Absolute()` | Out of flow; positioned by insets. |
| `Relative()` | In flow; insets shift it visually without affecting siblings. |
| `Top(l)`, `Right(l)`, `Bottom(l)`, `Left(l)` | Edge offsets. |
| `Inset(l)` | All four edges. |
| `Inset_0()` | Fill the containing block. |

An absolutely positioned element is laid out relative to the nearest ancestor
that establishes a containing block. In practice, position it inside the `Div`
you want it anchored to, and that `Div` should be the positioned ancestor
(relative is enough).

A common overlay:

```go
elements.NewDiv().
	Relative().
	Child(content).
	Child(elements.NewDiv().
		Absolute().Inset_0().
		BgColor(gc.RGBA(0x00000080).Hsla()).
		Child(spinner))
```

## Grid

Grid is for rows and columns that must line up across children.

```go
board := elements.NewDiv().
	Grid().GridCols(3).GridRows(2).Gap_4().
	Child(card1).Child(card2).Child(card3).
	Child(card4).Child(card5).Child(card6)
```

| Method | Meaning |
| --- | --- |
| `GridCols(n)` | `n` equal columns. |
| `GridRows(n)` | `n` equal rows. |
| `GridColsMinContent(n)` | `n` columns sized to their minimum content. |
| `GridColsMaxContent(n)` | `n` columns sized to their maximum content. |
| `Grid()` | Switch display to grid. |

Placement follows source order: children fill the first row, then the next. Grid
support covers the common cases; subgrid, named lines, masonry and named areas
are not part of the layout engine. For a two-dimensional arrangement with
precise placement, absolute positioning or nested flex rows are also valid.

## Overflow and scrolling

Overflow is per axis and defaults to visible. A scroll container clips its
content and handles wheel and touch scrolling.

```go
pane := elements.NewDiv().
	ID(elements.ButtonID("pane")).
	OverflowYScroll().
	Flex().FlexCol().
	Child(longContent)
```

| Method | Effect |
| --- | --- |
| `OverflowHidden()` | Clip both axes. |
| `OverflowScroll()` | Scroll both axes. |
| `OverflowXHidden()`, `OverflowYHidden()` | Clip one axis. |
| `OverflowXScroll()`, `OverflowYScroll()` | Scroll one axis. |
| `StyleRef().OverflowFadeY(l)` | Fade clipped content near the edges. |
| `ScrollbarWidth(l)` | Reserve space for a scrollbar. |

Pair a scroll container with a `ScrollHandle` when code needs to control the
offset or observe it:

```go
scroll := elements.NewScrollHandle()
pane := elements.NewDiv().
	OverflowYScroll().
	TrackScroll(scroll).
	Child(content)

scroll.ScrollToBottom()
```

`TrackScroll` is covered in [Elements](elements.md#scroll-containers).

## Responsive layout

There are no media queries. Use a `ContainerQuery` to branch on the size the
container actually received:

```go
elements.NewContainerQuery(func(size geometry.Size[geometry.Pixels], w *core.Window) core.Element {
	if size.Width < geometry.Px(720) {
		return narrowLayout()
	}
	return wideLayout()
}).StyleRef().Size_Full()
```

The callback runs after layout, during prepaint, with the resolved size in
logical pixels. Because the contents do not exist until then, they cannot
influence the measured size.

## Debugging layout

The debug overlay shows the active renderer, frame statistics and per-frame
primitive counts:

```go
w.SetDebugOverlay(true)
```

or run an example with `--debug` / `GPUI_DEBUG=1`. To inspect the tree from a
test, read `handle.Window.RenderedHitboxes()` and
`handle.Window.ElementBounds(element)`; see [Testing](testing.md).

Layout mistakes usually show up as one of these:

- **A child collapses to zero width.** It has no content, no explicit width and
  no `Flex1`; the flex base size is zero.
- **A row overflows.** Children have intrinsic widths larger than the container
  and `FlexShrink` is zero, or wrapping is off.
- **`Size_Full` does nothing.** The parent has an indefinite size, so there is
  no percentage to resolve against.
- **Text does not wrap.** The text container has no bounded width. Give it
  `W(...)`, `MaxW(...)` or a flex constraint.

## Next steps

- [Styling](styling.md): colors, borders, shadows and state styles.
- [Elements](elements.md): text, lists, images and overlays.
- [Text and fonts](text.md): wrapping, truncation and alignment.
