package system50

import (
	"image"
	"image/color"
	"math"
	"time"

	"github.com/irai/fshub/gns/gfx"
)

// The screen is the programmer face with, under it, a strip for the
// controls mounted elsewhere in the aircraft: the yoke's AP disconnect and
// the remote GNSS switch with its light.
//
//   - the TURN knob on the left, centred at its detent, L and R beside it;
//   - the annunciator window in the middle: RDY, AP, ST, HD, TRK, ALT,
//     GPSS, and the TRIM arrows;
//   - the AP and ALT keys under the window;
//   - the mode selector on the right: ST, HD, LO, HI.
//
// The shapes and colours are our own drawing; no S-TEC artwork, logo or
// font is used.

// Screen size in panel pixels: the programmer face (faceH) and the strip.
const (
	W     = 640
	H     = 290
	faceH = 236
)

var (
	bodyTop   = color.RGBA{0x30, 0x31, 0x34, 0xff}
	bodyBot   = color.RGBA{0x17, 0x18, 0x1a, 0xff}
	bodyEdge  = color.RGBA{0x4a, 0x4c, 0x52, 0xff}
	frameLine = color.RGBA{0x46, 0x48, 0x4e, 0xff}
	winBack   = color.RGBA{0x05, 0x05, 0x06, 0xff}
	keyTop    = color.RGBA{0x50, 0x53, 0x5a, 0xff}
	keyBot    = color.RGBA{0x2a, 0x2c, 0x31, 0xff}
	keyEdge   = color.RGBA{0x0c, 0x0c, 0x0e, 0xff}
	keyText   = color.RGBA{0xf0, 0xf0, 0xf0, 0xff}
	printText = color.RGBA{0xd8, 0xd8, 0xd8, 0xff}
	dimText   = color.RGBA{0x30, 0x30, 0x32, 0xff}
	litGreen  = color.RGBA{0x40, 0xe8, 0x60, 0xff}
	litAmber  = color.RGBA{0xf0, 0xc0, 0x20, 0xff}
	litRed    = color.RGBA{0xf0, 0x30, 0x30, 0xff}
	knobDark  = color.RGBA{0x14, 0x14, 0x16, 0xff}
	knobRim   = color.RGBA{0x5a, 0x5c, 0x62, 0xff}
	stripBack = color.RGBA{0x0e, 0x0f, 0x10, 0xff}
	discTop   = color.RGBA{0xc8, 0x2a, 0x2a, 0xff}
	discBot   = color.RGBA{0x7a, 0x12, 0x12, 0xff}
)

type key struct {
	name, label string
	r           image.Rectangle
}

const knobR = 46

var (
	turnC  = image.Pt(100, 128)
	modeC  = image.Pt(540, 128)
	window = image.Rect(194, 24, 446, 124)
	strip  = image.Rect(0, faceH+4, W, H)
	keys   = []key{
		{"AP", "AP", image.Rect(214, 150, 304, 204)},
		{"ALT", "ALT", image.Rect(336, 150, 426, 204)},
		{"DISC", "AP DISC", image.Rect(72, faceH+10, 232, H-6)},
		{"GNSS", "GNSS", image.Rect(440, faceH+10, 560, H-6)},
	}
	// mode selector positions, degrees clockwise from straight up
	modeAngle = map[string]float64{ST: -60, HD: -20, LO: 20, HI: 60}
)

// keyAt returns the control at a point: a key, a knob's left or right half
// ("TURN-", "MODE+"...), the TURN knob's centre ("TURN0"), or "".
func keyAt(x, y int) string {
	pt := image.Pt(x, y)
	for _, k := range keys {
		if pt.In(k.r) {
			return k.name
		}
	}
	if n := knobAt(x, y); n != "" {
		c := turnC
		if n == "MODE" {
			c = modeC
		}
		switch {
		case n == "TURN" && dist(pt, c) < 14:
			return "TURN0"
		case x < c.X:
			return n + "-"
		default:
			return n + "+"
		}
	}
	return ""
}

