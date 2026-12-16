package g5

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The HSI page's layout: a heading-up compass rose filling the screen's
// width under the heading readout (PG 2.2). The G5 draws its own rose;
// efis.HSI is sized for the larger displays.
const (
	roseCX, roseCY = 120, 182
	roseR          = 98
	ringR          = 54 // the white ring that keeps the bearing pointers off the CDI (PG 2.2.2)
	dotPx          = 18 // one CDI dot
)

// drawHSIPage draws the HSI page (PG 2.2): the heading readout over the
// lubber line, the rotating rose (labels every 30°, major ticks every 10°,
// minor every 5°), the heading bug, the ground track, the bearing
// pointers, the course pointer and deviation bar, the aircraft symbol,
// the source and its scale, the distance to the waypoint, the selected
// heading, the vertical deviation and the wind. Without heading or track
// the rose is removed and a red X shown (PG 1.4.1.2).
func drawHSIPage(c *gfx.Canvas, st state) {
	c.Fill(image.Rect(0, 0, W, H), black)
	drawAPBox(c, st)
	hdg, trk, ok := st.heading()
	if !ok {
		efis.FailX(c, image.Rect(roseCX-roseR+10, roseCY-roseR+10, roseCX+roseR-10, roseCY+roseR-10), "")
		drawHSIReadout(c, st, 0, false, false)
		return
	}
	drawRose(c, hdg)
	drawHSIBug(c, st, hdg, trk)
	if st.trackOK() && !trk {
		drawTrack(c, st.trackMag()-hdg)
	}
	drawBearings(c, st, hdg)
	drawHSICourse(c, st, hdg)
	drawAircraft(c)
	drawHSIReadout(c, st, hdg, trk, true)
	drawHSIInfo(c, st)
	drawVDI(c, pfdNav(st), 228, roseCY, 44)
	drawWind(c, st, hdg)
	drawGPSS(c, st, image.Pt(roseCX, roseCY+roseR-34))
}

// drawRose draws the compass card, heading up.
func drawRose(c *gfx.Canvas, hdg float64) {
	cx, cy, r := float64(roseCX), float64(roseCY), float64(roseR)
	c.Disc(roseCX, roseCY, roseR, color.RGBA{0x14, 0x16, 0x1a, 0xff})
	for d := 0; d < 360; d += 5 {
		a := float64(d) - hdg
		l := 6.0
		w := 1
		if d%10 == 0 {
			l, w = 11, 2
		}
		x0, y0 := efis.Polar(cx, cy, r, a)
		x1, y1 := efis.Polar(cx, cy, r-l, a)
		c.ThickLine(int(math.Round(x0)), int(math.Round(y0)), int(math.Round(x1)), int(math.Round(y1)), w, white)
		if d%30 == 0 {
			s := map[int]string{0: "N", 90: "E", 180: "S", 270: "W"}[d]
			size := sm
			if s == "" {
				s = strconv.Itoa(d / 10)
			} else {
				size = md
			}
			lx, ly := efis.Polar(cx, cy, r-22, a)
			c.TextC(int(math.Round(lx)), int(math.Round(ly))-gfx.LineH(size)/2, s, white, size)
		}
	}
	// the 45° marks outside the rose
	for _, a := range []float64{-90, -45, 45, 90, 135, -135, 180} {
		x0, y0 := efis.Polar(cx, cy, r+2, a)
		x1, y1 := efis.Polar(cx, cy, r+7, a)
		c.ThickLine(int(x0), int(y0), int(x1), int(y1), 2, white)
	}
}

// drawHSIBug draws the selected heading bug on the rose's edge: cyan,
// magenta when the G5 shows ground track, hollow with GPSS (PG 2.2.1,
// 4.1.1). It parks at nothing: the rose shows all 360°.
func drawHSIBug(c *gfx.Canvas, st state, hdg float64, trk bool) {
	if !st.apOK {
		return
	}
	col := color.Color(cyan)
	if trk {
		col = magenta
	}
	a := float64(st.ap.HeadingLock) - hdg
	cx, cy, r := float64(roseCX), float64(roseCY), float64(roseR)
	pt := func(rr, da float64) [2]float64 {
		x, y := efis.Polar(cx, cy, rr, a+da)
		return [2]float64{x, y}
	}
	pts := [][2]float64{pt(r+1, -5), pt(r-8, -5), pt(r-8, -2), pt(r-4, 0), pt(r-8, 2), pt(r-8, 5), pt(r+1, 5)}
	if st.gpssOn && st.in.gpss {
		efis.Outline(c, pts, 1, col)
		return
	}
	c.FillPoly(pts, col)
}

// drawTrack draws the ground track: a magenta triangle on the rose with a
// dashed line from the centre to it (PG 2.2).
func drawTrack(c *gfx.Canvas, a float64) {
	cx, cy, r := float64(roseCX), float64(roseCY), float64(roseR)
	for rr := 16.0; rr < r-14; rr += 10 {
		x0, y0 := efis.Polar(cx, cy, rr, a)
		x1, y1 := efis.Polar(cx, cy, rr+5, a)
		c.ThickLine(int(x0), int(y0), int(x1), int(y1), 1, magenta)
	}
	tx, ty := efis.Polar(cx, cy, r-12, a)
	lx, ly := efis.Polar(cx, cy, r-3, a-3.5)
	rx, ry := efis.Polar(cx, cy, r-3, a+3.5)
	efis.Tri(c, tx, ty, lx, ly, rx, ry, magenta)
}

