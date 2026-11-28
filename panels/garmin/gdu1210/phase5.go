package gdu1210

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"time"

	"github.com/irai/fshub/gns/gfx"
)

// Approach and autopilot detail: reference speed bugs, flight director
// command bars, bearing pointers, minimums and selected altitude alerting.

// drawVSpeedBugs draws the reference speeds (Glide, Vy, Vx, Vr) as labels
// on the right of the airspeed tape when they are on (PG 3-32). y maps a
// speed to the screen.
func drawVSpeedBugs(c *gfx.Canvas, st state, y func(kt float64) int) {
	if !st.vspeeds {
		return
	}
	pr := st.profile
	for _, b := range []struct {
		s  string
		kt float64
	}{{"G", pr.glide}, {"Y", pr.vy}, {"X", pr.vx}, {"R", pr.vr}} {
		if b.kt <= 0 {
			continue
		}
		yy := y(b.kt)
		if yy < spdTape.Min.Y+6 || yy > spdTape.Max.Y-6 || (yy > attCY-36 && yy < attCY+36) {
			continue // off the tape, or under the readout
		}
		x := spdTape.Max.X + 3
		c.Fill(image.Rect(x, yy-8, x+14, yy+8), black)
		c.TextC(x+7, yy-gfx.LineH(small)/2, b.s, white, small)
	}
}

// drawFD draws the flight director's single-cue command bars (PG 4-22):
// magenta, shaped like the aircraft symbol, at the commanded pitch and
// bank relative to the aircraft. They are absent when the flight director
// is off or the commands are not valid.
func drawFD(c *gfx.Canvas, st state) {
	var fdPitch, fdBank float32
	switch {
	case st.afcsOK:
		// fshub's own flight director (garmin.gfc600)
		if !st.afcs.FD {
			return
		}
		fdPitch, fdBank = st.afcs.FDPitch, st.afcs.FDBank
	case st.apOK && st.ap.FDActive:
		fdPitch, fdBank = st.ap.FDPitch, st.ap.FDBank
	default:
		return
	}
	dp := float64(fdPitch) - float64(st.att.Pitch)
	db := float64(fdBank) - float64(st.att.Roll)
	dp = math.Max(-15, math.Min(15, dp))
	sin, cos := math.Sincos(-db * math.Pi / 180)
	ox, oy := float64(attCX), float64(attCY)-dp*pxPerDeg
	rot := func(x, y float64) [2]float64 { return [2]float64{ox + x*cos - y*sin, oy + x*sin + y*cos} }
	for _, s := range []float64{-1, 1} {
		bar := [][2]float64{rot(0, -3), rot(s*82, 24), rot(s*82, 34), rot(0, 9)}
		c.FillPoly(bar, magenta)
		outline(c, bar, 1, black)
	}
}

// drawBearingPointers draws bearing pointers 1 (single line) and 2 (double
// line) on the HSI, with their windows left and right of the card showing
// the source, ident and distance (PG 3-71, 3-72). They are not drawn with
// the HSI map, and a pointer whose source has no bearing is absent.
func drawBearingPointers(c *gfx.Canvas, st state, hdg float64) {
	cx, cy, r := float64(hsiCX), float64(hsiCY), float64(hsiR)
	col := color.RGBA{0x40, 0xd0, 0xf8, 0xff}
	for i, b := range st.bearing {
		if b.src == "" {
			continue
		}
		// window
		wx := 4
		if i == 1 {
			wx = pfdRect.Max.X - 96
		}
		win := image.Rect(wx, hsiCY-84, wx+92, hsiCY-22)
		field(c, win)
		c.Text(win.Min.X+5, win.Min.Y+2, strconv.Itoa(i+1)+" "+b.src, col, body)
		if !b.ok {
			c.Text(win.Min.X+5, win.Min.Y+22, "NO DATA", grey, body)
			continue
		}
		c.Text(win.Min.X+5, win.Min.Y+20, b.ident, col, body)
		if b.disOK {
			c.Text(win.Min.X+5, win.Min.Y+38, strconv.FormatFloat(b.disNM, 'f', 1, 64)+"NM", col, body)
		}
		// pointer: head towards the station, tail opposite
		a := b.brg - hdg
		hx, hy := polar(cx, cy, r-24, a)
		tx, ty := polar(cx, cy, r-24, a+180)
		lx, ly := polar(cx, cy, r-42, a-6)
		rx, ry := polar(cx, cy, r-42, a+6)
		if i == 0 {
			c.ThickLine(int(hx), int(hy), int(tx), int(ty), 2, col)
		} else {
			for _, off := range []float64{-4, 4} {
				s, co := math.Sincos(a * math.Pi / 180)
				dx, dy := off*co, off*s
				c.ThickLine(int(hx+dx), int(hy+dy), int(tx+dx), int(ty+dy), 2, col)
			}
		}
		outline(c, [][2]float64{{hx, hy}, {lx, ly}, {rx, ry}}, 2, col)
	}
}

