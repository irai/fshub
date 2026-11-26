package gdu1210

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
)

// drawHSI draws the 360° HSI (PG 3-50 to 3-57): the heading-up compass
// card, the current heading box, the heading bug, the ground track
// diamond, the turn rate indicator, and the course pointer with its
// deviation bar and TO/FROM arrow for the selected CDI source. The HDG,
// CRS and VS controls sit above it.
func drawHSI(c *gfx.Canvas, st state) {
	cx, cy, r := float64(hsiCX), float64(hsiCY), float64(hsiR)
	drawHSIControls(c, st)
	if !st.attOK {
		failX(c, image.Rect(hsiCX-120, hsiCY-120, hsiCX+120, hsiCY+120), "HDG")
		return
	}
	hdg := float64(st.att.HeadingMag)
	// the card: a dark disc with 5° and 10° ticks and labels every 30°
	c.Disc(hsiCX, hsiCY, hsiR, color.RGBA{0x12, 0x14, 0x18, 0xff})
	c.Ring(hsiCX, hsiCY, hsiR, 2, grey)
	for d := 0; d < 360; d += 5 {
		a := float64(d) - hdg
		l := 9.0
		if d%10 == 0 {
			l = 17
		}
		x0, y0 := polar(cx, cy, r-1, a)
		x1, y1 := polar(cx, cy, r-l, a)
		c.ThickLine(int(x0), int(y0), int(x1), int(y1), 2, white)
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
			tx, ty := polar(cx, cy, r-36, a)
			c.TextC(int(tx), int(ty)-gfx.LineH(mid)/2, s, white, mid)
		}
	}
	// turn rate indicator above the card: ticks for half and full standard
	// rate, and a magenta 6 s heading trend, with an arrowhead beyond 4°/s
	// (PG 3-51)
	for _, a := range []float64{-18, -9, 9, 18} {
		x0, y0 := polar(cx, cy, r+3, a)
		x1, y1 := polar(cx, cy, r+13, a)
		c.ThickLine(int(x0), int(y0), int(x1), int(y1), 2, white)
	}
	if tr := st.hdgTrend; math.Abs(tr) >= 1 {
		end := math.Max(-24, math.Min(24, tr))
		step := math.Copysign(1, end)
		for a := 0.0; math.Abs(a) < math.Abs(end); a += step {
			x0, y0 := polar(cx, cy, r+7, a)
			x1, y1 := polar(cx, cy, r+7, a+step)
			c.ThickLine(int(x0), int(y0), int(x1), int(y1), 4, magenta)
		}
		if math.Abs(st.turnRate) > 4 {
			tx, ty := polar(cx, cy, r+7, end+step*3)
			lx, ly := polar(cx, cy, r+1, end)
			rx, ry := polar(cx, cy, r+13, end)
			tri(c, tx, ty, lx, ly, rx, ry, magenta)
		}
	}
	// heading bug: cyan notch on the rim (PG 3-51)
	if st.apOK {
		a := float64(st.ap.HeadingLock) - hdg
		p := func(rr, da float64) [2]float64 { x, y := polar(cx, cy, rr, a+da); return [2]float64{x, y} }
		c.FillPoly([][2]float64{p(r+2, -5), p(r+2, 5), p(r-12, 5), p(r-12, 2), p(r-5, 0), p(r-12, -2), p(r-12, -5)}, cyan)
	}
	// ground track: magenta diamond on the card (PG 3-51)
	if st.gpsOK && st.gps.GSKt >= 5 {
		trk := float64(st.gps.TrackTrue)
		if st.simOK {
			trk -= float64(st.sim.MagVar)
		}
		x, y := polar(cx, cy, r-9, trk-hdg)
		c.FillPoly([][2]float64{{x, y - 7}, {x + 6, y}, {x, y + 7}, {x - 6, y}}, magenta)
	}
	drawCourse(c, st, hdg)
	// aircraft symbol in the centre and the lubber line
	c.ThickLine(hsiCX, hsiCY-18, hsiCX, hsiCY+20, 3, white)
	c.ThickLine(hsiCX-16, hsiCY-4, hsiCX+16, hsiCY-4, 3, white)
	c.ThickLine(hsiCX-7, hsiCY+16, hsiCX+7, hsiCY+16, 3, white)
	tri(c, cx, cy-r+2, cx-9, cy-r-12, cx+9, cy-r-12, white)
}

