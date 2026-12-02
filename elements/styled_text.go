package elements

import (
	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/gpui"
	"github.com/FlameInTheDark/go-gpui/layout"
	"github.com/FlameInTheDark/go-gpui/platform"
	"github.com/FlameInTheDark/go-gpui/style"
	"github.com/FlameInTheDark/go-gpui/text"
)

// FontFamilyOverride replaces the font family for a byte range of a
// StyledText (StyledText.with_font_family_overrides).
type FontFamilyOverride struct {
	Start, End int
	Family     string
}

// StyledText renders text with explicit runs, highlights and per-range font
// family overrides (StyledText). It is a thin
// wrapper over [Text], which already owns the shaping/paint path.
type StyledText struct {
	id   gpui.ElementId
	text *Text
}

// NewStyledText creates a styled text element.
func NewStyledText(value string) *StyledText {
	return &StyledText{text: NewText(value)}
}

// ID sets an explicit element id (StyledText has no id of its own;
// the id is supplied by the wrapping element, but exposing it keeps parity
// with [Text]).
func (s *StyledText) ID(id gpui.ElementId) *StyledText {
	s.id = id
	s.text.id = id
	return s
}

// WithRuns sets explicit styled runs (StyledText.with_runs).
func (s *StyledText) WithRuns(runs []text.TextRun) *StyledText {
	s.text.WithRuns(runs)
	return s
}

// WithHighlights overlays highlight styles on ranges. Ranges index the
// original text (byte offsets).
func (s *StyledText) WithHighlights(highlights []TextHighlight) *StyledText {
	s.text.highlights = highlights
	return s
}

// WithDefaultHighlights builds runs from highlights over a base style
// (StyledText.with_default_highlights).
func (s *StyledText) WithDefaultHighlights(base style.TextStyle, highlights []TextHighlight) *StyledText {
	s.text.WithDefaultHighlights(base, highlights)
	return s
}

// WithFontFamilyOverrides replaces the font family for the given ranges.
func (s *StyledText) WithFontFamilyOverrides(overrides []FontFamilyOverride) *StyledText {
	if len(overrides) == 0 {
		s.text.fontOverrides = nil
		return s
	}
	s.text.fontOverrides = append(s.text.fontOverrides[:0], overrides...)
	return s
}

// WithTextColor sets the text color of the default run.
func (s *StyledText) WithTextColor(c gc.Hsla) *StyledText {
	s.text.WithTextColor(c)
	return s
}

// TextLayout returns the measured layout after prepaint.
func (s *StyledText) TextLayout() *TextLayout { return s.text.TextLayout() }

// ElementID implements Element.
func (s *StyledText) ElementID() gpui.ElementId { return s.id }

// RequestLayout implements Element.
func (s *StyledText) RequestLayout(w *gpui.Window) { s.text.RequestLayout(w) }

// Measure implements [layout.Measured] by delegation so the layout tree can
// keep measuring the inner text directly.
func (s *StyledText) Measure(known layout.SizeDimension, available layout.AvailableSpace) layout.SizeResult {
	return s.text.Measure(known, available)
}

// Prepaint implements Element.
func (s *StyledText) Prepaint(w *gpui.Window, bounds geometry.Bounds[geometry.Pixels]) {
	s.text.prepaintAt(w, bounds)
}

// Paint implements Element.
func (s *StyledText) Paint(w *gpui.Window) {
	s.text.paintAt(w, w.ElementBounds(s), true)
}

// InteractiveText is a StyledText that reports clicks and hovers as byte
// indices, with per-range click handlers and per-character tooltips
// (InteractiveText). It is implemented as an
// interactive Div around the text; behaviour matches even though the
// internal element split differs.
type InteractiveText struct {
	div  *Div
	text *Text

	clickRanges [][2]int
	onClick     func(index int, w *gpui.Window)

	onHover func(index int, ev platform.MouseMoveEvent, w *gpui.Window)

	tooltip      func(index int, w *gpui.Window) gpui.Element
	mouseDownIdx int
	hasMouseDown bool
}

// NewInteractiveText creates an interactive text from a StyledText.
func NewInteractiveText(id gpui.ElementId, value *StyledText) *InteractiveText {
	t := value.text
	it := &InteractiveText{text: t, mouseDownIdx: -1}
	d := NewDiv().ID(id).Child(t)
	it.div = d
	it.wire()
	return it
}

