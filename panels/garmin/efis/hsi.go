package efis

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
)

// HSI draws a heading-up compass card and what sits on it: the turn rate
// band, the heading bug, the ground track diamond, the course pointer
// with its deviation bar and TO/FROM arrow, bearing pointers and the
// aircraft symbol. The GDU 1210 PFD and the GI 275 draw theirs with it.
// The detail sizes suit a card of radius 150 to 190 px.
type HSI struct {
	C        *gfx.Canvas
	CX, CY   int
	R        int
	CardFill color.Color // the card's disc
}

// HSICard is the card colour of the Garmin flight displays.
var HSICard = color.RGBA{0x12, 0x14, 0x18, 0xff}

// TurnBandDeg is the half width of the turn rate band.
const TurnBandDeg = 27.0

// HSIDot is one dot of course deviation on the card.
const HSIDot = 34.0

func (h HSI) f() (float64, float64, float64) { return float64(h.CX), float64(h.CY), float64(h.R) }

// Disc fills the card.
func (h HSI) Disc() {
	col := h.CardFill
	if col == nil {
		col = HSICard
	}
	h.C.Disc(h.CX, h.CY, h.R, col)
}

// Card draws the rim and the compass rose for heading hdg: 5° and 10°
// ticks and labels every 30°.
func (h HSI) Card(hdg float64) {
	cx, cy, r := h.f()
	c := h.C
	c.Ring(h.CX, h.CY, h.R, 2, Grey)
	for d := 0; d < 360; d += 5 {
		a := float64(d) - hdg
		l := 9.0
		if d%10 == 0 {
			l = 17
		}
		x0, y0 := Polar(cx, cy, r-1, a)
		x1, y1 := Polar(cx, cy, r-l, a)
		c.ThickLine(int(x0), int(y0), int(x1), int(y1), 2, White)
		if d%30 == 0 {
			s := strconv.Itoa(d / 10)
			switch d {
			case 0:
				s = "N"
			case 90:
				s = "E"
			case 180:
				s = "S"
			case 270:
				s = "W"
			}
			tx, ty := Polar(cx, cy, r-36, a)
			c.TextC(int(tx), int(ty)-gfx.LineH(Mid)/2, s, White, Mid)
		}
	}
}

// TurnBand draws the turn rate indicator above the card: a band with
// marks at half and full standard rate (the heading 6 s ahead at 1.5 and
// 3°/s: 9° and 18°), and the magenta 6 s heading trend along it, with an
// arrowhead beyond 4°/s.
func (h HSI) TurnBand(trend, rate float64, band color.Color) {
	cx, cy, r := h.f()
	c := h.C
	var pts [][2]float64
	for a := -TurnBandDeg; a <= TurnBandDeg; a += 1 {
		x, y := Polar(cx, cy, r+16, a)
		pts = append(pts, [2]float64{x, y})
	}
	for a := TurnBandDeg; a >= -TurnBandDeg; a -= 1 {
		x, y := Polar(cx, cy, r+1, a)
		pts = append(pts, [2]float64{x, y})
	}
	c.FillPoly(pts, band)
	for _, a := range []float64{-18, -9, 9, 18} {
		l := 15.0
		if math.Abs(a) == 9 {
			l = 9 // half standard rate: shorter
		}
		x0, y0 := Polar(cx, cy, r+2, a)
		x1, y1 := Polar(cx, cy, r+2+l, a)
		c.ThickLine(int(x0), int(y0), int(x1), int(y1), 3, White)
	}
	if math.Abs(trend) >= 1 {
		end := math.Max(-24, math.Min(24, trend))
		step := math.Copysign(1, end)
		for a := 0.0; math.Abs(a) < math.Abs(end); a += step {
			x0, y0 := Polar(cx, cy, r+7, a)
			x1, y1 := Polar(cx, cy, r+7, a+step)
			c.ThickLine(int(x0), int(y0), int(x1), int(y1), 4, Magenta)
		}
		if math.Abs(rate) > 4 {
			tx, ty := Polar(cx, cy, r+7, end+step*3)
			lx, ly := Polar(cx, cy, r+1, end)
			rx, ry := Polar(cx, cy, r+13, end)
			Tri(c, tx, ty, lx, ly, rx, ry, Magenta)
		}
	}
}

// HeadingBug draws the cyan heading bug notch on the rim.
func (h HSI) HeadingBug(hdg, bug float64) {
	cx, cy, r := h.f()
	a := bug - hdg
	p := func(rr, da float64) [2]float64 { x, y := Polar(cx, cy, rr, a+da); return [2]float64{x, y} }
	h.C.FillPoly([][2]float64{p(r+2, -5), p(r+2, 5), p(r-12, 5), p(r-12, 2), p(r-5, 0), p(r-12, -2), p(r-12, -5)}, Cyan)
}

// Track draws the magenta ground track diamond for magnetic track trk.
func (h HSI) Track(hdg, trk float64) {
	cx, cy, r := h.f()
	x, y := Polar(cx, cy, r-9, trk-hdg)
	h.C.FillPoly([][2]float64{{x, y - 7}, {x + 6, y}, {x, y + 7}, {x - 6, y}}, Magenta)
}

// Lubber draws the lubber line at the top of the card.
func (h HSI) Lubber() {
	cx, cy, r := h.f()
	Tri(h.C, cx, cy-r+2, cx-9, cy-r-12, cx+9, cy-r-12, White)
}

