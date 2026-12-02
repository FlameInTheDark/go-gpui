# Styling

Styling in go-gpui is ordinary Go: every visual property is a method on the
element, and every method returns the element so calls chain. There is no
stylesheet, no selector language and no separate build step.

This page covers colors, backgrounds, borders, corners, shadows, opacity, text
appearance, cursors, and the state and group styles that make controls feel
alive.

## How styles compose

Each element carries a `style.StyleRefinement`: a partial style where every
field is optional. A refinement is *applied on top of* inherited values during
layout and paint.

- Text properties (color, family, size, weight, line height, alignment,
  wrapping, tracking, decoration) are **inherited** by descendants.
- Layout and box properties (size, padding, background, border, radius,
  shadow, opacity) apply to the element itself.
- A state style (`Hover`, `Active`, `FocusStyle`, `DisabledStyle`) is another
  refinement applied only while that state is active. Unset properties keep
  their base value.

This means you can set a base text color once on a root container and override
only the accent color on a single label.

```go
root := elements.NewDiv().
	BgColor(gc.RGB(0x0f172a).Hsla()).
	TextColor(gc.RGB(0xe2e8f0).Hsla()).
	Font(font.New("Inter")).
	TextSize(geometry.PixelsLength(geometry.Px(14))).
	Child(elements.NewText("Inherited")).
	Child(elements.NewText("Accent").WithTextColor(gc.RGB(0x38bdf8).Hsla()))
```

If a property has no forwarder on `Div`, reach the refinement directly:

```go
d := elements.NewDiv()
d.StyleRef().SetRingColor(geometry.Px(2), accent)
```

## Colors

`color.Rgba` and `color.Hsla` are the two color types. Most APIs take `Hsla`.

```go
import gc "github.com/FlameInTheDark/go-gpui/color"

blue := gc.RGB(0x3b82f6)          // Rgba from 0xRRGGBB
blueA := gc.RGBA(0x3b82f680)      // Rgba with alpha
opaque := blueA.Opaque()
faded := blueA.Opacity(0.5)

h := gc.HSLA(210.0/360.0, 0.9, 0.55, 1.0) // hue in [0,1]
```

`RGB(hex)` takes `0xRRGGBB`; `RGBA(hex)` takes `0xRRGGBBAA`. Convert with
`Hsla()`. The palette also exposes `gc.Black()`, `gc.White()`, `gc.Red()`,
`gc.Green()`, `gc.Blue()`, `gc.Yellow()`, and the semantic
`gc.DarkColors()` / `gc.LightColors()` sets.

To follow the operating system's light/dark preference, read the window
appearance or use `gc.ColorsForAppearance(appearance)`.

```go
colors := gc.ColorsForAppearance(w.PlatformWindow().Appearance())
```

## Backgrounds

`BgColor` is the shorthand for a solid fill:

```go
elements.NewDiv().BgColor(gc.RGB(0x1e293b).Hsla())
```

For gradients and patterns, build a `color.Background` and pass it to `Bg`:

```go
gradient := gc.LinearGradient(
	180, // degrees
	gc.NewLinearColorStop(gc.RGB(0x312e81).Hsla(), 0),
	gc.NewLinearColorStop(gc.RGB(0x0f172a).Hsla(), 1),
)
elements.NewDiv().Bg(gradient)
```

| Constructor | Result |
| --- | --- |
| `gc.SolidBackground(c)` | Solid color. |
| `gc.LinearGradient(angle, from, to)` | Two-stop linear gradient. |
| `gc.Checkerboard(c, size)` | Checkerboard, useful behind transparency. |
| `gc.PatternSlash(c, width, interval)` | Diagonal stripe pattern. |

Gradients interpolate in sRGB by default; `Background.WithColorSpace` selects
another color space where supported.

## Borders

A border paints only when it has a non-zero width and a non-transparent color.

```go
elements.NewDiv().
	Border_1().
	BorderColor(gc.RGB(0x334155).Hsla()).
	Rounded_Md()
```

| Method | Meaning |
| --- | --- |
| `Border_1()`, `Border_2()`, ... | Width on all sides, in logical pixels. |
| `Border(l)` | Width from a typed length. |
| `BorderT_1()`, `BorderR_1()`, `BorderB_1()`, `BorderL_1()` | One side. |
| `BorderX_1()`, `BorderY_1()` | Horizontal or vertical pair. |
| `BorderColor(c)` | Color on all sides. |
| `BorderDashed()` | Dashed instead of solid. |
| `StyleRef().SetBorderDashedLength(v)`, `StyleRef().SetBorderDashedGap(v)` | Dash shape, as a multiple of the width. |

The builder forwards a single border color, which covers most interfaces.

## Corners

```go
elements.NewDiv().
	Rounded_Lg().
	Border_1().
	BorderColor(border).
	OverflowHidden() // clip children to the rounded shape
```