// drawBearings draws the two bearing pointers in cyan, pointer 1 a single
// line and pointer 2 a double one, outside the white ring that separates
// them from the CDI (PG 2.2.2). A pointer whose source has no bearing is
// removed; the ring shows while either pointer is set up.
func drawBearings(c *gfx.Canvas, st state, hdg float64) {
	if st.brg[0] == brgNone && st.brg[1] == brgNone {
		return
	}
	c.Circle(roseCX, roseCY, ringR, white)
	cx, cy := float64(roseCX), float64(roseCY)
	r0, r1 := float64(ringR)+2, float64(roseR)-14
	for i, b := range st.bearing {
		if st.brg[i] == brgNone || !b.OK {
			continue
		}
		a := b.Brg - hdg
		line := func(off float64) {
			s, co := math.Sincos((a + 90) * math.Pi / 180)
			dx, dy := off*s, -off*co
			for _, seg := range [][2]float64{{r0, r1}, {-r1, -r0}} {
				x0, y0 := efis.Polar(cx, cy, seg[0], a)
				x1, y1 := efis.Polar(cx, cy, seg[1], a)
				c.ThickLine(int(math.Round(x0+dx)), int(math.Round(y0+dy)), int(math.Round(x1+dx)), int(math.Round(y1+dy)), 1, cyan)
			}
		}
		if i == 0 {
			line(0)
		} else {
			line(-3)
			line(3)
		}
		// the head at the bearing's end, the tail at the other
		tx, ty := efis.Polar(cx, cy, r1+6, a)
		lx, ly := efis.Polar(cx, cy, r1-4, a-4)
		rx, ry := efis.Polar(cx, cy, r1-4, a+4)
		efis.Outline(c, [][2]float64{{tx, ty}, {lx, ly}, {rx, ry}}, 1, cyan)
	}
}

// drawHSICourse draws the course pointer and the deviation bar in the
// source's colour, magenta for GPS and green for VOR and LOC, on a scale
// of two dots each side, with the TO/FROM arrow (PG 2.2.3). The bar is
// removed when the deviation is not valid.
func drawHSICourse(c *gfx.Canvas, st state, hdg float64) {
	n := pfdNav(st)
	if !n.OK || (!n.VLOC && !n.Valid) {
		return // a GPS source with no active leg has no course (LOI shows)
	}
	col := efis.NavColour(n)
	cx, cy := float64(roseCX), float64(roseCY)
	a := n.Crs - hdg
	r := float64(ringR) - 4
	seg := func(r0, r1, off float64, w int) {
		s, co := math.Sincos((a + 90) * math.Pi / 180)
		dx, dy := off*s, -off*co
		x0, y0 := efis.Polar(cx, cy, r0, a)
		x1, y1 := efis.Polar(cx, cy, r1, a)
		c.ThickLine(int(math.Round(x0+dx)), int(math.Round(y0+dy)), int(math.Round(x1+dx)), int(math.Round(y1+dy)), w, col)
	}
	// the course pointer: the arrow outside the ring, the tail opposite
	seg(r, float64(roseR)-16, 0, 3)
	tx, ty := efis.Polar(cx, cy, float64(roseR)-12, a)
	lx, ly := efis.Polar(cx, cy, float64(roseR)-24, a-6)
	rx, ry := efis.Polar(cx, cy, float64(roseR)-24, a+6)
	efis.Tri(c, tx, ty, lx, ly, rx, ry, col)
	seg(-float64(roseR)+14, -r, 0, 3)
	// the dots
	for _, d := range []float64{-2, -1, 1, 2} {
		x, y := efis.Rotate(cx, cy, cx+d*dotPx, cy, a)
		c.Circle(int(math.Round(x)), int(math.Round(y)), 3, white)
	}
	if !n.Valid {
		return
	}
	dev := math.Max(-1, math.Min(1, n.Dev)) * 2 * dotPx
	seg(-r+2, r-2, dev, 3)
	// the TO/FROM arrow, between the centre and the pointer's head or tail
	var flip float64
	switch n.ToFrom {
	case labels.ToFromTo:
		flip = 1
	case labels.ToFromFrom:
		flip = -1
	default:
		return
	}
	// keep the arrow off the deviation bar: draw it on the other side
	shift := 12.0
	if dev > 0 {
		shift = -12
	}
	s, co := math.Sincos((a + 90) * math.Pi / 180)
	dx, dy := shift*s, -shift*co
	hx, hy := efis.Polar(cx, cy, 30*flip, a)
	lx2, ly2 := efis.Rotate(cx, cy, cx-6, cy-20*flip, a)
	rx2, ry2 := efis.Rotate(cx, cy, cx+6, cy-20*flip, a)
	efis.Tri(c, hx+dx, hy+dy, lx2+dx, ly2+dy, rx2+dx, ry2+dy, col)
}