// drawCourse draws the course pointer, the deviation scale and bar, and
// the TO/FROM arrow. GPS sources are magenta, VLOC green (PG 3-51).
func drawCourse(c *gfx.Canvas, st state, hdg float64) {
	cx, cy, r := float64(hsiCX), float64(hsiCY), float64(hsiR)
	n := st.nav
	if !n.ok {
		c.TextC(hsiCX, hsiCY+50, "NO CDI SOURCE", grey, body)
		return
	}
	col := color.Color(magenta)
	if n.vloc {
		col = green
	}
	// source and GPS phase annunciations inside the card (PG 3-56)
	c.Text(hsiCX-110, hsiCY-gfx.LineH(mid)/2-34, n.name, col, mid)
	if !n.vloc && n.phase != "" {
		c.TextR(hsiCX+110, hsiCY-gfx.LineH(mid)/2-34, n.phase, col, mid)
	}
	if n.obs != "" {
		c.TextC(hsiCX, hsiCY+56, n.obs, yellow, body)
	}
	a := n.crs - hdg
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
	const dot = 34.0 // one dot of deviation
	for _, d := range []float64{-2, -1, 1, 2} {
		x, y := pt(0, d*dot)
		c.Circle(int(x), int(y), 5, white)
		c.Circle(int(x), int(y), 4, white)
	}
	// course pointer with its arrowhead, and the tail
	line(r-48, 0, 62, 0, 5, col)
	hx, hy := pt(r-22, 0)
	lx, ly := pt(r-48, -12)
	rx, ry := pt(r-48, 12)
	tri(c, hx, hy, lx, ly, rx, ry, col)
	line(-62, 0, -(r - 20), 0, 5, col)
	if !n.valid {
		failX(c, image.Rect(hsiCX-40, hsiCY-40, hsiCX+40, hsiCY+40), "")
		return
	}
	dev := math.Max(-1, math.Min(1, n.dev)) * 2 * dot
	line(56, dev, -56, dev, 5, col)
	// TO/FROM arrow beside the deviation bar
	switch n.toFrom {
	case labels.ToFromTo:
		tx, ty := pt(44, 0)
		lx, ly := pt(26, -12)
		rx, ry := pt(26, 12)
		tri(c, tx, ty, lx, ly, rx, ry, col)
	case labels.ToFromFrom:
		tx, ty := pt(-44, 0)
		lx, ly := pt(-26, -12)
		rx, ry := pt(-26, 12)
		tri(c, tx, ty, lx, ly, rx, ry, col)
	}
	// station or waypoint ident and distance below the aircraft symbol
	if n.ident != "" {
		s := n.ident
		if n.disOK {
			s += "  " + strconv.FormatFloat(n.disNM, 'f', 1, 64) + "NM"
		}
		c.TextOn(hsiCX-gfx.TextW(s, body)/2, hsiCY+40, s, col, color.RGBA{0x12, 0x14, 0x18, 0xff}, body)
	}
}

// drawHSIControls draws the HDG and CRS controls and the current heading
// box above the card, and the VS control (PG 3-50).
func drawHSIControls(c *gfx.Canvas, st state) {
	hdgV := "---°"
	if st.apOK {
		hdgV = deg3(float64(st.ap.HeadingLock))
	}
	labelValue(c, hdgCtl, "HDG", hdgV, cyan, st.knob == "HDG")
	crsV, crsCol := "---°", color.Color(magenta)
	if st.nav.ok {
		crsV = deg3(st.nav.crs)
		if st.nav.vloc {
			crsCol = green
		}
	}
	labelValue(c, crsCtl, "CRS", crsV, crsCol, st.knob == "CRS")
	vsV := "- - -"
	if st.apOK && st.ap.VsHold {
		vsV = strconv.Itoa(int(st.ap.VerticalHoldLock))
	} else if st.apOK {
		vsV = "0"
	}
	labelValue(c, vsCtl, "VS", vsV, cyan, st.knob == "VS")
	// current heading
	c.Fill(hdgBox, black)
	c.Rect(hdgBox, white)
	c.Rect(hdgBox.Inset(1), white)
	h := "---°"
	if st.attOK {
		h = deg3(float64(st.att.HeadingMag))
	}
	c.TextC(hdgBox.Min.X+hdgBox.Dx()/2, hdgBox.Min.Y+(hdgBox.Dy()-gfx.LineH(big))/2, h, white, big)
}