// Aircraft draws the aircraft symbol in the centre.
func (h HSI) Aircraft() {
	c, x, y := h.C, h.CX, h.CY
	c.ThickLine(x, y-18, x, y+20, 3, White)
	c.ThickLine(x-16, y-4, x+16, y-4, 3, White)
	c.ThickLine(x-7, y+16, x+7, y+16, 3, White)
}

// NavColour is the colour of a CDI source: GPS magenta, VLOC green.
func NavColour(n Nav) color.Color {
	if n.VLOC {
		return Green
	}
	return Magenta
}

// CoursePointer draws the selected course as an arrowhead on the rim, as
// a map inside the card does (the needle is elsewhere).
func (h HSI) CoursePointer(n Nav, hdg float64) {
	if !n.OK {
		return
	}
	cx, cy, r := h.f()
	a := n.Crs - hdg
	tx, ty := Polar(cx, cy, r-30, a)
	lx, ly := Polar(cx, cy, r-6, a-5)
	rx, ry := Polar(cx, cy, r-6, a+5)
	Tri(h.C, tx, ty, lx, ly, rx, ry, NavColour(n))
}

// Course draws the source and phase, the course pointer, the deviation
// scale and bar, the TO/FROM arrow and the ident and distance.
func (h HSI) Course(n Nav, hdg float64) {
	cx, cy, r := h.f()
	c := h.C
	if !n.OK {
		c.TextC(h.CX, h.CY+50, "NO CDI SOURCE", Grey, Body)
		return
	}
	col := NavColour(n)
	// source and GPS phase annunciations inside the card
	c.Text(h.CX-110, h.CY-gfx.LineH(Mid)/2-34, n.Name, col, Mid)
	if !n.VLOC && n.Phase != "" {
		c.TextR(h.CX+110, h.CY-gfx.LineH(Mid)/2-34, n.Phase, col, Mid)
	}
	if n.OBS != "" {
		c.TextC(h.CX, h.CY+56, n.OBS, Yellow, Body)
	}
	a := n.Crs - hdg
	sin, cos := math.Sincos(a * math.Pi / 180)
	// along the course (towards its arrow) and across it (to the right)
	pt := func(along, across float64) (float64, float64) {
		return cx + along*sin + across*cos, cy - along*cos + across*sin
	}
	line := func(a0, x0, a1, x1 float64, w int, cl color.Color) {
		px0, py0 := pt(a0, x0)
		px1, py1 := pt(a1, x1)
		c.ThickLine(int(px0), int(py0), int(px1), int(py1), w, cl)
	}
	const dot = HSIDot
	for _, d := range []float64{-2, -1, 1, 2} {
		x, y := pt(0, d*dot)
		c.Circle(int(x), int(y), 5, White)
		c.Circle(int(x), int(y), 4, White)
	}
	// course pointer with its arrowhead, and the tail
	line(r-48, 0, 62, 0, 5, col)
	hx, hy := pt(r-22, 0)
	lx, ly := pt(r-48, -12)
	rx, ry := pt(r-48, 12)
	Tri(c, hx, hy, lx, ly, rx, ry, col)
	line(-62, 0, -(r - 20), 0, 5, col)
	if !n.Valid {
		FailX(c, image.Rect(h.CX-40, h.CY-40, h.CX+40, h.CY+40), "")
		return
	}
	dev := math.Max(-1, math.Min(1, n.Dev)) * 2 * dot
	line(56, dev, -56, dev, 5, col)
	// TO/FROM arrow beside the deviation bar
	switch n.ToFrom {
	case labels.ToFromTo:
		tx, ty := pt(44, 0)
		lx, ly := pt(26, -12)
		rx, ry := pt(26, 12)
		Tri(c, tx, ty, lx, ly, rx, ry, col)
	case labels.ToFromFrom:
		tx, ty := pt(-44, 0)
		lx, ly := pt(-26, -12)
		rx, ry := pt(-26, 12)
		Tri(c, tx, ty, lx, ly, rx, ry, col)
	}
	// station or waypoint ident and distance below the aircraft symbol
	if n.Ident != "" {
		s := n.Ident
		if n.DisOK {
			s += "  " + strconv.FormatFloat(n.DisNM, 'f', 1, 64) + "NM"
		}
		bg := h.CardFill
		if bg == nil {
			bg = HSICard
		}
		c.TextOn(h.CX-gfx.TextW(s, Body)/2, h.CY+40, s, col, bg, Body)
	}
}

// BearingCol is the bearing pointers' colour.
var BearingCol = color.RGBA{0x40, 0xd0, 0xf8, 0xff}

// BearingPointer draws bearing pointer i (0: single line, 1: double
// line), head towards the station, tail opposite. A pointer whose source
// has no bearing is absent.
func (h HSI) BearingPointer(i int, b Bearing, hdg float64) {
	if b.Src == "" || !b.OK {
		return
	}
	cx, cy, r := h.f()
	c := h.C
	col := BearingCol
	a := b.Brg - hdg
	hx, hy := Polar(cx, cy, r-24, a)
	tx, ty := Polar(cx, cy, r-24, a+180)
	lx, ly := Polar(cx, cy, r-42, a-6)
	rx, ry := Polar(cx, cy, r-42, a+6)
	if i == 0 {
		c.ThickLine(int(hx), int(hy), int(tx), int(ty), 2, col)
	} else {
		for _, off := range []float64{-4, 4} {
			s, co := math.Sincos(a * math.Pi / 180)
			dx, dy := off*co, off*s
			c.ThickLine(int(hx+dx), int(hy+dy), int(tx+dx), int(ty+dy), 2, col)
		}
	}
	Outline(c, [][2]float64{{hx, hy}, {lx, ly}, {rx, ry}}, 2, col)
}
