package gfx

import (
	"image"
	"testing"
)

// TestFramePool checks a frame handed back is drawn into again, cleared to
// black, and that sizes, duplicates and the limit are kept apart.
func TestFramePool(t *testing.T) {
	var p FramePool
	c := p.Canvas(10, 8, 2)
	c.Fill(c.Bounds(), White)
	img := c.Img
	p.Put(img)
	p.Put(img) // twice: kept once
	c2 := p.Canvas(10, 8, 2)
	if c2.Img != img {
		t.Fatal("the frame handed back was not reused")
	}
	if c2.Img.RGBAAt(3, 3) != Black || c2.Img.RGBAAt(19, 15) != Black {
		t.Fatal("a reused frame is not black")
	}
	if p.Canvas(10, 8, 2).Img == img {
		t.Fatal("one frame handed out twice")
	}
	// another size is not reused
	p.Put(img)
	if p.Canvas(10, 8, 1).Img == img {
		t.Fatal("a frame of another size was reused")
	}
	// the pool keeps a few frames only
	for range framePoolMax + 3 {
		p.Put(image.NewRGBA(image.Rect(0, 0, 4, 4)))
	}
	if len(p.free) != framePoolMax {
		t.Fatalf("pool keeps %d frames", len(p.free))
	}
	p.Put(image.NewGray(image.Rect(0, 0, 4, 4))) // not RGBA: ignored
	p.Put(nil)
}

// TestDiscSpans checks Disc covers exactly the pixels within its radius,
// as it did when it painted them one at a time.
func TestDiscSpans(t *testing.T) {
	for _, s := range []int{1, 2, 3} {
		for _, r := range []int{0, 1, 2, 5, 9} {
			c := NewScaled(40, 40, s)
			c.Disc(20, 20, r, White)
			pr := float64(r*s) + float64(s)/2
			px, py := c.centre(20), c.centre(20)
			for y := 0; y < 40*s; y++ {
				for x := 0; x < 40*s; x++ {
					dx, dy := x-px, y-py
					want := float64(dx*dx+dy*dy) <= pr*pr
					if got := c.Img.RGBAAt(x, y) == White; got != want {
						t.Fatalf("scale %d radius %d: pixel (%d,%d) painted %v", s, r, x, y, got)
					}
				}
			}
		}
	}
}
