package gi275

import (
	"fmt"
	"github.com/irai/fshub/gns/geo"
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// Shared colours and type (panels/garmin/efis).
var (
	white, black, grey = efis.White, efis.Black, efis.Grey
	cyan, magenta      = efis.Cyan, efis.Magenta
	green, yellow, red = efis.Green, efis.Yellow, efis.Red
	tapeBg             = efis.TapeBg
)

const (
	small = efis.Small
	body  = efis.Body
	mid   = efis.Mid
	big   = efis.Big
)

// cx is the screen's centre across.
const cx = W / 2

// layout is where everything sits for an installation. The screen is
// round, and the instrument is laid out on it as the pilot's guide's
// figures show (GI 275 PG section 2): the attitude fills the screen with
// the aircraft symbol at its centre and the roll scale under the top of
// the rim; the airspeed and altitude scales follow the rim at the left
// and right, each readout pointing out at its scale; the fields sit above
// and below the scales, with the CDI between the lower two. Under them
// the autopilot's mode bar crosses the screen and, in the 4-1
// configuration, the compass card is at the foot.
type layout struct {
	adi      efis.ADI
	cy       int
	ladder   image.Rectangle // the pitch scale's clip
	spd, alt image.Rectangle // the tapes, which the rim clips
	vs       image.Rectangle // the vertical speed, under the altitude readout
	baro     image.Rectangle
	overlay  image.Rectangle // the altitude in the other unit, above the readout
	gsl      image.Rectangle // the GSL label, at the top of the altimeter
	cdiY     int             // the CDI's centre line
	vdiX     int             // the VDI's centre line
	misc     image.Rectangle // the misc field (PG 2-15)
	msg      image.Rectangle // the Message Alert Indicator (PG 1-3)
	apBar    image.Rectangle // the autopilot's mode annunciations
	hdgBox   image.Rectangle // the heading readout
	cardC    image.Point     // the compass card's centre
	cardR    float64
	// the Selected Altitude field above the altimeter, the airspeed
	// reference above the airspeed indicator, the Heading Datafield below
	// the airspeed indicator (4-1 only)
	selAlt, spdRef, hdgField image.Rectangle
}

func layoutFor(in install) layout {
	const cy = cx // the aircraft symbol is the screen's centre
	l := layout{cy: cy,
		adi:     efis.ADI{CX: cx, CY: cy, PxPerDeg: 9, RollR: 204, K: 0.88, Font: body},
		ladder:  image.Rect(110, cy-150, 370, cy+60), // between the tapes, above the CDI
		spd:     image.Rect(0, cy-136, 94, cy+66),
		alt:     image.Rect(W-94, cy-136, W, cy+66),
		vs:      image.Rect(386, cy+24, 438, cy+46),
		overlay: image.Rect(386, cy-46, 438, cy-24),
		gsl:     image.Rect(W-90, cy-130, W-42, cy-110),
		baro:    image.Rect(370, cy+68, W, cy+94),
		cdiY:    cy + 81,
		vdiX:    358,
		apBar:   image.Rect(40, cy+100, W-40, cy+121),
		// at the rim beside the heading card, so they take no row of their own
		misc: image.Rect(0, cy+125, 150, cy+147),
		msg:  image.Rect(W-112, cy+125, W, cy+147),
		// the buttons run out to the rim, which cuts their outer ends
		spdRef:   image.Rect(0, cy-164, 132, cy-140),
		selAlt:   image.Rect(338, cy-164, W, cy-140),
		hdgField: image.Rect(0, cy+68, 110, cy+94),
	}
	if in.heading {
		// the card's rim crosses under the fields; the readout sits on it
		l.cardR = 190
		l.cardC = image.Pt(cx, cy+131+int(l.cardR))
		l.hdgBox = image.Rect(cx-36, cy+145, cx+36, cy+173)
	}
	return l
}

// tapeSpan is the height in pixels that the tapes' ranges cover
// (tapeRanges). The tapes run a little further, up to the fields.
const tapeSpan = 236

// rimX is the x of the screen's edge at height y: side -1 for the left
// edge, +1 for the right.
func rimX(y, side float64) float64 {
	dy := y - cx
	return cx + side*math.Sqrt(math.Max(0, R*R-dy*dy))
}

// rimBand fills a band that follows the screen's edge from y0 to y1,
// between off0 and off1 pixels in from the edge.
func rimBand(c *gfx.Canvas, side float64, y0, y1 int, off0, off1 float64, col color.Color) {
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	var out, in [][2]float64
	for y := y0; ; y = min(y+3, y1) {
		e := rimX(float64(y), side)
		out = append(out, [2]float64{e - side*off0, float64(y)})
		in = append(in, [2]float64{e - side*off1, float64(y)})
		if y == y1 {
			break
		}
	}
	for i := len(in) - 1; i >= 0; i-- {
		out = append(out, in[i])
	}
	c.FillPoly(out, col)
}

// rimNotch draws a bug on the scale at the rim: a notched block, open
// towards the readout that points at the scale.
func rimNotch(c *gfx.Canvas, side float64, y int, col color.Color) {
	e, yy := rimX(float64(y), side), float64(y)
	c.FillPoly([][2]float64{{e, yy - 7}, {e - side*10, yy - 7}, {e - side*4, yy}, {e - side*10, yy + 7}, {e, yy + 7}}, col)
}

// tapeRanges are the airspeed and altitude spans the tapes show, which
// the VSI range sets (PG 2-14): ±2000 fpm 60 kt and 500 ft, ±3000 70 kt
// and 600 ft, ±4000 80 kt and 700 ft.
func tapeRanges(vsi float64) (kt, ft float64) {
	switch vsi {
	case 3000:
		return 70, 600
	case 4000:
		return 80, 700
	}
	return 60, 500
}

// render draws a whole screen from a snapshot: the page shown, its touch
// buttons, an alert, the page bar and the menu. Tests call it directly.
func render(c *gfx.Canvas, st state) {
	switch st.shown() {
	case pageHSI:
		drawHSIPage(c, st)
	case pageCDI:
		drawCDIPage(c, st)
	case pageHSIMap:
		drawHSIMapPage(c, st)
	case pageMap:
		drawMapPage(c, st)
	case pageTraffic:
		drawTrafficPage(c, st)
	case pageTerrain:
		drawTerrainPage(c, st)
	case pageData:
		drawDataPage(c, st)
	case pageEIS:
		drawEISPage(c, st)
	case pageFuel:
		drawFuelPage(c, st)
	default:
		drawADIPage(c, st)
	}
	unusual := st.shown() == pageADI && st.unusual()
	if !unusual {
		drawButtons(c, st)
		drawAlert(c, st)
		drawPageBar(c, st)
		drawPageEnd(c, st)
	}
	switch {
	case unusual || st.menu.page == "":
	case st.menu.kp.on:
		drawKeypad(c, st) // over the page, in place of the menu
	default:
		drawMenu(c, st)
	}
	if st.backlight < 0 {
		// a darker display: the browser and the Pi have no backlight to turn
		// down (PG 1-6)
		c.Shade(c.Bounds(), color.RGBA{0, 0, 0, uint8(-st.backlight * 0x24)})
	}
	maskRound(c)
}

// drawADIPage draws the 'ADI' page: attitude, airspeed, altitude and
// vertical speed, the CDI and VDI, the misc field, the messages and, in
// the 4-1 configuration, the heading card.
func drawADIPage(c *gfx.Canvas, st state) {
	l := layoutFor(st.in)
	unusual := st.unusual()
	if st.attOK {
		drawAttitude(c, st, l)
	} else {
		c.Fill(c.Bounds(), efis.DarkGrey)
		efis.FailX(c, image.Rect(150, l.cy-100, 330, l.cy+100), "ATTITUDE FAIL")
	}
	drawSpeed(c, st, l)
	drawAltitude(c, st, l, unusual)
	drawVS(c, st, l)
	drawAPBar(c, st, l)
	if !unusual {
		if st.crsDevs {
			drawCDI(c, st, l)
			drawVDI(c, st, l)
		}
		drawMisc(c, st, l)
		drawMsg(c, st, l)
		if st.apOK {
			// the Selected Altitude above the altimeter (PG p. 43)
			drawSelAlt(c, st, l)
		}
		if st.in.heading {
			drawHeading(c, st, l)
			v, _ := hdgValue(st)
			drawField(c, l.hdgField, v, cyan, st.knobFn() == knobHdg)
		}
	}
}

// altText is the selected altitude in the altimeter's unit.
func altText(st state) string {
	if st.metres {
		return strconv.Itoa(int(math.Round(float64(st.ap.AltitudeTarget)*metres.k))) + "M"
	}
	return strconv.Itoa(int(st.ap.AltitudeTarget)) + "FT"
}

// Button colours: a raised key, lit from above.
var (
	btnTop  = color.RGBA{0x5c, 0x64, 0x6e, 0xff}
	btnFoot = color.RGBA{0x0c, 0x0e, 0x12, 0xff}
	btnEdge = color.RGBA{0x9a, 0xa4, 0xae, 0xff}
)

// drawButton draws the body of one of the ADI's buttons (airspeed,
// altitude, HDG, BARO): it sits flush against the rim, which cuts its
// outer end, and is rounded and shaded from light at the top to dark at
// the foot so it reads as a key to touch, as the guide's figures show.
// It has a cyan rim while it has the Small knob. A flat colour (the
// altitude alerts) replaces the shading. It returns the centre of the
// part of the button on the screen, for its text.
func drawButton(c *gfx.Canvas, r image.Rectangle, sel bool, flat color.Color) int {
	const rad = 8
	if flat != nil {
		c.FillRound(r, rad, flat)
	} else {
		c.FillRoundGrad(r, rad, btnTop, btnFoot)
		// the highlight under the top edge
		c.HLine(r.Min.X+rad, r.Max.X-rad, r.Min.Y+2, btnEdge)
	}
	if sel {
		c.RoundRect(r, rad, 2, cyan)
	} else {
		c.RoundRect(r, rad, 1, btnEdge)
	}
	// the rim's x at the button's corner nearest the screen's centre line
	y := float64(r.Min.Y)
	if r.Max.Y > cx && r.Min.Y > cx {
		y = float64(r.Max.Y)
	}
	x0, x1 := max(r.Min.X, int(rimX(y, -1))), min(r.Max.X, int(rimX(y, 1)))
	return (x0 + x1) / 2
}

// drawField draws a button with its value.
func drawField(c *gfx.Canvas, r image.Rectangle, v string, col color.Color, sel bool) {
	x := drawButton(c, r, sel, nil)
	c.TextC(x, r.Min.Y+(r.Dy()-gfx.LineH(body))/2, v, col, body)
}

// maskRound blacks out everything outside the round screen.
func maskRound(c *gfx.Canvas) {
	img, s := c.Img, float64(c.S)
	b := img.Bounds()
	r := float64(R) * s
	ctr := float64(cx) * s
	for y := b.Min.Y; y < b.Max.Y; y++ {
		dy := float64(y) + 0.5 - ctr
		if dy*dy >= r*r {
			for x := b.Min.X; x < b.Max.X; x++ {
				img.SetRGBA(x, y, black)
			}
			continue
		}
		half := math.Sqrt(r*r - dy*dy)
		for x := b.Min.X; x < b.Max.X; x++ {
			if dx := float64(x) + 0.5 - ctr; dx < -half || dx > half {
				img.SetRGBA(x, y, black)
			}
		}
	}
}

// drawAttitude draws the attitude indicator (PG 2-9, 2-10): blue sky and
// brown ground with a white horizon line, the pitch scale, the roll scale
// and pointer with the slip/skid indicator, the aircraft symbol, and the
// extreme pitch warnings (PG 2-20).
func drawAttitude(c *gfx.Canvas, st state, l layout) {
	a := l.adi
	pitch, roll := float64(st.att.Pitch), float64(st.att.Roll)
	a.SkyGround(c, pitch, roll)
	a.Horizon(c, pitch, roll)
	lad := c.Sub(l.ladder)
	drawLadder(lad, a, pitch, roll, st.in.fov)
	drawExtremePitch(lad, st, a)
	// with the horizon off the screen a bar of sky or ground stays at the
	// edge, so the way to the horizon is never lost (PG 2-20)
	if hy := a.CY + pitch*a.PxPerDeg; hy > H+40 {
		c.Fill(image.Rect(0, H-24, W, H), efis.Ground)
	} else if hy < -40 {
		c.Fill(image.Rect(0, 0, W, 64), efis.Sky)
	}
	a.RollScale(c, roll, st.in.skyPointer, st.in.rollArc)
	drawStandardRate(c, st, a)
	a.RollPointer(c, roll, float64(st.att.TurnCoordinator), st.in.skyPointer, white)
	drawFD(c.Sub(l.ladder), st, a)
	col := color.Color(efis.Symbol)
	if st.in.symbolCol == "white" {
		col = white
	}
	if st.standard {
		a.Standard(c, col)
	} else {
		a.Chevron(c, col)
	}
}

// flightDirector is the flight director's commanded pitch and bank:
// fshub's own autopilot's (garmin.gfc600) when there is one, else the
// simulator's. ok is false with the flight director off.
func (st state) flightDirector() (pitch, bank float64, ok bool) {
	switch {
	case st.afcsOK:
		return float64(st.afcs.FDPitch), float64(st.afcs.FDBank), st.afcs.FD
	case st.apOK && st.ap.FDActive:
		return float64(st.ap.FDPitch), float64(st.ap.FDBank), true
	}
	return 0, 0, false
}

// drawFD draws the flight director's command bars: a magenta chevron as
// long as the aircraft symbol's, at the commanded pitch and bank relative
// to the aircraft. Its underside is the shape of the symbol's top, so the
// symbol flown into it fits neatly inside with a hairline between them
// and neither covers the other. The bars are absent with the flight
// director off.
func drawFD(c *gfx.Canvas, st state, a efis.ADI) {
	fdPitch, fdBank, ok := st.flightDirector()
	if !ok {
		return
	}
	dp := math.Max(-15, math.Min(15, fdPitch-float64(st.att.Pitch)))
	db := fdBank - float64(st.att.Roll)
	sin, cos := math.Sincos(-db * math.Pi / 180)
	ox, oy := a.CX, a.CY-dp*a.PxPerDeg
	rot := func(x, y float64) [2]float64 { return [2]float64{ox + x*cos - y*sin, oy + x*sin + y*cos} }
	for _, s := range []float64{-1, 1} {
		// the symbol's wing runs from the centre to 68 across and 26 down,
		// times K (efis.ADI.Chevron): the bar lies along it, just above
		w, h := a.K*68, a.K*26
		bar := [][2]float64{rot(0, -2), rot(s*w, h-2), rot(s*w, h-13), rot(0, -11)}
		c.FillPoly(bar, magenta)
		efis.Outline(c, bar, 1, black)
	}
}

// drawExtremePitch draws red chevrons pointing towards the horizon from
// the installation's extreme pitch angles, every 10° (PG 2-20).
func drawExtremePitch(c *gfx.Canvas, st state, a efis.ADI) {
	pitch, roll := float64(st.att.Pitch), float64(st.att.Roll)
	chev := func(d, s float64) { // s: -1 points down, +1 up
		if math.Abs(d-pitch) > 24 {
			return
		}
		tx, ty := a.Point(pitch, roll, 0, d+s*4)
		lx, ly := a.Point(pitch, roll, -38, d-s*5)
		rx, ry := a.Point(pitch, roll, 38, d-s*5)
		c.ThickLine(int(lx), int(ly), int(tx), int(ty), 5, red)
		c.ThickLine(int(rx), int(ry), int(tx), int(ty), 5, red)
	}
	for d := st.in.upPitch; d <= 80; d += 10 {
		chev(d, -1)
	}
	for d := st.in.downPitch; d <= 80; d += 10 {
		chev(-d, 1)
	}
}

// drawLadder draws the pitch scale as the guide's figures show it: a long
// line every 10° with its label at each end, a shorter one at the 5°
// between and, up to fine degrees from the horizon, a short one every
// 2.5° (PG 2-9).
func drawLadder(c *gfx.Canvas, a efis.ADI, pitch, roll, fine float64) {
	for i := -36; i <= 36; i++ {
		d := float64(i) * 2.5
		if i == 0 || math.Abs(d-pitch) > 26 || (i%2 != 0 && math.Abs(d) > fine) {
			continue
		}
		half := 14.0
		switch {
		case i%4 == 0:
			half = 54
		case i%2 == 0:
			half = 30
		}
		x0, y0 := a.Point(pitch, roll, -half, d)
		x1, y1 := a.Point(pitch, roll, half, d)
		c.ThickLine(int(x0), int(y0), int(x1), int(y1), 2, white)
		if i%4 == 0 {
			s := strconv.Itoa(int(math.Abs(d)))
			for _, u := range []float64{-half - 18, half + 18} {
				lx, ly := a.Point(pitch, roll, u, d)
				c.TextC(int(lx), int(ly)-gfx.LineH(body)/2, s, white, body)
			}
		}
	}
}

// drawSpeed draws the airspeed indicator (PG 2-10 to 2-12): the moving
// scale along the left of the rim, with its speed range strip on the rim,
// ticks every 5 kt and labels every 10 kt, and the rolling readout in the
// black pointer, which points out at the scale and is red above VNE.
func drawSpeed(c *gfx.Canvas, st state, l layout) {
	r := l.spd
	c.ShadeRound(r, 8, tapeBg)
	if !st.airOK {
		efis.FailX(c, r, "ADC FAIL")
		return
	}
	ias := math.Max(0, float64(st.air.IAS))
	rngKt, _ := tapeRanges(st.in.vsiRange)
	pr := st.profile
	cy := float64(l.cy)
	kp := tapeSpan / rngKt
	y := func(kt float64) int { return int(math.Round(cy - (kt-ias)*kp)) }
	clamp := func(v int) int { return max(r.Min.Y, min(r.Max.Y, v)) }
	strip := func(from, to, off0, off1 float64, col color.Color) {
		if y0, y1 := clamp(y(to)), clamp(y(from)); y0 < y1 {
			rimBand(c, -1, y0, y1, off0, off1, col)
		}
	}
	strip(pr.VSO, pr.VFE, 0, 4, white)
	strip(pr.VS1, pr.VNO, 4, 8, green)
	strip(pr.VNO, pr.VNE, 0, 8, yellow)
	for k := pr.VNE; k < ias+rngKt; k += 10 {
		strip(k, k+5, 0, 8, red)
		strip(k+5, k+10, 0, 8, white)
	}
	t := c.Sub(r)
	for k := math.Max(20, math.Floor((ias-rngKt*0.6)/5)*5); k <= ias+rngKt*0.6; k += 5 {
		yy := y(k)
		e := int(math.Round(rimX(float64(yy), -1)))
		if int(k)%10 == 0 {
			t.ThickLine(e+8, yy, e+20, yy, 2, white)
			t.Text(e+24, yy-gfx.LineH(body)/2, strconv.Itoa(int(k)), white, body)
		} else if st.in.minorTicks {
			t.ThickLine(e+8, yy, e+14, yy, 2, white)
		}
	}
	// the trend vector beside the speed range strip, and the Vspeed bugs
	// (PG pp. 41, 42)
	if st.attOK {
		trendBar(c, -1, l.cy, clamp(y(ias+st.iasTrend)), 8, 12)
	}
	drawVspeedBugs(c, st, r, y)
	// the airspeed reference: the button above the indicator with the
	// autopilot's selected speed, and a cyan bug at it while the autopilot
	// holds an airspeed, parked at the tape's end when off it (PG p. 244)
	if st.apOK && !st.unusual() {
		v := "---KT"
		if st.selIAS > 0 {
			v = efis.Itoa(st.selIAS, 1) + "KT"
		}
		drawField(c, l.spdRef, v, cyan, st.knobFn() == knobIAS)
	}
	if st.selIAS > 0 && st.speedMode() {
		rimNotch(c, -1, max(r.Min.Y+8, min(r.Max.Y-8, y(st.selIAS))), cyan)
	}
	// the pointer: white text on black, white on red above VNE (PG 2-12),
	// yellow text while the trend vector crosses VNE (PG p. 41). Its point
	// is at the rim, on the scale; the last digit rolls in the taller end.
	fg := iasColour(st, ias)
	bg := color.Color(black)
	if ias > pr.VNE {
		bg = efis.ExceedRed
	}
	const tip, x0, drum, x1 = 3.0, 24.0, 78.0, 104.0
	box := [][2]float64{{tip, cy}, {x0, cy - 22}, {drum, cy - 22}, {drum, cy - 34}, {x1, cy - 34},
		{x1, cy + 34}, {drum, cy + 34}, {drum, cy + 22}, {x0, cy + 22}}
	c.FillPoly(box, bg)
	efis.Outline(c, box, 2, white)
	ty := l.cy - gfx.LineH(big)/2
	if ias < st.in.alive { // dashed below the come alive speed (PG 2-11)
		c.TextR(int(x1)-4, ty, "---", white, big)
		return
	}
	if tens := int(ias) / 10; tens > 0 {
		c.TextR(int(drum)-1, ty, strconv.Itoa(tens), fg, big)
	}
	roll := c.Sub(image.Rect(int(drum), l.cy-32, int(x1)-1, l.cy+32))
	efis.RollDigits(roll, int(drum+x1)/2, ias, 1, 30, func(k int) string { return strconv.Itoa(((k % 10) + 10) % 10) }, fg, big)
}

// altUnit is the altitude tape's unit: feet, or metres (PG 1-5).
type altUnit struct {
	k           float64 // per foot
	minor, step float64 // tick spacing and labelled ticks
	roll        float64 // the readout's rolling step
	suffix      string  // in the overlay
}

var (
	feet   = altUnit{k: 1, minor: 50, step: 100, roll: 20, suffix: "FT"}
	metres = altUnit{k: 0.3048, minor: 10, step: 50, roll: 10, suffix: "M"}
)

// altLabel writes a label of the altitude scale, its right end at x: in
// feet the thousands with the hundreds digit small beside them, as the
// guide's figures show ("5" and a small "7" for 5700 ft).
func altLabel(c *gfx.Canvas, x, y int, v float64, u altUnit) {
	n := int(math.Round(v))
	top := y - gfx.LineH(body)/2
	if u.k != 1 || n < 0 {
		c.TextR(x, top, strconv.Itoa(n), white, body)
		return
	}
	h := strconv.Itoa(n / 100 % 10)
	c.TextR(x, top+gfx.Ascent(body)-gfx.Ascent(small), h, white, small)
	if n >= 1000 {
		c.TextR(x-gfx.TextW(h, small)-1, top, strconv.Itoa(n/1000), white, body)
	}
}

// drawAltitude draws the altimeter (PG 2-12, 2-13): the moving scale along
// the right of the rim, with labels every 100 ft and ticks every 50 ft,
// the rolling readout in the pointer, which points out at the scale, the
// altitude overlay in the other unit above it and the barometric setting
// below. With the ADC failed it shows GSL altitude from the GPS when the
// installation allows (PG 2-19).
func drawAltitude(c *gfx.Canvas, st state, l layout, unusual bool) {
	r := l.alt
	c.ShadeRound(r, 8, tapeBg)
	var altFt float64
	switch {
	case st.airOK:
		altFt = float64(st.air.AltIndFt)
	case st.gsl():
		altFt = float64(st.gps.AltFt)
	default:
		efis.FailX(c, r, "ADC FAIL")
		return
	}
	u, o := feet, metres
	if st.metres {
		u, o = metres, feet
	}
	alt := altFt * u.k
	_, rngFt := tapeRanges(st.in.vsiRange)
	rng := rngFt * u.k
	cy := float64(l.cy)
	px := tapeSpan / rng
	y := func(v float64) int { return int(math.Round(cy - (v-alt)*px)) }
	clamp := func(v int) int { return max(r.Min.Y, min(r.Max.Y, v)) }
	t := c.Sub(r)
	for k := math.Floor((alt-rng*0.6)/u.minor) * u.minor; k <= alt+rng*0.6; k += u.minor {
		yy := y(k)
		e := int(math.Round(rimX(float64(yy), 1)))
		if math.Mod(k, u.step) == 0 {
			t.ThickLine(e-13, yy, e, yy, 2, white)
			altLabel(t, e-17, yy, k, u)
		} else if st.in.minorTicks {
			t.ThickLine(e-7, yy, e, yy, 2, white)
		}
	}
	// the altitude trend vector on the rim (PG p. 45)
	if st.airOK {
		trendBar(c, 1, l.cy, clamp(y((altFt+st.altTrend)*u.k)), 0, 4)
	}
	drawMinimums(c, st, r, altFt, y)
	// the selected altitude bug: a cyan notch on the scale, parked at the
	// end when off it; yellow while deviating (PG p. 60)
	if st.apOK {
		bug := color.Color(cyan)
		if st.altAlert == efis.AlertDeviate {
			bug = yellow
		}
		rimNotch(c, 1, max(r.Min.Y+8, min(r.Max.Y-8, y(float64(st.ap.AltitudeTarget)*u.k))), bug)
	}
	// the readout: the thousands large, the hundreds smaller, and the last
	// two digits rolling in the taller end, whose point is on the scale
	const x0, drum, x1, tip = 386.0, 438.0, 466.0, 477.0
	box := [][2]float64{{x0, cy - 22}, {drum, cy - 22}, {drum, cy - 34}, {x1, cy - 34}, {x1, cy - 9}, {tip, cy},
		{x1, cy + 9}, {x1, cy + 34}, {drum, cy + 34}, {drum, cy + 22}, {x0, cy + 22}}
	c.FillPoly(box, black)
	efis.Outline(c, box, 2, white)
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
	ty := l.cy - gfx.LineH(big)/2
	xh := int(drum) - 2
	c.TextR(xh, ty+gfx.Ascent(big)-gfx.Ascent(mid)-3, hs, white, mid)
	c.TextR(xh-gfx.TextW(hs, mid)-1, ty, ts, white, big)
	roll := c.Sub(image.Rect(int(drum)+1, l.cy-32, int(x1)-1, l.cy+32))
	step := int(u.roll)
	efis.RollDigits(roll, int(drum+x1)/2, math.Abs(alt), u.roll, 19, func(k int) string { return fmt.Sprintf("%02d", ((k*step)%100+100)%100) }, white, body)

	if st.gsl() {
		// GSL altitude: an amber label, the baro setting disabled (PG 2-19)
		g := l.gsl
		c.Fill(g, black)
		c.TextC(g.Min.X+g.Dx()/2, g.Min.Y+2, "GSL", yellow, body)
	}
	if unusual {
		return // the baro setting and metric altitude declutter (PG 2-20)
	}
	if st.overlay {
		ov := l.overlay
		c.Fill(ov, black)
		c.TextR(ov.Max.X-3, ov.Min.Y+(ov.Dy()-gfx.LineH(small))/2,
			strconv.Itoa(int(math.Round(altFt*o.k)))+o.suffix, white, small)
	}
	drawBaro(c, st, l)
}

// drawBaro draws the altimeter setting below the altimeter, cyan, in inHg
// or hPa; STD at the standard setting once STD BARO is selected (PG
// 2-13): "STD BARO" does not fit the field.
func drawBaro(c *gfx.Canvas, st state, l layout) {
	b := l.baro
	mid := drawButton(c, b, st.knobFn() == knobBaro && !st.gsl(), nil)
	ty := b.Min.Y + (b.Dy()-gfx.LineH(body))/2
	switch {
	case st.gsl():
		c.TextC(mid, ty, "-----", grey, body)
	case st.std && isStd(st.baroMB):
		c.TextC(mid, ty, "STD", cyan, body)
	case st.hPa:
		c.TextC(mid, ty, strconv.Itoa(int(math.Round(st.baroMB)))+" HPA", cyan, body)
	default:
		c.TextC(mid, ty, fmt.Sprintf("%.2f IN", st.baroMB*0.0295300), cyan, body)
	}
}

// isStd reports whether a setting is the standard 1013.25 hPa (29.92 in),
// as the simulators report it, in whole hectopascals.
func isStd(mb float64) bool { return math.Abs(mb-1013.25) < 0.6 }

// drawVS draws the vertical speed under the altitude readout, as the
// guide's altimeter figure shows it: an arrow up or down and the rate in
// thousands of feet per minute to a tenth, or in metres per second. It is
// absent in level flight.
func drawVS(c *gfx.Canvas, st state, l layout) {
	if !st.airOK {
		return // the ADC's vertical speed (PG 1-4)
	}
	v := float64(st.air.VSFPM) / 1000
	if st.metres {
		v = float64(st.air.VSFPM) * 0.00508
	}
	v = math.Round(v*10) / 10
	if v == 0 {
		return
	}
	r := l.vs
	c.FillRound(r, 4, black)
	c.RoundRect(r, 4, 1, white)
	c.TextR(r.Max.X-5, r.Min.Y+(r.Dy()-gfx.LineH(body))/2, strconv.FormatFloat(math.Abs(v), 'f', 1, 64), white, body)
	// the arrow: its head at the top when climbing
	x, m, s := float64(r.Min.X+12), float64(r.Min.Y+r.Dy()/2), 1.0
	if v < 0 {
		s = -1
	}
	efis.Tri(c, x, m-s*8, x-6, m-s*1, x+6, m-s*1, white)
	c.FillPoly([][2]float64{{x - 2, m - s*1}, {x + 2, m - s*1}, {x + 2, m + s*8}, {x - 2, m + s*8}}, white)
}

// adiCourse is what the ADI's CDI shows: its source's name, colour,
// course and deviation. The source is the unit's CDI source, the one the
// HSI and CDI pages show: a pilot sets it on any page and it stays on all
// of them. VOR1/LOC1 is the NAV receiver, in green; a GPS is that
// navigator's NAV_SOLUTION, in magenta (PG 2-16). With no source selected
// it shows the NAV receiver.
func (st state) adiCourse() (name string, col color.Color, crs float64, crsOK, valid bool, dev float64, toFrom uint8) {
	if g := st.cdi; st.adiGPS() {
		return g.Name, magenta, g.Crs, g.Valid, g.Valid, g.Dev, g.ToFrom
	}
	name = "VOR1"
	dev = st.nav.Dev
	if st.nav.LOC {
		name = "ILS"
		if st.backCrs {
			name, dev = "BC", -dev
		}
	}
	return name, green, st.nav.Crs, st.navOK, st.nav.Valid, dev, st.nav.ToFrom
}

// adiGPS reports whether the unit's CDI source is a GPS.
func (st state) adiGPS() bool { return st.cdi.OK && !st.cdi.VLOC }

// drawCDI draws the course deviation of the ADI's CDI source across the
// foot of the attitude display (PG 2-16, 2-17): two dots each side, the
// source and, with CRS Select on, the selected course. A localizer shows
// "ILS", or "BC" on the back course, whose deviation is reversed.
func drawCDI(c *gfx.Canvas, st state, l layout) {
	y := l.cdiY
	name, col, crs, crsOK, valid, dev, toFrom := st.adiCourse()
	bg := image.Rect(cx-80, y-11, cx+80, y+11)
	c.ShadeRound(bg, 5, tapeBg)
	for _, d := range []int{-2, -1, 1, 2} {
		c.Ring(cx+d*32, y, 4, 2, white)
	}
	c.ThickLine(cx, y-9, cx, y+9, 2, white)
	c.TextR(bg.Min.X-4, y-gfx.LineH(body)/2, name, col, body)
	if st.crsSelect && crsOK {
		c.Text(bg.Max.X+4, y-gfx.LineH(body)/2, efis.Deg3(crs), col, body)
	}
	if !valid {
		return // no deviation: the bar is removed
	}
	dx := math.Max(-1, math.Min(1, dev)) * 64
	x := float64(cx) + dx
	c.FillPoly([][2]float64{{x - 4, float64(y) - 9}, {x + 4, float64(y) - 9}, {x + 4, float64(y) + 9}, {x - 4, float64(y) + 9}}, col)
	// to/from: a small triangle at the bar's top
	switch toFrom {
	case labels.ToFromTo:
		efis.Tri(c, x-6, float64(y)-10, x+6, float64(y)-10, x, float64(y)-17, col)
	case labels.ToFromFrom:
		efis.Tri(c, x-6, float64(y)+10, x+6, float64(y)+10, x, float64(y)+17, col)
	}
}

// drawVDI draws the glideslope left of the altimeter on a localizer, in
// green; "NO GS" without a valid glideslope (PG 2-17). It is not shown on
// the back course. On a GPS source it is the navigator's glidepath or
// VNAV path in magenta, shown only while the navigator gives one.
func drawVDI(c *gfx.Canvas, st state, l layout) {
	x, cy := l.vdiX, l.cy
	r := image.Rect(x-8, cy-66, x+8, cy+66)
	gsOK, gsDev, col := st.nav.GSOK, st.nav.GSDev, color.Color(green)
	switch {
	case st.adiGPS():
		if !st.cdi.GSOK {
			return
		}
		gsOK, gsDev, col = true, st.cdi.GSDev, magenta
	case !st.nav.LOC || st.backCrs:
		return
	}
	c.ShadeRound(r, 5, tapeBg)
	if !gsOK {
		c.TextC(x, cy-gfx.LineH(small)/2, "NO", yellow, small)
		c.TextC(x, cy+2, "GS", yellow, small)
		return
	}
	for _, d := range []int{-2, -1, 1, 2} {
		c.Ring(x, cy+d*28, 4, 2, white)
	}
	c.ThickLine(x-7, cy, x+7, cy, 2, white)
	yy := float64(cy) - math.Max(-1, math.Min(1, gsDev))*56
	xf := float64(x)
	c.FillPoly([][2]float64{{xf, yy - 9}, {xf + 7, yy}, {xf, yy + 9}, {xf - 7, yy}}, col)
}

// drawMisc draws the misc field at the lower left of the attitude display
// (PG 2-15): TAS, GS or OAT.
func drawMisc(c *gfx.Canvas, st state, l layout) {
	if st.misc == "" {
		return
	}
	v := "---"
	switch st.misc {
	case "TAS":
		if st.airOK && st.tasKt > 0 {
			v = efis.Itoa(st.tasKt, 1) + "KT"
		}
	case "GS":
		if st.gpsOK {
			v = efis.Itoa(float64(st.gps.GSKt), 1) + "KT"
		}
	case "OAT":
		if st.airOK {
			v = strconv.Itoa(int(math.Round(float64(st.air.OATC)))) + "°C"
		}
	}
	// flush against the left rim, which cuts its outer end
	r := l.misc
	c.ShadeRound(r, 6, tapeBg)
	ty := r.Min.Y + (r.Dy()-gfx.LineH(body))/2
	c.Text(int(rimX(float64(r.Max.Y), -1))+6, ty, st.misc, white, body)
	c.TextR(r.Max.X-6, ty, v, white, body)
}

// drawMsg draws the Message Alert Indicator (PG 1-3): it flashes while
// there are messages the pilot has not seen, and stays while any is
// active.
func drawMsg(c *gfx.Canvas, st state, l layout) {
	if len(st.msgs) == 0 {
		return
	}
	r := l.msg
	fg, bg := white, color.Color(black)
	if st.msgNew && st.now.UnixMilli()%1000 < 500 {
		fg, bg = black, white
	}
	// flush against the right rim
	c.FillRound(r, 6, bg)
	c.TextC((r.Min.X+int(rimX(float64(r.Max.Y), 1)))/2, r.Min.Y+(r.Dy()-gfx.LineH(body))/2, "MSG", fg, body)
}

// drawHeading draws the 4-1 heading card at the foot of the screen (PG
// 2-14): a compass card turning heading up, cardinal letters and labels
// every 30°, major ticks every 10° and minor every 5°, with the heading
// readout on it under the lubber line. Without the magnetometer it shows the GPS track in magenta as
// TRK; with neither, a red X.
func drawHeading(c *gfx.Canvas, st state, l layout) {
	hdg, trk, ok := st.heading()
	ccx, ccy := float64(l.cardC.X), float64(l.cardC.Y)
	// the card's face: a translucent disc segment, clipped by the screen
	var face [][2]float64
	for a := -60.0; a <= 60; a += 4 {
		x, y := efis.Polar(ccx, ccy, l.cardR+2, a)
		face = append(face, [2]float64{x, y})
	}
	face = append(face, [2]float64{ccx + 200, H}, [2]float64{ccx - 200, H})
	c.FillPoly(face, tapeBg)
	box := l.hdgBox
	if !ok {
		efis.FailX(c, image.Rect(box.Min.X-50, box.Min.Y, box.Max.X+50, H-10), "HDG FAIL")
		return
	}
	col := color.Color(white)
	if trk {
		col = magenta
	}
	for h := 0; h < 360; h += 5 {
		a := geo.Norm180(float64(h) - hdg)
		if math.Abs(a) > 60 {
			continue
		}
		ln := 7.0
		if h%10 == 0 {
			ln = 13
		}
		x0, y0 := efis.Polar(ccx, ccy, l.cardR, a)
		x1, y1 := efis.Polar(ccx, ccy, l.cardR-ln, a)
		c.ThickLine(int(x0), int(y0), int(x1), int(y1), 2, white)
		if h%30 == 0 {
			s := map[int]string{0: "N", 90: "E", 180: "S", 270: "W"}[h]
			if s == "" {
				s = strconv.Itoa(h / 10)
			}
			lx, ly := efis.Polar(ccx, ccy, l.cardR-26, a)
			c.TextC(int(lx), int(ly)-gfx.LineH(body)/2, s, white, body)
		}
	}
	// the heading bug: a cyan notch on the card's rim
	if st.apOK {
		if a := geo.Norm180(float64(st.ap.HeadingLock) - hdg); math.Abs(a) <= 60 {
			p := func(rr, da float64) [2]float64 { x, y := efis.Polar(ccx, ccy, rr, a+da); return [2]float64{x, y} }
			r := l.cardR
			c.FillPoly([][2]float64{p(r+2, -3), p(r+2, 3), p(r-9, 3), p(r-9, 1), p(r-4, 0), p(r-9, -1), p(r-9, -3)}, cyan)
		}
	}
	// the lubber line and readout
	top := float64(l.cardC.Y) - l.cardR
	efis.Tri(c, ccx, top+1, ccx-7, top-8, ccx+7, top-8, col)
	c.FillRound(box, 5, black)
	c.RoundRect(box, 5, 2, white)
	c.TextC(box.Min.X+box.Dx()/2, box.Min.Y+(box.Dy()-gfx.LineH(mid))/2, efis.Deg3(hdg), col, mid)
	if trk {
		c.TextR(box.Min.X-4, box.Min.Y+(box.Dy()-gfx.LineH(body))/2, "TRK", magenta, body)
	}
}
