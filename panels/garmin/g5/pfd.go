package g5

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The PFD page (PG 2.1) on the upright 240 x 320 screen: the heading tape
// across the top (PG 2.1.5), under it the battery status, the autopilot's
// status box and the selected altitude; the airspeed tape down the left
// and the altimeter and VSI down the right, over the attitude; under the
// airspeed tape the ground speed and TAS, under the altimeter the
// altimeter setting and the OAT; and at the foot the turn rate indicator
// with the slip/skid ball, and the CDI below it (PG 2.1.4, 2.3.1).
var (
	hdgTape   = image.Rect(0, 0, W, 24)
	selAltBox = image.Rect(186, 26, W, 44)
	apBox     = image.Rect(50, 26, 185, 48)
	spdTape   = image.Rect(0, 50, 50, 256)
	altTape   = image.Rect(186, 50, 228, 256)
	vsiTape   = image.Rect(228, 50, W, 256)
	gsBox     = image.Rect(0, 260, 58, 277)
	tasBox    = image.Rect(0, 280, 58, 297)
	baroBox   = image.Rect(182, 260, W, 277)
	oatBox    = image.Rect(182, 280, W, 297)
	ladderBox = image.Rect(52, 50, 184, 276)
)

const (
	adiCX   = 118         // the aircraft symbol, between the tapes
	adiCY   = 153         // and level with the readouts
	cdiY    = 280         // the CDI's centre line, above the slip/skid ball (PG 2.3.1)
	slipY   = 296         // the slip/skid ball's centre
	turnY   = 311         // the turn rate indicator's line, at the bottom (PG 2.1.4)
	vdiX    = 166         // the vertical deviation scale, left of the altimeter
	kpKt    = 206.0 / 60  // px per knot: 60 kt in view (PG 2.1.1)
	pxFt    = 206.0 / 400 // px per foot: 400 ft in view (PG 2.1.3)
	vsiFull = 2000.0      // the VSI's range, ± fpm
	vsiX0   = 228         // the VSI strip's left edge (vsiTape)
)

// adi is the attitude display's geometry on this screen.
var adi = efis.ADI{CX: adiCX, CY: adiCY, PxPerDeg: 5, RollR: 84, K: 0.5, Font: tiny}

// ladder: a line every 2.5° through all pitch ranges, labels every 10°
// (PG 2.1.2).
var ladder = efis.LadderStyle{Short: 14, Mid: 30, Long: 56, LabelEvery: 10, LabelGap: 26}

// drawPFDPage draws the PFD page.
func drawPFDPage(c *gfx.Canvas, st state) {
	drawAttitude(c, st)
	drawHeadingTape(c, st)
	drawSpeedTape(c, st)
	drawAltTape(c, st)
	drawVSI(c, st)
	drawAPBox(c, st)
	drawSelAlt(c, st)
	drawBaro(c, st)
	drawPFDFields(c, st)
	drawTurnRate(c, st)
	drawPFDCDI(c, st)
	drawPFDVDI(c, st)
	drawGPSS(c, st, image.Pt(adiCX, 52))
}

// drawAttitude draws the attitude indicator (PG 2.1.2): blue sky, brown
// ground and the white horizon, the pitch scale, the roll scale with its
// pointer, the yellow aircraft symbol, the flight director's command bars
// (PG 3.3.3.3), the ESP roll limits (PG 3.5.1) and the trim alerts (PG
// 3.4.1). ALIGNING shows after power on (PG 1.3); with the AHRS failed,
// a red X and ATTITUDE FAIL (PG 1.4.1.1).
func drawAttitude(c *gfx.Canvas, st state) {
	if !st.attOK {
		c.Fill(c.Bounds(), color.RGBA{0x20, 0x22, 0x26, 0xff})
		efis.FailX(c, image.Rect(56, 70, 180, 240), "")
		label(c, image.Rect(adiCX-50, adiCY-9, adiCX+50, adiCY+9), "ATTITUDE FAIL", red)
		return
	}
	pitch, roll := float64(st.att.Pitch), float64(st.att.Roll)
	adi.SkyGround(c, pitch, roll)
	adi.Horizon(c, pitch, roll)
	lad := c.Sub(ladderBox)
	adi.Ladder(lad, pitch, roll, 90, 22, ladder)
	adi.RollScale(c, roll, st.in.skyPointer, true)
	drawStdTurn(c, st)
	drawESPLimits(c, st)
	drawRollPointer(c, st)
	if fdPitch, fdBank, ok := efis.FDCommand(st.afcs, st.afcsOK, st.ap, st.apOK); ok {
		drawCommandBars(lad, pitch, roll, fdPitch, fdBank, !st.autopilotOn())
	}
	adi.Chevron(c, efis.Symbol)
	if s := trimAlert(st); s != "" {
		label(c, image.Rect(adiCX-40, adiCY-48, adiCX+40, adiCY-32), s, yellow)
	}
	if st.aligning() {
		label(c, image.Rect(adiCX-40, adiCY+28, adiCX+40, adiCY+44), "ALIGNING", white)
	}
}

