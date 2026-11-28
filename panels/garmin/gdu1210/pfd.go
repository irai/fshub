package gdu1210

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
)

// PFD geometry, in screen pixels. The PFD pane starts at the screen's
// origin. Positions follow the trainer's split layout.
const (
	attCX, attCY = 247, 217 // aircraft symbol: the centre of the attitude display
	pxPerDeg     = 16.5     // pitch scale
	rollR        = 158      // roll scale radius

	ktPx = 4.2   // airspeed tape, pixels per knot
	ftPx = 0.525 // altitude tape, pixels per foot

	hsiCX, hsiCY, hsiR = 247, 640, 186
)

var (
	spdTape   = image.Rect(2, 86, 98, 350)
	selSpdBox = image.Rect(2, 52, 98, 86)
	altTape   = image.Rect(395, 86, 485, 350)
	vsiTape   = image.Rect(485, 70, 514, 366)
	selAltBox = image.Rect(395, 52, 485, 86)
	baroBox   = image.Rect(395, 352, 485, 382)
	hdgCtl    = image.Rect(114, 394, 190, 438)
	hdgBox    = image.Rect(203, 388, 291, 432)
	crsCtl    = image.Rect(304, 394, 380, 438)
	vsCtl     = image.Rect(426, 394, 510, 438)
	cdiKey    = image.Rect(203, 708, 291, 742)
	menuKey   = image.Rect(2, 706, 78, 780)
	fullKey   = image.Rect(432, 706, 510, 780)
)

func drawPFD(c *gfx.Canvas, st state) {
	if st.attOK {
		drawAttitude(c, st)
	} else {
		c.Fill(c.Bounds(), darkGrey)
		failX(c, image.Rect(110, 40, 385, 380), "AHRS")
	}
	if st.airOK {
		drawSpeedTape(c, st)
		drawAltTape(c, st)
		drawVSI(c, st)
		drawVNAVTarget(c, st)
	} else {
		failX(c, image.Rect(spdTape.Min.X, selSpdBox.Min.Y, spdTape.Max.X, spdTape.Max.Y), "IAS")
		failX(c, image.Rect(altTape.Min.X, selAltBox.Min.Y, vsiTape.Max.X, baroBox.Max.Y), "ALT")
	}
	drawAFCS(c, st)
	drawGlideslope(c, st)
	drawAnnunciations(c, st)
	if st.hsiMap {
		drawLDI(c, st)
	}
	drawHSI(c, st)
	drawAirFields(c, st) // over the HSI card's edge, as on the trainer
	drawPFDKeys(c, st)
	drawPFDMenus(c, st)
	if st.ctl != "" {
		drawCtlMenu(c, st)
	}
	if st.kp != "" {
		drawKeypad(c, st)
	}
	if l := pfdLists[st.pm.list]; l != nil {
		// the menu or keypad behind the list is dimmed (trainer)
		under := pfdMenuPanel
		if st.kp != "" {
			under = kpRect
		}
		c.FillRound(under, 8, dimCol)
		drawList(c, l, st.pm.scroll, st)
	}
}

