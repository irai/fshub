package display

import (
	"image"
	"testing"
)

// TestHashImage checks the frame hash tells a changed pixel from an
// unchanged frame, for both flat-buffer and other image types.
func TestHashImage(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 64, 40))
	b := image.NewRGBA(a.Bounds())
	if hashImage(a) != hashImage(b) {
		t.Fatal("equal frames hash differently")
	}
	b.Pix[len(b.Pix)/2] = 1
	if hashImage(a) == hashImage(b) {
		t.Fatal("a changed pixel was not seen")
	}
	g := image.NewGray(a.Bounds())
	h0 := hashImage(g)
	g.Pix[5] = 9
	if hashImage(g) == h0 {
		t.Fatal("a changed pixel in a Gray image was not seen")
	}
}

// BenchmarkHashImage hashes a GDU 1210 frame at 2x (2560 x 1600).
func BenchmarkHashImage(b *testing.B) {
	img := image.NewRGBA(image.Rect(0, 0, 2560, 1600))
	b.SetBytes(int64(len(img.Pix)))
	for b.Loop() {
		hashImage(img)
	}
}