// drawStdTurn draws the Standard Turn Roll Reference when the installer
// shows it (IM 5.3.1, Attitude page): small marks on the roll scale at the
// bank of a standard rate turn at the present true airspeed. They turn
// with the scale, as its ticks do.
func drawStdTurn(c *gfx.Canvas, st state) {
	if !st.in.stdTurn {
		return
	}
	bank, ok := efis.StandardRateBank(st.airOK, st.tasKt, float64(st.air.IAS))
	if !ok {
		return
	}
	rot := -float64(st.att.Roll)
	if st.in.skyPointer {
		rot = 0
	}
	for _, s := range []float64{-1, 1} {
		a := s*bank + rot
		tx, ty := efis.Polar(adiCX, adiCY, adi.RollR-1, a)
		lx, ly := efis.Polar(adiCX, adiCY, adi.RollR-8, a-2.5)
		rx, ry := efis.Polar(adiCX, adiCY, adi.RollR-8, a+2.5)
		efis.Outline(c, [][2]float64{{tx, ty}, {lx, ly}, {rx, ry}}, 1, white)
	}
}

// label draws text on a black box.
func label(c *gfx.Canvas, r image.Rectangle, s string, col color.Color) {
	w := gfx.TextW(s, sm) + 8
	x := r.Min.X + r.Dx()/2
	b := image.Rect(x-w/2, r.Min.Y, x+w/2, r.Max.Y)
	c.FillRound(b, 2, black)
	c.TextC(x, textMid(b, sm), s, col, sm)
}

// drawRollPointer draws the roll pointer under the roll scale: fixed at
// the top with the ground pointer, turning with the sky with the sky
// pointer (PG 2.1.2.1). The slip/skid ball is at the foot of the screen.
func drawRollPointer(c *gfx.Canvas, st state) {
	rot := 0.0
	if st.in.skyPointer {
		rot = -float64(st.att.Roll)
	}
	pt := func(x, y float64) (float64, float64) {
		return efis.Rotate(adiCX, adiCY, adiCX+x, adiCY-adi.RollR+y, rot)
	}
	tx, ty := pt(0, 1)
	lx, ly := pt(-6, 11)
	rx, ry := pt(6, 11)
	efis.Tri(c, tx, ty, lx, ly, rx, ry, white)
	efis.Outline(c, [][2]float64{{tx, ty}, {lx, ly}, {rx, ry}}, 1, black)
}

// drawESPLimits draws the ESP roll limit indicators on the roll scale
// with ESP enabled: at the configured bank, and once ESP is engaged 15°
// less, where it disengages (PG 3.5.1).
func drawESPLimits(c *gfx.Canvas, st state) {
	if !st.afcsOK || !st.esp {
		return
	}
	lim := st.in.espBank
	if math.Abs(float64(st.att.Roll)) > lim {
		lim -= 15
	}
	rot := -float64(st.att.Roll)
	if st.in.skyPointer {
		rot = 0
	}
	for _, s := range []float64{-1, 1} {
		for _, d := range []float64{-1.2, 1.2} {
			x0, y0 := efis.Polar(adiCX, adiCY, adi.RollR+1, s*lim+d+rot)
			x1, y1 := efis.Polar(adiCX, adiCY, adi.RollR+7, s*lim+d+rot)
			c.ThickLine(int(x0), int(y0), int(x1), int(y1), 1, green)
		}
	}
}

// drawCommandBars draws the single-cue command bars in magenta: solid
// with the autopilot engaged, hollow while the pilot hand-flies them (PG
// 3.3.3.3). The geometry is the shared flight director's (efis).
func drawCommandBars(c *gfx.Canvas, pitch, roll, fdPitch, fdBank float64, hollow bool) {
	if !hollow {
		adi.FlightDirector(c, pitch, roll, fdPitch, fdBank)
		return
	}
	a := adi
	dp := math.Max(-15, math.Min(15, fdPitch-pitch))
	sin, cos := math.Sincos(-(fdBank - roll) * math.Pi / 180)
	ox, oy := a.CX, a.CY-dp*a.PxPerDeg
	rot := func(x, y float64) [2]float64 { return [2]float64{ox + x*cos - y*sin, oy + x*sin + y*cos} }
	w, h := 68*a.K, 26*a.K
	for _, s := range []float64{-1, 1} {
		bar := [][2]float64{rot(0, -2*a.K), rot(s*w, h-2*a.K), rot(s*w, h-13*a.K), rot(0, -11*a.K)}
		efis.Outline(c, bar, 2, magenta)
	}
}