// drawAircraft draws the aircraft symbol at the rose's centre (PG 2.2).
func drawAircraft(c *gfx.Canvas) {
	x, y := float64(roseCX), float64(roseCY)
	c.ThickLine(int(x), int(y)-12, int(x), int(y)+12, 3, white)
	c.ThickLine(int(x)-12, int(y)-2, int(x)+12, int(y)-2, 3, white)
	c.ThickLine(int(x)-5, int(y)+10, int(x)+5, int(y)+10, 2, white)
}

// drawHSIReadout draws the heading readout over the lubber line at the top
// of the rose: white, magenta when it is the GPS ground track (PG 2.2).
func drawHSIReadout(c *gfx.Canvas, st state, hdg float64, trk, ok bool) {
	box := image.Rect(roseCX-24, roseCY-roseR-26, roseCX+24, roseCY-roseR-4)
	c.Fill(box, black)
	c.Rect(box, white)
	if !ok {
		c.Line(box.Min.X, box.Min.Y, box.Max.X, box.Max.Y, red)
		c.Line(box.Min.X, box.Max.Y, box.Max.X, box.Min.Y, red)
		return
	}
	col := color.Color(white)
	if trk {
		col = magenta
	}
	c.TextC(roseCX, textMid(box, lg), deg3(hdg), col, lg)
	efis.Tri(c, roseCX, float64(box.Max.Y)+7, roseCX-5, float64(box.Max.Y), roseCX+5, float64(box.Max.Y), white)
}

// drawHSIInfo draws the text round the rose (PG 2.2): the distance to the
// waypoint and its ident top left in the source's colour, the selected
// heading (or track) top right in cyan, the source inside the rose on the
// left and the CDI scale on the right, and the navigator's annunciations
// (LOI, DR, OBS, SUSP) below the source.
func drawHSIInfo(c *gfx.Canvas, st state) {
	top := roseCY - roseR - 22
	n := pfdNav(st)
	if n.OK {
		col := efis.NavColour(n)
		if n.DisOK {
			d := strconv.FormatFloat(n.DisNM, 'f', 1, 64)
			if n.DisNM >= 100 {
				d = strconv.Itoa(int(n.DisNM + 0.5))
			}
			c.Text(2, top, d, col, md)
			c.Text(4+gfx.TextW(d, md), top+3, "NM", col, tiny)
		}
		if n.Ident != "" {
			c.Text(2, top+15, n.Ident, col, sm)
		}
		c.Text(roseCX-roseR+26, roseCY-24, navLabel(n), col, sm)
		if n.Phase != "" && !n.VLOC {
			c.TextR(roseCX+roseR-26, roseCY-24, n.Phase, col, sm)
		}
		switch {
		case n.OBS != "":
			c.Text(roseCX-roseR+26, roseCY-10, n.OBS, white, tiny)
		case !n.Valid && !n.VLOC:
			c.Text(roseCX-roseR+26, roseCY-10, "LOI", yellow, tiny)
		}
	}
	if st.apOK {
		hdgSel := "HDG"
		if _, trk, _ := st.heading(); trk {
			hdgSel = "TRK"
		}
		c.TextR(W-2, top, deg3(float64(st.ap.HeadingLock)), cyan, md)
		c.TextR(W-2, top+15, hdgSel, cyan, tiny)
		if st.syncing {
			c.TextR(W-2, top+27, "SYNC", cyan, tiny) // PG 3.3.5.2.1
		}
	}
}

// drawWind draws the wind from the GAD 13 at the bottom left, beside the
// message indicator (PG 4.2): an arrow along the wind relative to the
// heading, the direction it comes from and the speed.
func drawWind(c *gfx.Canvas, st state, hdg float64) {
	dir, kt, ok := st.wind()
	if !ok {
		return
	}
	box := image.Rect(26, 290, 96, 318)
	c.FillRound(box, 3, color.RGBA{0x14, 0x16, 0x1a, 0xff})
	// the arrow points where the wind blows to
	cx, cy := float64(box.Min.X+12), float64(box.Min.Y+box.Dy()/2)
	a := dir + 180 - hdg
	x0, y0 := efis.Polar(cx, cy, -9, a)
	x1, y1 := efis.Polar(cx, cy, 6, a)
	c.ThickLine(int(x0), int(y0), int(x1), int(y1), 2, white)
	tx, ty := efis.Polar(cx, cy, 11, a)
	lx, ly := efis.Polar(cx, cy, 4, a-35)
	rx, ry := efis.Polar(cx, cy, 4, a+35)
	efis.Tri(c, tx, ty, lx, ly, rx, ry, white)
	c.Text(box.Min.X+26, box.Min.Y+1, deg3(dir)+"°", white, tiny)
	c.Text(box.Min.X+26, box.Min.Y+14, strconv.Itoa(int(kt+0.5))+"kt", white, tiny)
}
