package elements

import (
	"unicode/utf8"

	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/font"
	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/gpui"
	"github.com/FlameInTheDark/go-gpui/layout"
	"github.com/FlameInTheDark/go-gpui/style"
	"github.com/FlameInTheDark/go-gpui/text"
)

// Re-exported style enums used by the generated forwarders.
type (
	TextOverflow = style.TextOverflow
	Overflow     = style.Overflow
	BoxShadow    = style.BoxShadow
)

// Text renders a styled string (, condensed).
type Text struct {
	value string
	id    gpui.ElementId
	// colorOverrideVal/hasColorOverride hold the WithTextColor override
	// inline (a *Hsla field allocated one box per colored text).
	colorOverrideVal gc.Hsla
	hasColorOverride bool
	// width, when set, gives a text block a definite layout width so its
	// wrapped paint bounds match the width used during measurement.
	width *geometry.Pixels
	// runs overrides the window text style with explicit spans.
	runs []text.TextRun
	// fontOverrides replaces the font family for byte ranges (
	// StyledText.with_font_family_overrides).
	fontOverrides []FontFamilyOverride
	// overrideBuf is the scratch output of applying fontOverrides.
	overrideBuf []text.TextRun
	// highlight applies a highlight over ranges.
	highlights []TextHighlight
	// markedRange is the IME preedit (marked text) range, painted with
	// the platform inline-IME highlight: a translucent background over
	// the marked text plus a stronger one for the selected clause
	// (InputHandler.marked_range rendering inside the text
	// element).
	markedRange   [2]int
	selectedRange [2]int
	hasMarked     bool
	hasSelected   bool
	caretIndex    int
	caretColorVal gc.Hsla
	hasCaretColor bool
	// layoutValue is the string used for layout/painting after applying the
	// text transform. It has the same UTF-8 byte length as value, so run
	// ranges and caret indices still address the same source positions.
	layoutValue string
	// layout cache per frame
	layout *text.LineLayout
	// wrapW is this element's scratch for the wrap-width pointer the text
	// system stores on the shaped line (WrappedLineLayout.WrapWidth). Keeping
	// the value in the element instead of a local makes repeated shape calls
	// allocate nothing; the pointer stays valid for the element's lifetime.
	wrapW geometry.Pixels
	// rowRangesBuf is reused when painting wrapped rows, so a text paint does
	// not allocate a range slice per frame.
	rowRangesBuf [][2]int
	// layoutBounds/layoutLineHeight are captured at prepaint for the public
	// TextLayout query API.
	layoutBounds     geometry.Bounds[geometry.Pixels]
	layoutLineHeight geometry.Pixels
	hasLayoutBounds  bool
	// shapeMemo caches this frame's shaping: elements are measured
	// several times per frame (flex base size, cross size, final
	// layout) and then prepainted; shaping is deterministic for the
	// same inputs, so the repeated calls reuse the first result.
	memo    shapeMemo
	hasMemo bool
	// meta is the run metadata of the memoized shaping (fonts +
	// lengths; colors never affect layout). Small text (the common
	// case) keeps it inline so shaping a text element allocates no
	// slice; metaBig takes over for longer run lists.
	meta    [4]runMeta
	metaN   int
	metaBig []runMeta
	// Inline scratch for the per-frame run/font-run lists and the shaped
	// layout. Text is measured for every visible label on every frame, so
	// the one-element slices these used to be were a top frame allocator.
	runsBuf     [4]text.TextRun
	fontRunsBuf [4]text.FontRun
	shapeObj    textShape
	// measureWin/measureStyle capture what Measure needs from the window
	// text style at RequestLayout time, so the element itself can be the
	// layout measurer (see layout.Measured) instead of a closure.
	measureWin   *gpui.Window
	measureStyle style.TextStyle
}

// textShape holds one element's shaped line plus its wrap state; both live
// inline in the Text element so shaping allocates nothing.
type textShape struct {
	layout  text.LineLayout
	wrapped text.WrappedLineLayout
}

// shapeMemo is the per-instance shaping cache key + result.
type shapeMemo struct {
	value    string
	fontSize float32
	wrapSet  bool
	wrapW    float32
	clamp    int
	layout   *text.LineLayout
}

// TextHighlight is a (range, style) overlay.
type TextHighlight struct {
	Start, End int
	Style      style.HighlightStyle
}

// NewText creates a text element.
func NewText(value string) *Text {
	return &Text{value: value}
}

