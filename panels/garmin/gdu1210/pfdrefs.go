package gdu1210

import (
	"image"
	"strconv"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The PFD's references: the reference speed bugs, the bearing pointers,
// the minimums bug and selected altitude alerting. The flight director's
// command bars are the shared ones (efis.ADI.FlightDirector, in pfd.go).

// drawVSpeedBugs draws the reference speeds (Glide, Vr, Vx, Vy) that are
// on in the Airspeeds menu as labels on the right of the airspeed tape
// (PG 3-32). y maps a speed to the screen.
func drawVSpeedBugs(c *gfx.Canvas, st state, y func(kt float64) int) {
	for i, s := range []string{"G", "R", "X", "Y"} {
		b := struct {
			s  string
			kt float64
		}{s, vsSpeed(st, i)}
		if !st.vsOn[i] || b.kt <= 0 {
			continue
		}
		yy := y(b.kt)
		if yy < spdTape.Min.Y+6 || yy > spdTape.Max.Y-6 || (yy > attCY-36 && yy < attCY+36) {
			continue // off the tape, or under the readout
		}
		x := spdTape.Max.X + 3
		c.Fill(image.Rect(x, yy-8, x+14, yy+8), efis.Black)
		c.TextC(x+7, yy-gfx.LineH(efis.Small)/2, b.s, efis.White, efis.Small)
	}
}

// drawBearingPointers draws bearing pointers 1 (single line) and 2 (double
// line) on the HSI, with their windows left and right of the card showing
// the source, ident and distance (PG 3-71, 3-72). They are not drawn with
// the HSI map, and a pointer whose source has no bearing is absent.
func drawBearingPointers(c *gfx.Canvas, st state, hdg float64) {
	h := efis.HSI{C: c, CX: hsiCX, CY: hsiCY, R: hsiR}
	col := efis.BearingCol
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
		c.Text(win.Min.X+5, win.Min.Y+2, strconv.Itoa(i+1)+" "+b.src, col, efis.Body)
		if !b.ok {
			c.Text(win.Min.X+5, win.Min.Y+22, "NO DATA", efis.Grey, efis.Body)
			continue
		}
		c.Text(win.Min.X+5, win.Min.Y+20, b.ident, col, efis.Body)
		if b.disOK {
			c.Text(win.Min.X+5, win.Min.Y+38, strconv.FormatFloat(b.disNM, 'f', 1, 64)+"NM", col, efis.Body)
		}
		h.BearingPointer(i, efis.Bearing{Src: b.src, OK: b.ok, Brg: b.brg}, hdg)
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
	col := efis.MinimumsColour(float64(st.air.AltIndFt), st.minsFt)
	yy := y(st.minsFt)
	if yy < altTape.Min.Y+4 || yy > altTape.Max.Y-4 {
		box := image.Rect(altTape.Min.X, altTape.Max.Y-24, altTape.Max.X, altTape.Max.Y)
		c.Fill(box, efis.Black)
		c.Rect(box, col)
		c.TextC(box.Min.X+box.Dx()/2, box.Min.Y+3, "BARO "+strconv.Itoa(int(st.minsFt)), col, efis.Small)
		return
	}
	efis.MinimumsBug(c, altTape.Min.X+2, yy, col)
	if col == efis.Yellow {
		c.TextC(attCX, 300, "MINIMUMS", efis.Yellow, efis.Mid)
	}
}
