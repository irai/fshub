package gdu1210

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
)

// turnBandDeg is the half width of the turn rate band, and turnBand its
// colour.
const turnBandDeg = 27.0

var turnBand = tapeBg // 60% black over the attitude display (trainer)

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
	if st.hsiMap {
		drawHSIMap(c, st)
	}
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
	// turn rate indicator above the card (PG 3-51, trainer): a dark arc
	// band with white marks at half and full standard rate (the heading
	// 6 s ahead at 1.5 and 3°/s: 9° and 18°), a magenta 6 s heading trend
	// along it, with an arrowhead beyond 4°/s
	var band [][2]float64
	for a := -turnBandDeg; a <= turnBandDeg; a += 1 {
		x, y := polar(cx, cy, r+16, a)
		band = append(band, [2]float64{x, y})
	}
	for a := turnBandDeg; a >= -turnBandDeg; a -= 1 {
		x, y := polar(cx, cy, r+1, a)
		band = append(band, [2]float64{x, y})
	}
	c.FillPoly(band, turnBand)
	for _, a := range []float64{-18, -9, 9, 18} {
		l := 15.0
		if math.Abs(a) == 9 {
			l = 9 // half standard rate: shorter
		}
		x0, y0 := polar(cx, cy, r+2, a)
		x1, y1 := polar(cx, cy, r+2+l, a)
		c.ThickLine(int(x0), int(y0), int(x1), int(y1), 3, white)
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
	if st.hsiMap {
		drawCoursePointer(c, st, hdg)
		ownship(c, cx, cy)
	} else {
		drawBearingPointers(c, st, hdg)
		drawCourse(c, st, hdg)
		// aircraft symbol in the centre
		c.ThickLine(hsiCX, hsiCY-18, hsiCX, hsiCY+20, 3, white)
		c.ThickLine(hsiCX-16, hsiCY-4, hsiCX+16, hsiCY-4, 3, white)
		c.ThickLine(hsiCX-7, hsiCY+16, hsiCX+7, hsiCY+16, 3, white)
	}
	// lubber line
	tri(c, cx, cy-r+2, cx-9, cy-r-12, cx+9, cy-r-12, white)
}

// drawHSIMap draws the map inside the HSI card (PG 4-2): heading up, the
// aircraft in the centre, the flight plan and traffic, and its range.
func drawHSIMap(c *gfx.Canvas, st state) {
	if !st.gpsOK {
		return
	}
	in := float64(hsiR - 22) // inside the tick marks
	v := mapView{c: c, here: geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}, ac: image.Pt(hsiCX, hsiCY),
		up: float64(st.att.HeadingTrue), pxPerNM: in / st.hsiRangeNM, clipR: in, clipC: image.Pt(hsiCX, hsiCY)}
	// overlays (HSI Setup > Overlays): TOPO, or terrain relative to the
	// aircraft
	if st.terrain != nil && (st.hsiTopo || st.hsiTerrain) {
		v.terrain(st, st.terrain, st.hsiTerrain)
	}
	v.plan(st)
	alt := 0.0
	if st.airOK {
		alt = float64(st.air.AltIndFt)
	}
	if st.hsiTraffic {
		v.traffic(st, alt)
	}
	// range at the card's lower left, as on the trainer
	s := rangeText(st.hsiRangeNM)
	x, y := hsiCX-hsiR-2, hsiCY-gfx.LineH(body)
	c.Fill(image.Rect(x-2, y-1, x+gfx.TextW(s, body)+4, y+gfx.LineH(body)+1), black)
	c.Rect(image.Rect(x-2, y-1, x+gfx.TextW(s, body)+4, y+gfx.LineH(body)+1), white)
	c.Text(x+1, y, s, white, body)
}

// drawCoursePointer draws the selected course as an arrowhead on the
// card's rim, as the HSI map does (the needle is in the deviation strip).
func drawCoursePointer(c *gfx.Canvas, st state, hdg float64) {
	if !st.nav.ok {
		return
	}
	col := color.Color(magenta)
	if st.nav.vloc {
		col = green
	}
	a := st.nav.crs - hdg
	tx, ty := polar(hsiCX, hsiCY, hsiR-30, a)
	lx, ly := polar(hsiCX, hsiCY, hsiR-6, a-5)
	rx, ry := polar(hsiCX, hsiCY, hsiR-6, a+5)
	tri(c, tx, ty, lx, ly, rx, ry, col)
}

// ldiRect is the lateral deviation strip under the attitude display, used
// with the HSI map.
var ldiRect = image.Rect(104, 356, 392, 386)

// drawLDI draws the lateral deviation indicator (PG 3-50, 3-56): the CDI
// source on the left, a two-dot scale either side of the centre, the
// deviation bar and the GPS phase on the right.
func drawLDI(c *gfx.Canvas, st state) {
	r := ldiRect
	c.ShadeRound(r, fieldRad, color.RGBA{0, 0, 0, 0xa0})
	n := st.nav
	if !n.ok {
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+6, "NO CDI SOURCE", grey, body)
		return
	}
	col := color.Color(magenta)
	if n.vloc {
		col = green
	}
	cy := r.Min.Y + r.Dy()/2
	c.Text(r.Min.X+4, cy-gfx.LineH(mid)/2, n.name, col, mid)
	const dot = 34
	for _, d := range []int{-2, -1, 1, 2} {
		c.Circle(attCX+d*dot, cy, 4, white)
	}
	c.ThickLine(attCX, r.Min.Y+2, attCX, r.Max.Y-2, 2, white)
	if !n.vloc && n.phase != "" {
		c.TextR(r.Max.X-4, cy-gfx.LineH(body)/2, n.phase, col, body)
	}
	if !n.valid {
		failX(c, image.Rect(attCX-60, r.Min.Y+2, attCX+60, r.Max.Y-2), "")
		return
	}
	x := float64(attCX) + math.Max(-1, math.Min(1, n.dev))*2*dot
	c.FillPoly([][2]float64{{x - 5, float64(r.Min.Y + 4)}, {x + 5, float64(r.Min.Y + 4)}, {x + 5, float64(r.Max.Y - 4)}, {x - 5, float64(r.Max.Y - 4)}}, col)
	switch n.toFrom {
	case labels.ToFromTo:
		tri(c, x, float64(r.Min.Y+1), x-5, float64(r.Min.Y+7), x+5, float64(r.Min.Y+7), col)
	case labels.ToFromFrom:
		tri(c, x, float64(r.Max.Y-1), x-5, float64(r.Max.Y-7), x+5, float64(r.Max.Y-7), col)
	}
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
	c.FillRound(hdgBox, 4, black)
	c.RoundRect(hdgBox, 4, 2, white)
	h := "---°"
	if st.attOK {
		h = deg3(float64(st.att.HeadingMag))
	}
	c.TextC(hdgBox.Min.X+hdgBox.Dx()/2, hdgBox.Min.Y+(hdgBox.Dy()-gfx.LineH(big))/2, h, white, big)
}