// NewTextWithID creates a text element with an explicit id.
func NewTextWithID(id gpui.ElementId, value string) *Text {
	return &Text{value: value, id: id}
}

// WithRuns sets explicit runs.
func (t *Text) WithRuns(runs []text.TextRun) *Text {
	t.runs = runs
	return t
}

// WithCaret paints a caret at a byte boundary in single-line text. The
// caret and glyphs share the same shaping and origin. A narrow, clipped
// field pans the line as needed to keep the caret visible.
func (t *Text) WithCaret(byteIndex int, color gc.Hsla) *Text {
	t.caretIndex, t.caretColorVal, t.hasCaretColor = byteIndex, color, true
	return t
}

// WithWidth sets a definite text layout width in logical pixels. This is
// useful for wrapped text in containers whose intrinsic width is otherwise
// larger than the available viewport.
func (t *Text) WithWidth(width geometry.Pixels) *Text {
	if width < 0 {
		width = 0
	}
	t.width = &width
	return t
}

// WithMarkedRange sets the IME marked-text (preedit) range and the
// selected clause inside it (marked_range/selected_range on the
// input handler): the marked text paints with the inline-IME highlight
// background and the selected clause with a stronger one, like macOS
// inline composition. Ranges are byte offsets into the value.
func (t *Text) WithMarkedRange(marked [2]int, selected [2]int) *Text {
	t.markedRange = marked
	t.selectedRange = selected
	t.hasMarked = true
	if selected[0] < selected[1] {
		t.hasSelected = true
	}
	return t
}

// styleRuns resolves the runs used for painting: the explicit runs when set,
// else a single run from the window text style. WithTextColor overrides the
// color of the fallback run (it has no effect on explicit runs, which carry
// their own colors).
func (t *Text) styleRuns(ts style.TextStyle, value string) []text.TextRun {
	var runs []text.TextRun
	if t.runs != nil {
		runs = t.runs
	} else {
		r := runOf(ts, value)
		if t.hasColorOverride {
			r.Color = t.colorOverrideVal
		}
		t.runsBuf[0] = r
		runs = t.runsBuf[:1]
	}
	if len(t.fontOverrides) == 0 {
		return runs
	}
	// Split runs at override boundaries and relabel the family. Overrides
	// are byte ranges (they survive text transforms, which are
	// byte-length preserving).
	out := t.overrideBuf[:0]
	pos := 0
	for i := range runs {
		r := runs[i]
		end := pos + r.Len
		if end > len(value) {
			end = len(value)
		}
		cur := pos
		for cur < end {
			next := end
			family := ""
			for _, o := range t.fontOverrides {
				if o.Start <= cur && o.End > cur {
					if o.End < next {
						next = o.End
					}
					family = o.Family
				} else if o.Start > cur && o.Start < next {
					next = o.Start
				}
			}
			if next <= cur {
				next = end
			}
			part := r
			part.Len = next - cur
			if family != "" {
				part.Font.Family = family
			}
			out = append(out, part)
			cur = next
		}
		pos = end
	}
	// Drop any zero-length parts produced at range boundaries.
	n := 0
	for _, r := range out {
		if r.Len > 0 {
			out[n] = r
			n++
		}
	}
	t.overrideBuf = out[:n]
	return t.overrideBuf
}

// WithDefaultHighlights computes runs from highlights over a base style.
func (t *Text) WithDefaultHighlights(base style.TextStyle, highlights []TextHighlight) *Text {
	t.highlights = highlights
	// Build runs eagerly.
	ts := base
	var runs []text.TextRun
	pos := 0
	for _, h := range highlights {
		if h.Start > pos {
			runs = append(runs, runOf(ts, t.value[pos:h.Start]))
		}
		hl := ts.Highlight(h.Style)
		runs = append(runs, runOf(hl, t.value[h.Start:h.End]))
		pos = h.End
	}
	if pos < len(t.value) {
		runs = append(runs, runOf(ts, t.value[pos:]))
	}
	t.runs = runs
	return t
}

func runOf(ts style.TextStyle, s string) text.TextRun {
	r := text.TextRun{Len: len(s), Font: ts.ToFont(), Color: ts.Color, LetterSpacing: ts.LetterSpacing}
	if ts.BackgroundColor != nil {
		r.BackgroundColor = ts.BackgroundColor
	}
	if ts.Underline != nil {
		r.Underline = ts.Underline
	}
	if ts.Strikethrough != nil {
		r.Strikethrough = ts.Strikethrough
	}
	return r
}

