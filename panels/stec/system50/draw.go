package system50

import (
	"image"
	"image/color"
	"math"
	"time"

	"github.com/irai/fshub/gns/gfx"
)

// The screen is the programmer face as installed: a square slate face in a
// grey bezel with four mounting holes and four screws.
//
//   - the MODES window across the top: STB, HDG, NAV over APR, ALT, REV,
//     lit amber;
//   - the ON/OFF, ALT and NAV keys under the window, white plates;
//   - RDY, a green light, on the left; the TRIM UP and DN lights, amber,
//     on the right with TRIM printed down between them;
//   - the knob in the middle, L– and –R beside it, an index triangle over
//     it and PUSH HDG/STB under it;
//   - the APR and REV keys at the bottom.
//
// Under the face is a strip for the controls mounted elsewhere: the yoke's
// AP disconnect and the panel's GNSS switch with its light.
//
// The shapes and colours are our own drawing; no S-TEC logo, artwork or
// font is used: the logo's place on the face is left blank.

// Screen size in panel pixels: the face (faceH) and the strip.
const (
	W     = 420
	H     = 494
	faceH = 430
)

var (
	bezel      = color.RGBA{0x3c, 0x3f, 0x42, 0xff}
	bezelHi    = color.RGBA{0x5c, 0x60, 0x64, 0xff}
	faceTop    = color.RGBA{0x2a, 0x37, 0x40, 0xff}
	faceBot    = color.RGBA{0x1f, 0x2a, 0x31, 0xff}
	faceEdge   = color.RGBA{0x12, 0x18, 0x1c, 0xff}
	hole       = color.RGBA{0xf4, 0xf4, 0xf4, 0xff}
	winFrame   = color.RGBA{0x7a, 0x7e, 0x82, 0xff}
	winFrameHi = color.RGBA{0x98, 0x9c, 0xa0, 0xff}
	winBack    = color.RGBA{0x1c, 0x1e, 0x20, 0xff}
	winPrint   = color.RGBA{0x9a, 0x9c, 0x9e, 0xff}
	amberLit   = color.RGBA{0xe8, 0xa8, 0x18, 0xff}
	amberOff   = color.RGBA{0x2a, 0x26, 0x1e, 0xff}
	plate      = color.RGBA{0xf2, 0xf2, 0xf0, 0xff}
	plateEdge  = color.RGBA{0xa8, 0xa8, 0xa6, 0xff}
	plateText  = color.RGBA{0x14, 0x14, 0x14, 0xff}
	printText  = color.RGBA{0xf0, 0xf0, 0xf0, 0xff}
	greenLit   = color.RGBA{0x7c, 0xf0, 0x58, 0xff}
	greenOff   = color.RGBA{0x24, 0x3a, 0x22, 0xff}
	lampAmber  = color.RGBA{0xf8, 0xb8, 0x10, 0xff}
	lampOff    = color.RGBA{0x4a, 0x3c, 0x1a, 0xff}
	lampRim    = color.RGBA{0x0a, 0x0c, 0x0e, 0xff}
	stripBack  = color.RGBA{0x0e, 0x0f, 0x10, 0xff}
	frameLine  = color.RGBA{0x46, 0x48, 0x4e, 0xff}
	discTop    = color.RGBA{0xc8, 0x2a, 0x2a, 0xff}
	discBot    = color.RGBA{0x7a, 0x12, 0x12, 0xff}
	keyTop     = color.RGBA{0x50, 0x53, 0x5a, 0xff}
	keyBot     = color.RGBA{0x2a, 0x2c, 0x31, 0xff}
)

type key struct {
	name, label string
	r           image.Rectangle
}

// The knob: the knurled ring out to knobR, the smooth cap inside capR.
const (
	knobR = 50
	capR  = 31
)

var (
	knobC   = image.Pt(206, 292)
	winOut  = image.Rect(50, 46, 358, 188)
	winIn   = image.Rect(60, 56, 348, 178)
	rdyC    = image.Pt(40, 288)
	upC     = image.Pt(382, 110)
	dnC     = image.Pt(382, 288)
	strip   = image.Rect(0, faceH+6, W, H)
	annunXs = [3]int{118, 206, 296}
	annunYs = [2]int{92, 134}
	annuns  = [2][3]string{{STB, HDG, NAV}, {APR, ALT, REV}}
	keys    = []key{
		{"ON/OFF", "ON / OFF", image.Rect(56, 198, 156, 218)},
		{"ALT", "ALT", image.Rect(164, 198, 250, 218)},
		{"NAV", "NAV", image.Rect(272, 198, 356, 218)},
		{"APR", "APR", image.Rect(110, 392, 208, 412)},
		{"REV", "REV", image.Rect(222, 392, 302, 412)},
		{"DISC", "AP DISC", image.Rect(62, faceH+14, 192, H-8)},
		{"GNSS", "GNSS", image.Rect(272, faceH+14, 360, H-8)},
	}
	screws = []image.Point{{37, 130}, {380, 57}, {37, 344}, {380, 372}}
	holes  = []image.Point{{17, 17}, {W - 17, 17}, {17, faceH - 17}, {W - 17, faceH - 17}}
)