// drawAttitude draws the sky and ground, the pitch scale, the roll scale
// and pointer, the slip/skid indicator and the aircraft symbol (PG 3-17,
// 3-18). The whole pane is the attitude background, as on the trainer.
func drawAttitude(c *gfx.Canvas, st state) {
	pitch, roll := float64(st.att.Pitch), float64(st.att.Roll)
	sin, cos := math.Sincos(roll * math.Pi / 180)
	// screen point at u pixels along the horizon direction and pitch
	// angle d degrees above the horizon
	pt := func(u, d float64) (float64, float64) {
		o := (pitch - d) * pxPerDeg
		return attCX + o*sin + u*cos, attCY + o*cos - u*sin
	}
	b := c.Bounds()
	c.FillGrad(b, skyHigh, sky)
	far := float64(b.Dx() + b.Dy())
	ax, ay := pt(-far, 0)
	bx, by := pt(far, 0)
	c.FillPoly([][2]float64{{ax, ay}, {bx, by}, {bx + far*sin, by + far*cos}, {ax + far*sin, ay + far*cos}}, ground)
	drawSVT(c, st, pitch, roll)
	drawSVTRunways(c, st, pitch, roll)
	c.ThickLine(int(ax), int(ay), int(bx), int(by), 2, white)

	// pitch scale: a line every 2.5°, 5° lines labelled (PG 3-18)
	// clipped below the roll scale and above the HSI controls, as on the
	// trainer
	ladBottom := 372
	if st.hsiMap {
		ladBottom = ldiRect.Min.Y - 2 // above the deviation strip
	}
	lad := c.Sub(image.Rect(104, 84, 390, ladBottom))
	for i := -36; i <= 36; i++ {
		d := float64(i) * 2.5
		if i == 0 || math.Abs(d-pitch) > 22 {
			continue
		}
		half := 15.0
		switch {
		case i%4 == 0:
			half = 50
		case i%2 == 0:
			half = 36
		}
		x0, y0 := pt(-half, d)
		x1, y1 := pt(half, d)
		lad.ThickLine(int(x0), int(y0), int(x1), int(y1), 2, white)
		if i%2 == 0 {
			s := strconv.Itoa(int(math.Abs(d)))
			lx, ly := pt(-half-22, d)
			rx, ry := pt(half+22, d)
			lad.TextC(int(lx), int(ly)-gfx.LineH(mid)/2, s, white, mid)
			lad.TextC(int(rx), int(ry)-gfx.LineH(mid)/2, s, white, mid)
		}
	}

	// roll scale, turning with the sky; its zero index stays over the
	// horizon's "up" (PG 3-17)
	scale := func(a, r float64) (float64, float64) { return polar(attCX, attCY, r, a-roll) }
	for _, a := range []float64{-60, -30, -20, -10, 10, 20, 30, 60} {
		l := 12.0
		if math.Abs(a) == 30 || math.Abs(a) == 60 {
			l = 22
		}
		x0, y0 := scale(a, rollR)
		x1, y1 := scale(a, rollR+l)
		c.ThickLine(int(x0), int(y0), int(x1), int(y1), 3, white)
	}
	for _, a := range []float64{-45, 45} {
		x0, y0 := scale(a, rollR)
		x1, y1 := scale(a-3, rollR+14)
		x2, y2 := scale(a+3, rollR+14)
		outline(c, [][2]float64{{x0, y0}, {x1, y1}, {x2, y2}}, 2, white)
	}
	{
		x0, y0 := scale(0, rollR)
		x1, y1 := scale(-4.5, rollR+24)
		x2, y2 := scale(4.5, rollR+24)
		tri(c, x0, y0, x1, y1, x2, y2, white)
	}
	// standard rate turn indicators: the bank for a 3°/s turn at this TAS,
	// at most 30° (from 210 kt); removed below 60 kt TAS and on the ground
	// (PG 3-17). They sit inside the roll scale's arc, as wedges pointing
	// at it, so they stay distinct from the 10° and 20° ticks outside it,
	// where a standard rate bank often falls.
	if bank, ok := standardRateBank(st); ok {
		for _, s := range []float64{-1, 1} {
			tx, ty := scale(s*bank, rollR-1)
			lx, ly := scale(s*bank-3, rollR-18)
			rx, ry := scale(s*bank+3, rollR-18)
			tri(c, tx, ty, lx, ly, rx, ry, white)
			outline(c, [][2]float64{{tx, ty}, {lx, ly}, {rx, ry}}, 1, black)
		}
	}
	// roll pointer, fixed, and the slip/skid bar under it (PG 3-18)
	tri(c, attCX, attCY-rollR+2, attCX-11, attCY-rollR+20, attCX+11, attCY-rollR+20, white)
	slip := math.Max(-1, math.Min(1, float64(st.att.TurnCoordinator)/6)) * 22
	sx := float64(attCX) + slip
	c.FillPoly([][2]float64{{sx - 12, attCY - rollR + 23}, {sx + 12, attCY - rollR + 23}, {sx + 14, attCY - rollR + 29}, {sx - 14, attCY - rollR + 29}}, white)

	drawFD(c, st)
	drawFPM(c, st)
	drawAircraftSymbol(c)
}

// drawAircraftSymbol draws the chevron symbol with its wing bars (PG 3-19).
func drawAircraftSymbol(c *gfx.Canvas) {
	x, y := float64(attCX), float64(attCY)
	for _, s := range []float64{-1, 1} {
		wing := [][2]float64{{x, y}, {x + s*68, y + 26}, {x + s*50, y + 26}, {x, y + 9}}
		c.FillPoly(wing, symbol)
		outline(c, wing, 1, black)
		bar := [][2]float64{{x + s*85, y - 4}, {x + s*112, y - 4}, {x + s*112, y + 4}, {x + s*85, y + 4}, {x + s*80, y}}
		c.FillPoly(bar, symbol)
		outline(c, bar, 1, black)
	}
}