// ElementID implements Element.
func (t *Text) ElementID() gpui.ElementId { return t.id }

// RequestLayout implements Element.
func (t *Text) RequestLayout(w *gpui.Window) {
	ts := w.TextStyle()
	st := style.DefaultStyle()
	st.Text = ts
	if t.width != nil {
		st.Size.Width = geometry.LengthFromPixels(*t.width)
	}
	if ts.WhiteSpace != style.WhiteSpaceNormal {
		st.Overflow[0] = style.OverflowHidden
	}
	if t.hasCaretColor {
		st.MinSize.Width = geometry.LengthFromPixels(0)
		st.FlexGrow = 1 // the caret can use the field's spare space after the last glyph
	}
	t.measureWin, t.measureStyle = w, ts
	w.RequestMeasuredLayoutWith(st, t)
}

// Measure implements [layout.Measured]: the layout tree calls the element
// directly instead of a closure.
func (t *Text) Measure(known layout.SizeDimension, available layout.AvailableSpace) layout.SizeResult {
	w, ts := t.measureWin, t.measureStyle
	l := t.shape(w, ts, known, available)
	return layout.SizeResult{Width: l.Width.AsF32(), Height: lineHeights(l, ts, w.RemSize())}
}

func lineHeights(l *text.LineLayout, ts style.TextStyle, rem geometry.Pixels) float32 {
	lh := ts.LineHeightInPixels(rem)
	if l.WrapLines > 1 {
		return lh * float32(l.WrapLines)
	}
	return lh
}

// shape computes the line layout (with wrap boundaries). LayoutLine
// results are shared and cached by the text system, wrap boundaries are
// cached against the shaped layout, and this frame's result is memoized on
// the element (the flexbox algorithm measures the same element several
// times per frame and then prepaints it), so repeated per-frame calls are
// cheap comparisons. The cached layout itself stays immutable; the wrap
// state is attached to a clone.
//
// ts is the text style CAPTURED when the element requested layout - the
// measure closure runs during ComputeLayout, after the ancestor div's
// WithTextStyle has been popped, so re-reading w.TextStyle there shaped
// every styled text (TextSize/FontFamily refinements) at the default size:
// the width, wrap count and line heights then disagreed with the painted
// result (a TextSize(22) title measured as 16px, wrapped in layout and
// painted 26px-tall lines over the elements below it).
func (t *Text) shape(w *gpui.Window, ts style.TextStyle, known layout.SizeDimension, available layout.AvailableSpace) *text.LineLayout {
	sys := w.TextSystem()
	if sys == nil {
		return &text.LineLayout{}
	}
	fontSize := ts.FontSize.ToPixels(w.RemSize())
	value := t.value
	if ts.TextTransform != nil {
		value = style.ApplyTextTransform(value, *ts.TextTransform)
	}

	// Wrapping width (None = unwrapped). The value lives on the element so the
	// pointer stored on the shaped line does not escape per call.
	var wrapWidth *geometry.Pixels
	if ts.WhiteSpace == style.WhiteSpaceNormal {
		if wd, ok := known.Width.Resolve(available.Width); ok {
			t.wrapW = geometry.Px(wd)
			wrapWidth = &t.wrapW
		} else if w, definite := available.IsDefiniteAxis(true); definite {
			t.wrapW = geometry.Px(w)
			wrapWidth = &t.wrapW
		}
	}
	maxLines := 0
	if ts.LineClamp != nil {
		maxLines = *ts.LineClamp
	}
	// Memo pre-check on run METADATA (fonts + lengths; colors never
	// affect layout). Checked before building FontRuns so repeat calls
	// skip the FontID lookups entirely. With explicit runs the metadata
	// captured last call is compared against the runs; without them the
	// single fallback run is compared against the window text style.
	if t.hasMemo && runMetaMatches(t.metaSlice(), t.runs, ts, t.value) &&
		t.memo.value == value && t.memo.fontSize == fontSize.AsF32() &&
		t.memo.wrapSet == (wrapWidth != nil) &&
		(!t.memo.wrapSet || t.memo.wrapW == wrapWidth.AsF32()) &&
		t.memo.clamp == maxLines {
		return t.memo.layout
	}

	// Resolve runs (color not needed for metrics, but kept consistent).
	runs := t.styleRuns(ts, value)
	fontRuns := t.buildFontRuns(sys, runs)

	shaped := sys.LayoutLine(value, fontSize, fontRuns)
	// The element's own copy carries WrapLines/Wrapped (per-caller state);
	// both live inline so a shape allocates no layout object.
	l := &t.shapeObj.layout
	*l = *shaped

	wrapped := &t.shapeObj.wrapped
	*wrapped = text.WrappedLineLayout{Unwrapped: shaped, WrapWidth: wrapWidth}
	if wrapWidth != nil {
		wr := sys.WrapBoundariesWithIndent(shaped, value, *wrapWidth, maxLines)
		wrapped.WrapBoundaries = wr.Boundaries
		wrapped.Indent = wr.Indent
	}
	l.WrapLines = len(wrapped.WrapBoundaries) + 1
	l.Wrapped = wrapped

	t.layoutValue = value
	t.setRunMeta(runs)
	t.memo = shapeMemo{
		value:    value,
		fontSize: fontSize.AsF32(),
		wrapSet:  wrapWidth != nil,
		wrapW: func() float32 {
			if wrapWidth != nil {
				return wrapWidth.AsF32()
			}
			return 0
		}(),
		clamp:  maxLines,
		layout: l,
	}
	t.hasMemo = true
	return l
}