// trimAlert is TRIM UP or TRIM DOWN over the pitch scale while fshub's
// autopilot needs trim it cannot give (PG 3.4.1).
func trimAlert(st state) string {
	if !st.afcsOK {
		return ""
	}
	switch {
	case containsLine(st.afcs.Message, "ELE TRM UP"):
		return "TRIM UP"
	case containsLine(st.afcs.Message, "ELE TRM DN"):
		return "TRIM DOWN"
	}
	return ""
}

func containsLine(msg, s string) bool {
	for len(msg) > 0 {
		i := 0
		for i < len(msg) && msg[i] != '\n' {
			i++
		}
		if msg[:i] == s {
			return true
		}
		if i == len(msg) {
			break
		}
		msg = msg[i+1:]
	}
	return false
}

// autopilotOn reports whether the autopilot is engaged.
func (st state) autopilotOn() bool {
	if st.afcsOK {
		return st.afcs.AP
	}
	return st.apOK && st.ap.Master
}

// drawHeadingTape draws the heading tape at the top (PG 2.1.5): labels
// every 10°, major ticks every 5° and minor every 1°, the heading in the
// box, the cyan selected heading bug (magenta with ground track, hollow
// with GPSS), the magenta ground track triangle and the navigation
// course. With neither heading nor track, a red X (PG 1.4.1.2).
func drawHeadingTape(c *gfx.Canvas, st state) {
	r := hdgTape
	c.Fill(r, tapeBg)
	hdg, trk, ok := st.heading()
	if !ok {
		efis.FailX(c, r, "")
		return
	}
	const pxDeg = 3.6
	cx := float64(W / 2)
	x := func(d float64) float64 { return cx + geo.Norm180(d-hdg)*pxDeg }
	t := c.Sub(r)
	for d := math.Floor(hdg) - 36; d <= hdg+36; d++ {
		n := int(geo.Norm360(d)+0.5) % 360
		xx := int(math.Round(x(d)))
		switch {
		case n%10 == 0:
			t.ThickLine(xx, r.Max.Y-8, xx, r.Max.Y, 1, white)
			s := map[int]string{0: "N", 90: "E", 180: "S", 270: "W"}[n]
			if s == "" {
				s = deg3(float64(n))
			}
			t.TextC(xx, 1, s, white, sm)
		case n%5 == 0:
			t.ThickLine(xx, r.Max.Y-6, xx, r.Max.Y, 1, white)
		default:
			t.VLine(xx, r.Max.Y-3, r.Max.Y, white)
		}
	}
	park := func(v float64) float64 { return math.Max(4, math.Min(W-4, v)) }
	// the navigation course
	if crs, col, ok := pfdCourse(st); ok {
		xc := park(x(crs))
		c.FillPoly([][2]float64{{xc - 3, float64(r.Max.Y) - 9}, {xc + 3, float64(r.Max.Y) - 9}, {xc, float64(r.Max.Y) - 3}}, col)
	}
	// the ground track triangle
	if st.trackOK() && !trk {
		xt := park(x(st.trackMag()))
		efis.Tri(c, xt, float64(r.Max.Y)-6, xt-4, float64(r.Max.Y), xt+4, float64(r.Max.Y), magenta)
	}
	// the selected heading or track bug, parked at the tape's end when off it
	if st.apOK {
		col := color.Color(cyan)
		if trk {
			col = magenta
		}
		drawTapeBug(c, park(x(float64(st.ap.HeadingLock))), float64(r.Max.Y), col, st.gpssOn && st.in.gpss)
	}
	// the readout
	box := image.Rect(W/2-21, 0, W/2+21, 22)
	c.Fill(box, black)
	c.Rect(box, white)
	col := color.Color(white)
	if trk {
		col = magenta
	}
	c.TextC(W/2, textMid(box, lg), deg3(hdg), col, lg)
	efis.Tri(c, W/2, float64(box.Max.Y)+5, W/2-4, float64(box.Max.Y), W/2+4, float64(box.Max.Y), white)
}

