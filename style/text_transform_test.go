package style

import "testing"

func TestApplyTextTransformPreservesByteLength(t *testing.T) {
	input := "hello   WORLD\tfoo-bar 123baz don't panic"
	tests := []struct {
		name string
		tr   TextTransform
		want string
	}{
		{"none", TextTransformNone, input},
		{"uppercase", TextTransformUppercase, "HELLO   WORLD\tFOO-BAR 123BAZ DON'T PANIC"},
		{"lowercase", TextTransformLowercase, "hello   world\tfoo-bar 123baz don't panic"},
		{"capitalize", TextTransformCapitalize, "Hello   WORLD\tFoo-Bar 123Baz Don't Panic"},
	}
	for _, tc := range tests {
		got := ApplyTextTransform(input, tc.tr)
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
		if len(got) != len(input) {
			t.Errorf("%s: byte length changed from %d to %d", tc.name, len(input), len(got))
		}
	}
}

func TestApplyTextTransformSkipsExpandingMappings(t *testing.T) {
	// 'ß' uppercases to "SS" in Unicode, which would change the byte length;
	// this implementation leaves it alone so run ranges stay valid.
	input := "straße"
	got := ApplyTextTransform(input, TextTransformUppercase)
	if got != "STRAßE" {
		t.Fatalf("got %q, want %q", got, "STRAßE")
	}
	if len(got) != len(input) {
		t.Fatalf("byte length changed: %d != %d", len(got), len(input))
	}
}

func TestApplyTextTransformCapitalizeAfterDigitPrefix(t *testing.T) {
	if got := ApplyTextTransform("123BAZ", TextTransformCapitalize); got != "123BAZ" {
		t.Fatalf("got %q", got)
	}
	if got := ApplyTextTransform("foo2BAR", TextTransformCapitalize); got != "Foo2BAR" {
		t.Fatalf("got %q", got)
	}
}