// buildFontRuns resolves TextRuns to shaping FontRuns, merging neighbors
// that share a font, letter spacing and width. FontID is a cached system
// lookup.
func (t *Text) buildFontRuns(sys *text.System, runs []text.TextRun) []text.FontRun {
	fontRuns := t.fontRunsBuf[:0]
	for _, r := range runs {
		id, _ := sys.FontID(r.Font)
		width := r.Font.Width.Percent()
		var spacing float32
		if r.LetterSpacing != nil {
			spacing = r.LetterSpacing.AsF32()
		}
		if n := len(fontRuns); n > 0 {
			last := &fontRuns[n-1]
			lastSpacing := float32(0)
			if last.LetterSpacing != nil {
				lastSpacing = last.LetterSpacing.AsF32()
			}
			if last.FontID == id && lastSpacing == spacing && last.FontWidth == width {
				last.Len += r.Len
				continue
			}
		}
		fontRuns = append(fontRuns, text.FontRun{
			Len:           r.Len,
			FontID:        id,
			LetterSpacing: r.LetterSpacing,
			FontWidth:     width,
		})
	}
	return fontRuns
}

// metaSlice returns the captured run metadata slice.
func (t *Text) metaSlice() []runMeta {
	if t.metaBig != nil {
		return t.metaBig
	}
	return t.meta[:t.metaN]
}

// setRunMeta captures the layout-relevant parts of runs. Up to four runs
// (the common case) use the inline array, so no allocation.
func (t *Text) setRunMeta(runs []text.TextRun) {
	if len(runs) > len(t.meta) {
		if cap(t.metaBig) < len(runs) {
			t.metaBig = make([]runMeta, len(runs))
		} else {
			t.metaBig = t.metaBig[:len(runs)]
		}
		for i := range runs {
			t.metaBig[i] = runMetaOf(&runs[i])
		}
		return
	}
	t.metaBig = nil
	for i := range runs {
		t.meta[i] = runMetaOf(&runs[i])
	}
	t.metaN = len(runs)
}

// runMeta is the layout-relevant part of one run (font identity,
// letter spacing, width + length).
type runMeta struct {
	family  string
	weight  font.FontWeight
	width   float32
	style   font.FontStyle
	spacing float32
	length  int
}

func runMetaOf(r *text.TextRun) runMeta {
	spacing := float32(0)
	if r.LetterSpacing != nil {
		spacing = r.LetterSpacing.AsF32()
	}
	return runMeta{
		family:  r.Font.Family,
		weight:  r.Font.Weight,
		width:   r.Font.Width.Percent(),
		style:   r.Font.Style,
		spacing: spacing,
		length:  r.Len,
	}
}

// runMetaMatches reports whether the runs that produced the memo are
// layout-identical to the ones this call would use. Colors are irrelevant
// to shaping; fonts and byte lengths are not.
func runMetaMatches(meta []runMeta, runs []text.TextRun, ts style.TextStyle, value string) bool {
	if meta == nil {
		return false
	}
	if runs == nil {
		// styleRuns falls back to a single run from the text style.
		if len(meta) != 1 {
			return false
		}
		spacing := float32(0)
		if ts.LetterSpacing != nil {
			spacing = ts.LetterSpacing.AsF32()
		}
		return meta[0].family == ts.FontFamily &&
			meta[0].weight == ts.FontWeight &&
			meta[0].width == ts.FontWidth.Percent() &&
			meta[0].style == ts.FontStyle &&
			meta[0].spacing == spacing &&
			meta[0].length == len(value)
	}
	if len(meta) != len(runs) {
		return false
	}
	for i := range runs {
		m := runMetaOf(&runs[i])
		if meta[i] != m {
			return false
		}
	}
	return true
}