// drawSpeedTape draws the airspeed tape (PG 3-26 to 3-31): the moving tape
// with its speed range strip, the rolling readout, the trend vector, the
// selected airspeed box and TAS/GS below.
func drawSpeedTape(c *gfx.Canvas, st state) {
	ias := math.Max(0, float64(st.air.IAS))
	pr := st.profile
	cy := float64(attCY)
	y := func(kt float64) int { return int(math.Round(cy - (kt-ias)*ktPx)) }
	c.ShadeRound(spdTape, fieldRad, tapeBg)
	t := c.Sub(spdTape)
	// speed range strip at the right edge: white flap range, green normal,
	// yellow caution, red/white barber pole above VNE (PG 3-29)
	strip := func(from, to float64, x0, x1 int, col color.Color) {
		t.Fill(image.Rect(x0, y(to), x1, y(from)), col)
	}
	// low-speed awareness: up to the stall speed from the angle of attack
	// when the sender has one, else up to VSO (PG 3-29)
	low := pr.vso
	if st.stallKt > 0 {
		low = st.stallKt
	}
	strip(pr.vso, pr.vfe, 94, 98, white)
	strip(pr.vs1, pr.vno, 90, 94, green)
	strip(pr.vno, pr.vne, 90, 98, yellow)
	strip(20, low, 90, 98, red) // over the arcs: it moves with the angle of attack
	for k := pr.vne; k < pr.vne+400; k += 10 {
		strip(k, k+5, 90, 98, red)
		strip(k+5, k+10, 90, 98, white)
	}
	// ticks every 5 kt from 20 kt, labelled every 10 (the tape starts at 20)
	for k := math.Max(20, math.Floor((ias-40)/5)*5); k <= ias+40; k += 5 {
		yy := y(k)
		if int(k)%10 == 0 {
			t.ThickLine(76, yy, 90, yy, 2, white)
			t.TextR(72, yy-gfx.LineH(mid)/2, strconv.Itoa(int(k)), white, mid)
		} else {
			t.ThickLine(82, yy, 90, yy, 2, white)
		}
	}
	// trend vector: magenta, right of the tape (PG 3-27)
	if math.Abs(st.iasTrend) >= 1 {
		y1 := int(math.Max(float64(spdTape.Min.Y), math.Min(float64(spdTape.Max.Y), cy-st.iasTrend*ktPx)))
		c.ThickLine(spdTape.Max.X-1, attCY, spdTape.Max.X-1, y1, 4, magenta)
	}
	// readout: black pointer box with a rolling units digit; the box turns
	// red above VNE (PG 3-31)
	bg := black
	if ias > pr.vne || (st.stallKt > 0 && ias < st.stallKt) { // and in the low-speed band (PG 3-31)
		bg = color.RGBA{0xc0, 0x10, 0x10, 0xff}
	}
	box := [][2]float64{{4, cy - 24}, {74, cy - 24}, {74, cy - 34}, {94, cy - 34}, {94, cy - 8}, {101, cy}, {94, cy + 8}, {94, cy + 34}, {74, cy + 34}, {74, cy + 24}, {4, cy + 24}}
	c.FillPoly(box, bg)
	outline(c, box, 2, white)
	col := white
	if ias+st.iasTrend > pr.vne || (ias > 20 && ias+st.iasTrend < low) {
		col = yellow
	}
	if ias < 20 {
		c.TextR(72, attCY-gfx.LineH(big)/2, "---", col, big)
	} else {
		tens := int(ias) / 10
		if tens > 0 {
			c.TextR(73, attCY-gfx.LineH(big)/2, strconv.Itoa(tens), col, big)
		}
		roll := c.Sub(image.Rect(74, attCY-33, 93, attCY+33))
		rollDigits(roll, 84, ias, 1, 26, func(k int) string { return strconv.Itoa(((k % 10) + 10) % 10) }, col, big)
	}
	// selected airspeed bug: cyan, on the tape's right inboard edge,
	// parked at the end when out of range (PG 3-27)
	if st.selIAS > 0 {
		by := math.Max(float64(spdTape.Min.Y)+10, math.Min(float64(spdTape.Max.Y)-10, cy-(st.selIAS-ias)*ktPx))
		x := float64(spdTape.Max.X) - 1
		c.FillPoly([][2]float64{{x, by - 13}, {x - 9, by - 13}, {x - 9, by - 5}, {x - 3, by}, {x - 9, by + 5}, {x - 9, by + 13}, {x, by + 13}}, cyan)
	}
	drawVSpeedBugs(c, st, y)
	// approach speed cue: a hollow green circle at about 1.3 times the stall
	// speed, from the angle of attack (PG 3-27)
	if st.stallKt > 0 {
		if cy := y(1.3 * st.stallKt); cy > spdTape.Min.Y+8 && cy < spdTape.Max.Y-8 {
			t.Ring(84, cy, 6, 2, green)
		}
	}
	// selected airspeed box (PG 3-27)
	selField(c, selSpdBox, st.knob == "IAS")
	txt := "- - -"
	if st.selIAS > 0 {
		txt = itoa(st.selIAS, 1) + "KT"
	}
	c.TextC(selSpdBox.Min.X+selSpdBox.Dx()/2, selSpdBox.Min.Y+5, txt, cyan, mid)
}