// drawTapeBug draws the heading bug on the tape's lower edge at x: a
// notched block, an outline only when hollow (GPSS, PG 4.1.1).
func drawTapeBug(c *gfx.Canvas, x, y float64, col color.Color, hollow bool) {
	pts := [][2]float64{{x - 6, y}, {x - 6, y - 6}, {x - 2, y - 6}, {x, y - 3}, {x + 2, y - 6}, {x + 6, y - 6}, {x + 6, y}}
	if hollow {
		efis.Outline(c, pts, 1, col)
		return
	}
	c.FillPoly(pts, col)
}

// pfdCourse is the navigation course and its colour: the CDI source's, or
// NAV 1's with no source selected.
func pfdCourse(st state) (float64, color.Color, bool) {
	switch {
	case st.cdi.OK && st.cdi.Valid:
		return st.cdi.Crs, efis.NavColour(st.cdi), true
	case !st.cdi.OK && st.navOK && st.nav.Valid:
		return st.nav.Crs, green, true
	}
	return 0, nil, false
}

// drawSpeedTape draws the airspeed indicator (PG 2.1.1): a moving tape
// with labels and major ticks every 10 kt from 30 kt, 60 kt in view; the
// speed range strip (red low speed, white flaps, green normal, yellow
// caution, red and white above VNE); the magenta trend vector beside it,
// to the airspeed in 6 s; the Vspeed references (PG 2.1.1.1); and the
// airspeed in the black pointer, red above VNE and yellow while the trend
// crosses VNE.
func drawSpeedTape(c *gfx.Canvas, st state) {
	r := spdTape
	c.Fill(r, tapeBg)
	if !st.airOK {
		efis.FailX(c, r, "")
		return
	}
	ias := math.Max(0, float64(st.air.IAS))
	pr := st.profile
	cy := float64(adiCY)
	y := func(kt float64) int { return int(math.Round(cy - (kt-ias)*kpKt)) }
	clamp := func(v int) int { return max(r.Min.Y, min(r.Max.Y, v)) }
	strip := func(from, to float64, x0, x1 int, col color.Color) {
		if y0, y1 := clamp(y(to)), clamp(y(from)); y0 < y1 {
			c.Fill(image.Rect(x0, y0, x1, y1), col)
		}
	}
	const sx = 45 // the strip's left edge
	strip(30, pr.VSO, sx, r.Max.X, red)
	strip(pr.VSO, pr.VFE, sx, sx+3, white)
	strip(pr.VS1, pr.VNO, sx+2, r.Max.X, green)
	strip(pr.VNO, pr.VNE, sx, r.Max.X, yellow)
	for k := pr.VNE; k < ias+40; k += 10 {
		strip(k, k+5, sx, r.Max.X, red)
		strip(k+5, k+10, sx, r.Max.X, white)
	}
	t := c.Sub(r)
	for k := math.Max(30, math.Floor((ias-36)/10)*10); k <= ias+36; k += 10 {
		yy := y(k)
		t.ThickLine(sx-7, yy, sx, yy, 2, white)
		t.TextR(sx-9, yy-gfx.LineH(sm)/2, strconv.Itoa(int(k)), white, sm)
	}
	// the trend vector
	if tr := st.iasTrend; math.Abs(tr) >= 1 {
		y0, y1 := clamp(y(ias+tr)), int(cy)
		if y0 > y1 {
			y0, y1 = y1, y0
		}
		c.Fill(image.Rect(r.Max.X, y0, r.Max.X+3, y1), magenta)
	}
	drawVspeeds(c, st, y, ias)
	// the pointer
	fg, bg := color.Color(white), color.Color(black)
	switch {
	case ias > pr.VNE:
		bg = efis.ExceedRed
	case ias+st.iasTrend > pr.VNE:
		fg = yellow
	}
	box := [][2]float64{{0, cy - 13}, {34, cy - 13}, {34, cy - 19}, {46, cy - 19}, {46, cy - 5}, {52, cy}, {46, cy + 5},
		{46, cy + 19}, {34, cy + 19}, {34, cy + 13}, {0, cy + 13}}
	c.FillPoly(box, bg)
	efis.Outline(c, box, 1, white)
	ty := adiCY - gfx.LineH(lg)/2
	if ias < 30 {
		c.TextR(44, ty, "---", white, lg) // indication starts at 30 kt
		return
	}
	if tens := int(ias) / 10; tens > 0 {
		c.TextR(34, ty, strconv.Itoa(tens), fg, lg)
	}
	roll := c.Sub(image.Rect(34, adiCY-18, 46, adiCY+18))
	efis.RollDigits(roll, 40, ias, 1, 20, func(k int) string { return strconv.Itoa(((k % 10) + 10) % 10) }, fg, lg)
}