| Method | Radius |
| --- | --- |
| `Rounded_None()` | 0 |
| `Rounded_Sm()`, `Rounded_Md()`, `Rounded_Lg()`, `Rounded_Xl()` | Increasing steps |
| `Rounded_Full()` | Half the shorter side; a pill or circle |
| `RoundedTL_Md()`, `RoundedTR_Md()`, `RoundedBL_Md()`, `RoundedBR_Md()` | One corner |
| `RoundedT_Md()`, `RoundedB_Md()`, `RoundedL_Md()`, `RoundedR_Md()` | One side |
| `Rounded(l)` | Explicit radius from an absolute length, such as `PixelsLength(Px(6))`. |

Radii are clamped to half the shorter side at paint time. A radius does not clip
children by itself; add `OverflowHidden()` when the child content must follow
the curve.

## Shadows

Use a preset:

```go
elements.NewDiv().
	BgColor(surface).
	Rounded_Lg().
	ShadowMd()
```

Presets are `Shadow2xs`, `ShadowXs`, `ShadowSm`, `ShadowMd`, `ShadowLg`,
`ShadowXl`, `Shadow2xl`, and `ShadowNone`.

For a custom shadow, build a `style.BoxShadow`:

```go
import "github.com/FlameInTheDark/go-gpui/style"

shadow := style.NewBoxShadow(0, 8, gc.RGBA(0x00000066).Hsla()).
	WithBlurRadius(24).
	WithSpreadRadius(-4)

elements.NewDiv().BgColor(surface).Shadow([]style.BoxShadow{shadow})
```

`BoxShadow` has `OffsetX`, `OffsetY`, `BlurRadius`, `SpreadRadius` and `Inset`.
`WithInset()` creates an inner shadow. Paint order is drop shadows, background,
children, inset shadows.

## Opacity

`Opacity(v)` takes a value in `[0, 1]` and applies to the element and its
children as a group:

```go
elements.NewDiv().Opacity(0.6)
```

Opacity multiplies during paint. It does not change hit testing unless the
element is also `Disabled` or hidden.

## Rings

A ring is a solid outline painted outside the element bounds. It is useful for
focus indicators and selection:

```go
d := elements.NewDiv()
d.StyleRef().
	SetRingColor(geometry.Px(2), accent).
	SetRing(geometry.Px(2))
```

`SetRingColor(width, color)` sets both; `SetRing(width)` uses the current text
color. `InsetRing` paints inside the bounds.

## Filters

Blur is available on an element's own content and on the backdrop behind it:

```go
d := elements.NewDiv()
d.StyleRef().FilterBlur(geometry.Px(4))
d.StyleRef().BackdropBlur(geometry.Px(12))
```

Backdrop blur requires backend support; when unsupported, the element paints
normally. Filters are applied to the subtree, so keep them on small surfaces.

## Text appearance

Text style is inherited, so set it on a container or on the text element
itself. The `Text` element exposes a smaller API; containers expose the full
text surface.

```go
elements.NewDiv().
	FontFamily("Inter").
	FontWeight(font.WeightSemibold).
	TextSize(geometry.PixelsLength(geometry.Px(15))).
	LineHeight(geometry.RelativeDefinite(1.45)).
	TextColor(gc.RGB(0xe5e7eb).Hsla()).
	Child(elements.NewText("Body text"))
```

| Method | Meaning |
| --- | --- |
| `FontFamily(name)` | Family name. |
| `Font(font.Font)` | Full descriptor: family, weight, width, style, features, fallbacks. |
| `FontWeight(w)` | `font.WeightNormal`, `font.WeightSemibold`, `font.BOLD`, ... |
| `FontWidth(w)` | Width percentage; `font.WidthNormal` is 100. |
| `Italic()` | Italic style. |
| `TextSize(l)` | Font size as an absolute length; `PixelsLength(Px(14))`. |
| `LineHeight(l)` | A fraction multiplies the font size. |
| `LetterSpacing(px)` | Extra advance between characters. |
| `TextColor(c)` | Foreground color. |
| `TextBg(c)` | Background behind glyphs. |
| `TextTransform(t)` | `TextTransformUppercase`, `Lowercase`, `Capitalize`. |

The named size scale is also available: `TextXs`, `TextSm`, `TextBase`,
`TextLg`, `TextXl`, `Text2xl`, and so on.

### Decorations

```go
elements.NewDiv().
	Underline().
	TextDecorationColor(accent).
	TextDecorationWavy().
	TextDecoration2()
```

| Method | Effect |
| --- | --- |
| `Underline()`, `LineThrough()` | Add a decoration. |
| `TextDecorationNone()` | Remove decorations. |
| `TextDecorationColor(c)` | Line color. |
| `TextDecorationSolid()`, `TextDecorationWavy()` | Line style. |
| `TextDecoration1()`, `TextDecoration2()`, `TextDecoration4()` | Line thickness. |

### Wrapping, truncation and alignment

These are text properties; they inherit like the rest of the text style.

```go
elements.NewDiv().
	W(geometry.LengthFromPixels(geometry.Px(220))).
	WhitespaceNormal().
	TextEllipsis().
	TextAlignCenter().
	Child(elements.NewText("A long label that wraps and then truncates"))
```