// Prepaint implements Element.
func (t *Text) Prepaint(w *gpui.Window, bounds geometry.Bounds[geometry.Pixels]) {
	t.prepaintAt(w, bounds)
}

// prepaintAt shapes the text for the given bounds and records them for the
// public TextLayout API. Wrappers (StyledText/InteractiveText) call it with
// their own element bounds so the layout reports window-space positions.
func (t *Text) prepaintAt(w *gpui.Window, bounds geometry.Bounds[geometry.Pixels]) {
	// The shaped line lives inline on the element (shapeObj) and is cached by
	// the text system, so it needs no element-state slot: the state lookup
	// here cost a path hash + map probe for every visible text label.
	t.layout = t.shape(w, w.TextStyle(),
		layout.SizeDimension{Width: layout.LengthDimension(bounds.Size.Width.AsF32())},
		layout.DefiniteAvailable(bounds.Size.Width.AsF32(), bounds.Size.Height.AsF32()))
	t.layoutBounds = bounds
	t.layoutLineHeight = geometry.Px(w.TextStyle().LineHeightInPixels(w.RemSize()))
	t.hasLayoutBounds = true
}

// Paint implements Element.
func (t *Text) Paint(w *gpui.Window) {
	t.paintAt(w, w.ElementBounds(t), true)
}