// vspeeds are the reference speeds the G5 marks (PG 2.1.1.1): the
// configured ones come from the aircraft profile.
var vspeeds = []struct {
	tag string
	of  func(efis.Profile) float64
}{
	{"R", func(p efis.Profile) float64 { return p.VR }},
	{"X", func(p efis.Profile) float64 { return p.VX }},
	{"Y", func(p efis.Profile) float64 { return p.VY }},
	{"G", func(p efis.Profile) float64 { return p.Glide }},
}

// drawVspeeds draws the Vspeed references: at their speeds right of the
// airspeed scale, or at its foot when the airspeed is not yet shown (PG
// 2.1.1.1).
func drawVspeeds(c *gfx.Canvas, st state, y func(float64) int, ias float64) {
	tag := func(x, yy int, s string) {
		b := image.Rect(x, yy-6, x+11, yy+6)
		c.Fill(b, black)
		c.TextC(x+6, textMid(b, tiny), s, cyan, tiny)
	}
	if ias < 30 {
		for i, v := range vspeeds {
			if v.of(st.profile) > 0 {
				b := image.Rect(2+i*12, spdTape.Max.Y-14, 13+i*12, spdTape.Max.Y-2)
				c.Fill(b, black)
				c.TextC(b.Min.X+6, textMid(b, tiny), v.tag, cyan, tiny)
			}
		}
		return
	}
	for _, v := range vspeeds {
		kt := v.of(st.profile)
		if kt <= 0 {
			continue
		}
		if yy := y(kt); yy > spdTape.Min.Y+6 && yy < spdTape.Max.Y-6 && math.Abs(float64(yy-adiCY)) > 20 {
			tag(spdTape.Max.X+4, yy, v.tag)
		}
	}
}

// drawAltTape draws the altimeter (PG 2.1.3): a moving tape with labels
// and major ticks every 100 ft and minor ticks every 20 ft, 400 ft in
// view, the cyan selected altitude bug (parked at the tape's end when off
// it, yellow while deviating), and the altitude in the black pointer with
// the last two digits rolling.
func drawAltTape(c *gfx.Canvas, st state) {
	r := altTape
	c.Fill(r, tapeBg)
	if !st.airOK {
		efis.FailX(c, image.Rect(r.Min.X, r.Min.Y, vsiTape.Max.X, r.Max.Y), "")
		return
	}
	alt := float64(st.air.AltIndFt)
	cy := float64(adiCY)
	y := func(v float64) int { return int(math.Round(cy - (v-alt)*pxFt)) }
	t := c.Sub(r)
	for k := math.Floor((alt-240)/20) * 20; k <= alt+240; k += 20 {
		yy := y(k)
		if math.Mod(k, 100) == 0 {
			t.ThickLine(r.Min.X, yy, r.Min.X+8, yy, 2, white)
			t.Text(r.Min.X+10, yy-gfx.LineH(sm)/2, strconv.Itoa(int(k)), white, sm)
		} else {
			t.HLine(r.Min.X, r.Min.X+4, yy, white)
		}
	}
	if st.apOK {
		col := color.Color(cyan)
		if st.altAlert == efis.AlertDeviate {
			col = yellow
		}
		by := float64(max(r.Min.Y+6, min(r.Max.Y-6, y(float64(st.ap.AltitudeTarget)))))
		x := float64(r.Min.X)
		c.FillPoly([][2]float64{{x, by - 7}, {x + 6, by - 7}, {x + 6, by + 7}, {x, by + 7}, {x, by + 3}, {x + 3, by}, {x, by - 3}}, col)
	}
	// the pointer: thousands large, hundreds smaller, the tens rolling
	// it ends at the VSI strip, which stays in view beside it
	const xr = vsiX0 - 1
	box := [][2]float64{{174, cy}, {180, cy - 6}, {180, cy - 13}, {xr - 21, cy - 13}, {xr - 21, cy - 19}, {xr, cy - 19},
		{xr, cy + 19}, {xr - 21, cy + 19}, {xr - 21, cy + 13}, {180, cy + 13}, {180, cy + 6}}
	c.FillPoly(box, black)
	efis.Outline(c, box, 1, white)
	a := int(math.Round(alt))
	neg := a < 0
	if neg {
		a = -a
	}
	var hs, ts string
	if a >= 100 {
		hs = strconv.Itoa(a / 100 % 10)
	}
	if a >= 1000 {
		ts = strconv.Itoa(a / 1000)
	}
	if neg {
		ts = "-" + ts
	}
	ty := adiCY - gfx.LineH(lg)/2
	c.TextR(xr-21, ty+gfx.Ascent(lg)-gfx.Ascent(md), hs, white, md)
	c.TextR(xr-22-gfx.TextW(hs, md), ty, ts, white, lg)
	roll := c.Sub(image.Rect(xr-20, adiCY-18, xr, adiCY+18))
	efis.RollDigits(roll, xr-10, math.Abs(alt), 20, 15, func(k int) string {
		v := ((k*20)%100 + 100) % 100
		s := strconv.Itoa(v)
		if v < 10 {
			s = "0" + s
		}
		return s
	}, white, md)
}