// rollDigits draws a rolling counter column centred on x and on the
// canvas's vertical centre: values are multiples of step, spacing pixels
// apart, and v scrolls them (higher values above, as on a tape).
func rollDigits(c *gfx.Canvas, x int, v, step float64, spacing int, label func(k int) string, col color.Color, size int) {
	b := c.Bounds()
	cy := float64(b.Min.Y+b.Dy()/2) - float64(gfx.LineH(size))/2
	base := math.Floor(v / step)
	for k := base - 2; k <= base+2; k++ {
		y := cy - (k-v/step)*float64(spacing)
		c.TextC(x, int(math.Round(y)), label(int(k)), col, size)
	}
}

// drawAltTape draws the altimeter (PG 3-36 to 3-40): the moving tape, the
// rolling readout with 20 ft digits, the selected altitude bug and box,
// the trend vector and the barometric setting.
func drawAltTape(c *gfx.Canvas, st state) {
	alt := float64(st.air.AltIndFt)
	cy := float64(attCY)
	y := func(ft float64) int { return int(math.Round(cy - (ft-alt)*ftPx)) }
	c.ShadeRound(altTape, fieldRad, tapeBg)
	t := c.Sub(altTape)
	for k := math.Floor((alt-350)/20) * 20; k <= alt+350; k += 20 {
		yy := y(k)
		if int(k)%100 == 0 {
			t.ThickLine(altTape.Min.X, yy, altTape.Min.X+16, yy, 2, white)
			t.TextR(altTape.Max.X-6, yy-gfx.LineH(mid)/2, strconv.Itoa(int(k)), white, mid)
		} else {
			t.ThickLine(altTape.Min.X, yy, altTape.Min.X+8, yy, 1, white)
		}
	}
	// selected altitude bug: cyan, on the tape's left edge, parked at the
	// edge when out of range (PG 3-37)
	sel, haveSel := float64(st.ap.AltitudeTarget), st.apOK
	if haveSel {
		by := float64(y(sel))
		by = math.Max(float64(altTape.Min.Y)+10, math.Min(float64(altTape.Max.Y)-10, by))
		x := float64(altTape.Min.X)
		bug := [][2]float64{{x, by - 13}, {x + 9, by - 13}, {x + 9, by - 5}, {x + 3, by}, {x + 9, by + 5}, {x + 9, by + 13}, {x, by + 13}}
		c.FillPoly(bug, cyan)
	}
	// trend vector: magenta, left of the tape (PG 3-36)
	if math.Abs(st.altTrend) >= 10 {
		y1 := math.Max(float64(altTape.Min.Y), math.Min(float64(altTape.Max.Y), cy-st.altTrend*ftPx))
		c.ThickLine(altTape.Min.X-2, attCY, altTape.Min.X-2, int(y1), 4, magenta)
	}
	// readout
	box := [][2]float64{{398, cy}, {410, cy - 12}, {410, cy - 24}, {452, cy - 24}, {452, cy - 38}, {484, cy - 38}, {484, cy + 38}, {452, cy + 38}, {452, cy + 24}, {410, cy + 24}, {410, cy + 12}}
	c.FillPoly(box, black)
	outline(c, box, 2, white)
	a := int(math.Round(alt))
	neg := a < 0
	if neg {
		a = -a
	}
	hundreds := a / 100
	prefix := strconv.Itoa(hundreds)
	if hundreds == 0 {
		prefix = ""
	}
	if neg {
		prefix = "-" + prefix
	}
	c.TextR(452, attCY-gfx.LineH(big)/2, prefix, white, big)
	roll := c.Sub(image.Rect(453, attCY-37, 483, attCY+37))
	av := math.Abs(alt)
	rollDigits(roll, 468, av, 20, 24, func(k int) string { return fmt.Sprintf("%02d", ((k*20)%100+100)%100) }, white, mid)

	drawMinimums(c, st, y)

	// selected altitude box above the tape (PG 3-36), with the alerting
	// (PG 3-40): approaching, black on cyan; within 200 ft, flashing
	// cyan; deviating after reaching it, flashing yellow
	selField(c, selAltBox, st.knob == "ALT")
	txt, fg := "- - - -", color.Color(cyan)
	show := true
	if haveSel {
		txt = strconv.Itoa(int(sel))
		switch st.altAlert {
		case alert1000:
			c.FillRound(selAltBox.Inset(2), fieldRad-2, cyan)
			fg = black
		case alert200:
			show = flashOn(st.now)
		case alertDeviate:
			fg, show = yellow, flashOn(st.now)
		}
	}
	if show {
		c.FillPoly([][2]float64{{399, 59}, {407, 59}, {407, 65}, {403, 69}, {407, 73}, {407, 79}, {399, 79}}, fg)
		c.TextR(selAltBox.Max.X-6, selAltBox.Min.Y+5, txt, fg, mid)
	}

	// barometric setting below the tape, in inches (PG 3-37); STD at
	// 29.92
	selField(c, baroBox, st.knob == "BARO")
	mb := st.baroMB
	if mb <= 0 {
		mb = float64(st.air.BaroMB)
	}
	inHg := mb * 0.0295300
	if baroAlerting(st) && !flashOn(st.now) {
		return // the setting flashes (PG 3-45)
	}
	if math.Abs(mb-1013.25) < 0.6 {
		c.TextC(baroBox.Min.X+baroBox.Dx()/2, baroBox.Min.Y+4, "STD BARO", cyan, body)
	} else {
		c.TextR(baroBox.Max.X-24, baroBox.Min.Y+3, fmt.Sprintf("%.2f", inHg), cyan, mid)
		c.Text(baroBox.Max.X-22, baroBox.Min.Y+10, "IN", cyan, small)
	}
}