// keyAt returns the control at a point: a key, the knob's cap ("PUSH"), the
// knob's ring left or right of centre ("TURN-", "TURN+"), or "".
func keyAt(x, y int) string {
	pt := image.Pt(x, y)
	for _, k := range keys {
		// the plates are thin: take a touch a little above or below them
		if pt.In(k.r.Inset(-4)) {
			return k.name
		}
	}
	switch d := dist(pt, knobC); {
	case d < capR:
		return "PUSH"
	case d <= knobR+8 && x < knobC.X:
		return "TURN-"
	case d <= knobR+8:
		return "TURN+"
	}
	return ""
}

// knobAt returns "TURN" for a point on the knob, else "".
func knobAt(x, y int) string {
	if dist(image.Pt(x, y), knobC) <= knobR+8 {
		return "TURN"
	}
	return ""
}

func dist(a, b image.Point) float64 { return math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y)) }

// Draw implements bus.Screen.
func (p *Panel) Draw() image.Image { return p.DrawScaled(1) }

// DrawScaled renders the programmer at s device pixels per panel pixel.
func (p *Panel) DrawScaled(s int) image.Image {
	if s < 1 {
		s = 1
	}
	st := p.Status()
	blink := time.Now().UnixMilli()/300%2 == 0
	c := gfx.NewScaled(W, H, s)
	c.Fill(c.Bounds(), color.Black)
	drawFace(c)
	drawWindow(c, st, blink)
	for _, k := range keys[:5] {
		drawPlate(c, k)
	}

	// RDY: flashes after the AP let go by itself, until acknowledged
	rdy := st.RDY && !(st.Fault && !blink)
	drawLamp(c, rdyC, rdy, greenLit, greenOff)
	c.TextC(rdyC.X, rdyC.Y+16, "RDY", printText, gfx.BoldLabel)

	// TRIM: UP over its light, TRIM printed down the face, the DN light
	c.TextC(upC.X, upC.Y-36, "UP", printText, gfx.BoldBody)
	drawLamp(c, upC, st.TrimUp, lampAmber, lampOff)
	lh := gfx.LineH(gfx.BoldLabel)
	for i, r := range "TRIM" {
		c.TextC(upC.X, 168+i*(lh+4), string(r), printText, gfx.BoldLabel)
	}
	drawLamp(c, dnC, st.TrimDn, lampAmber, lampOff)
	c.TextC(dnC.X, dnC.Y+16, "DN", printText, gfx.BoldBody)

	// the knob, its index and its markings
	tri := [][2]float64{{float64(knobC.X) - 7, 228}, {float64(knobC.X) + 7, 228}, {float64(knobC.X), 240}}
	c.FillPoly(tri, printText)
	ty := knobC.Y - gfx.LineH(gfx.BoldIdent)/2
	c.TextR(knobC.X-knobR-12, ty, "L–", printText, gfx.BoldIdent)
	c.Text(knobC.X+knobR+12, ty, "–R", printText, gfx.BoldIdent)
	drawKnob(c, knobC, 12*float64(st.Turn))
	c.TextC(knobC.X, 360, "PUSH HDG/STB", printText, gfx.BoldBody)

	drawStrip(c, st, blink)
	return c.Img
}