// drawVSI draws the vertical speed indicator (PG 2.1.6): a fixed tape at
// the right edge with minor ticks every 100 fpm, and a white arrow at the
// vertical speed. The cyan bug marks the selected vertical speed in VS
// mode.
func drawVSI(c *gfx.Canvas, st state) {
	r := vsiTape
	c.Fill(r, color.RGBA{0x00, 0x00, 0x00, 0xb0})
	if !st.airOK {
		return
	}
	cy := adiCY
	half := float64(r.Dy()/2 - 4)
	y := func(fpm float64) int { return cy - int(math.Round(math.Max(-1, math.Min(1, fpm/vsiFull))*half)) }
	for v := -2000; v <= 2000; v += 100 {
		l := 3
		if v%1000 == 0 {
			l = 7
		} else if v%500 == 0 {
			l = 5
		}
		c.HLine(r.Max.X-l, r.Max.X, y(float64(v)), white)
	}
	if ref, ok := vsRef(st); ok {
		by := float64(y(ref))
		x := float64(r.Max.X - 1)
		c.FillPoly([][2]float64{{x, by - 5}, {x - 5, by - 5}, {x - 5, by + 5}, {x, by + 5}}, cyan)
	}
	ay := float64(y(float64(st.air.VSFPM)))
	x := float64(r.Min.X)
	c.FillPoly([][2]float64{{x, ay}, {x + 6, ay - 5}, {x + 11, ay - 5}, {x + 11, ay + 5}, {x + 6, ay + 5}}, white)
	efis.Outline(c, [][2]float64{{x, ay}, {x + 6, ay - 5}, {x + 11, ay - 5}, {x + 11, ay + 5}, {x + 6, ay + 5}}, 1, black)
}

// vsRef is the selected vertical speed while the autopilot is in VS mode.
func vsRef(st state) (float64, bool) {
	if st.afcsOK {
		return float64(st.afcs.VSRefFPM), (st.afcs.AP || st.afcs.FD) && st.afcs.VertActive == "VS"
	}
	if st.apOK && st.ap.VsHold && (st.ap.Master || st.ap.FDActive) {
		return float64(st.ap.VerticalHoldLock), true
	}
	return 0, false
}

// drawSelAlt draws the selected altitude above the altimeter, in cyan by
// its bug symbol (PG 2.1.3), with the altitude alerting (PG 2.1.3.2): it
// flashes for 5 s passing within 1000 ft and within 200 ft, and turns
// yellow on black, flashing for 5 s, when the aircraft leaves the ±200 ft
// band after reaching it.
func drawSelAlt(c *gfx.Canvas, st state) {
	r := selAltBox
	c.Fill(r, black)
	c.Rect(r, grey)
	if !st.apOK {
		c.TextR(r.Max.X-4, textMid(r, md), "-----", cyan, md)
		return
	}
	col := color.Color(cyan)
	if st.altAlert == efis.AlertDeviate {
		col = yellow
	}
	// the bug symbol
	x, m := float64(r.Min.X+3), float64(r.Min.Y+r.Dy()/2)
	c.FillPoly([][2]float64{{x, m - 6}, {x + 6, m - 6}, {x + 6, m + 6}, {x, m + 6}, {x, m + 2}, {x + 3, m}, {x, m - 2}}, col)
	if st.altFlash && !efis.FlashOn(st.now) {
		return
	}
	c.TextR(r.Max.X-4, textMid(r, md), strconv.Itoa(int(st.ap.AltitudeTarget)), col, md)
}