// vsiY maps a vertical speed to the standard VSI scale (PG 3-47): 1000 fpm
// takes most of the half-height, as on the trainer, and the scale is
// compressed above that up to the range.
func vsiY(fpm, rng float64) float64 {
	const inner, outer = 75.0, 42.0
	s := math.Copysign(1, fpm)
	v := math.Min(math.Abs(fpm), rng)
	px := v / 1000 * inner
	if v > 1000 {
		px = inner + (v-1000)/(rng-1000)*outer
	}
	return float64(attCY) - s*px
}

// drawVSI draws the standard VSI (PG 3-47): the fixed scale right of the
// altimeter, the pointer with the rate and the selected VS bug.
func drawVSI(c *gfx.Canvas, st state) {
	rng := st.profile.vsiRange
	c.ShadeRound(vsiTape, fieldRad, tapeBg)
	x := vsiTape.Min.X
	for v := -rng; v <= rng; v += 500 {
		yy := int(vsiY(v, rng))
		if int(v)%1000 == 0 && v != 0 {
			c.ThickLine(x, yy, x+8, yy, 2, white)
			c.Text(x+12, yy-gfx.LineH(body)/2, strconv.Itoa(int(math.Abs(v))/1000), white, body)
		} else if v != 0 {
			c.ThickLine(x, yy, x+5, yy, 1, white)
		}
	}
	// selected VS bug: cyan, on the scale (PG 3-49)
	if st.apOK && (st.ap.VsHold || st.ap.VerticalHoldLock != 0) {
		by := vsiY(float64(st.ap.VerticalHoldLock), rng)
		c.FillPoly([][2]float64{{float64(x), by - 7}, {float64(x) + 6, by - 7}, {float64(x) + 6, by - 2}, {float64(x) + 2, by}, {float64(x) + 6, by + 2}, {float64(x) + 6, by + 7}, {float64(x), by + 7}}, cyan)
	}
	// pointer: a white wedge pointing at the scale. The numeric rate is
	// only shown in the expanded layouts, not in this three-pane one (PG
	// 3-48).
	py := vsiY(float64(st.air.VSFPM), rng)
	tri(c, float64(x)+1, py, float64(x)+13, py-7, float64(x)+13, py+7, white)
	// required vertical speed from the navigator's VNAV: a magenta chevron
	// (PG 3-49)
	if st.nav.vnavOK {
		ry := vsiY(st.nav.vsrFPM, rng)
		xf := float64(x)
		outline(c, [][2]float64{{xf + 14, ry - 8}, {xf + 4, ry}, {xf + 14, ry + 8}}, 3, magenta)
	}
}