// drawFace draws the bezel with its mounting holes, the slate face and its
// screws.
func drawFace(c *gfx.Canvas) {
	plateR := image.Rect(0, 0, W, faceH)
	c.FillRound(plateR, 10, bezel)
	c.RoundRect(plateR, 10, 1, bezelHi)
	for _, h := range holes {
		c.Disc(h.X, h.Y, 8, hole)
		c.Ring(h.X, h.Y, 8, 1, color.RGBA{0x88, 0x88, 0x88, 0xff})
	}
	// the face is square with its corners cut away round the holes: an
	// edge, then the face, shaded down in bands
	oct := func(in, cut float64) [][2]float64 {
		w, h := float64(W), float64(faceH)
		return [][2]float64{
			{cut, in}, {w - cut, in}, {w - in, cut}, {w - in, h - cut}, {w - cut, h - in},
			{cut, h - in}, {in, h - cut}, {in, cut},
		}
	}
	c.FillPoly(oct(6, 34), faceEdge)
	c.FillPoly(oct(8, 35), faceTop)
	for y := 120; y < faceH-8; y += 2 {
		t := float64(y-120) / float64(faceH-128)
		col := mix(faceTop, faceBot, t)
		x0, x1 := 9, W-9
		if y > faceH-35 {
			d := y - (faceH - 35)
			x0, x1 = 9+d, W-9-d
		}
		c.Fill(image.Rect(x0, y, x1, y+2), col)
	}
	for _, sc := range screws {
		drawScrew(c, sc)
	}
}

// drawScrew draws a cross-head screw.
func drawScrew(c *gfx.Canvas, at image.Point) {
	c.Disc(at.X, at.Y+1, 7, color.RGBA{0x08, 0x0a, 0x0c, 0xff})
	c.Disc(at.X, at.Y, 6, color.RGBA{0x54, 0x58, 0x5c, 0xff})
	c.Disc(at.X-1, at.Y-1, 4, color.RGBA{0x6c, 0x70, 0x74, 0xff})
	d := color.RGBA{0x14, 0x16, 0x18, 0xff}
	c.ThickLine(at.X-4, at.Y-4, at.X+4, at.Y+4, 2, d)
	c.ThickLine(at.X-4, at.Y+4, at.X+4, at.Y-4, 2, d)
}

// drawWindow draws the MODES window. A mode flashes when its signal is not
// valid (NAV without a CDI, HDG on GNSS without steering).
func drawWindow(c *gfx.Canvas, st Status, blink bool) {
	c.FillRound(winOut, 10, winFrame)
	c.RoundRect(winOut, 10, 1, winFrameHi)
	c.FillRound(winIn, 5, winBack)
	// MODES, with the bracket printed under the window's top edge
	my := winIn.Min.Y + 6
	lw := gfx.TextW("MODES", gfx.Label)
	cx := (winIn.Min.X + winIn.Max.X) / 2
	c.TextC(cx, my-2, "MODES", winPrint, gfx.Label)
	ly := my + gfx.LineH(gfx.Label)/2 - 1
	c.HLine(winIn.Min.X+24, cx-lw/2-6, ly, winPrint)
	c.HLine(cx+lw/2+6, winIn.Max.X-24, ly, winPrint)
	c.VLine(winIn.Min.X+24, ly, ly+5, winPrint)
	c.VLine(winIn.Max.X-24, ly, ly+5, winPrint)

	flashing := map[string]bool{}
	if st.NoNav {
		if st.Mode == HDG {
			flashing[HDG] = true
		} else {
			flashing[NAV] = true
		}
	}
	for row, names := range annuns {
		for col, m := range names {
			on := st.Lit(m) && !(flashing[m] && !blink)
			col2 := amberOff
			if on {
				col2 = amberLit
			}
			c.TextC(annunXs[col], annunYs[row], m, col2, gfx.BoldIdent)
		}
	}
}

// drawPlate draws a key: a white plate with its name in black.
func drawPlate(c *gfx.Canvas, k key) {
	rad := k.r.Dy() / 2
	c.FillRound(k.r.Add(image.Pt(0, 1)), rad, color.RGBA{0, 0, 0, 0xa0})
	c.FillRound(k.r, rad, plate)
	c.RoundRect(k.r, rad, 1, plateEdge)
	ty := k.r.Min.Y + (k.r.Dy()-gfx.LineH(gfx.BoldLabel))/2
	c.TextC(k.r.Min.X+k.r.Dx()/2, ty, k.label, plateText, gfx.BoldLabel)
}

// drawLamp draws a round light in a dark rim, lit with a bright centre.
func drawLamp(c *gfx.Canvas, at image.Point, on bool, lit, off color.RGBA) {
	c.Disc(at.X, at.Y, 11, lampRim)
	if !on {
		c.Disc(at.X, at.Y, 9, off)
		c.Disc(at.X-3, at.Y-3, 2, color.RGBA{off.R + 0x18, off.G + 0x18, off.B + 0x18, 0xff})
		return
	}
	c.Disc(at.X, at.Y, 9, lit)
	c.Disc(at.X-1, at.Y-1, 6, mix(lit, color.RGBA{0xff, 0xff, 0xf0, 0xff}, 0.45))
	c.Disc(at.X-2, at.Y-2, 2, color.RGBA{0xff, 0xff, 0xff, 0xff})
}