// drawBaro draws the altimeter setting below the altimeter in cyan:
// inches of mercury, hectopascals or millibars (PG 2.1.3.1).
func drawBaro(c *gfx.Canvas, st state) {
	r := baroBox
	c.Fill(r, black)
	c.Rect(r, grey)
	if !st.airOK {
		c.TextR(r.Max.X-4, textMid(r, md), "-----", cyan, md)
		return
	}
	v, unit := strconv.FormatFloat(st.baroMB*0.0295300, 'f', 2, 64), "in"
	switch st.in.baro {
	case unitHPa:
		v, unit = strconv.Itoa(int(math.Round(st.baroMB))), "hPa"
	case unitMB:
		v, unit = strconv.Itoa(int(math.Round(st.baroMB))), "mb"
	}
	uw := gfx.TextW(unit, tiny)
	c.TextR(r.Max.X-3, textMid(r, tiny)+2, unit, cyan, tiny)
	c.TextR(r.Max.X-4-uw, textMid(r, md), v, cyan, md)
}

// drawPFDFields draws the ground speed under the airspeed tape (unless the
// installer hides the GPS data field, IM 5.3.1), and with a GAD 13 the
// true airspeed and the outside air temperature (PG 2.1, 4.2).
func drawPFDFields(c *gfx.Canvas, st state) {
	if st.in.gpsData {
		gs := "---"
		if st.gpsOK {
			gs = strconv.Itoa(int(math.Round(float64(st.gps.GSKt))))
		}
		field(c, gsBox, "GS", gs, "kt", magenta)
	}
	if !st.in.gad13 {
		return
	}
	tas, oat := "---", "---"
	if st.airOK {
		tas = strconv.Itoa(int(math.Round(st.tasKt)))
		oat = strconv.Itoa(int(math.Round(float64(st.air.OATC))))
	}
	field(c, tasBox, "TAS", tas, "kt", white)
	field(c, oatBox, "OAT", oat, "°C", white)
}

// drawTurnRate draws the turn rate indicator at the bottom of the page
// (PG 2.1.4): the rate of turn triangles left and right of the centre at
// standard rate (3°/s) and the magenta trend vector, which stops at them
// in a standard rate turn; and above it the slip/skid ball.
func drawTurnRate(c *gfx.Canvas, st state) {
	const std = 36.0 // px at 3°/s
	cx := float64(adiCX)
	bg := image.Rect(adiCX-56, slipY-7, adiCX+56, turnY+7)
	c.ShadeRound(bg, 4, tapeBg)
	c.HLine(adiCX-52, adiCX+52, turnY, white)
	for _, s := range []float64{-1, 1} {
		x := cx + s*std
		efis.Tri(c, x, float64(turnY)-1, x-4, float64(turnY)-7, x+4, float64(turnY)-7, white)
		efis.Tri(c, x, float64(turnY)+1, x-4, float64(turnY)+7, x+4, float64(turnY)+7, white)
	}
	c.VLine(adiCX, turnY-3, turnY+2, white)
	if st.attOK || st.trackOK() {
		w := math.Max(-52, math.Min(52, st.turnRate/3*std))
		if math.Abs(w) >= 1 {
			x0, x1 := cx, cx+w
			if x0 > x1 {
				x0, x1 = x1, x0
			}
			c.Fill(image.Rect(int(x0), turnY-2, int(x1), turnY+2), magenta)
		}
	}
	// the slip/skid ball between its two lines
	c.RoundRect(image.Rect(adiCX-24, slipY-6, adiCX+24, slipY+6), 6, 1, grey)
	c.VLine(adiCX-6, slipY-6, slipY+6, white)
	c.VLine(adiCX+6, slipY-6, slipY+6, white)
	if st.attOK {
		x := adiCX + int(math.Max(-1, math.Min(1, float64(st.att.TurnCoordinator)/6))*18)
		c.Disc(x, slipY, 5, white)
		c.Circle(x, slipY, 5, black)
	}
}

// pfdNav is what the PFD page's CDI shows: the CDI source the navigator
// selects, or NAV 1 with none (PG 2.3.1).
func pfdNav(st state) efis.Nav {
	if st.cdi.OK {
		return st.cdi
	}
	if !st.navOK {
		return efis.Nav{}
	}
	n := efis.Nav{OK: true, VLOC: true, Name: "VOR", Valid: st.nav.Valid, Crs: st.nav.Crs, Dev: st.nav.Dev,
		ToFrom: st.nav.ToFrom, GSOK: st.nav.GSOK, GSDev: st.nav.GSDev}
	if st.nav.LOC {
		n.Name = "LOC"
	}
	return n
}

// navLabel is a source's annunciation (PG Table 2-1): GPS, VOR or LOC,
// with the receiver's number when there are two.
func navLabel(n efis.Nav) string {
	switch {
	case !n.VLOC:
		if n.Name == "GPS1" {
			return "GPS"
		}
		return n.Name
	case n.Name == "LOC1", n.Name == "LOC":
		return "LOC"
	}
	return "VOR"
}