func (t *Text) paintAt(w *gpui.Window, bounds geometry.Bounds[geometry.Pixels], accessible bool) {
	if t.layout == nil {
		return
	}
	if accessible {
		// Accessibility: static text nodes carry their value (
		// the accessibility layer StaticText).
		idx := w.AppendA11yNode(gpui.AccessibilityNode{
			Role:   gpui.AccessibilityStaticText,
			Label:  t.value,
			Value:  t.value,
			Bounds: bounds,
		})
		w.PushA11yParent(idx)
		w.PopA11yParent(idx)
	}
	ts := w.TextStyle()
	rem := w.RemSize()
	lineHeight := geometry.Px(ts.LineHeightInPixels(rem))
	sys := w.TextSystem()

	// Truncation.
	value := t.layoutValue
	if value == "" && t.value != "" {
		value = t.value
	}
	truncated := false
	if ts.TextOverflow != nil && t.layout.Width.AsF32() > bounds.Size.Width.AsF32()+0.5 {
		truncated = true
		affixWidth := float32(0)
		if ts.TextOverflow.Affix != "" {
			ar := sys.LayoutLine(ts.TextOverflow.Affix, ts.FontSize.ToPixels(rem), t.buildFontRuns(sys, t.styleRuns(ts, ts.TextOverflow.Affix)))
			affixWidth = ar.Width.AsF32()
		}
		value = truncateString(value, t.layout, bounds.Size.Width, *ts.TextOverflow, affixWidth)
		t.layout = nil
		// Reshape the truncated string.
		runs := t.styleRuns(ts, value)
		fontRuns := t.buildFontRuns(sys, runs)
		t.layout = sys.LayoutLine(value, ts.FontSize.ToPixels(rem), fontRuns)
	}

	// Align.
	origin := bounds.Origin
	switch ts.TextAlign {
	case style.TextAlignCenter:
		origin.X += geometry.Px((bounds.Size.Width.AsF32() - t.layout.Width.AsF32()) / 2)
	case style.TextAlignRight:
		origin.X += geometry.Px(bounds.Size.Width.AsF32() - t.layout.Width.AsF32())
	}
	const caretWidth = geometry.Pixels(1.5)
	showCaret := t.hasCaretColor && !truncated && t.layout.WrapLines <= 1
	var caretX geometry.Pixels
	if showCaret {
		idx := clampInt(t.caretIndex, 0, len(value))
		caretX = origin.X + t.layout.XForIndex(idx) - t.layout.XForIndex(0)
		if caretX > bounds.Origin.X && t.layout.Width+caretWidth > bounds.Size.Width {
			if shift := caretX - max(bounds.Origin.X, bounds.Right()-caretWidth); shift > 0 {
				origin.X -= shift
				caretX -= shift
			}
		}
	}

	// Paint each run's glyphs with its decoration run color.
	ascent := t.layout.Ascent
	descent := t.layout.Descent
	paddingTop := geometry.Px((lineHeight.AsF32() - ascent.AsF32() + descent.AsF32()) / 2)
	baseline := paddingTop + ascent

	// Walk decoration runs (the t.runs split when present, with the
	// WithTextColor override applied to the fallback).
	decoRuns := t.styleRuns(ts, value)
	if truncated && len(decoRuns) > 0 {
		// Scale runs to the truncated text.
		total := 0
		for _, r := range decoRuns {
			total += r.Len
		}
		if total > len(value) {
			scaled := len(value)
			for i := range decoRuns {
				if decoRuns[i].Len > scaled {
					decoRuns[i].Len = scaled
				}
				scaled -= decoRuns[i].Len
				if scaled < 0 {
					scaled = 0
				}
			}
		}
	}

	lineOrigin := origin
	// The common unwrapped case uses a stack range; wrapped rows are built
	// into the element's reusable buffer (RowRanges allocates per call).
	var singleRow [1][2]int
	singleRow[0] = [2]int{0, len(value)}
	rowRanges := singleRow[:]
	if wl := t.layout.Wrapped; wl != nil && len(wl.WrapBoundaries) > 0 {
		rowRanges = t.rowRangesInto(wl, value)
	}
	for row := 0; row < t.layout.WrapLines && row < len(rowRanges); row++ {
		rr := rowRanges[row]
		rowIndent := geometry.Px(0)
		if row > 0 && t.layout.Wrapped != nil {
			rowIndent = geometry.Px(t.layout.Wrapped.Indent)
		}
		rowOrigin := lineOrigin
		rowOrigin.X = rowOrigin.X.Add(rowIndent)
		paintLine(w, sys, t.layout, decoRuns, rowOrigin, baseline, lineHeight, ts, rem, value, rr[0], rr[1])
		// IME marked text (preedit): a translucent highlight over
		// the marked range and a stronger one over the selected
		// clause (marked_range/selected_range painting).
		if t.hasMarked {
			rowBaseX := t.layout.XForIndex(rr[0]).AsF32()
			markedX := t.layout.XForIndex(clampInt(t.markedRange[0], rr[0], rr[1])).AsF32() - rowBaseX
			markedEnd := t.layout.XForIndex(clampInt(t.markedRange[1], rr[0], rr[1])).AsF32() - rowBaseX
			if markedEnd > markedX {
				st := style.DefaultStyle()
				bg := gc.SolidBackground(gc.Hsla{H: 210, S: 1, L: 0.5, A: 0.25})
				st.Background = &bg
				w.PaintQuad(st, geometry.Bounds[geometry.Pixels]{
					Origin: geometry.Point[geometry.Pixels]{X: rowOrigin.X.Add(geometry.Px(markedX)), Y: rowOrigin.Y},
					Size:   geometry.Size[geometry.Pixels]{Width: geometry.Px(markedEnd - markedX), Height: lineHeight},
				})
			}
			if t.hasSelected {
				selX := t.layout.XForIndex(clampInt(t.selectedRange[0], rr[0], rr[1])).AsF32() - rowBaseX
				selEnd := t.layout.XForIndex(clampInt(t.selectedRange[1], rr[0], rr[1])).AsF32() - rowBaseX
				if selEnd > selX {
					st := style.DefaultStyle()
					bg := gc.SolidBackground(gc.Hsla{H: 210, S: 1, L: 0.5, A: 0.45})
					st.Background = &bg
					w.PaintQuad(st, geometry.Bounds[geometry.Pixels]{
						Origin: geometry.Point[geometry.Pixels]{X: rowOrigin.X.Add(geometry.Px(selX)), Y: rowOrigin.Y},
						Size:   geometry.Size[geometry.Pixels]{Width: geometry.Px(selEnd - selX), Height: lineHeight},
					})
				}
			}
		}
		lineOrigin.Y += lineHeight
	}
	if showCaret {
		height := min(lineHeight, t.layout.FontSize)
		st := style.DefaultStyle()
		bg := gc.SolidBackground(t.caretColorVal)
		st.Background = &bg
		w.PaintQuad(st, geometry.Bounds[geometry.Pixels]{
			Origin: geometry.Point[geometry.Pixels]{X: caretX, Y: origin.Y + (lineHeight-height)/2},
			Size:   geometry.Size[geometry.Pixels]{Width: caretWidth, Height: height},
		})
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func paintLine(w *gpui.Window, sys *text.System, l *text.LineLayout, runs []text.TextRun,
	origin geometry.Point[geometry.Pixels], baseline, lineHeight geometry.Pixels, ts style.TextStyle, rem geometry.Pixels, value string,
	rowStart, rowEnd int) {

	// Underline y (underline_y_offset).
	underlineY := geometry.Px((lineHeight.AsF32()-l.Ascent.AsF32()+l.Descent.AsF32())/2 + l.Ascent.AsF32() + l.Descent.AsF32()*0.618)

	// rowX maps an unwrapped-layout byte index to this wrapped row's
	// x: the row's glyphs keep their absolute positions; the row's own
	// first glyph anchors at the row origin.
	rowBaseX := l.XForIndex(rowStart).AsF32()
	if rowStart >= rowEnd {
		rowBaseX = 0
	}
	rowX := func(ix int) geometry.Pixels {
		return geometry.Px(l.XForIndex(ix).AsF32() - rowBaseX)
	}
	// Pass 1: run backgrounds. They must be painted BEFORE the glyphs:
	// selection and match highlights are translucent backgrounds over the
	// text, not overlays that hide it (paints the background
	// layer first, then the glyph layer on top). A run is clipped to the
	// row's byte range: wrapped rows paint only their slice.
	runStart := 0
	for _, run := range runs {
		runEnd := runStart + run.Len
		if rs := maxIntLocal(runStart, rowStart); rs < runEnd {
			re := runEnd
			if rowEnd < re {
				re = rowEnd
			}
			startX := rowX(rs)
			endX := rowX(re)
			if run.BackgroundColor != nil {
				width := geometry.Px(endX.AsF32() - startX.AsF32())
				b := geometry.Bounds[geometry.Pixels]{
					Origin: geometry.Point[geometry.Pixels]{X: origin.X.Add(startX), Y: origin.Y},
					Size:   geometry.Size[geometry.Pixels]{Width: width, Height: lineHeight},
				}
				st := style.DefaultStyle()
				bg := gc.SolidBackground(*run.BackgroundColor)
				st.Background = &bg
				w.PaintQuad(st, b)
			}
		}
		runStart = runEnd
		if runStart >= len(value) && len(value) > 0 {
			break
		}
	}

	// Pass 2: glyphs and decorations, in run order (filtered to the row).
	runStart = 0
	for _, run := range runs {
		runEnd := runStart + run.Len
		rs := runStart
		if rs < rowStart {
			rs = rowStart
		}
		re := runEnd
		if rowEnd < re {
			re = rowEnd
		}
		if rs < re {
			startX := rowX(rs)
			endX := rowX(re)
			for _, sr := range l.Runs {
				for _, g := range sr.Glyphs {
					if g.Index < rs || g.Index >= re {
						continue
					}
					pen := geometry.Point[geometry.Pixels]{X: origin.X.Add(g.Position.X).Sub(geometry.Px(rowBaseX)), Y: origin.Y.Add(baseline).Add(g.Position.Y)}
					scaleX := sr.Width / 100
					if scaleX <= 0 {
						scaleX = 1
					}
					w.PaintGlyphScaled(pen, sr.FontID, g.ID, l.FontSize, run.Color, scaleX)
				}
			}
			width := geometry.Px(endX.AsF32() - startX.AsF32())
			left := geometry.Point[geometry.Pixels]{X: origin.X.Add(startX), Y: origin.Y}
			if run.Underline != nil {
				thickness := geometry.Px(run.Underline.Thickness)
				if thickness.AsF32() <= 0 {
					thickness = geometry.Px(1)
				}
				c := run.Color
				if run.Underline.Color != nil {
					c = *run.Underline.Color
				}
				w.PaintUnderline(
					geometry.Point[geometry.Pixels]{X: left.X, Y: origin.Y + underlineY},
					width, thickness, style.UnderlineStyle{Thickness: run.Underline.Thickness, Color: &c, Wavy: run.Underline.Wavy})
			}
			if run.Strikethrough != nil {
				c := run.Color
				if run.Strikethrough.Color != nil {
					c = *run.Strikethrough.Color
				}
				strikeY := origin.Y + baseline.DivScalar(2)
				w.PaintUnderline(
					geometry.Point[geometry.Pixels]{X: left.X, Y: strikeY},
					width, geometry.Px(run.Strikethrough.Thickness), style.UnderlineStyle{Thickness: run.Strikethrough.Thickness, Color: &c})
			}
		}
		runStart = runEnd
		if runStart >= len(value) && len(value) > 0 {
			break
		}
	}
	_ = font.WeightNormal
	_ = gc.Black()
}

func maxIntLocal(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// rowRangesInto builds the [start, end) byte range of each wrapped row into
// the element's reusable buffer. It mirrors
// WrappedLineLayout.RowRanges but allocates nothing after the first paint;
// the paint path calls it for every wrapped text run on every uncovered frame.
func (t *Text) rowRangesInto(w *text.WrappedLineLayout, value string) [][2]int {
	if w == nil || w.Unwrapped == nil {
		t.rowRangesBuf = append(t.rowRangesBuf[:0], [2]int{0, len(value)})
		return t.rowRangesBuf
	}
	ranges := t.rowRangesBuf[:0]
	start := 0
	for _, b := range w.WrapBoundaries {
		if b.RunIx < len(w.Unwrapped.Runs) {
			run := w.Unwrapped.Runs[b.RunIx]
			if b.GlyphIx < len(run.Glyphs) {
				ix := run.Glyphs[b.GlyphIx].Index
				if ix > start {
					ranges = append(ranges, [2]int{start, ix})
					start = ix
				}
			}
		}
	}
	ranges = append(ranges, [2]int{start, len(value)})
	t.rowRangesBuf = ranges
	return ranges
}

// truncateString cuts text to fit width and inserts overflow.Affix at the
// cut. affixWidth is the shaped width of the affix; the retained part is
// measured against width-affixWidth. The cut always lands on a UTF-8 rune
// boundary. Kind selects end, start or middle truncation.
func truncateString(value string, l *text.LineLayout, width geometry.Pixels, overflow style.TextOverflow, affixWidth float32) string {
	if l == nil || width.AsF32() <= 0 || len(value) == 0 {
		return value
	}
	affix := overflow.Affix
	avail := width.AsF32() - affixWidth
	if avail < 0 {
		avail = 0
	}
	if l.Width.AsF32() <= avail {
		return value
	}
	// indexAtWidth returns the largest rune-boundary byte index whose x is
	// <= target on the shaped line.
	indexAtWidth := func(target float32) int {
		lo, hi := 0, len(value)
		for lo < hi {
			mid := (lo + hi) / 2
			if l.XForIndex(mid).AsF32() <= target {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		idx := lo - 1
		if idx <= 0 {
			return 0
		}
		if idx > len(value) {
			idx = len(value)
		}
		for idx > 0 && !utf8.RuneStart(value[idx]) {
			idx--
		}
		return idx
	}
	// indexForSuffix returns the smallest rune-boundary byte index whose
	// suffix fits in target pixels.
	indexForSuffix := func(target float32) int {
		lo, hi := 0, len(value)
		for lo < hi {
			mid := (lo + hi) / 2
			if l.Width.AsF32()-l.XForIndex(mid).AsF32() > target {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		idx := lo
		for idx < len(value) && !utf8.RuneStart(value[idx]) {
			idx++
		}
		if idx > len(value) {
			idx = len(value)
		}
		return idx
	}

	switch overflow.Kind {
	case style.TextOverflowTruncateStart:
		start := indexForSuffix(avail)
		if start <= 0 {
			return affix
		}
		return affix + value[start:]
	case style.TextOverflowTruncateMiddle:
		// The implementation keeps about two thirds of the width for the front and
		// one third for the tail, with the affix between them.
		frontAvail := avail * 2 / 3
		backAvail := avail - frontAvail
		end := indexAtWidth(frontAvail)
		start := indexForSuffix(backAvail)
		if start < end {
			start = end
		}
		if end <= 0 && start >= len(value) {
			return affix
		}
		return value[:end] + affix + value[start:]
	default:
		end := indexAtWidth(avail)
		if end <= 0 {
			return affix
		}
		return value[:end] + affix
	}
}

var _ = geometry.Px(0)

// WithTextColor sets the text color.
func (t *Text) WithTextColor(c gc.Hsla) *Text {
	t.colorOverrideVal, t.hasColorOverride = c, true
	return t
}

// Layout returns the most recent shaping of this element (test/telemetry
// hook; nil before the first paint).
func (t *Text) Layout() *text.LineLayout { return t.layout }
