package gfx

import (
	"image"
	"image/color"
	"math"
)

// Shapes for the touchscreen navigator (gtn/unit): rounded keys, filled
// polygons (arrows, symbols) and vertical gradients. All take logical
// coordinates and are drawn at the canvas's physical resolution.

// inRound reports whether physical pixel (x,y) lies inside rounded
// rectangle pr with physical corner radius rad.
func inRound(x, y int, pr image.Rectangle, rad int) bool {
	cx, cy := x, y
	switch {
	case x < pr.Min.X+rad:
		cx = pr.Min.X + rad
	case x >= pr.Max.X-rad:
		cx = pr.Max.X - rad - 1
	}
	switch {
	case y < pr.Min.Y+rad:
		cy = pr.Min.Y + rad
	case y >= pr.Max.Y-rad:
		cy = pr.Max.Y - rad - 1
	}
	dx, dy := float64(x-cx), float64(y-cy)
	return dx*dx+dy*dy <= float64(rad*rad)+float64(rad)*0.5
}

// FillRound paints a rounded rectangle with corner radius rad (logical).
func (c *Canvas) FillRound(r image.Rectangle, rad int, col color.Color) {
	c.FillRoundGrad(r, rad, col, col)
}

// FillRoundGrad paints a rounded rectangle shaded from top to bottom.
// Translucent colours blend over what is there (a glass panel over a
// picture); opaque ones replace it.
func (c *Canvas) FillRoundGrad(r image.Rectangle, rad int, top, bottom color.Color) {
	pr := c.phys(r)
	pc := pr.Intersect(c.pclip()).Intersect(c.Img.Rect)
	prad := rad * c.S
	t := color.RGBAModel.Convert(top).(color.RGBA)
	b := color.RGBAModel.Convert(bottom).(color.RGBA)
	// a radius wider than half the shape: the corner test pixel by pixel
	slow := roundSlow(pr, prad)
	r2 := roundLimit(prad)
	for y := pc.Min.Y; y < pc.Max.Y; y++ {
		f := 0.0
		if pr.Dy() > 1 {
			f = float64(y-pr.Min.Y) / float64(pr.Dy()-1)
		}
		col := lerp(t, b, f)
		if slow {
			for x := pc.Min.X; x < pc.Max.X; x++ {
				if inRound(x, y, pr, prad) {
					c.blend(x, y, col)
				}
			}
			continue
		}
		x0, x1 := roundSpan(y, pr, prad, r2)
		c.span(max(x0, pc.Min.X), min(x1, pc.Max.X), y, col)
	}
}

// roundSpan is the span of row y (one of pr's) inside rounded rectangle
// pr with physical corner radius rad, as inRound tests each pixel, for a
// radius no wider than half the shape; r2 is inRound's limit for rad. It
// is all of the row, except in the corner rows, where it is cut to the
// corner circles.
func roundSpan(y int, pr image.Rectangle, rad int, r2 float64) (x0, x1 int) {
	x0, x1 = pr.Min.X, pr.Max.X
	if rad <= 0 {
		return
	}
	dy := 0
	switch {
	case y < pr.Min.Y+rad:
		dy = pr.Min.Y + rad - y
	case y >= pr.Max.Y-rad:
		dy = y - (pr.Max.Y - rad - 1)
	}
	if dy > 0 {
		k := int(math.Sqrt(max(0, r2-float64(dy*dy))))
		for float64((k+1)*(k+1)+dy*dy) <= r2 {
			k++
		}
		for k > 0 && float64(k*k+dy*dy) > r2 {
			k--
		}
		if float64(dy*dy) > r2 {
			return x0, x0 // the corner's row lies past the circle
		}
		x0, x1 = pr.Min.X+rad-k, pr.Max.X-rad+k
	}
	return
}

// roundLimit is inRound's limit for a radius.
func roundLimit(rad int) float64 { return float64(rad*rad) + float64(rad)*0.5 }

// roundSlow reports whether a rounded rectangle's radius is wider than
// half the shape, where roundSpan does not apply.
func roundSlow(pr image.Rectangle, rad int) bool {
	return rad > 0 && (2*rad > pr.Dx() || 2*rad > pr.Dy())
}

// span paints physical pixels x0 to x1 (not included) of row y with
// premultiplied col, as blend paints each.
func (c *Canvas) span(x0, x1, y int, s color.RGBA) {
	if x1 <= x0 || s.A == 0 {
		return
	}
	pix := c.Img.Pix[c.Img.PixOffset(x0, y):c.Img.PixOffset(x1, y)]
	if s.A == 0xff {
		pix[0], pix[1], pix[2], pix[3] = s.R, s.G, s.B, s.A
		for n := 4; n < len(pix); n *= 2 {
			copy(pix[n:], pix[:n])
		}
		return
	}
	a := 255 - uint32(s.A)
	for i := 0; i < len(pix); i += 4 {
		pix[i] = uint8(uint32(s.R) + uint32(pix[i])*a/255)
		pix[i+1] = uint8(uint32(s.G) + uint32(pix[i+1])*a/255)
		pix[i+2] = uint8(uint32(s.B) + uint32(pix[i+2])*a/255)
		pix[i+3] = uint8(uint32(s.A) + uint32(pix[i+3])*a/255)
	}
}

