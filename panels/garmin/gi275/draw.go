package gi275

import (
	"fmt"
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
)

// cx is the screen's centre across.
const cx = W / 2

// layout is where everything sits for an installation. In the 4-1
// configuration the attitude display moves up to make room for the
// heading card at the foot of the screen.
type layout struct {
	adi      efis.ADI
	cy       int
	ladder   image.Rectangle // the pitch scale's clip
	spd, alt image.Rectangle // the tapes
	vsi      image.Rectangle
	baro     image.Rectangle
	overlay  image.Rectangle // the altitude in the other unit, above the readout
	cdiY     int             // the CDI's centre line
	vdiX     int             // the VDI's centre line
	misc     image.Rectangle // the misc field (PG 2-15)
	msg      image.Rectangle // the Message Alert Indicator (PG 1-3)
	hdgBox   image.Rectangle // the heading readout
	cardC    image.Point     // the compass card's centre
	cardR    float64
	// the Selected Altitude field above the altimeter, the airspeed
	// reference above the airspeed indicator, the Heading Datafield below
	// the airspeed indicator (4-1 only)
	selAlt, spdRef, hdgField image.Rectangle
}

func layoutFor(in install) layout {
	cy := 232
	if in.heading {
		cy = 205
	}
	l := layout{cy: cy,
		adi:     efis.ADI{CX: cx, CY: float64(cy), PxPerDeg: 8, RollR: 142, K: 0.62, Font: body},
		ladder:  image.Rect(118, cy-126, 362, cy+78), // above the CDI
		spd:     image.Rect(48, cy-118, 112, cy+118),
		alt:     image.Rect(368, cy-118, 432, cy+118),
		vsi:     image.Rect(434, cy-70, 454, cy+70),
		baro:    image.Rect(362, cy+122, 438, cy+146),
		overlay: image.Rect(374, cy-56, 432, cy-36),
		cdiY:    cy + 92,
		vdiX:    352,
		misc:    image.Rect(104, cy+110, 214, cy+134),
		msg:     image.Rect(282, cy+110, 340, cy+134),
		// above the tapes, moved in to stay inside the round screen
		spdRef:   image.Rect(88, cy-146, 152, cy-122),
		selAlt:   image.Rect(316, cy-146, 392, cy-122),
		hdgField: image.Rect(36, cy+122, 102, cy+146),
	}
	if in.heading {
		l.hdgBox = image.Rect(cx-36, cy+150, cx+36, cy+178)
		l.cardR = 190
		l.cardC = image.Pt(cx, l.hdgBox.Max.Y+6+int(l.cardR))
	}
	return l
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
	drawVSI(c, st, l)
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

// drawField draws a touch field: its value on a dark ground, with a cyan
// rim while it has the Small knob.
func drawField(c *gfx.Canvas, r image.Rectangle, v string, col color.Color, sel bool) {
	c.ShadeRound(r, 5, tapeBg)
	if sel {
		c.RoundRect(r, 5, 2, cyan)
	}
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+(r.Dy()-gfx.LineH(body))/2, v, col, body)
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
	a.Ladder(lad, pitch, roll, st.in.fov, 22)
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

// drawSpeed draws the airspeed indicator (PG 2-10 to 2-12): the moving
// tape with its speed range strip, ticks every 5 kt and labels every
// 10 kt, and the rolling readout in the black pointer, red above VNE.
func drawSpeed(c *gfx.Canvas, st state, l layout) {
	r := l.spd
	if !st.airOK {
		c.ShadeRound(r, 6, tapeBg)
		efis.FailX(c, r, "ADC FAIL")
		return
	}
	ias := math.Max(0, float64(st.air.IAS))
	rngKt, _ := tapeRanges(st.in.vsiRange)
	pr := st.profile
	cy := float64(l.cy)
	kp := float64(r.Dy()) / rngKt
	y := func(kt float64) int { return int(math.Round(cy - (kt-ias)*kp)) }
	c.ShadeRound(r, 6, tapeBg)
	t := c.Sub(r)
	strip := func(from, to float64, x0, x1 int, col color.Color) {
		t.Fill(image.Rect(x0, y(to), x1, y(from)), col)
	}
	x := r.Max.X
	strip(pr.VSO, pr.VFE, x-4, x, white)
	strip(pr.VS1, pr.VNO, x-8, x-4, green)
	strip(pr.VNO, pr.VNE, x-8, x, yellow)
	for k := pr.VNE; k < pr.VNE+400; k += 10 {
		strip(k, k+5, x-8, x, red)
		strip(k+5, k+10, x-8, x, white)
	}
	for k := math.Max(20, math.Floor((ias-rngKt/2)/5)*5); k <= ias+rngKt/2; k += 5 {
		yy := y(k)
		if int(k)%10 == 0 {
			t.ThickLine(x-20, yy, x-8, yy, 2, white)
			t.TextR(x-23, yy-gfx.LineH(body)/2, strconv.Itoa(int(k)), white, body)
		} else if st.in.minorTicks {
			t.ThickLine(x-14, yy, x-8, yy, 2, white)
		}
	}
	// the trend vector right of the speed range strip, and the Vspeed
	// bugs (PG pp. 41, 42)
	if st.attOK {
		trendBar(c.Sub(image.Rect(x, r.Min.Y, x+5, r.Max.Y)), x+1, x+5, l.cy, y(ias+st.iasTrend))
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
		yy := float64(max(r.Min.Y+6, min(r.Max.Y-6, y(st.selIAS))))
		xr := float64(x)
		c.FillPoly([][2]float64{{xr - 10, yy - 7}, {xr, yy - 7}, {xr, yy + 7}, {xr - 10, yy + 7}, {xr - 4, yy}}, cyan)
	}
	// the pointer: white text on black, white on red above VNE (PG 2-12),
	// yellow text while the trend vector crosses VNE (PG p. 41)
	fg := iasColour(st, ias)
	bg := color.Color(black)
	if ias > pr.VNE {
		bg = efis.ExceedRed
	}
	x0, x1 := float64(r.Min.X+2), float64(r.Max.X-8)
	box := [][2]float64{{x0, cy - 17}, {x1 - 17, cy - 17}, {x1 - 17, cy - 26}, {x1, cy - 26}, {x1, cy - 7},
		{x1 + 8, cy}, {x1, cy + 7}, {x1, cy + 26}, {x1 - 17, cy + 26}, {x1 - 17, cy + 17}, {x0, cy + 17}}
	c.FillPoly(box, bg)
	efis.Outline(c, box, 2, white)
	if ias < st.in.alive { // dashed below the come alive speed (PG 2-11)
		c.TextR(int(x1)-2, l.cy-gfx.LineH(mid)/2, "---", white, mid)
		return
	}
	if tens := int(ias) / 10; tens > 0 {
		c.TextR(int(x1)-17, l.cy-gfx.LineH(mid)/2, strconv.Itoa(tens), fg, mid)
	}
	roll := c.Sub(image.Rect(int(x1)-17, l.cy-25, int(x1), l.cy+25))
	efis.RollDigits(roll, int(x1)-8, ias, 1, 20, func(k int) string { return strconv.Itoa(((k % 10) + 10) % 10) }, fg, mid)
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

// drawAltitude draws the altimeter (PG 2-12, 2-13): the moving tape with
// labels every 100 ft and ticks every 50 ft, the rolling readout, the
// altitude overlay in the other unit above it and the barometric setting
// below. With the ADC failed it shows GSL altitude from the GPS when the
// installation allows (PG 2-19).
func drawAltitude(c *gfx.Canvas, st state, l layout, unusual bool) {
	r := l.alt
	c.ShadeRound(r, 6, tapeBg)
	var altFt float64
	switch {
	case st.airOK:
		altFt = float64(st.air.AltIndFt)
	case st.gsl():
		altFt = float64(st.gps.AltFt)
	default:
		efis.FailX(c, image.Rect(r.Min.X, r.Min.Y, l.vsi.Max.X, r.Max.Y), "ADC FAIL")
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
	px := float64(r.Dy()) / rng
	y := func(v float64) int { return int(math.Round(cy - (v-alt)*px)) }
	t := c.Sub(r)
	for k := math.Floor((alt-rng/2)/u.minor) * u.minor; k <= alt+rng/2; k += u.minor {
		yy := y(k)
		if math.Mod(k, u.step) == 0 {
			t.ThickLine(r.Min.X, yy, r.Min.X+12, yy, 2, white)
			t.TextR(r.Max.X-4, yy-gfx.LineH(body)/2, strconv.Itoa(int(k)), white, body)
		} else if st.in.minorTicks {
			t.ThickLine(r.Min.X, yy, r.Min.X+6, yy, 2, white)
		}
	}
	// the altitude trend vector right of the tape (PG p. 45)
	if st.airOK {
		trendBar(t, r.Max.X-4, r.Max.X, l.cy, y((altFt+st.altTrend)*u.k))
	}
	drawMinimums(c, st, r, altFt, y)
	// the selected altitude bug: a cyan notch on the tape's left edge,
	// parked at the end when off it; yellow while deviating (PG p. 60)
	if st.apOK {
		bug := color.Color(cyan)
		if st.altAlert == efis.AlertDeviate {
			bug = yellow
		}
		yy := float64(max(r.Min.Y+6, min(r.Max.Y-6, y(float64(st.ap.AltitudeTarget)*u.k))))
		xl := float64(r.Min.X)
		c.FillPoly([][2]float64{{xl, yy - 7}, {xl + 10, yy - 7}, {xl + 4, yy}, {xl + 10, yy + 7}, {xl, yy + 7}}, bug)
	}
	// readout
	x0, x1 := float64(r.Min.X+4), float64(r.Max.X-1)
	split := x1 - 26 // the rolling last two digits
	box := [][2]float64{{x0 - 8, cy}, {x0, cy - 8}, {x0, cy - 17}, {split, cy - 17}, {split, cy - 28}, {x1, cy - 28},
		{x1, cy + 28}, {split, cy + 28}, {split, cy + 17}, {x0, cy + 17}, {x0, cy + 8}}
	c.FillPoly(box, black)
	efis.Outline(c, box, 2, white)
	a := int(math.Round(alt))
	neg := a < 0
	if neg {
		a = -a
	}
	prefix := ""
	if a/100 > 0 {
		prefix = strconv.Itoa(a / 100)
	}
	if neg {
		prefix = "-" + prefix
	}
	c.TextR(int(split), l.cy-gfx.LineH(mid)/2, prefix, white, mid)
	roll := c.Sub(image.Rect(int(split)+1, l.cy-27, int(x1), l.cy+27))
	step := int(u.roll)
	efis.RollDigits(roll, int(split)+13, math.Abs(alt), u.roll, 19, func(k int) string { return fmt.Sprintf("%02d", ((k*step)%100+100)%100) }, white, body)

	if st.gsl() {
		// GSL altitude: an amber label, the baro setting disabled (PG 2-19)
		g := image.Rect(r.Min.X+10, r.Min.Y-22, r.Max.X-10, r.Min.Y-2)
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
	c.ShadeRound(b, 5, tapeBg)
	if st.knobFn() == knobBaro && !st.gsl() {
		c.RoundRect(b, 5, 2, cyan)
	}
	mid := b.Min.X + b.Dx()/2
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

// drawVSI draws the vertical speed indicator right of the altimeter (PG
// 2-13, 2-14): a fixed scale labelled in thousands of feet per minute, or
// metres per second, and a white pointer.
func drawVSI(c *gfx.Canvas, st state, l layout) {
	r := l.vsi
	c.ShadeRound(r, 5, tapeBg)
	if !st.airOK {
		efis.FailX(c, r, "") // the ADC's vertical speed (PG 1-4)
		return
	}
	rng := st.in.vsiRange
	half := float64(r.Dy()) / 2
	cy := float64(l.cy)
	y := func(fpm float64) float64 { return cy - math.Max(-1, math.Min(1, fpm/rng))*half }
	labelStep, label := 1000.0, func(fpm float64) string { return strconv.Itoa(int(math.Abs(fpm)) / 1000) }
	if st.metres {
		// labels every 5 m/s
		labelStep = 5 / 0.00508
		label = func(fpm float64) string { return strconv.Itoa(int(math.Round(math.Abs(fpm) * 0.00508))) }
	}
	for v := labelStep; v <= rng+1; v += labelStep {
		for _, s := range []float64{-1, 1} {
			yy := int(y(s * v))
			c.ThickLine(r.Min.X, yy, r.Min.X+5, yy, 2, white)
			c.TextC(r.Min.X+13, yy-gfx.LineH(small)/2, label(v), white, small)
		}
	}
	c.ThickLine(r.Min.X, l.cy, r.Min.X+8, l.cy, 2, white)
	py := y(float64(st.air.VSFPM))
	x := float64(r.Min.X)
	efis.Tri(c, x+1, py, x+14, py-7, x+14, py+7, white)
	efis.Outline(c, [][2]float64{{x + 1, py}, {x + 14, py - 7}, {x + 14, py + 7}}, 1, black)
}

// adiCourse is what the ADI's CDI shows: its source's name, colour,
// course and deviation. VOR1/LOC1 is the NAV receiver, in green; a GPS is
// that navigator's NAV_SOLUTION, in magenta (NAV > CDI Source, PG 2-16).
func (st state) adiCourse() (name string, col color.Color, crs float64, crsOK, valid bool, dev float64, toFrom uint8) {
	if st.settings.adiCDI != "" {
		g := st.adiGPS
		return st.settings.adiCDI, magenta, g.Crs, g.Valid, g.Valid, g.Dev, g.ToFrom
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
	case st.settings.adiCDI != "":
		if !st.adiGPS.GSOK {
			return
		}
		gsOK, gsDev, col = true, st.adiGPS.GSDev, magenta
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
	r := l.misc
	c.ShadeRound(r, 5, tapeBg)
	ty := r.Min.Y + (r.Dy()-gfx.LineH(body))/2
	c.Text(r.Min.X+5, ty, st.misc, white, body)
	c.TextR(r.Max.X-5, ty, v, white, body)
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
	c.FillRound(r, 5, bg)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+(r.Dy()-gfx.LineH(body))/2, "MSG", fg, body)
}

// drawHeading draws the 4-1 heading card at the foot of the screen (PG
// 2-14): a compass card turning heading up, cardinal letters and labels
// every 30°, major ticks every 10° and minor every 5°, under the heading
// readout. Without the magnetometer it shows the GPS track in magenta as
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
		a := efis.NormSigned(float64(h) - hdg)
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
		if a := efis.NormSigned(float64(st.ap.HeadingLock) - hdg); math.Abs(a) <= 60 {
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