// drawMinimums draws the minimums bug on the altitude tape (PG 3-37, 3-44):
// a cyan bracket at the minimums altitude, white within 100 ft above it,
// yellow at or below it. Off the tape the value shows in a box at the
// tape's foot.
func drawMinimums(c *gfx.Canvas, st state, y func(ft float64) int) {
	if !st.minsOn {
		return
	}
	alt := float64(st.air.AltIndFt)
	col := color.Color(cyan)
	switch d := alt - st.minsFt; {
	case d <= 0:
		col = yellow
	case d <= 100:
		col = white
	}
	yy := y(st.minsFt)
	if yy < altTape.Min.Y+4 || yy > altTape.Max.Y-4 {
		box := image.Rect(altTape.Min.X, altTape.Max.Y-24, altTape.Max.X, altTape.Max.Y)
		c.Fill(box, black)
		c.Rect(box, col)
		c.TextC(box.Min.X+box.Dx()/2, box.Min.Y+3, "BARO "+strconv.Itoa(int(st.minsFt)), col, small)
		return
	}
	x := altTape.Min.X + 2
	c.ThickLine(x, yy, x+14, yy, 3, col)
	c.ThickLine(x, yy, x, yy+12, 3, col)
	c.ThickLine(x+14, yy, x+20, yy-6, 3, col)
	if col == yellow {
		c.TextC(attCX, 300, "MINIMUMS", yellow, mid)
	}
}

// altAlert follows the selected altitude alerting sequence (PG 3-40):
// approaching (within 1000 ft), close (within 200 ft), and deviating more
// than 200 ft after reaching it. Each alert lasts five seconds.
type altAlert struct {
	sel     float64
	reached bool
	state   int // alertNone...
	since   time.Time
}

// Selected altitude alert states.
const (
	alertNone = iota
	alert1000
	alert200
	alertDeviate
)

// alertSeconds is how long each alert shows.
const alertSeconds = 5

// update moves the alerting on for altitude alt and selection sel.
func (a *altAlert) update(now time.Time, alt, sel float64) {
	if sel != a.sel { // a new selection resets the alerting
		*a = altAlert{sel: sel}
	}
	d := math.Abs(alt - sel)
	next := a.state
	switch {
	case a.reached && d > 200:
		next = alertDeviate
	case d <= 200:
		if !a.reached && a.state != alert200 {
			next = alert200
		}
		if d <= 20 {
			a.reached = true
		}
	case d <= 1000 && !a.reached && a.state == alertNone:
		next = alert1000
	}
	if next != a.state {
		a.state, a.since = next, now
	}
}

// active is the alert showing now, or alertNone once its five seconds are
// over.
func (a altAlert) active(now time.Time) int {
	if a.state == alertNone || now.Sub(a.since) > alertSeconds*time.Second {
		return alertNone
	}
	return a.state
}

// flashOn is the phase of flashing text: on for half of each second.
func flashOn(now time.Time) bool { return now.UnixMilli()%1000 < 500 }