// drawVNAVTarget draws the VNAV target altitude reference field in magenta
// at the foot of the altimeter, above the baro setting (PG 3-24).
func drawVNAVTarget(c *gfx.Canvas, st state) {
	if !st.nav.vnavOK {
		return
	}
	r := image.Rect(altTape.Min.X+4, baroBox.Min.Y-26, altTape.Max.X-4, baroBox.Min.Y-2)
	c.Fill(r, black)
	c.TextC((r.Min.X+r.Max.X)/2, r.Min.Y+2, strconv.Itoa(int(math.Round(st.nav.vnavTargetFt/10)*10))+"FT", magenta, body)
}

// drawGlideslope draws the vertical deviation indicator left of the
// altimeter when the source has a glideslope or glidepath (PG section 3):
// green for a glideslope, magenta for a GPS glidepath.
func drawGlideslope(c *gfx.Canvas, st state) {
	if !st.nav.gsOK {
		return
	}
	x := altTape.Min.X - 16
	col := magenta
	if st.nav.vloc {
		col = green
	}
	r := image.Rect(x-6, attCY-76, x+8, attCY+76)
	c.Shade(r, tapeBg)
	for _, d := range []int{-2, -1, 1, 2} {
		c.Circle(x+1, attCY+d*34, 4, white)
	}
	c.ThickLine(x-6, attCY, x+8, attCY, 2, white)
	dy := math.Max(-1, math.Min(1, st.nav.gsDev)) * 68
	yy := float64(attCY) - dy
	c.FillPoly([][2]float64{{float64(x) + 1, yy - 9}, {float64(x) + 8, yy}, {float64(x) + 1, yy + 9}, {float64(x) - 6, yy}}, col)
	label := "G"
	if !st.nav.vloc {
		label = "V"
	}
	c.TextC(x+1, r.Min.Y-gfx.LineH(body)-1, label, col, body)
}

// drawAFCS draws the autopilot mode annunciations across the top (PG 4-22):
// active lateral modes left in green, AP in the middle, active vertical
// modes right in green with the target, armed modes in white.
func drawAFCS(c *gfx.Canvas, st state) {
	if st.afcsOK {
		drawGFC(c, st)
		return
	}
	if !st.apOK {
		return
	}
	a := st.ap
	lat, latArm, vert, vertArm := "", "", "", ""
	switch {
	case a.ApproachHold:
		lat = "APR"
	case a.NavHold:
		lat = "GPS"
		if st.nav.vloc {
			lat = "VOR"
		}
	case a.HeadingHold:
		lat = "HDG"
	case a.Master || a.FDActive:
		lat = "ROL"
	}
	switch {
	case a.NavArm:
		latArm = "NAV"
	case a.ApproachArm:
		latArm = "APR"
	}
	switch {
	case a.AltitudeHold:
		vert = "ALT " + strconv.Itoa(int(a.AltitudeLock)) + "FT"
	case a.VsHold:
		vert = "VS " + strconv.Itoa(int(a.VerticalHoldLock)) + "FPM"
	case a.FLC:
		vert = "IAS"
		if a.AirspeedTarget > 0 {
			vert += " " + strconv.Itoa(int(math.Round(float64(a.AirspeedTarget)))) + "KT"
		}
	case a.Master || a.FDActive:
		vert = "PIT"
	}
	switch {
	case a.AltitudeArm:
		vertArm = "ALTS"
	case a.VSArm:
		vertArm = "VS"
	case a.FLCArm:
		vertArm = "IAS"
	}
	if lat == "" && vert == "" && !a.Master && !a.FDActive {
		return
	}
	r := image.Rect(104, 0, 390, 26)
	c.Fill(r, color.RGBA{0x10, 0x10, 0x12, 0xe8})
	c.Text(r.Min.X+6, r.Min.Y+4, lat, green, body)
	c.Text(r.Min.X+48, r.Min.Y+4, latArm, white, body)
	switch {
	case a.Master:
		c.TextC(r.Min.X+118, r.Min.Y+4, "AP", green, body)
	case a.FDActive:
		c.TextC(r.Min.X+118, r.Min.Y+4, "FD", white, body)
	}
	c.TextR(r.Max.X-6, r.Min.Y+4, vert, green, body)
	c.TextR(r.Max.X-6-gfx.TextW(vert, body)-8, r.Min.Y+4, vertArm, white, body)
}