// blend paints physical pixel (x,y) with premultiplied col: replacing it
// when col is opaque, blending over it otherwise.
func (c *Canvas) blend(x, y int, s color.RGBA) {
	if s.A == 0xff {
		c.Img.SetRGBA(x, y, s)
		return
	}
	if s.A == 0 {
		return
	}
	a := uint32(s.A)
	d := c.Img.RGBAAt(x, y)
	// s is premultiplied: out = s + d*(1-a)
	m := func(sv, dv uint8) uint8 { return uint8(uint32(sv) + uint32(dv)*(255-a)/255) }
	c.Img.SetRGBA(x, y, color.RGBA{m(s.R, d.R), m(s.G, d.G), m(s.B, d.B), m(s.A, d.A)})
}

// RoundRect draws a rounded rectangle outline w logical pixels wide.
func (c *Canvas) RoundRect(r image.Rectangle, rad, w int, col color.Color) {
	pr := c.phys(r)
	pc := pr.Intersect(c.pclip())
	prad := rad * c.S
	pw := w * c.S
	in := image.Rect(pr.Min.X+pw, pr.Min.Y+pw, pr.Max.X-pw, pr.Max.Y-pw)
	irad := prad - pw
	if irad < 0 {
		irad = 0
	}
	rgba := color.RGBAModel.Convert(col).(color.RGBA)
	if !roundSlow(pr, prad) && (in.Empty() || !roundSlow(in, irad)) {
		// each row: the outer span less the inner one, painted as spans
		pc = pc.Intersect(c.Img.Rect)
		r2, ir2 := roundLimit(prad), roundLimit(irad)
		for y := pc.Min.Y; y < pc.Max.Y; y++ {
			x0, x1 := roundSpan(y, pr, prad, r2)
			x0, x1 = max(x0, pc.Min.X), min(x1, pc.Max.X)
			i0, i1 := x1, x1 // no hole
			if y >= in.Min.Y && y < in.Max.Y && !in.Empty() {
				i0, i1 = roundSpan(y, in, irad, ir2)
				i0, i1 = max(i0, x0), min(i1, x1)
				if i1 <= i0 {
					i0, i1 = x1, x1
				}
			}
			c.span(x0, i0, y, rgba)
			c.span(i1, x1, y, rgba)
		}
		return
	}
	for y := pc.Min.Y; y < pc.Max.Y; y++ {
		for x := pc.Min.X; x < pc.Max.X; x++ {
			if !inRound(x, y, pr, prad) {
				continue
			}
			if image.Pt(x, y).In(in) && inRound(x, y, in, irad) {
				continue
			}
			c.blend(x, y, rgba)
		}
	}
}

// FillGrad paints a rectangle shaded from top to bottom.
func (c *Canvas) FillGrad(r image.Rectangle, top, bottom color.Color) {
	c.FillRoundGrad(r, 0, top, bottom)
}

func lerp(a, b color.RGBA, f float64) color.RGBA {
	m := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*f)) }
	return color.RGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), m(a.A, b.A)}
}

// FillPoly fills a polygon given in logical coordinates (float, so rotated
// symbols keep their shape at any scale). Even-odd rule. A translucent
// colour blends over what is there.
func (c *Canvas) FillPoly(pts [][2]float64, col color.Color) {
	if len(pts) < 3 {
		return
	}
	S := float64(c.S)
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, p := range pts {
		minY = math.Min(minY, p[1]*S)
		maxY = math.Max(maxY, p[1]*S)
	}
	clip := c.pclip().Intersect(c.Img.Rect)
	rgba := color.RGBAModel.Convert(col).(color.RGBA)
	y0 := int(math.Max(math.Floor(minY), float64(clip.Min.Y)))
	y1 := int(math.Min(math.Ceil(maxY), float64(clip.Max.Y)))
	xs := make([]float64, 0, 8)
	for y := y0; y < y1; y++ {
		fy := float64(y) + 0.5
		xs = xs[:0]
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
			c.span(xa, xb, y, rgba)
		}
	}
}

// Ring draws a circle outline w logical pixels wide.
func (c *Canvas) Ring(cx, cy, r, w int, col color.Color) {
	pr := float64(r * c.S)
	pcx, pcy := float64(c.centre(cx)), float64(c.centre(cy))
	steps := int(math.Max(48, pr*6))
	px, py := int(pcx+pr), int(pcy)
	for i := 1; i <= steps; i++ {
		a := 2 * math.Pi * float64(i) / float64(steps)
		x := int(math.Round(pcx + pr*math.Cos(a)))
		y := int(math.Round(pcy + pr*math.Sin(a)))
		c.pline(px, py, x, y, w*c.S, col)
		px, py = x, y
	}
}

// ShadeRound blends col, with its alpha, over a rounded rectangle: a
// translucent panel over a picture (FillRound writes col as it is).
// It is FillRound, kept for its name at call sites that shade.
func (c *Canvas) ShadeRound(r image.Rectangle, rad int, col color.Color) {
	c.FillRoundGrad(r, rad, col, col)
}
