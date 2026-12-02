package style

import (
	"testing"

	"github.com/FlameInTheDark/go-gpui/geometry"
)

func TestResolveDirection(t *testing.T) {
	if got := ResolveDirection(LayoutDirectionRightToLeft, ResolvedLeftToRight, "hello"); got != ResolvedRightToLeft {
		t.Fatalf("RTL authored resolved to %v", got)
	}
	if got := ResolveDirection(LayoutDirectionInherit, ResolvedRightToLeft, "hello"); got != ResolvedRightToLeft {
		t.Fatalf("inherit should keep parent, got %v", got)
	}
	if got := ResolveDirection(LayoutDirectionAuto, ResolvedLeftToRight, "שלום"); got != ResolvedRightToLeft {
		t.Fatalf("auto Hebrew should be RTL, got %v", got)
	}
	if got := ResolveDirection(LayoutDirectionAuto, ResolvedLeftToRight, "123 שלום"); got != ResolvedRightToLeft {
		t.Fatalf("auto should skip neutrals, got %v", got)
	}
	if got := ResolveDirection(LayoutDirectionAuto, ResolvedRightToLeft, "abc"); got != ResolvedLeftToRight {
		t.Fatalf("auto Latin should be LTR, got %v", got)
	}
	if got := ResolveDirection(LayoutDirectionAuto, ResolvedRightToLeft, "123"); got != ResolvedRightToLeft {
		t.Fatalf("auto without strong chars keeps parent, got %v", got)
	}
}

func TestStyleEffectsRefineMerge(t *testing.T) {
	st := DefaultStyle()
	if st.BorderDashedLength != DefaultBorderDashedLength || st.BorderDashedGap != DefaultBorderDashedGap {
		t.Fatalf("default dashes = %v/%v", st.BorderDashedLength, st.BorderDashedGap)
	}
	ref := NewStyleRefinement()
	ref.RTL()
	ref.SetUnicodeBidi(UnicodeBidiIsolate)
	ref.OverflowFadeY(geometry.PixelsLength(geometry.Px(8)))
	ref.AlignMiddle()
	ref.SetBorderDashedLength(3)
	ref.SetBorderDashedGap(2)
	ref.SetCornerSmoothing(0.5)
	ref.SetRing(geometry.Px(2))
	ref.SetInsetRingColor(geometry.Px(1), st.Text.Color)
	ref.FilterBlur(geometry.Px(4))
	ref.BackdropBlur(geometry.Px(6))
	st.Refine(ref)

	if st.Direction != LayoutDirectionRightToLeft {
		t.Fatalf("direction = %v", st.Direction)
	}
	if st.UnicodeBidi != UnicodeBidiIsolate || !st.UnicodeBidiExplicit {
		t.Fatalf("bidi = %v explicit=%v", st.UnicodeBidi, st.UnicodeBidiExplicit)
	}
	if st.OverflowFade.Top.ToPixels(0).AsF32() != 8 || st.OverflowFade.Bottom.ToPixels(0).AsF32() != 8 {
		t.Fatalf("overflow fade y = %+v", st.OverflowFade)
	}
	if st.OverflowFade.Left.ToPixels(0).AsF32() != 0 {
		t.Fatalf("overflow fade left should stay 0")
	}
	if st.VerticalAlign != VerticalAlignMiddle {
		t.Fatalf("vertical align = %v", st.VerticalAlign)
	}
	if st.BorderDashedLength != 3 || st.BorderDashedGap != 2 {
		t.Fatalf("dashes = %v/%v", st.BorderDashedLength, st.BorderDashedGap)
	}
	if st.CornerSmoothing == nil || *st.CornerSmoothing != 0.5 {
		t.Fatalf("corner smoothing = %v", st.CornerSmoothing)
	}
	if !st.Ring.IsVisible() || st.Ring.Width != 2 {
		t.Fatalf("ring = %+v", st.Ring)
	}
	if !st.InsetRing.IsVisible() || st.InsetRing.Color == nil {
		t.Fatalf("inset ring = %+v", st.InsetRing)
	}
	if len(st.Filter) != 1 || st.Filter[0].Blur != 4 {
		t.Fatalf("filter = %+v", st.Filter)
	}
	if len(st.BackdropFilter) != 1 || st.BackdropFilter[0].Blur != 6 {
		t.Fatalf("backdrop filter = %+v", st.BackdropFilter)
	}

	// Merge: a later refinement overrides scalar effect fields and keeps the
	// untouched ones.
	override := NewStyleRefinement()
	override.SetRing(geometry.Px(3))
	merged := ref.Merge(override)
	if merged.Ring == nil || merged.Ring.Width != 3 {
		t.Fatalf("merged ring = %+v", merged.Ring)
	}
	if merged.BorderDashedLength == nil || *merged.BorderDashedLength != 3 {
		t.Fatalf("merge dropped dash length: %+v", merged.BorderDashedLength)
	}
	if merged.Filter == nil || merged.Filter[0].Blur != 4 {
		t.Fatalf("merge dropped filter: %+v", merged.Filter)
	}

	// Clone must deep-copy the composite effect fields.
	clone := ref.Clone()
	clone.Ring.Width = 9
	clone.Filter[0].Blur = 99
	if ref.Ring.Width != 2 || ref.Filter[0].Blur != 4 {
		t.Fatalf("clone aliased ref: ring=%+v filter=%+v", ref.Ring, ref.Filter)
	}
}
