package gfx

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"testing"
)

// fillRoundGradRef is FillRoundGrad as it was, pixel by pixel.
func (c *Canvas) fillRoundGradRef(r image.Rectangle, rad int, top, bottom color.Color) {
	pr := c.phys(r)
	pc := pr.Intersect(c.pclip())
	prad := rad * c.S
	t := color.RGBAModel.Convert(top).(color.RGBA)
	b := color.RGBAModel.Convert(bottom).(color.RGBA)
	for y := pc.Min.Y; y < pc.Max.Y; y++ {
		f := 0.0
		if pr.Dy() > 1 {
			f = float64(y-pr.Min.Y) / float64(pr.Dy()-1)
		}
		col := lerp(t, b, f)
		for x := pc.Min.X; x < pc.Max.X; x++ {
			if prad == 0 || inRound(x, y, pr, prad) {
				c.blend(x, y, col)
			}
		}
	}
}

// roundRectRef is RoundRect as it was, pixel by pixel.
func (c *Canvas) roundRectRef(r image.Rectangle, rad, w int, col color.Color) {
	pr := c.phys(r)
	pc := pr.Intersect(c.pclip())
	prad, pw := rad*c.S, w*c.S
	in := image.Rect(pr.Min.X+pw, pr.Min.Y+pw, pr.Max.X-pw, pr.Max.Y-pw)
	irad := max(0, prad-pw)
	rgba := color.RGBAModel.Convert(col).(color.RGBA)
	for y := pc.Min.Y; y < pc.Max.Y; y++ {
		for x := pc.Min.X; x < pc.Max.X; x++ {
			if !inRound(x, y, pr, prad) || image.Pt(x, y).In(in) && inRound(x, y, in, irad) {
				continue
			}
			c.blend(x, y, rgba)
		}
	}
}

// fillPolyRef is FillPoly as it was, pixel by pixel.
func (c *Canvas) fillPolyRef(pts [][2]float64, col color.Color) {
	S := float64(c.S)
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, p := range pts {
		minY = math.Min(minY, p[1]*S)
		maxY = math.Max(maxY, p[1]*S)
	}
	clip := c.pclip()
	rgba := color.RGBAModel.Convert(col).(color.RGBA)
	y0 := int(math.Max(math.Floor(minY), float64(clip.Min.Y)))
	y1 := int(math.Min(math.Ceil(maxY), float64(clip.Max.Y)))
	for y := y0; y < y1; y++ {
		fy := float64(y) + 0.5
		var xs []float64
		for i := range pts {
			a, b := pts[i], pts[(i+1)%len(pts)]
			ay, by := a[1]*S, b[1]*S
			if (ay <= fy && by > fy) || (by <= fy && ay > fy) {
				xs = append(xs, a[0]*S+(fy-ay)/(by-ay)*(b[0]*S-a[0]*S))
			}
		}
		for i := 1; i < len(xs); i++ {
			for j := i; j > 0 && xs[j] < xs[j-1]; j-- {
				xs[j], xs[j-1] = xs[j-1], xs[j]
			}
		}
		for i := 0; i+1 < len(xs); i += 2 {
			xa := int(math.Max(math.Round(xs[i]), float64(clip.Min.X)))
			xb := int(math.Min(math.Round(xs[i+1]), float64(clip.Max.X)))
			for x := xa; x < xb; x++ {
				c.blend(x, y, rgba)
			}
		}
	}
}

// TestSpanFills fills random rounded rectangles, gradients and polygons,
// opaque and translucent, at scales 1 to 3, cut by the clip and on a
// translated canvas, and rounded outlines: the row spans paint exactly
// the pixels the pixel by pixel code painted.
func TestSpanFills(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	colour := func() color.RGBA {
		a := uint8(rnd.IntN(256))
		if rnd.IntN(2) == 0 {
			a = 0xff
		}
		m := func() uint8 { return uint8(rnd.IntN(int(a) + 1)) } // premultiplied
		return color.RGBA{m(), m(), m(), a}
	}
	for n := 0; n < 3000; n++ {
		s := 1 + n%3
		got, want := NewScaled(80, 60, s), NewScaled(80, 60, s)
		for i := range got.Img.Pix {
			v := uint8(rnd.IntN(256))
			got.Img.Pix[i], want.Img.Pix[i] = v, v
		}
		gc, wc := got, want
		switch n % 4 {
		case 1: // cut by a smaller clip
			cl := image.Rect(rnd.IntN(30), rnd.IntN(20), 40+rnd.IntN(40), 30+rnd.IntN(30))
			gc, wc = got.Sub(cl), want.Sub(cl)
		case 2: // drawn on a translated canvas
			d := image.Pt(rnd.IntN(20)-10, rnd.IntN(20)-10)
			gc, wc = got.Translate(d), want.Translate(d)
		}
		x, y := rnd.IntN(100)-10, rnd.IntN(80)-10
		r := image.Rect(x, y, x+rnd.IntN(50), y+rnd.IntN(40))
		if n%5 == 3 && n%2 == 1 {
			rad, w := rnd.IntN(25), 1+rnd.IntN(4)
			col := colour()
			gc.RoundRect(r, rad, w, col)
			wc.roundRectRef(r, rad, w, col)
		} else if n%5 == 4 {
			pts := make([][2]float64, 3+rnd.IntN(4))
			for i := range pts {
				pts[i] = [2]float64{rnd.Float64()*100 - 10, rnd.Float64()*80 - 10}
			}
			col := colour()
			gc.FillPoly(pts, col)
			wc.fillPolyRef(pts, col)
		} else {
			rad := rnd.IntN(25)
			top, bottom := colour(), colour()
			gc.FillRoundGrad(r, rad, top, bottom)
			wc.fillRoundGradRef(r, rad, top, bottom)
		}
		if !bytes.Equal(got.Img.Pix, want.Img.Pix) {
			t.Fatalf("case %d (scale %d, %v): pixels differ", n, s, r)
		}
	}
}

// BenchmarkFillRound fills a key-sized rounded rectangle.
func BenchmarkFillRound(b *testing.B) {
	c := NewScaled(400, 200, 2)
	top, bottom := color.RGBA{0x40, 0x40, 0x48, 0xff}, color.RGBA{0x20, 0x20, 0x24, 0xff}
	for b.Loop() {
		c.FillRoundGrad(image.Rect(10, 10, 390, 190), 8, top, bottom)
	}
}