| Method | Effect |
| --- | --- |
| `WhitespaceNormal()` | Wrap at word boundaries. |
| `WhitespaceNowrap()` | Never wrap. |
| `Truncate()` | One line ending in an ellipsis. |
| `TextEllipsis()` | Ellipsis at the end. |
| `TextEllipsisStart()`, `TextEllipsisMiddle()` | Ellipsis at the start or in the middle. |
| `TextOverflow(style.TextOverflow{...})` | Custom truncation kind and affix. |
| `LineClamp(n)` | Show at most `n` lines. |
| `TextAlignLeft()`, `TextAlignCenter()`, `TextAlignRight()` | Horizontal alignment. |

Wrapping needs a bounded width: set `W`, `MaxW`, or a flex constraint on the
text or its container.

## Cursors

```go
elements.NewDiv().CursorPointer()
elements.NewDiv().CursorText()
elements.NewDiv().CursorNotAllowed()
```

`CursorDefault`, `CursorPointer`, `CursorText`, `CursorNotAllowed`,
`CursorMove`, `CursorColResize` and `CursorRowResize` are the common shapes.
`Cursor(style.MouseCursor)` accepts a raw cursor value. The window applies the
hovered cursor through the platform's cursor service.

## State styles

State styles are refinements applied while a state is active. The element owns
the state; you describe the appearance.

```go
button := elements.NewDiv().
	ID(elements.ButtonID("save")).
	Px_4().Py_2().Rounded_Md().
	BgColor(blue).
	TextColor(gc.White()).
	Hover(func(s *style.StyleRefinement) {
		s.BgColor(blueHover)
	}).
	Active(func(s *style.StyleRefinement) {
		s.BgColor(bluePressed)
	}).
	FocusStyle(func(s *style.StyleRefinement) {
		s.Border_2().BorderColor(gc.White())
	}).
	DisabledStyle(func(s *style.StyleRefinement) {
		s.Opacity(0.5)
	}).
	Disabled(!enabled).
	CursorPointer().
	Child(elements.NewText("Save"))
```

| Method | Active while |
| --- | --- |
| `Hover(f)` | The pointer is over the element. |
| `Active(f)` | The pointer is pressed on the element. |
| `FocusStyle(f)` | The element or a descendant has keyboard focus. |
| `DisabledStyle(f)` | `Disabled(true)` is set. |
| `DragOverStyle(f)` | A compatible drag hovers the element. |

State styles are not mutually exclusive; later application wins where they
overlap. Keep each refinement focused on the properties that actually change.

### Transitions

State changes can animate colors instead of snapping:

```go
button := button.Transition(style.Transition{
	DurationMS: 140,
	Properties: style.TransitionColor | style.TransitionBorderColor,
})
```

`TransitionProperty` values are `TransitionColor`, `TransitionBorderColor`,
`TransitionTextColor` and `TransitionOpacity`. A zero duration or zero property
set disables the transition. `Easing` defaults to ease-in-out; supply
`func(t float32) float32` to change it.

Text color transitions apply to descendant text as well, which is why a button
can fade its label together with its background.

### Group styles

A parent can expose a named state so descendants can react to it:

```go
card := elements.NewDiv().
	Group("card").
	BgColor(surface).
	Hover(func(s *style.StyleRefinement) { s.BgColor(surfaceHover) }).
	Child(elements.NewDiv().
		GroupHover("card", func(s *style.StyleRefinement) {
			s.TextColor(accent)
		}).
		Child(elements.NewText("Show actions on hover")))
```

`GroupActive` and `GroupDragOver` work the same way. A group is identified by a
string; any number of descendants can observe it.

## Selection and accessibility states

Accessibility state is styling-adjacent: set it on the element that owns the
semantics.

```go
elements.NewDiv().
	A11y(core.AccessibilityCheckBox, "Enable notifications").
	AriaSelected(enabled).
	AriaDisabled(!available).
	Child(elements.NewText("Notifications"))
```

The visual state remains your responsibility. A common pattern is to derive
colors and marks from the same boolean you pass to `AriaSelected`, so sighted
and assistive users see the same truth.

## A small theme

Centralizing color and text values pays off immediately:

```go
type theme struct {
	bg, surface, border, text, dim, accent gc.Hsla
}

func darkTheme() theme {
	return theme{
		bg:      gc.RGB(0x0f172a).Hsla(),
		surface: gc.RGB(0x1e293b).Hsla(),
		border:  gc.RGB(0x334155).Hsla(),
		text:    gc.RGB(0xe2e8f0).Hsla(),
		dim:     gc.RGB(0x94a3b8).Hsla(),
		accent:  gc.RGB(0x38bdf8).Hsla(),
	}
}

func (t theme) root(children ...core.Element) *elements.Div {
	return elements.NewDiv().
		Flex().FlexCol().Size_Full().
		BgColor(t.bg).TextColor(t.text).
		Children(children...)
}
```

Pass the theme to render functions or store it on the view. Avoid package-level
mutable themes if windows can have different appearances; derive a theme per
window from `ColorsForAppearance`.

## Next steps

- [Layout](layout.md): where boxes go.
- [Elements](elements.md): the element vocabulary.
- [Text and fonts](text.md): shaping, runs, carets and custom fonts.
- [Animation](animation.md): transitions, springs and animated elements.
