package gfx

import (
	"image"
	"testing"
)

func TestTranslate(t *testing.T) {
	for _, s := range []int{1, 3} {
		c := NewScaled(40, 30, s)
		sub := c.Sub(image.Rect(10, 10, 30, 20))
		tr := sub.Translate(image.Pt(5, -8))
		if want := image.Rect(5, 18, 25, 28); tr.Bounds() != want {
			t.Fatalf("scale %d: clip %v, want %v", s, tr.Bounds(), want)
		}
		// (6,19) lands at (11,11); (6,30) is outside the clip
		tr.Fill(image.Rect(6, 19, 7, 20), White)
		tr.Fill(image.Rect(6, 30, 7, 31), White)
		for y := 0; y < 30*s; y++ {
			for x := 0; x < 40*s; x++ {
				want := Black
				if x/s == 11 && y/s == 11 {
					want = White
				}
				if got := c.Img.RGBAAt(x, y); got != want {
					t.Fatalf("scale %d: pixel %d,%d is %v, want %v", s, x, y, got, want)
				}
			}
		}
	}
}
