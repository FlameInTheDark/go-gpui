# Text and fonts

Text is measured, shaped and painted by a pure-Go text stack. You normally
interact with it through `elements.Text`, `elements.StyledText` and the text
properties on `Div`. The lower-level `text` and `font` packages are available
for editors, custom drawing and measurement.

This page covers styled text, runs, highlights, carets, measurement, fonts,
wrapping and the patterns for building an input control.

## The text elements

| Element | Constructor | Use |
| --- | --- | --- |
| `Text` | `elements.NewText(s)` | A single styled string. |
| `StyledText` | `elements.NewStyledText(s)` | Runs, highlights and per-range font overrides. |
| `InteractiveText` | `elements.NewInteractiveText(id, styled)` | Click and hover by byte index. |

`Text` inherits the surrounding text style. Style the container, or use the
small `Text` API:

```go
elements.NewDiv().
	FontFamily("Inter").
	FontWeight(font.WeightMedium).
	TextSize(geometry.PixelsLength(geometry.Px(15))).
	LineHeight(geometry.RelativeDefinite(1.45)).
	TextColor(gc.RGB(0xe5e7eb).Hsla()).
	Child(elements.NewText("Inherited style"))
```

`Text` itself exposes `WithTextColor`, `WithWidth`, `WithRuns`, `WithCaret`,
`WithMarkedRange` and `WithDefaultHighlights`. Everything else comes from the
container's inherited style. See [Styling](styling.md#text-appearance) for the
full property list.

### Width and wrapping

Text wraps at the width it is given. A text element with an unbounded width
does not wrap, because there is no wrap width to compute against:

```go
elements.NewDiv().
	W(geometry.LengthFromPixels(geometry.Px(260))).
	Child(elements.NewText("A long paragraph that wraps at 260 pixels."))
```

`WithWidth` pins the width of the text element itself. `WhitespaceNowrap`
disables wrapping, and `TextEllipsis` truncates with an ellipsis instead:

```go
elements.NewDiv().
	W(geometry.LengthFromPixels(geometry.Px(180))).
	WhitespaceNowrap().
	TextEllipsis().
	Child(elements.NewText("A very long label that is cut off"))
```

`TextEllipsisStart` and `TextEllipsisMiddle` cut at other positions.
`LineClamp(n)` limits wrapped text to `n` lines. Truncation is a style
property, so it applies to descendants as well.

## Runs

A run is a byte range with its own font and decorations. Run lengths are
**UTF-8 byte counts**, not rune counts, which matches how the text stack indexes
text everywhere.

```go
value := "Hello world"
runs := []text.TextRun{
	{Len: len("Hello"), Font: font.New("Inter"), Color: gc.RGB(0xffffff).Hsla()},
	{Len: len(" "), Font: font.New("Inter"), Color: gc.RGB(0xffffff).Hsla()},
	{Len: len("world"), Font: font.New("Inter").Bold(), Color: gc.RGB(0x38bdf8).Hsla()},
}
elements.NewText(value).WithRuns(runs)
```

Each `TextRun` carries:

| Field | Meaning |
| --- | --- |
| `Len` | UTF-8 bytes covered by the run. |
| `Font` | Full font descriptor. |
| `Color` | Foreground color. |
| `BackgroundColor` | Optional background behind the glyphs. |
| `Underline`, `Strikethrough` | Optional decorations. |
| `LetterSpacing` | Extra advance in logical pixels. |

The runs must cover the whole string in order. A common mistake is to use
`len([]rune(...))`; that under-counts multi-byte characters and shifts every
later run.

`StyledText.WithFontFamilyOverrides` is a shorter path when only the family
changes:

```go
elements.NewStyledText("const x = 1").
	WithFontFamilyOverrides([]elements.FontFamilyOverride{
		{Start: 0, End: 5, Family: "monospace"},
	})
```

## Highlights

A highlight overlays a partial style on a byte range without changing the
shaped text. It is the editor primitive for selections, search matches and
diagnostics.

```go
selectionColor := gc.RGB(0x2563eb).Hsla()
selection := elements.TextHighlight{
	Start: 6,
	End:   11,
	Style: style.HighlightStyle{
		BackgroundColor: &selectionColor,
	},
}
elements.NewStyledText("Hello world").WithHighlights([]elements.TextHighlight{selection})
```

`HighlightStyle` fields are all optional:

| Field | Effect |
| --- | --- |
| `Color` | Blended over the text color (alpha-over), not replaced. |
| `FontWeight`, `FontWidth`, `FontStyle` | Replace the corresponding font attribute. |
| `BackgroundColor` | Replaces the text background. |
| `Underline`, `Strikethrough` | Replace the decoration. |
| `FadeOut` | Reduces text alpha; `1` makes it fully transparent. |