// knobAt returns "TURN" or "MODE" for a point on that knob, else "".
func knobAt(x, y int) string {
	pt := image.Pt(x, y)
	switch {
	case dist(pt, turnC) <= knobR+8:
		return "TURN"
	case dist(pt, modeC) <= knobR+8:
		return "MODE"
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
	face := image.Rect(0, 0, W, faceH)
	c.FillRoundGrad(face, 12, bodyTop, bodyBot)
	c.RoundRect(face, 12, 1, bodyEdge)
	c.FillRound(strip, 8, stripBack)
	c.RoundRect(strip, 8, 1, frameLine)
	c.Text(14, strip.Min.Y+(strip.Dy()-gfx.LineH(gfx.Label))/2, "YOKE", printText, gfx.Label)
	c.Text(380, strip.Min.Y+(strip.Dy()-gfx.LineH(gfx.Label))/2, "PANEL", printText, gfx.Label)
	c.TextC(W/2, faceH-24, "SYSTEM FIFTY", printText, gfx.BoldLabel)

	drawWindow(c, st, blink)
	for _, k := range keys {
		drawKey(c, k)
	}
	// the GNSS switch's light
	g := keys[3].r
	lamp := dimText
	if st.GNSS {
		lamp = litGreen
		if st.AP && st.NoNav && st.Mode == HD && !blink {
			lamp = dimText
		}
	}
	c.Disc(g.Max.X+20, g.Min.Y+g.Dy()/2, 8, color.RGBA{5, 5, 5, 0xff})
	c.Disc(g.Max.X+20, g.Min.Y+g.Dy()/2, 6, lamp)

	// TURN knob: the pointer swings up to 120° each way from its detent
	c.TextC(turnC.X, 10, "TURN", printText, gfx.BoldLabel)
	c.TextC(turnC.X-knobR-18, turnC.Y-8, "L", printText, gfx.BoldBody)
	c.TextC(turnC.X+knobR+18, turnC.Y-8, "R", printText, gfx.BoldBody)
	drawKnob(c, turnC, 120*float64(st.Turn)/TurnClicks)

	// mode selector: the positions printed round it
	c.TextC(modeC.X, 10, "MODE", printText, gfx.BoldLabel)
	for _, m := range Selector {
		a := modeAngle[m] * math.Pi / 180
		x := modeC.X + int(math.Round(math.Sin(a)*(knobR+20)))
		y := modeC.Y - int(math.Round(math.Cos(a)*(knobR+20))) - gfx.LineH(gfx.BoldLabel)/2
		col := printText
		if m == st.Mode {
			col = litGreen
		}
		c.TextC(x, y, m, col, gfx.BoldLabel)
	}
	drawKnob(c, modeC, modeAngle[st.Mode])
	return c.Img
}

// drawWindow draws the annunciator window. A mode light flashes when its
// signal is not valid (TRK without a CDI, GPSS without steering); every
// light but RDY flashes red after the AP let go by itself.
func drawWindow(c *gfx.Canvas, st Status, blink bool) {
	c.FillRound(window, 6, winBack)
	c.RoundRect(window, 6, 2, frameLine)
	lamp := func(x, y int, text string, on bool, col color.Color, flash bool) {
		if !on || flash && !blink {
			col = dimText
		}
		c.TextC(x, y, text, col, gfx.BoldBody)
	}
	x0, dx := window.Min.X+30, 48
	y1, y2 := window.Min.Y+16, window.Min.Y+58
	lamp(x0, y1, "RDY", st.RDY, litGreen, false)
	apCol := litGreen
	if st.Fault {
		apCol = litRed
	}
	lamp(x0+dx, y1, "AP", st.AP || st.Fault, apCol, st.Fault)
	lamp(x0+2*dx, y1, "ST", st.AP && st.Mode == ST, litGreen, false)
	lamp(x0+3*dx, y1, "HD", st.AP && st.Mode == HD, litGreen, st.NoNav)
	lamp(x0+4*dx, y1, "TRK", st.AP && (st.Mode == LO || st.Mode == HI), litGreen, st.NoNav)
	lamp(x0, y2, "ALT", st.ALT, litGreen, false)
	lamp(x0+dx+10, y2, "GPSS", st.AP && st.GNSS && st.Mode == HD, litGreen, st.NoNav)
	c.TextC(x0+3*dx, y2, "TRIM", printText, gfx.BoldLabel)
	tri := func(x, y int, up, on bool) {
		col := color.Color(dimText)
		if on {
			col = litAmber
		}
		fx, fy, d := float64(x), float64(y), 1.0
		if !up {
			d = -1
		}
		c.FillPoly([][2]float64{{fx - 9, fy + 7*d}, {fx + 9, fy + 7*d}, {fx, fy - 7*d}}, col)
	}
	tri(x0+4*dx-8, y2+10, true, st.TrimUp)
	tri(x0+4*dx+16, y2+10, false, st.TrimDn)
}

// drawKnob draws a knob with its pointer at angle degrees clockwise from
// straight up.
func drawKnob(c *gfx.Canvas, at image.Point, angle float64) {
	c.Disc(at.X, at.Y+3, knobR, color.RGBA{0, 0, 0, 0x90})
	c.Disc(at.X, at.Y, knobR, knobDark)
	c.Ring(at.X, at.Y, knobR, 2, knobRim)
	c.Ring(at.X, at.Y, knobR-10, 1, frameLine)
	a := angle * math.Pi / 180
	sx, cx := math.Sin(a), math.Cos(a)
	c.ThickLine(at.X+int(sx*10), at.Y-int(cx*10), at.X+int(sx*(knobR-6)), at.Y-int(cx*(knobR-6)), 4, keyText)
}

// drawKey draws a key: a rounded cap shaded from the top. AP DISC is red.
func drawKey(c *gfx.Canvas, k key) {
	top, bot := keyTop, keyBot
	rad := 7
	if k.name == "DISC" {
		top, bot, rad = discTop, discBot, k.r.Dy()/2
	}
	c.FillRound(k.r.Add(image.Pt(0, 2)), rad, color.RGBA{0, 0, 0, 0x90})
	c.FillRoundGrad(k.r, rad, top, bot)
	c.RoundRect(k.r, rad, 1, keyEdge)
	size := gfx.BoldBody
	if gfx.TextW(k.label, size) > k.r.Dx()-10 {
		size = gfx.BoldLabel
	}
	c.TextC(k.r.Min.X+k.r.Dx()/2, k.r.Min.Y+(k.r.Dy()-gfx.LineH(size))/2, k.label, keyText, size)
}