// NewInteractiveTextFromText builds an InteractiveText directly from a Text
// element (the StyledText wrapper is optional in this implementation).
func NewInteractiveTextFromText(id gpui.ElementId, t *Text) *InteractiveText {
	it := &InteractiveText{text: t, mouseDownIdx: -1}
	it.div = NewDiv().ID(id).Child(t)
	it.wire()
	return it
}

// OnClick registers a handler for clicks landing inside one of ranges. The
// handler receives the range index. Ranges are byte offsets into the text.
func (it *InteractiveText) OnClick(ranges [][2]int, f func(index int, w *gpui.Window)) *InteractiveText {
	it.clickRanges = ranges
	it.onClick = f
	if len(ranges) > 0 {
		it.div.Cursor(style.MouseCursorPointingHand)
	}
	return it
}

// OnHover registers a move handler called with the hovered byte index (or -1
// when the pointer leaves the text).
func (it *InteractiveText) OnHover(f func(index int, ev platform.MouseMoveEvent, w *gpui.Window)) *InteractiveText {
	it.onHover = f
	return it
}

// Tooltip builds a tooltip for the character under the pointer (
// InteractiveText.tooltip). Returning nil shows nothing.
func (it *InteractiveText) Tooltip(f func(index int, w *gpui.Window) gpui.Element) *InteractiveText {
	it.tooltip = f
	return it
}

func (it *InteractiveText) wire() {
	it.div.OnMouseDown(func(ev platform.MouseDownEvent, w *gpui.Window) {
		if idx, ok := it.indexAt(ev.Position); ok {
			it.mouseDownIdx = idx
			it.hasMouseDown = true
		}
	})
	it.div.OnMouseUp(func(ev platform.MouseUpEvent, w *gpui.Window) {
		if it.onClick == nil || !it.hasMouseDown {
			return
		}
		down := it.mouseDownIdx
		it.hasMouseDown = false
		up, ok := it.indexAt(ev.Position)
		if !ok {
			return
		}
		for i, r := range it.clickRanges {
			if down >= r[0] && down <= r[1] && up >= r[0] && up <= r[1] {
				it.onClick(i, w)
			}
		}
	})
	it.div.OnMouseMove(func(ev platform.MouseMoveEvent, w *gpui.Window) {
		idx, ok := it.indexAt(ev.Position)
		if !ok {
			idx = -1
		}
		if it.onHover != nil {
			it.onHover(idx, ev, w)
		}
	})
	it.div.OnHover(func(hovered bool, w *gpui.Window) {
		if !hovered && it.onHover != nil {
			var me platform.MouseMoveEvent
			it.onHover(-1, me, w)
		}
	})
	it.div.TooltipBuilder(func(w *gpui.Window) gpui.Element {
		if it.tooltip == nil {
			return nil
		}
		idx, ok := it.indexAt(w.MousePosition())
		if !ok {
			return nil
		}
		return it.tooltip(idx, w)
	})
}

func (it *InteractiveText) inClickRange(idx int) bool {
	for _, r := range it.clickRanges {
		if idx >= r[0] && idx <= r[1] {
			return true
		}
	}
	return false
}

func (it *InteractiveText) indexAt(p geometry.Point[geometry.Pixels]) (int, bool) {
	l := it.text.TextLayout()
	if l == nil {
		return 0, false
	}
	return l.IndexForPosition(p)
}

// ElementID implements Element.
func (it *InteractiveText) ElementID() gpui.ElementId { return it.div.ElementID() }

// RequestLayout implements Element.
func (it *InteractiveText) RequestLayout(w *gpui.Window) { it.div.RequestLayout(w) }

// Prepaint implements Element.
func (it *InteractiveText) Prepaint(w *gpui.Window, bounds geometry.Bounds[geometry.Pixels]) {
	it.div.Prepaint(w, bounds)
}

// Paint implements Element.
func (it *InteractiveText) Paint(w *gpui.Window) { it.div.Paint(w) }

// TextLayout returns the measured layout after prepaint.
func (it *InteractiveText) TextLayout() *TextLayout { return it.text.TextLayout() }
