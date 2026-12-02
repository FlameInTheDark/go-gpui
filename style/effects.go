package style

import (
	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/geometry"
)

// LayoutDirection is the authored inline direction of an element and its
// descendants (LayoutDirection).
type LayoutDirection uint8

const (
	// LayoutDirectionInherit uses the parent's resolved direction.
	LayoutDirectionInherit LayoutDirection = 0
	// LayoutDirectionLeftToRight establishes LTR directionality.
	LayoutDirectionLeftToRight LayoutDirection = 1
	// LayoutDirectionRightToLeft establishes RTL directionality.
	LayoutDirectionRightToLeft LayoutDirection = 2
	// LayoutDirectionAuto derives direction from the first strong character.
	LayoutDirectionAuto LayoutDirection = 3
)

// ResolvedDirection is a direction after inheritance and auto-detection
// (ResolvedDirection).
type ResolvedDirection uint8

const (
	// ResolvedLeftToRight is left-to-right inline flow.
	ResolvedLeftToRight ResolvedDirection = 0
	// ResolvedRightToLeft is right-to-left inline flow.
	ResolvedRightToLeft ResolvedDirection = 1
)

// IsRTL reports whether the resolved direction is right-to-left.
func (d ResolvedDirection) IsRTL() bool { return d == ResolvedRightToLeft }

// ResolveDirection resolves authored direction against the parent direction.
// For LayoutDirectionAuto the text is scanned for its first strong character
// (ResolvedDirection.from_first_strong); without one the parent
// direction is kept.
func ResolveDirection(dir LayoutDirection, parent ResolvedDirection, text string) ResolvedDirection {
	switch dir {
	case LayoutDirectionLeftToRight:
		return ResolvedLeftToRight
	case LayoutDirectionRightToLeft:
		return ResolvedRightToLeft
	case LayoutDirectionAuto:
		if d, ok := directionFromFirstStrong(text); ok {
			return d
		}
	}
	return parent
}

// directionFromFirstStrong finds the first strong bidi character class
// (Latin → LTR; Hebrew/Arabic → RTL). It is a compact implementation of the
// unicode-bidi lookup for the scripts this implementation shapes.
func directionFromFirstStrong(text string) (ResolvedDirection, bool) {
	for _, r := range text {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z':
			return ResolvedLeftToRight, true
		case r >= 0x0590 && r <= 0x08FF, // Hebrew, Arabic, Syriac, Thaana, NKo
			r >= 0xFB1D && r <= 0xFDFF, // Hebrew/Arabic presentation forms
			r >= 0xFE70 && r <= 0xFEFF:
			return ResolvedRightToLeft, true
		}
	}
	return ResolvedLeftToRight, false
}

// UnicodeBidi controls how an element participates in bidi formatting
// (UnicodeBidi).
type UnicodeBidi uint8

const (
	// UnicodeBidiNormal applies ordinary bidirectional processing.
	UnicodeBidiNormal UnicodeBidi = 0
	// UnicodeBidiEmbed establishes a directional embedding.
	UnicodeBidiEmbed UnicodeBidi = 1
	// UnicodeBidiIsolate isolates the element's inline content.
	UnicodeBidiIsolate UnicodeBidi = 2
	// UnicodeBidiOverride overrides inline ordering with the element direction.
	UnicodeBidiOverride UnicodeBidi = 3
	// UnicodeBidiIsolateOverride isolates and overrides inline ordering.
	UnicodeBidiIsolateOverride UnicodeBidi = 4
	// UnicodeBidiPlaintext derives each paragraph's direction from its content.
	UnicodeBidiPlaintext UnicodeBidi = 5
)

// VerticalAlign aligns an inline box against its line (
// VerticalAlign; only meaningful for inline display contexts).
type VerticalAlign uint8

const (
	// VerticalAlignBaseline aligns the box baseline with the line baseline.
	VerticalAlignBaseline VerticalAlign = 0
	// VerticalAlignTop aligns the box with the top of its line.
	VerticalAlignTop VerticalAlign = 1
	// VerticalAlignMiddle aligns the box midpoint with the parent baseline
	// plus half the x-height.
	VerticalAlignMiddle VerticalAlign = 2
	// VerticalAlignBottom aligns the box with the bottom of its line.
	VerticalAlignBottom VerticalAlign = 3
)

// DefaultBorderDashedLength is the default dash length as a multiple of the
// border width (DEFAULT_BORDER_DASHED_LENGTH).
const DefaultBorderDashedLength = float32(2.0)

// DefaultBorderDashedGap is the default gap between dashes as a multiple of
// the border width (DEFAULT_BORDER_DASHED_GAP).
const DefaultBorderDashedGap = float32(1.0)

// RingStyle is a solid ring painted outside (or inside) an element
// (RingStyle). A zero width disables the ring; a nil Color resolves
// to the element's current text color (CSS currentColor).
type RingStyle struct {
	Width geometry.Pixels
	Color *gc.Hsla
}

// IsVisible reports whether the ring has a positive width.
func (r RingStyle) IsVisible() bool { return r.Width > 0 }

// ResolveColor returns the ring color, falling back to current.
func (r RingStyle) ResolveColor(current gc.Hsla) gc.Hsla {
	if r.Color == nil {
		return current
	}
	return *r.Color
}

// Filter is a content filter. Only blur is defined.

type Filter struct {
	// Blur is the gaussian blur radius in logical pixels (CSS blur).
	Blur geometry.Pixels
}

// IsIdentity reports whether the filter has no visible effect.
func (f Filter) IsIdentity() bool { return f.Blur <= 0 }

// BlurFilter returns a blur filter of the given radius.
func BlurFilter(radius geometry.Pixels) Filter { return Filter{Blur: radius} }

// FiltersAreIdentity reports whether every filter is a no-op, letting paint
// skip the offscreen isolation pass.
func FiltersAreIdentity(filters []Filter) bool {
	for _, f := range filters {
		if !f.IsIdentity() {
			return false
		}
	}
	return true
}