// drawKnob draws the knob: a knurled silver ring that turns angle degrees
// clockwise with the knob, and a brushed cap that does not show the turn.
func drawKnob(c *gfx.Canvas, at image.Point, angle float64) {
	c.Disc(at.X+1, at.Y+4, knobR+1, color.RGBA{0, 0, 0, 0xb0})
	c.Disc(at.X, at.Y, knobR, color.RGBA{0x9c, 0x9e, 0xa2, 0xff})
	// the knurling: dark and light ridges round the ring, lit from the top
	// left
	const ridges = 72
	for i := 0; i < ridges; i++ {
		a := (float64(i)*360/ridges + angle) * math.Pi / 180
		sx, cy := math.Sin(a), -math.Cos(a)
		light := 0.5 + 0.5*math.Cos(a+math.Pi/4) // brightest at the top left
		v := uint8(0x50 + 0x80*light)
		if i%2 == 1 {
			v = uint8(0x28 + 0x40*light)
		}
		col := color.RGBA{v, v, v + 4, 0xff}
		c.ThickLine(at.X+int(math.Round(sx*(capR+4))), at.Y+int(math.Round(cy*(capR+4))),
			at.X+int(math.Round(sx*(knobR-2))), at.Y+int(math.Round(cy*(knobR-2))), 2, col)
	}
	c.Ring(at.X, at.Y, knobR, 1, color.RGBA{0x30, 0x32, 0x36, 0xff})
	// the ring's mark, which shows how far the knob is turned
	a := angle * math.Pi / 180
	c.ThickLine(at.X+int(math.Round(math.Sin(a)*(capR+5))), at.Y-int(math.Round(math.Cos(a)*(capR+5))),
		at.X+int(math.Round(math.Sin(a)*(knobR-3))), at.Y-int(math.Round(math.Cos(a)*(knobR-3))), 3, color.RGBA{0x10, 0x10, 0x12, 0xff})
	// the cap: a domed metal face, light at the top left
	c.Disc(at.X, at.Y, capR+3, color.RGBA{0x2a, 0x2c, 0x30, 0xff})
	for r := capR; r > 0; r-- {
		t := float64(r) / capR
		v := uint8(0xc8 - 0x50*t)
		off := int(math.Round((1 - t) * -6))
		c.Disc(at.X+off, at.Y+off, r, color.RGBA{v, v, v + 4, 0xff})
	}
	c.Ring(at.X, at.Y, capR, 1, color.RGBA{0x58, 0x5a, 0x5e, 0xff})
}

// drawStrip draws the controls mounted elsewhere: the yoke's AP DISC and
// the panel's GNSS switch, whose light shows it on (flashing in HDG with
// no steering).
func drawStrip(c *gfx.Canvas, st Status, blink bool) {
	c.FillRound(strip, 8, stripBack)
	c.RoundRect(strip, 8, 1, frameLine)
	ty := strip.Min.Y + (strip.Dy()-gfx.LineH(gfx.Label))/2
	c.Text(12, ty, "YOKE", printText, gfx.Label)
	c.Text(212, ty, "PANEL", printText, gfx.Label)
	for _, k := range keys[5:] {
		top, bot, rad := keyTop, keyBot, 7
		if k.name == "DISC" {
			top, bot, rad = discTop, discBot, k.r.Dy()/2
		}
		c.FillRound(k.r.Add(image.Pt(0, 2)), rad, color.RGBA{0, 0, 0, 0x90})
		c.FillRoundGrad(k.r, rad, top, bot)
		c.RoundRect(k.r, rad, 1, color.RGBA{0x0c, 0x0c, 0x0e, 0xff})
		c.TextC(k.r.Min.X+k.r.Dx()/2, k.r.Min.Y+(k.r.Dy()-gfx.LineH(gfx.BoldBody))/2, k.label, printText, gfx.BoldBody)
	}
	g := keys[6].r
	on := st.GNSS && !(st.AP && st.NoNav && st.Mode == HDG && !blink)
	drawLamp(c, image.Pt(g.Max.X+24, g.Min.Y+g.Dy()/2), on, greenLit, greenOff)
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t) }
	return color.RGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 0xff}
}