// drawAirFields draws TAS and GS under the airspeed tape, the outside air
// temperature, the wind and the clock (PG 3-26, 3-77, 3-79).
func drawAirFields(c *gfx.Canvas, st state) {
	r := image.Rect(2, 352, 98, 396)
	field(c, r)
	row := func(y int, label, v string) {
		c.Text(r.Min.X+4, y, label, white, body)
		c.TextR(r.Max.X-4, y, v, white, body)
	}
	tas, gs := "---", "---"
	if st.airOK && st.tasKt > 0 {
		tas = itoa(st.tasKt, 1) + "KT"
	}
	if st.gpsOK {
		gs = itoa(float64(st.gps.GSKt), 1) + "KT"
	}
	row(r.Min.Y+2, "TAS", tas)
	row(r.Min.Y+23, "GS", gs)

	// G-meter readout over the temperature field, each a pill, as on the
	// trainer (PG 3-92: in the split layout the digital readout below the
	// airspeed tape); PFD Setup > G-Meter turns it off
	gm := image.Rect(2, 399, 98, 420)
	if st.gmeterOn {
		pill(c, gm)
		if st.afrOK {
			g := float64(st.afr.GLoad)
			col := color.Color(white)
			if g > 3.8 || g < -1.52 { // normal category limits
				col = yellow
			}
			c.TextC(gm.Min.X+gm.Dx()/2, gm.Min.Y+1, strconv.FormatFloat(g, 'f', 1, 64)+"G", col, body)
		}
	}
	sat := image.Rect(2, 423, 98, 444)
	pill(c, sat)
	label, t := tempField(st)
	c.Text(sat.Min.X+9, sat.Min.Y+1, label, white, body)
	c.TextR(sat.Max.X-9, sat.Min.Y+1, t, white, body)

	if st.windOn {
		drawWind(c, image.Rect(2, 447, 98, 511), st)
	}
	if st.aglOn {
		drawAGL(c, st)
	}

	// the clock is drawn as a key on the trainer (PFD Setup > Clock/Timer)
	if !st.clockOn {
		return
	}
	clk := image.Rect(4, 642, 98, 692)
	keyBox(c, clk)
	c.TextC(clk.Min.X+clk.Dx()/2, clk.Min.Y+2, "Clock", white, body)
	t, suffix := clockText(st, false)
	w := gfx.TextW(t, mid) + 3 + gfx.TextW(suffix, small)
	x := clk.Min.X + (clk.Dx()-w)/2
	c.Text(x, clk.Min.Y+22, t, white, mid)
	c.Text(x+gfx.TextW(t, mid)+3, clk.Min.Y+29, suffix, white, small)
}

// tempField is the temperature field's label and value (PG 3-79): the
// outside air temperature as SAT, TAT or the difference from ISA, in °C
// or °F, or the density altitude.
func tempField(st state) (string, string) {
	if !st.airOK {
		if st.dalt {
			return "DALT", "---"
		}
		return tempRefNames[st.tempRef], "---"
	}
	oat := float64(st.air.OATC)
	alt := float64(st.air.AltIndFt)
	isa := 15 - 1.98*alt/1000
	if st.dalt {
		// pressure altitude corrected for the temperature, in tens of feet
		pa := alt + (1013.25-float64(st.air.BaroMB))*27
		da := pa + 118.8*(oat-(15-1.98*pa/1000))
		return "DALT", strconv.Itoa(int(math.Round(da/10)*10)) + "FT"
	}
	t := oat
	switch st.tempRef {
	case tempTAT: // the ram rise at the true airspeed
		t = oat + st.tasKt*st.tasKt/7592
	case tempISA:
		t = oat - isa
	}
	if st.tempF {
		if st.tempRef == tempISA {
			t *= 1.8
		} else {
			t = t*1.8 + 32
		}
		return tempRefNames[st.tempRef], signed(st.tempRef == tempISA, t) + "°F"
	}
	return tempRefNames[st.tempRef], signed(st.tempRef == tempISA, t) + "°C"
}

