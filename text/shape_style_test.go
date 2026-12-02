package text

import (
	"math"
	"testing"

	"github.com/FlameInTheDark/go-gpui/geometry"
)

func TestLetterSpacingAddsPerGlyphAdvance(t *testing.T) {
	s := testSystem(t)
	id := dejavuID(t, s)
	base := s.LayoutLine("abc", geometry.Px(32), []FontRun{{Len: 3, FontID: id}})
	spacing := geometry.Px(4)
	spaced := s.LayoutLine("abc", geometry.Px(32), []FontRun{{Len: 3, FontID: id, LetterSpacing: &spacing}})

	// Letter spacing is added after every base glyph (including the last),
	// so three characters add three spacing units.
	if got, want := spaced.Width.AsF32(), base.Width.AsF32()+12; math.Abs(float64(got-want)) > 0.51 {
		t.Fatalf("spaced width = %v, want %v", got, want)
	}
	plain := base.Runs[0].Glyphs
	wide := spaced.Runs[0].Glyphs
	if len(plain) != 3 || len(wide) != 3 {
		t.Fatalf("expected 3 glyphs, got %d and %d", len(plain), len(wide))
	}
	if wide[0].Position.X != plain[0].Position.X {
		t.Fatalf("first glyph moved: %v != %v", wide[0].Position.X, plain[0].Position.X)
	}
	if d := wide[1].Position.X.AsF32() - plain[1].Position.X.AsF32(); math.Abs(float64(d-4)) > 0.51 {
		t.Fatalf("second glyph shifted by %v, want 4", d)
	}
	if d := wide[2].Position.X.AsF32() - plain[2].Position.X.AsF32(); math.Abs(float64(d-8)) > 0.51 {
		t.Fatalf("third glyph shifted by %v, want 8", d)
	}
}

func TestFontWidthScalesAdvancesAndGlyphs(t *testing.T) {
	s := testSystem(t)
	id := dejavuID(t, s)
	base := s.LayoutLine("abc", geometry.Px(32), []FontRun{{Len: 3, FontID: id}})
	condensed := s.LayoutLine("abc", geometry.Px(32), []FontRun{{Len: 3, FontID: id, FontWidth: 75}})

	if got := condensed.Runs[0].Width; got != 75 {
		t.Fatalf("run width = %v, want 75", got)
	}
	if got, want := condensed.Width.AsF32(), base.Width.AsF32()*0.75; math.Abs(float64(got-want)) > 0.51 {
		t.Fatalf("condensed width = %v, want %v", got, want)
	}
	// Per-glyph positions scale with the run width too.
	if got, want := condensed.Runs[0].Glyphs[1].Position.X.AsF32(), base.Runs[0].Glyphs[1].Position.X.AsF32()*0.75; math.Abs(float64(got-want)) > 0.51 {
		t.Fatalf("second glyph x = %v, want %v", got, want)
	}
}