Highlights may overlap. Later highlights apply over earlier ones.

## Carets and IME

A caret is a byte index. It is drawn at the leading edge of the character at
that index:

```go
elements.NewText(value).
	WithCaret(caret, gc.RGB(0x38bdf8).Hsla())
```

IME composition uses a marked range and a selection range:

```go
elements.NewText(value).
	WithMarkedRange([2]int{markedStart, markedEnd}, [2]int{selStart, selEnd})
```

The marked range is underlined as composition text; the selection range paints
the selection background. When composition ends, replace the marked range with
the committed text and clear it.

## Measuring and hit testing

`Text.TextLayout()` returns the measured layout after prepaint:

```go
layout := textElement.TextLayout()
if layout.HasBounds() {
	caretPos, _ := layout.PositionForIndex(caret)
	index, _ := layout.IndexForPosition(pointer)
	lineHeight := layout.LineHeight()
	_, _, _ = caretPos, index, lineHeight
}
```

| Method | Result |
| --- | --- |
| `Bounds()` | Painted bounds in logical pixels. |
| `PositionForIndex(i)` | Caret position for byte index `i`. |
| `IndexForPosition(p)` | Byte index nearest a point. |
| `LineHeight()` | Resolved line height. |
| `LineLayouts()` | Per-line `*text.LineLayout` values. |
| `LineLayoutForIndex(i)` | The line containing a byte index. |
| `Len()` | Text length in bytes. |
| `Text()`, `WrappedText()` | Source and wrapped strings. |

The layout is valid after the first prepaint. Reading it during render, before
layout, returns the zero value; use it from an `OnPrepaint` callback or a
subsequent frame.

`InteractiveText` wraps the same layout with pointer callbacks:

```go
link := elements.NewInteractiveText(
	id,
	elements.NewStyledText("Open the documentation"),
).OnClick([][2]int{{0, 21}}, func(index int, w *core.Window) {
	openDocs()
})
```

`OnHover` and `Tooltip` receive the byte index under the pointer, which is how
a per-character tooltip is built.

## Fonts

`font.Font` is the descriptor used for shaping and as a cache key:

```go
f := font.New("Inter").
	WithWeight(font.WeightSemibold).
	WithStyle(font.StyleItalic)

f = font.New("Source Code Pro").
	WithFeatures(font.ParseFeatures("liga=0")).
	WithFallbacks(font.FallbacksFrom([]string{"Consolas", "monospace"}))
```

| Constructor | Meaning |
| --- | --- |
| `font.New(family)` | A family at normal weight and width. |
| `font.Default()` | The system default descriptor. |
| `WithWeight`, `Bold()` | Weight. |
| `WithWidth` | Width percentage, CSS `font-stretch`. |
| `WithStyle`, `Italic()` | Normal, italic or oblique. |
| `WithFeatures` | OpenType feature tags. |
| `WithFallbacks` | Ordered fallback families. |

The style layer also exposes `FontFamily(name)`, `FontWeight(w)`,
`FontWidth(w)`, `FontStyle`, `Italic()` and `Font(font.Font)`. Prefer those on
elements and reserve `font.Font` for runs and the text system.

### Family resolution

The text system resolves a family to a registered face. It understands a few
virtual names and applies a built-in fallback stack when the family is missing:

- A name containing `mono` uses the monospace stack.
- `font.SystemFamilyFor(name)` maps generic names such as `sans-serif` or
  `serif` to the platform's families.
- A missing family falls back rather than failing to shape.

If no usable face and no fallback exist, `System.FontID` returns `ok == false`.
In that case text renders nothing; check the family spelling before assuming a
layout bug.

### Loading fonts

The application owns one text system, shared by all windows. Add fonts before
opening windows:

```go
data, err := os.ReadFile("assets/Inter-Regular.ttf")
if err != nil {
	log.Fatal(err)
}
if err := application.Text.AddFonts([][]byte{data}); err != nil {
	log.Fatal(err)
}
```

| Method | Effect |
| --- | --- |
| `AddFonts([][]byte)` | Register in-memory font files. |
| `LoadDir(path)` | Register every font in a directory. |
| `AllFontNames()` | List registered families. |
| `DefaultFontID()` | The fallback face. |
| `SystemFontDirs()` | Platform font directories, for inspection. |

`NewSystemWithSystemFonts()` builds a system populated from installed fonts.
`gpui.NewApplication` does this for you and exposes the result as
`Application.Text` and `w.TextSystem()`.

