package face

import (
	"image"
	"image/color"
	"math"

	"github.com/irai/fshub/gns/gfx"
)

// Colours, close to the browser bezels'.
var (
	bodyTop    = rgb(0x46, 0x48, 0x4d)
	bodyBottom = rgb(0x1d, 0x1e, 0x21)
	bodyEdge   = rgb(0x0c, 0x0c, 0x0d)
	frameEdge  = rgb(0x5c, 0x5f, 0x66)
	keyTop     = rgb(0x4b, 0x4e, 0x54)
	keyBottom  = rgb(0x23, 0x24, 0x27)
	keyDownTop = rgb(0x2e, 0x30, 0x34)
	keyDownBot = rgb(0x17, 0x18, 0x1a)
	keyEdge    = rgb(0x11, 0x11, 0x11)
	ink        = rgb(0xe8, 0xe8, 0xe8)
	knobEdge   = rgb(0x0e, 0x0e, 0x10)
	knobOuter  = rgb(0x3c, 0x3e, 0x43)
	knobShine  = rgb(0x55, 0x58, 0x5e)
	knobInner  = rgb(0x2c, 0x2d, 0x30)
	knurl      = rgb(0x26, 0x27, 0x2a)
	pushCol    = rgb(0x3a, 0x3c, 0x40)
	pushDown   = rgb(0x24, 0x25, 0x28)
	arrow      = rgb(0x63, 0xa5, 0xe3)
	lettering  = rgb(0xc9, 0xcc, 0xd1)
)

func rgb(r, g, b uint8) color.RGBA { return color.RGBA{r, g, b, 0xff} }

// drawStatic draws everything that does not change: the body, the screen
// frame, lettering, decoration, knobs and keys at rest.
func (f *Face) drawStatic(c *gfx.Canvas) {
	all := image.Rect(0, 0, f.W, f.H)
	top, bot := f.BodyTop, f.BodyBottom
	if top.A == 0 {
		top, bot = bodyTop, bodyBottom
	}
	c.FillRoundGrad(all, f.Radius, top, bot)
	c.RoundRect(all, f.Radius, 2, bodyEdge)
	fr := f.Frame
	if fr.Empty() {
		fr = f.Screen.Inset(-6)
	}
	c.FillRound(fr, 8, gfx.Black)
	c.RoundRect(fr, 8, 2, frameEdge)
	for _, d := range f.Deco {
		if d.Circle {
			cx, cy, r := d.R.Min.X+d.R.Dx()/2, d.R.Min.Y+d.R.Dy()/2, d.R.Dx()/2
			c.Disc(cx, cy, r, d.Fill)
			if d.Line.A != 0 {
				c.Ring(cx, cy, r, 1, d.Line)
			}
			continue
		}
		c.FillRound(d.R, 4, d.Fill)
		if d.Line.A != 0 {
			c.RoundRect(d.R, 4, 1, d.Line)
		}
	}
	for _, t := range f.Text {
		size := t.Size
		if size == 0 {
			size = gfx.BoldLabel
		}
		col := t.Col
		if col.A == 0 {
			col = lettering
		}
		switch t.Align {
		case -1:
			c.Text(t.X, t.Y, t.S, col, size)
		case 1:
			c.TextR(t.X, t.Y, t.S, col, size)
		default:
			c.TextC(t.X, t.Y, t.S, col, size)
		}
	}
	for i := range f.Knobs {
		drawKnob(c, &f.Knobs[i], false)
	}
	for i := range f.Keys {
		drawKey(c, &f.Keys[i], false)
	}
}

// drawKey draws a key, pressed or at rest.
func drawKey(c *gfx.Canvas, k *Key, pressed bool) {
	r := k.R
	rad := min(8, r.Dy()/4)
	top, bot := keyTop, keyBottom
	if pressed {
		top, bot = keyDownTop, keyDownBot
	}
	c.FillRoundGrad(r, rad, top, bot)
	c.RoundRect(r, rad, 2, keyEdge)
	cx, cy := r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2
	if pressed {
		cy++ // the cap goes down a little
	}
	size := k.Size
	if size == 0 {
		size = gfx.BoldBody
	}
	switch k.Icon {
	case IconDirect:
		directIcon(c, cx, cy)
		return
	case IconHome:
		homeIcon(c, cx, cy)
		return
	}
	// an icon beside the label: centre the pair
	iw := 0
	switch k.Icon {
	case IconFlip:
		iw = 18
	case IconUp, IconDown:
		iw = 14
	}
	tw := 0
	if k.Label != "" {
		tw = gfx.TextW(k.Label, size)
	}
	gap := 0
	if iw > 0 && tw > 0 {
		gap = 6
	}
	x := cx - (iw+gap+tw)/2
	switch k.Icon {
	case IconFlip:
		flipIcon(c, x, cy)
	case IconUp:
		triangle(c, x, cy, 14, true)
	case IconDown:
		triangle(c, x, cy, 14, false)
	}
	if tw > 0 {
		c.Text(x+iw+gap, cy-gfx.LineH(size)/2, k.Label, ink, size)
	}
}