// signed formats a whole number, with a + sign when plus is set and it is
// positive.
func signed(plus bool, v float64) string {
	n := int(math.Round(v))
	if plus && n > 0 {
		return "+" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// aglRect is the AGL field left of the altitude tape's foot (trainer).
var aglRect = image.Rect(306, 306, 390, 332)

// drawAGL draws the GPS height above terrain (PG 3-90): absent above
// 2500 ft, AGL FAIL without GPS or terrain data.
func drawAGL(c *gfx.Canvas, st state) {
	r := aglRect
	c.ShadeRound(r, 4, fieldBg)
	c.Text(r.Min.X+4, r.Min.Y+(r.Dy()-gfx.LineH(small))/2, "AGL", white, small)
	var h float64
	ok := st.gpsOK && st.terrain != nil
	if ok {
		var tok bool
		h, tok = st.terrain(geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon})
		ok = tok
	}
	if !ok {
		c.TextR(r.Max.X-4, r.Min.Y+(r.Dy()-gfx.LineH(small))/2, "FAIL", yellow, small)
		return
	}
	agl := float64(st.gps.AltFt) - h
	if agl > 2500 {
		return
	}
	c.TextR(r.Max.X-4, r.Min.Y+(r.Dy()-gfx.LineH(body))/2, strconv.Itoa(int(math.Max(0, math.Round(agl)))), magenta, body)
}

// baroAlerting reports whether the BARO alert prompts a change of the
// altimeter setting (PG 3-46): 280 ft or more above the transition
// altitude without STD BARO, or 280 ft or more below it with STD BARO.
func baroAlerting(st state) bool {
	if !st.baroAlert || !st.airOK || st.transAlt <= 0 {
		return false
	}
	alt := float64(st.air.AltIndFt)
	std := math.Abs(st.baroMB-1013.25) < 0.6
	return (alt >= st.transAlt+280 && !std) || (alt <= st.transAlt-280 && std)
}

// drawWind draws the relative wind field (PG 3-77): "No Wind Data" below
// 30 kt ground speed or without data, "Calm" at 2.5 kt or less, else an
// arrow for the wind relative to the heading with its direction and speed.
func drawWind(c *gfx.Canvas, r image.Rectangle, st state) {
	field(c, r)
	cx := r.Min.X + r.Dx()/2
	if !st.simOK || !st.gpsOK || !st.attOK || st.gps.GSKt < 30 {
		c.TextC(cx, r.Min.Y+12, "No Wind", white, body)
		c.TextC(cx, r.Min.Y+34, "Data", white, body)
		return
	}
	kt := float64(st.sim.WindKt)
	if kt <= 2.5 {
		c.TextC(cx, r.Min.Y+24, "Calm", white, body)
		return
	}
	from := normDeg(float64(st.sim.WindDir) - float64(st.sim.MagVar))
	rel := from + 180 - float64(st.att.HeadingMag) // where the wind blows, relative to the nose
	ax, ay := float64(r.Min.X+26), float64(r.Min.Y+r.Dy()/2)
	tx, ty := polar(ax, ay, 18, rel)
	bx, by := polar(ax, ay, -18, rel)
	c.ThickLine(int(bx), int(by), int(tx), int(ty), 3, white)
	lx, ly := polar(tx, ty, 10, rel+150)
	rx, ry := polar(tx, ty, 10, rel-150)
	tri(c, tx, ty, lx, ly, rx, ry, white)
	c.TextR(r.Max.X-5, r.Min.Y+10, deg3(from), white, body)
	c.TextR(r.Max.X-5, r.Min.Y+36, itoa(kt, 1)+"KT", white, body)
}

// drawPFDKeys draws the on-screen keys at the bottom of the PFD (PG section 1):
// Menu, CDI and Full.
// While a control menu is open, Close takes the Menu key's place and the
// Full key is hidden (trainer).
func drawPFDKeys(c *gfx.Canvas, st state) {
	drawKey(c, cdiKey, "CDI", white)
	if st.ctl != "" {
		drawKey(c, menuKey, "Close", white)
		return
	}
	drawKey(c, menuKey, "Menu", white)
	if !st.full { // the full layout has an MFD key at its right instead
		drawKey(c, fullKey, "Full", white)
	}
}

// standardRateBank is the bank angle of a standard rate (3°/s) turn at the
// present TAS, at most 30°, and whether the indicators show: a valid TAS of
// 60 kt or more and the aircraft airborne (PG 3-17).
func standardRateBank(st state) (float64, bool) {
	if !st.airOK || st.tasKt < 60 || st.air.IAS < 40 {
		return 0, false
	}
	b := math.Atan(st.tasKt*0.514444*(3*math.Pi/180)/9.80665) * 180 / math.Pi
	return math.Min(30, b), true
}
