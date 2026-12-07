package style

import (
	"testing"

	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/geometry"
)

// TestCloneSlotIndependence pins the inline-slot contract: builder setters
// write through slots owned by the refinement, so mutating a clone (or the
// original after cloning) must never leak into the other.
func TestCloneSlotIndependence(t *testing.T) {
	px := func(v float32) geometry.Length { return geometry.LengthFromPixels(geometry.Px(v)) }
	red := gc.RGB(0xff0000).Hsla()
	blue := gc.RGB(0x0000ff).Hsla()

	r := NewStyleRefinement()
	r.W(px(10)).H(px(20)).TextColor(red).Flex()
	c := r.Clone()
	if c == nil {
		t.Fatal("Clone returned nil")
	}
	// Mutate the clone: the original keeps its values.
	c.W(px(99)).TextColor(blue)
	if got := *r.Size.Width; got != px(10) {
		t.Fatalf("original width after clone mutation = %v, want 10px", got)
	}
	if got := *c.Size.Width; got != px(99) {
		t.Fatalf("clone width = %v, want 99px", got)
	}
	if *r.Text.Color != red {
		t.Fatalf("original text color = %v, want red", *r.Text.Color)
	}
	if *c.Text.Color != blue {
		t.Fatalf("clone text color = %v, want blue", *c.Text.Color)
	}
	// Mutate the original after cloning: the clone keeps its values (this is
	// the direction slot sharing would leak without Clone remapping).
	r.W(px(30)).TextColor(red)
	if got := *c.Size.Width; got != px(99) {
		t.Fatalf("clone width after original mutation = %v, want 99px", got)
	}
	// Merge still resolves per-field with other winning.
	other := NewStyleRefinement()
	other.H(px(7))
	m := r.Merge(other)
	if *m.Size.Width != px(30) || *m.Size.Height != px(7) {
		t.Fatalf("merged size = %v x %v, want 30px x 7px", *m.Size.Width, *m.Size.Height)
	}
}

// TestSlotSettersResolve checks the refinement values land where Refine reads
// them, for a representative chain touching every slot family.
func TestSlotSettersResolve(t *testing.T) {
	px := func(v float32) geometry.Length { return geometry.LengthFromPixels(geometry.Px(v)) }
	dp := func(v float32) geometry.DefiniteLength { return geometry.PixelsDefinite(geometry.Px(v)) }
	ap := func(v float32) geometry.AbsoluteLength { return geometry.PixelsLength(geometry.Px(v)) }

	r := NewStyleRefinement()
	r.Flex().FlexCol().ItemsCenter().JustifyBetween().
		W(px(100)).H(px(50)).
		P(dp(8)).SetGap(dp(4)).
		Rounded(ap(6)).
		BgColor(gc.RGB(0x112233).Hsla()).
		SetFlexGrow(2).
		OverflowHidden()
	s := DefaultStyle()
	s.Refine(r)
	if s.Size.Width != px(100) || s.Size.Height != px(50) {
		t.Fatalf("size = %v x %v", s.Size.Width, s.Size.Height)
	}
	if s.Display != DisplayFlex || s.FlexDirection != FlexDirectionColumn {
		t.Fatalf("display/dir = %v/%v", s.Display, s.FlexDirection)
	}
	if s.AlignItems == nil || *s.AlignItems != AlignItemsCenter {
		t.Fatalf("align items = %v", s.AlignItems)
	}
	if s.Padding.Top != dp(8) {
		t.Fatalf("padding top = %v", s.Padding.Top)
	}
	if s.Gap.Width != dp(4) {
		t.Fatalf("gap = %v", s.Gap.Width)
	}
	if s.CornerRadii.TopLeft != ap(6) {
		t.Fatalf("radius = %v", s.CornerRadii.TopLeft)
	}
	if s.FlexGrow != 2 {
		t.Fatalf("flex grow = %v", s.FlexGrow)
	}
}