### Metrics

```go
sys := w.TextSystem()
id, ok := sys.FontID(font.New("Inter"))
if ok {
	ascent := sys.Ascent(id, geometry.Px(16))
	descent := sys.Descent(id, geometry.Px(16))
	lineHeight := sys.LineHeight(id, geometry.Px(16))
	bottom := sys.BaselineOffset(id, geometry.Px(16), lineHeight)
	_ = ascent
	_ = descent
	_ = bottom
}
```

These are useful for custom drawing, caret placement and aligning text with
non-text elements.

## The shaping API

For an editor or a custom text view, shape directly:

```go
sys := w.TextSystem()
id, ok := sys.FontID(font.New("Inter"))
if !ok {
	return
}

value := "Hello, world"
line := sys.LayoutLine(value, geometry.Px(16), []text.FontRun{
	{Len: len(value), FontID: id},
})

x := line.XForIndex(7)          // pixel x of the caret before byte 7
i, ok := line.IndexForX(x)      // inverse mapping
```

`LineLayout` is immutable and cached. `XForIndex` and `IndexForX` are
bidi-aware, so they work for right-to-left text as well as left-to-right.
`ClosestIndexForX` is the forgiving variant used by pointer hit testing.

Wrapping is a second step:

```go
wrapped := &text.WrappedLineLayout{Unwrapped: line}
boundaries := wrapped.ComputeWrapBoundaries(value, geometry.Px(240), 0)

pos, ok := wrapped.PositionForIndex(12, lineHeight)
index, row, ok := wrapped.IndexForPosition(pos, lineHeight)
rows := wrapped.RowRanges(value)
```

`ComputeWrapBoundaries` returns the byte offsets where rows break;
`maxLines == 0` means unlimited. `WrapWithIndent` is a simpler string-level
wrapper for fixed-width columns such as terminals.

For punctuation-aware break opportunities without shaping:

```go
for _, offset := range text.BreakOpportunities(value) {
	_ = offset
}
```

## Building an input control

A text field is a view field for the value, a caret byte index and an element
that reports keys. The tutorial's input is a complete example; the shape is:

```go
type Input struct {
	value string
	caret int
}

func (in *Input) render(w *core.Window, update func(func(*Input))) core.Element {
	return elements.NewDiv().
		ID(elements.ButtonID("input")).
		TabStop(true).
		TrackFocus(in.focus).
		OnKeyDown(func(ev platform.KeyDownEvent, w *core.Window) {
			switch ev.Keystroke.Key {
			case "left":
				update(func(in *Input) { in.caret = prevBoundary(in.value, in.caret) })
			case "right":
				update(func(in *Input) { in.caret = nextBoundary(in.value, in.caret) })
			case "backspace":
				update(func(in *Input) { in.deleteBefore() })
			case "enter":
				update(func(in *Input) { in.commit() })
			default:
				if ch := ev.Keystroke.KeyChar; ch != "" {
					update(func(in *Input) { in.insert(ch) })
				}
			}
			w.Refresh()
		}).
		Child(elements.NewText(in.value).
			WithCaret(in.caret, caretColor))
}
```

Rules that matter:

- Move the caret on **rune boundaries**, not bytes. Use
  `utf8.DecodeLastRuneInString` / `utf8.DecodeRuneInString`.
- Use `KeyChar` for printable input so shifted characters and layouts work.
- Ignore key events while `ev.IsHeld` if you do not want auto-repeat.
- Handle `PreferCharacterInput` when an IME is active; composition arrives as
  `platform.CompositionEvent`, not as individual key presses.
- Not every character has a glyph in every font. The shaper falls back per
  rune, but a missing glyph still renders as nothing.

`w.PromptForInput` provides a native-feeling modal input without building one.
See [Windows](windows.md#prompts) for the asynchronous response pattern.

## Limitations

The text stack is deliberately focused:

- The OpenType feature set is fixed. Feature lists on `font.Font` are carried
  and compared but do not change shaping today.
- Colour emoji fonts are not supported. Monochrome symbols such as `♥` and `★`
  work when the font provides them; emoji sequences do not.
- Bidirectional layout handles the common cases and bracket pairs; directional
  isolates are approximated.
- Text is shaped on demand and cached. Very large documents should shape only
  the visible lines; a virtualized list plus `LayoutLine` is the intended
  pattern.

## Next steps

- [Styling](styling.md#text-appearance): inherited text properties.
- [Rendering](rendering.md): painting glyphs and custom text layouts.
- [Elements](elements.md): the text element catalogue.
