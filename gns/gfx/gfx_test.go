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

func TestOutline(t *testing.T) {
	r := image.Rect(0, 0, 100, 100)
	pts := Points([]int{0, 1, 2, 3}, func(i int) image.Point {
		return []image.Point{{-10, 5}, {-20, 50}, {200, 50}, {9000, 0}}[i]
	})
	var drawn [][2]image.Point
	Outline(pts, r, func(a, b image.Point) { drawn = append(drawn, [2]image.Point{a, b}) })
	// kept: (-20,50)-(200,50) crosses r. Dropped: wholly left of r, and the
	// two segments with an end 9000 px away.
	if len(drawn) != 1 || drawn[0] != [2]image.Point{{-20, 50}, {200, 50}} {
		t.Fatalf("drawn %v", drawn)
	}
	Outline(nil, r, func(a, b image.Point) { t.Fatal("drew an empty outline") })
}