// directIcon is Direct-To: a D with an arrow through it.
func directIcon(c *gfx.Canvas, cx, cy int) {
	h := gfx.LineH(gfx.BoldIdent)
	c.TextC(cx-2, cy-h/2, "D", ink, gfx.BoldIdent)
	c.ThickLine(cx-22, cy, cx+12, cy, 3, ink)
	c.FillPoly([][2]float64{{float64(cx + 12), float64(cy - 7)}, {float64(cx + 22), float64(cy)}, {float64(cx + 12), float64(cy + 7)}}, ink)
}

// homeIcon is a house outline.
func homeIcon(c *gfx.Canvas, cx, cy int) {
	c.ThickLine(cx-15, cy, cx, cy-13, 3, ink)
	c.ThickLine(cx, cy-13, cx+15, cy, 3, ink)
	c.ThickLine(cx-10, cy-4, cx-10, cy+12, 3, ink)
	c.ThickLine(cx-10, cy+12, cx+10, cy+12, 3, ink)
	c.ThickLine(cx+10, cy+12, cx+10, cy-4, 3, ink)
}

// flipIcon is the flip-flop pair: an arrow up and an arrow down.
func flipIcon(c *gfx.Canvas, x, cy int) {
	f := func(v int) float64 { return float64(v) }
	c.FillPoly([][2]float64{{f(x), f(cy - 2)}, {f(x + 4), f(cy - 9)}, {f(x + 8), f(cy - 2)}}, ink)
	c.Fill(image.Rect(x+3, cy-3, x+5, cy+6), ink)
	c.FillPoly([][2]float64{{f(x + 10), f(cy + 2)}, {f(x + 14), f(cy + 9)}, {f(x + 18), f(cy + 2)}}, ink)
	c.Fill(image.Rect(x+13, cy-6, x+15, cy+3), ink)
}

// triangle is a filled triangle w wide pointing up or down, centred on cy.
func triangle(c *gfx.Canvas, x, cy, w int, up bool) {
	f := func(v int) float64 { return float64(v) }
	h := w * 3 / 4
	if up {
		c.FillPoly([][2]float64{{f(x), f(cy + h/2)}, {f(x + w/2), f(cy - h/2)}, {f(x + w), f(cy + h/2)}}, ink)
		return
	}
	c.FillPoly([][2]float64{{f(x), f(cy - h/2)}, {f(x + w/2), f(cy + h/2)}, {f(x + w), f(cy - h/2)}}, ink)
}

// drawKnob draws a knob: a knurled outer ring, the inner knob, the push and
// blue arrows on each ring that turns.
func drawKnob(c *gfx.Canvas, k *Knob, pushed bool) {
	x, y, r := k.C.X, k.C.Y, k.R
	if !pushed {
		c.Disc(x, y, r, knobEdge)
		c.Disc(x, y, r-2, knobOuter)
		c.Ring(x, y, r-4, 1, knobShine)
		knurling(c, x, y, r-4, r-10, 48)
		if k.Inner > 0 {
			c.Disc(x, y, k.Inner+1, knobEdge)
			c.Disc(x, y, k.Inner-1, knobInner)
			knurling(c, x, y, k.Inner-3, k.Inner-7, 32)
		}
		if k.Outer != "" {
			arrows(c, x, y, r)
		}
		if k.InnerName != "" && k.Inner > 0 {
			arrows(c, x, y, k.Inner)
		}
		if k.Label != "" {
			c.TextC(x, y-r-gfx.LineH(gfx.BoldLabel)-6, k.Label, lettering, gfx.BoldLabel)
		}
	}
	if k.Push > 0 {
		col := pushCol
		if pushed {
			col = pushDown
		}
		c.Disc(x, y, k.Push, col)
		c.Ring(x, y, k.Push, 1, keyEdge)
	}
}

// knurling draws n short radial lines between radii r0 and r1.
func knurling(c *gfx.Canvas, x, y, r0, r1, n int) {
	for i := 0; i < n; i++ {
		a := float64(i) * 2 * math.Pi / float64(n)
		ca, sa := math.Cos(a), math.Sin(a)
		c.Line(x+int(math.Round(float64(r0)*ca)), y+int(math.Round(float64(r0)*sa)),
			x+int(math.Round(float64(r1)*ca)), y+int(math.Round(float64(r1)*sa)), knurl)
	}
}

// arrows draws the turn arrows on a ring of radius r: left and right,
// pointing outwards, as on the browser bezel.
func arrows(c *gfx.Canvas, x, y, r int) {
	tip := float64(r) * 0.14
	base := tip + math.Max(6, float64(r)*0.15)
	half := math.Max(5, float64(r)*0.13)
	fx, fy := float64(x), float64(y)
	R := float64(r)
	c.FillPoly([][2]float64{{fx - R + tip, fy}, {fx - R + base, fy - half}, {fx - R + base, fy + half}}, arrow)
	c.FillPoly([][2]float64{{fx + R - tip, fy}, {fx + R - base, fy - half}, {fx + R - base, fy + half}}, arrow)
}
