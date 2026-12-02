package gpui

import (
	"image"
	"image/color"
	"testing"
)

// keyedTestImage lets a test supply an explicit atlas key.
type keyedTestImage struct {
	*image.RGBA
	key string
}

func (k keyedTestImage) ImageKey() string { return k.key }

// TestImageKeyTracksContent guards regenerated images: two buffers with the
// same dimensions must not share an atlas key when their pixels differ, even
// if the allocator reuses the old buffer's address.
func TestImageKeyTracksContent(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 8, 8))
	b := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for i := range a.Pix {
		a.Pix[i] = 0x20
		b.Pix[i] = 0x80
	}
	if ka, kb := imageKeyOf(a), imageKeyOf(b); ka == kb {
		t.Fatalf("different pixels produced the same key %q", ka)
	}
	// A buffer mutated in place must change its key as well.
	before := imageKeyOf(a)
	a.Pix[0] ^= 0xff
	if after := imageKeyOf(a); after == before {
		t.Fatalf("mutated buffer kept key %q", before)
	}
	// Identical content may share a tile.
	c := image.NewRGBA(image.Rect(0, 0, 8, 8))
	copy(c.Pix, b.Pix)
	if kb, kc := imageKeyOf(b), imageKeyOf(c); kb != kc {
		t.Fatalf("identical pixels got different keys %q and %q", kb, kc)
	}
}

// TestImageKeyExplicitOverride verifies the ImageKey escape hatch wins over
// the pixel hash so callers with a cheap content version avoid hashing.
func TestImageKeyExplicitOverride(t *testing.T) {
	img := keyedTestImage{RGBA: image.NewRGBA(image.Rect(0, 0, 4, 4)), key: "picker-area-217"}
	if got := imageKeyOf(img); got != "img-key-picker-area-217" {
		t.Fatalf("imageKeyOf(keyed) = %q", got)
	}
}

// TestImageKeyLargeUsesPointerIdentity keeps large images off the per-frame
// hashing path.
func TestImageKeyLargeUsesPointerIdentity(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 512, 512))
	b := image.NewRGBA(image.Rect(0, 0, 512, 512))
	a.Set(0, 0, color.RGBA{R: 1, A: 255})
	b.Set(0, 0, color.RGBA{R: 2, A: 255})
	if ka, kb := imageKeyOf(a), imageKeyOf(b); ka == kb {
		t.Fatalf("large images shared key %q", ka)
	}
}