// drawPFDCDI draws the CDI above the slip/skid ball (PG 2.3.1): two dots
// each side, the deviation bar in the source's colour (magenta GPS, green
// VOR and LOC) with the TO/FROM triangle, and the source at its left. It
// is not displayed when the deviation is not valid.
func drawPFDCDI(c *gfx.Canvas, st state) {
	n := pfdNav(st)
	if !n.OK || !n.Valid {
		return
	}
	col := efis.NavColour(n)
	bg := image.Rect(adiCX-58, cdiY-7, adiCX+58, cdiY+7)
	c.ShadeRound(bg, 3, tapeBg)
	c.Text(bg.Min.X+2, cdiY-gfx.LineH(tiny)/2, navLabel(n), col, tiny)
	for _, d := range []int{-2, -1, 1, 2} {
		c.Circle(adiCX+d*16, cdiY, 2, white)
	}
	c.VLine(adiCX, cdiY-6, cdiY+6, white)
	x := float64(adiCX) + math.Max(-1, math.Min(1, n.Dev))*32
	y := float64(cdiY)
	c.FillPoly([][2]float64{{x - 3, y - 6}, {x + 3, y - 6}, {x + 3, y + 6}, {x - 3, y + 6}}, col)
	switch n.ToFrom {
	case labels.ToFromTo:
		efis.Tri(c, x+4, y-6, x+4, y+6, x+9, y, col)
	case labels.ToFromFrom:
		efis.Tri(c, x-4, y-6, x-4, y+6, x-9, y, col)
	}
}

// drawPFDVDI draws the vertical deviation left of the altimeter (PG
// 2.3.2 to 2.3.4): the glideslope as a green diamond on an ILS, "NO GS"
// without one; the GPS glidepath as a magenta diamond; the VNAV path as a
// magenta chevron.
func drawPFDVDI(c *gfx.Canvas, st state) {
	n := pfdNav(st)
	drawVDI(c, n, vdiX, adiCY, 42)
}

// drawVDI draws a vertical deviation scale centred at x, cy, h pixels per
// full scale each way.
func drawVDI(c *gfx.Canvas, n efis.Nav, x, cy, h int) {
	loc := n.VLOC && (n.Name == "LOC1" || n.Name == "LOC")
	if !n.OK || (!loc && !n.GSOK) {
		return
	}
	r := image.Rect(x-6, cy-h-6, x+6, cy+h+6)
	c.ShadeRound(r, 3, tapeBg)
	src, col := "G", color.Color(green)
	if !n.VLOC {
		src, col = "G", magenta
		if n.VNAVOK {
			src = "V"
		}
	}
	c.TextC(x, r.Min.Y-gfx.LineH(tiny)-1, src, col, tiny)
	if loc && !n.GSOK {
		c.TextC(x, cy-gfx.LineH(tiny)-1, "NO", yellow, tiny)
		c.TextC(x, cy+1, "GS", yellow, tiny)
		return
	}
	for _, d := range []int{-2, -1, 1, 2} {
		c.Circle(x, cy+d*h/2, 2, white)
	}
	c.HLine(x-5, x+5, cy, white)
	yy := float64(cy) - math.Max(-1, math.Min(1, n.GSDev))*float64(h)
	xf := float64(x)
	if n.VNAVOK {
		c.FillPoly([][2]float64{{xf - 5, yy - 5}, {xf + 5, yy}, {xf - 5, yy + 5}, {xf - 2, yy}}, col)
		return
	}
	c.FillPoly([][2]float64{{xf, yy - 6}, {xf + 5, yy}, {xf, yy + 6}, {xf - 5, yy}}, col)
}

// drawGPSS draws the GPSS annunciation with GPSS selected (PG 4.1.1):
// green, or amber with no GPS steering to give, beside a crossed-out
// heading bug: the autopilot is not following the bug.
func drawGPSS(c *gfx.Canvas, st state, at image.Point) {
	if !st.in.gpss || !st.gpssOn {
		return
	}
	col := color.Color(green)
	if !st.gpssValid() {
		col = amber
	}
	w := gfx.TextW("GPSS", sm)
	b := image.Rect(at.X-w/2-16, at.Y, at.X+w/2+4, at.Y+15)
	c.FillRound(b, 2, black)
	c.Text(b.Min.X+16, textMid(b, sm), "GPSS", col, sm)
	x, y := float64(b.Min.X+8), float64(b.Max.Y-3)
	drawTapeBug(c, x, y, cyan, true)
	c.Line(int(x)-6, int(y)-8, int(x)+6, int(y)+1, red)
}
