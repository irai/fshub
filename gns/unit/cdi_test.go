package unit

import (
	"image"
	"testing"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
)

// TestCDIOffScaleNumber: beyond full scale the trainer replaces the needle
// with the cross-track ("2.0" and an arrow) on the side the needle would be
// pegged, hiding that side's dots; within full scale the needle is back.
func TestCDIOffScaleNumber(t *testing.T) {
	u := newTestUnit(t)
	r := image.Rect(0, 0, 140, 22)
	green := func(c *gfx.Canvas, x0, x1 int) int {
		n := 0
		for y := r.Min.Y + 1; y < r.Max.Y-1; y++ {
			for x := x0; x < x1; x++ {
				if c.Img.RGBAAt(x, y) == gfx.Green {
					n++
				}
			}
		}
		return n
	}
	draw := func(xtk float64) *gfx.Canvas {
		u.sol = nav.Solution{Active: true, ToFrom: "TO", XTKNM: xtk, CDIScaleNM: 1, CDI: max(-1, min(1, -xtk))}
		c := gfx.New(r.Dx(), r.Dy())
		u.drawCDI(c, r)
		return c
	}
	cx := r.Dx() / 2

	// 2 NM left of course: fly right, the number is on the right
	c := draw(-2)
	if left, right := green(c, 1, cx-8), green(c, cx+8, r.Max.X-1); left != 0 || right < 20 {
		t.Errorf("left of course: green pixels left %d right %d, want the number on the right", left, right)
	}
	// 2 NM right of course: the number is on the left
	c = draw(2)
	if left, right := green(c, 1, cx-8), green(c, cx+8, r.Max.X-1); right != 0 || left < 20 {
		t.Errorf("right of course: green pixels left %d right %d, want the number on the left", left, right)
	}
	// within full scale: the needle at half scale, nothing at the far right
	// where the number and arrow go
	edge := r.Max.X - 20
	if n := green(draw(-2), edge, r.Max.X-1); n == 0 {
		t.Error("off scale: no arrow at the right end")
	}
	if n := green(draw(-0.5), edge, r.Max.X-1); n != 0 {
		t.Errorf("on scale: %d green pixels at the right end, want none", n)
	}
}
