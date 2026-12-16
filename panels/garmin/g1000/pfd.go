package g1000

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// PFD geometry, in screen pixels (PG 2.1, Figure 2-1): the attitude
// display across the whole screen, the airspeed tape left of centre, the
// altimeter and VSI right of it, the HSI centred at the foot.
const (
	attCX, attCY = 512, 250
	pxPerDeg     = 10.5
	rollR        = 172

	ktPx = 4.0 // airspeed tape, pixels per knot
	ftPx = 0.5 // altitude tape, pixels per foot

	hsiCX, hsiCY, hsiR = 512, 598, 140
)

var adi = efis.ADI{CX: attCX, CY: attCY, PxPerDeg: pxPerDeg, RollR: rollR, K: 1, Font: efis.Body}

var (
	spdTape   = image.Rect(150, 110, 240, 390)
	selSpdBox = image.Rect(150, 84, 240, 108)
	tasBox    = image.Rect(150, 392, 240, 416)
	altTape   = image.Rect(752, 110, 842, 390)
	selAltBox = image.Rect(752, 80, 842, 108)
	baroBox   = image.Rect(752, 392, 842, 418)
	vsiTape   = image.Rect(844, 120, 884, 380)
	minBox    = image.Rect(634, 392, 748, 418)
	hdgBox    = image.Rect(340, 446, 444, 472)
	crsBox    = image.Rect(580, 446, 684, 472)
	oatBox    = image.Rect(4, 716, 150, 740)
	xpdrBox   = image.Rect(760, 716, 906, 740)
	timeBox   = image.Rect(910, 716, 1020, 740)
	insetRect = image.Rect(4, 452, 252, 712)
	windRect  = image.Rect(262, 640, 356, 712)
	dmeRect   = image.Rect(262, 486, 356, 552)
	brg1Rect  = image.Rect(262, 560, 356, 632)
	brg2Rect  = image.Rect(668, 640, 758, 712)
)

// drawPFD draws the primary flight display.
func (u *Unit) drawPFD(c *gfx.Canvas, st *state) {
	if st.attOK {
		u.drawAttitude(c, st)
	} else {
		c.Fill(c.Bounds(), efis.DarkGrey)
		efis.FailX(c, image.Rect(340, 90, 690, 420), "AHRS")
	}
	if st.airOK {
		u.drawSpeedTape(c, st)
		u.drawAltTape(c, st)
		drawVSI(c, st)
	} else {
		efis.FailX(c, image.Rect(spdTape.Min.X, spdTape.Min.Y, spdTape.Max.X, tasBox.Max.Y), "IAS")
		efis.FailX(c, image.Rect(altTape.Min.X, selAltBox.Min.Y, vsiTape.Max.X, baroBox.Max.Y), "ALT")
	}
	drawVertDev(c, st)
	u.drawHSI(c, st)
	u.drawPFDFields(c, st)
	if u.set.inset {
		u.drawInset(c, st)
	}
	u.drawTopBar(c, st)
	drawAFCS(c, st)
	if w := u.win; w != nil {
		r := u.winRect(w.kind)
		switch w.kind {
		case winDirect:
			u.drawDirect(c, w, r)
		case winFPL:
			u.drawFPL(c, w, r, false)
		case winProc:
			u.drawProc(c, w, r)
		case winProcLoad:
			u.drawProcLoad(c, w, r)
		case winNrst:
			u.drawPFDNrst(c, w, r)
		case winADF:
			u.drawADF(c, w, r, st)
		case winTmrRef:
			u.drawTmrRef(c, w, r, st)
		case winAlerts:
			u.drawAlerts(c, w, r)
		}
	}
	if u.menu != nil {
		drawMenu(c, u.menu, image.Rect(pfdWin.Min.X-120, 120, pfdWin.Max.X, pfdWin.Max.Y))
	}
}

// drawAttitude draws the attitude indicator (PG 2.1): sky and ground over
// the whole display, the pitch scale, the roll scale and pointer, the
// slip/skid indicator, the flight director and the aircraft symbol.
func (u *Unit) drawAttitude(c *gfx.Canvas, st *state) {
	pitch, roll := float64(st.att.Pitch), float64(st.att.Roll)
	adi.SkyGround(c, pitch, roll)
	u.drawSVT(c, st)
	adi.Horizon(c, pitch, roll)
	u.drawSVTSymbols(c, st)
	lr := image.Rect(300, 76, 724, 430)
	if st.svt.OK {
		// with synthetic vision the pitch scale is 10° up and 7.5° down (PG 8)
		lr.Min.Y, lr.Max.Y = attCY-110, attCY+84 // 10.5° and 8° at pxPerDeg
	}
	adi.Ladder(c.Sub(lr), pitch, roll, 90, 20, efis.LadderTXi)
	adi.RollScale(c, roll, false, false)
	adi.RollPointer(c, roll, float64(st.att.TurnCoordinator), false, efis.White)
	if fdPitch, fdBank, ok := efis.FDCommand(st.afcs, st.afcsOK, st.ap, st.apOK); ok {
		adi.FlightDirector(c, pitch, roll, fdPitch, fdBank)
	}
	adi.Chevron(c, efis.Symbol)
}

// drawSpeedTape draws the airspeed indicator (PG 2.1, Airspeed
// Indicator): the moving tape with its speed ranges, the readout with a
// rolling digit, the trend vector, the reference speed flags and TAS.
func (u *Unit) drawSpeedTape(c *gfx.Canvas, st *state) {
	ias := math.Max(0, float64(st.air.IAS))
	pr := st.profile
	cy := float64(attCY)
	y := func(kt float64) int { return int(math.Round(cy - (kt-ias)*ktPx)) }
	c.Shade(spdTape, efis.TapeBg)
	t := c.Sub(spdTape)
	x0, x1 := spdTape.Max.X-10, spdTape.Max.X
	strip := func(from, to float64, a, b int, col color.Color) {
		t.Fill(image.Rect(a, y(to), b, y(from)), col)
	}
	strip(pr.VSO, pr.VFE, x0+5, x1, efis.White)
	strip(pr.VS1, pr.VNO, x0, x0+5, efis.Green)
	strip(pr.VNO, pr.VNE, x0, x1, efis.Yellow)
	strip(20, pr.VSO, x0, x1, efis.Red)
	for k := pr.VNE; k < pr.VNE+300; k += 10 {
		strip(k, k+5, x0, x1, efis.Red)
		strip(k+5, k+10, x0, x1, efis.White)
	}
	for k := math.Max(20, math.Floor((ias-40)/5)*5); k <= ias+40; k += 5 {
		yy := y(k)
		if int(k)%10 == 0 {
			t.ThickLine(x0-14, yy, x0, yy, 2, efis.White)
			t.TextR(x0-18, yy-gfx.LineH(fBody)/2, strconv.Itoa(int(k)), efis.White, fBody)
		} else {
			t.ThickLine(x0-8, yy, x0, yy, 2, efis.White)
		}
	}
	// reference speed flags (TMR/REF, PG 2.1)
	names := []string{"G", "R", "X", "Y"}
	vals := []float64{pr.Glide, pr.VR, pr.VX, pr.VY}
	for i, on := range u.set.vref {
		if !on || vals[i] <= 0 {
			continue
		}
		yy := y(vals[i])
		if yy < spdTape.Min.Y || yy > spdTape.Max.Y {
			c.Text(spdTape.Max.X+4, spdTape.Min.Y+i*16, efis.Itoa(vals[i], 1)+names[i], efis.Cyan, fSmall)
			continue
		}
		c.Fill(image.Rect(spdTape.Max.X+1, yy-8, spdTape.Max.X+16, yy+8), efis.Black)
		c.TextC(spdTape.Max.X+8, yy-7, names[i], efis.Cyan, fSmall)
	}
	if math.Abs(st.iasTrend) >= 1 {
		y1 := int(math.Max(float64(spdTape.Min.Y), math.Min(float64(spdTape.Max.Y), cy-st.iasTrend*ktPx)))
		c.ThickLine(x0-2, attCY, x0-2, y1, 3, efis.Magenta)
	}
	// readout box
	bg := efis.Black
	if ias > pr.VNE {
		bg = color.RGBA{0xc0, 0x10, 0x10, 0xff}
	}
	l := float64(spdTape.Min.X + 2)
	box := [][2]float64{{l, cy - 20}, {l + 56, cy - 20}, {l + 56, cy - 30}, {l + 76, cy - 30}, {l + 76, cy - 8}, {l + 84, cy}, {l + 76, cy + 8}, {l + 76, cy + 30}, {l + 56, cy + 30}, {l + 56, cy + 20}, {l, cy + 20}}
	c.FillPoly(box, bg)
	efis.Outline(c, box, 2, efis.White)
	if ias < 20 {
		c.TextR(int(l)+54, attCY-gfx.LineH(fMid)/2, "---", efis.White, fMid)
	} else {
		if tens := int(ias) / 10; tens > 0 {
			c.TextR(int(l)+56, attCY-gfx.LineH(fMid)/2, strconv.Itoa(tens), efis.White, fMid)
		}
		roll := c.Sub(image.Rect(int(l)+57, attCY-29, int(l)+75, attCY+29))
		efis.RollDigits(roll, int(l)+66, ias, 1, 22, func(k int) string { return strconv.Itoa(((k % 10) + 10) % 10) }, efis.White, fMid)
	}
	if st.selIAS > 0 {
		by := math.Max(float64(spdTape.Min.Y)+8, math.Min(float64(spdTape.Max.Y)-8, cy-(st.selIAS-ias)*ktPx))
		x := float64(spdTape.Max.X) - 1
		c.FillPoly([][2]float64{{x, by - 10}, {x - 7, by - 10}, {x - 7, by - 4}, {x - 2, by}, {x - 7, by + 4}, {x - 7, by + 10}, {x, by + 10}}, efis.Cyan)
		c.Fill(selSpdBox, efis.Black)
		c.Rect(selSpdBox, winRim)
		c.TextC(selSpdBox.Min.X+selSpdBox.Dx()/2, selSpdBox.Min.Y+4, efis.Itoa(st.selIAS, 1)+"KT", efis.Cyan, fBody)
	}
	c.Fill(tasBox, efis.Black)
	c.Rect(tasBox, winRim)
	tas := "---KT"
	if st.tasKt > 0 {
		tas = efis.Itoa(st.tasKt, 1) + "KT"
	}
	c.Text(tasBox.Min.X+4, tasBox.Min.Y+5, "TAS", efis.White, fSmall)
	c.TextR(tasBox.Max.X-4, tasBox.Min.Y+4, tas, efis.White, fBody)
}

// drawAltTape draws the altimeter (PG 2.1, Altimeter): the moving tape,
// the rolling readout, the selected altitude bug and box with the
// altitude alerting, the minimums bug, the trend vector and the
// barometric setting.
func (u *Unit) drawAltTape(c *gfx.Canvas, st *state) {
	alt := float64(st.air.AltIndFt)
	cy := float64(attCY)
	y := func(ft float64) int { return int(math.Round(cy - (ft-alt)*ftPx)) }
	c.Shade(altTape, efis.TapeBg)
	t := c.Sub(altTape)
	for k := math.Floor((alt-300)/20) * 20; k <= alt+300; k += 20 {
		yy := y(k)
		if int(k)%100 == 0 {
			t.ThickLine(altTape.Min.X, yy, altTape.Min.X+14, yy, 2, efis.White)
			t.TextR(altTape.Max.X-6, yy-gfx.LineH(fBody)/2, strconv.Itoa(int(k)), efis.White, fBody)
		} else {
			t.ThickLine(altTape.Min.X, yy, altTape.Min.X+7, yy, 1, efis.White)
		}
	}
	// the selected altitude is AP 1's shared state (efis.APBugs), whoever
	// flies. AFCS_STATE's SelAltFt is the altitude the autopilot holds in
	// ALT, which the ALT knob does not move: it belongs in the AFCS box only
	sel, haveSel := float64(st.ap.AltitudeTarget), st.apOK
	if haveSel {
		by := math.Max(float64(altTape.Min.Y)+10, math.Min(float64(altTape.Max.Y)-10, float64(y(sel))))
		x := float64(altTape.Min.X)
		c.FillPoly([][2]float64{{x, by - 11}, {x + 8, by - 11}, {x + 8, by - 4}, {x + 3, by}, {x + 8, by + 4}, {x + 8, by + 11}, {x, by + 11}}, efis.Cyan)
	}
	// minimums bug (PG 2.3, MDA/DH alerting)
	if u.set.minOn {
		if yy := y(u.set.minFt); yy > altTape.Min.Y && yy < altTape.Max.Y {
			efis.MinimumsBug(c, altTape.Min.X, yy, efis.MinimumsColour(alt, u.set.minFt))
		}
		c.Fill(minBox, efis.Black)
		c.Rect(minBox, winRim)
		c.Text(minBox.Min.X+4, minBox.Min.Y+5, "BARO MIN", efis.Cyan, fSmall)
		c.TextR(minBox.Max.X-4, minBox.Min.Y+4, strconv.Itoa(int(u.set.minFt)), efis.MinimumsColour(alt, u.set.minFt), fBody)
	}
	if math.Abs(st.altTrend) >= 10 {
		y1 := math.Max(float64(altTape.Min.Y), math.Min(float64(altTape.Max.Y), cy-st.altTrend*ftPx))
		c.ThickLine(altTape.Min.X-2, attCY, altTape.Min.X-2, int(y1), 3, efis.Magenta)
	}
	l := float64(altTape.Min.X)
	box := [][2]float64{{l + 2, cy}, {l + 12, cy - 10}, {l + 12, cy - 20}, {l + 56, cy - 20}, {l + 56, cy - 32}, {l + 88, cy - 32}, {l + 88, cy + 32}, {l + 56, cy + 32}, {l + 56, cy + 20}, {l + 12, cy + 20}, {l + 12, cy + 10}}
	c.FillPoly(box, efis.Black)
	efis.Outline(c, box, 2, efis.White)
	a := int(math.Round(alt))
	neg := a < 0
	if neg {
		a = -a
	}
	prefix := ""
	if h := a / 100; h > 0 {
		prefix = strconv.Itoa(h)
	}
	if neg {
		prefix = "-" + prefix
	}
	c.TextR(int(l)+56, attCY-gfx.LineH(fMid)/2, prefix, efis.White, fMid)
	roll := c.Sub(image.Rect(int(l)+57, attCY-31, int(l)+87, attCY+31))
	efis.RollDigits(roll, int(l)+72, math.Abs(alt), 20, 20, func(k int) string { return fmt.Sprintf("%02d", ((k*20)%100+100)%100) }, efis.White, fBody)
	if u.set.meters { // the metric readout above the box (ALT UNIT METERS)
		c.Fill(image.Rect(altTape.Min.X+10, attCY-54, altTape.Max.X, attCY-34), efis.Black)
		c.TextR(altTape.Max.X-4, attCY-53, strconv.Itoa(int(math.Round(alt*0.3048)))+"M", efis.White, fBody)
	}

	// selected altitude box (PG 2.3, Altitude Alerting)
	c.Fill(selAltBox, efis.Black)
	c.Rect(selAltBox, winRim)
	txt, fg := "----", color.Color(efis.Cyan)
	show := true
	if haveSel {
		txt = strconv.Itoa(int(sel))
		switch st.altAlert {
		case efis.Alert1000:
			c.Fill(selAltBox.Inset(1), efis.Cyan)
			fg = efis.Black
		case efis.Alert200:
			show = efis.FlashOn(st.now)
		case efis.AlertDeviate:
			fg, show = efis.Yellow, efis.FlashOn(st.now)
		}
	}
	if show {
		c.TextR(selAltBox.Max.X-6, selAltBox.Min.Y+2, txt, fg, fMid)
	}
	// barometric setting
	c.Fill(baroBox, efis.Black)
	c.Rect(baroBox, winRim)
	mb := st.baroMB
	switch {
	case math.Abs(mb-1013.25) < 0.4:
		c.TextC(baroBox.Min.X+baroBox.Dx()/2, baroBox.Min.Y+4, "STD BARO", efis.Cyan, fBody)
	case u.set.hpa:
		c.TextR(baroBox.Max.X-6, baroBox.Min.Y+4, strconv.Itoa(int(math.Round(mb)))+"HPA", efis.Cyan, fBody)
	default:
		c.TextR(baroBox.Max.X-6, baroBox.Min.Y+4, fmt.Sprintf("%.2fIN", mb*0.0295300), efis.Cyan, fBody)
	}
}

// vsiY maps a vertical speed onto the VSI (PG 2.1): ±2000 fpm on the
// scale.
func vsiY(fpm float64) float64 {
	v := math.Max(-2000, math.Min(2000, fpm))
	return float64(attCY) - v/2000*float64(vsiTape.Dy()/2-12)
}

// drawVSI draws the vertical speed indicator (PG 2.1): the scale, the
// pointer with the rate in it, the selected vertical speed bug and the
// required vertical speed.
func drawVSI(c *gfx.Canvas, st *state) {
	c.Shade(vsiTape, efis.TapeBg)
	x := vsiTape.Min.X
	for v := -2000.0; v <= 2000; v += 500 {
		yy := int(vsiY(v))
		if int(v)%1000 == 0 && v != 0 {
			c.ThickLine(x, yy, x+8, yy, 2, efis.White)
			c.Text(x+12, yy-gfx.LineH(fSmall)/2, strconv.Itoa(int(math.Abs(v))/1000), efis.White, fSmall)
		} else if v != 0 {
			c.ThickLine(x, yy, x+5, yy, 1, efis.White)
		}
	}
	if st.apOK && st.ap.VsHold {
		by := vsiY(float64(st.ap.VerticalHoldLock))
		c.FillPoly([][2]float64{{float64(x), by - 7}, {float64(x) + 6, by - 7}, {float64(x) + 6, by - 2}, {float64(x) + 2, by}, {float64(x) + 6, by + 2}, {float64(x) + 6, by + 7}, {float64(x), by + 7}}, efis.Cyan)
	}
	if st.cdi.VNAVOK {
		ry := vsiY(st.cdi.VSRFPM)
		xf := float64(x)
		efis.Outline(c, [][2]float64{{xf + 14, ry - 8}, {xf + 4, ry}, {xf + 14, ry + 8}}, 3, efis.Magenta)
	}
	vs := float64(st.air.VSFPM)
	py := vsiY(vs)
	xf := float64(x)
	ptr := [][2]float64{{xf + 2, py}, {xf + 12, py - 10}, {xf + 54, py - 10}, {xf + 54, py + 10}, {xf + 12, py + 10}}
	c.FillPoly(ptr, efis.Black)
	efis.Outline(c, ptr, 1, efis.White)
	if math.Abs(vs) >= 100 {
		c.TextR(x+52, int(py)-gfx.LineH(fSmall)/2, strconv.Itoa(int(math.Round(vs/50)*50)), efis.White, fSmall)
	}
}

// drawVertDev draws the vertical deviation indicators left of the
// altimeter (PG 2.1, Vertical Deviation, Figure 2-11): the glideslope as
// a green diamond; the GPS approach glidepath (LNAV+V, L/VNAV, LPV) as a
// magenta diamond, "NO GP" when the approach downgrades; "NO GS" for a
// localizer with no glideslope; and the baro-VNAV vertical deviation
// (VDI) as a magenta chevron, full scale ±500 ft, with the VNV target
// altitude. Full scale is two dots each way.
func drawVertDev(c *gfx.Canvas, st *state) {
	x := altTape.Min.X - 16
	r := image.Rect(x-7, attCY-74, x+9, attCY+74)
	label, col := "", color.Color(efis.Magenta)
	switch {
	case st.noGS:
		label, col = "NO GS", efis.Green
	case st.noGP:
		label = "NO GP"
	}
	if label != "" {
		c.Shade(r, efis.TapeBg)
		c.TextC(x+1, attCY-gfx.LineH(fSmall)/2, label[:2], col, fSmall)
		c.TextC(x+1, attCY+2, label[3:], col, fSmall)
		return
	}
	if !st.cdi.GSOK {
		return
	}
	c.Shade(r, efis.TapeBg)
	for _, d := range []int{-2, -1, 1, 2} {
		c.Circle(x+1, attCY+d*32, 4, efis.White)
	}
	c.ThickLine(x-7, attCY, x+9, attCY, 2, efis.White)
	yy := float64(attCY) - math.Max(-1, math.Min(1, st.cdi.GSDev))*64
	xf := float64(x)
	switch {
	case st.cdi.VLOC: // the glideslope
		col, label = efis.Green, "G"
		c.FillPoly([][2]float64{{xf + 1, yy - 9}, {xf + 8, yy}, {xf + 1, yy + 9}, {xf - 6, yy}}, col)
	case st.gp: // the GPS glidepath
		label = "G"
		c.FillPoly([][2]float64{{xf + 1, yy - 9}, {xf + 8, yy}, {xf + 1, yy + 9}, {xf - 6, yy}}, col)
	default: // the VNAV path: the VDI chevron
		label = "V"
		efis.Outline(c, [][2]float64{{xf - 6, yy - 8}, {xf + 6, yy}, {xf - 6, yy + 8}}, 3, col)
	}
	c.TextC(x+1, r.Min.Y-gfx.LineH(fBody)-1, label, col, fBody)
	if st.cdi.VNAVOK && !st.cdi.VLOC && !st.gp {
		// the VNV target altitude above the VSI (Figure 2-11)
		t := image.Rect(vsiTape.Min.X-4, vsiTape.Min.Y-24, vsiTape.Max.X+40, vsiTape.Min.Y-2)
		c.Fill(t, efis.Black)
		c.TextC(t.Min.X+t.Dx()/2, t.Min.Y+3, strconv.Itoa(int(math.Round(st.cdi.VNAVTargetFt/100)*100))+"FT", efis.Magenta, fSmall)
	}
}

// drawHSI draws the HSI (PG 2.1): the 360° rose or the arc, the heading
// and course boxes, the heading bug, the track, the turn rate indicator,
// the bearing pointers and the course pointer with its deviation bar.
func (u *Unit) drawHSI(c *gfx.Canvas, st *state) {
	if !st.attOK {
		efis.FailX(c, image.Rect(hsiCX-110, hsiCY-110, hsiCX+110, hsiCY+110), "HDG")
		return
	}
	hdg := float64(st.att.HeadingMag)
	h := efis.HSI{C: c, CX: hsiCX, CY: hsiCY, R: hsiR}
	if u.set.arcHSI { // ARC HSI: a wider rose, its upper part only
		h = efis.HSI{C: c.Sub(image.Rect(300, 440, 724, 742)), CX: hsiCX, CY: 760, R: 290}
	}
	h.Disc()
	h.Card(hdg)
	h.TurnBand(st.hdgTrend, st.turnRate, efis.TapeBg)
	if st.apOK {
		h.HeadingBug(hdg, float64(st.ap.HeadingLock))
	}
	if st.gpsOK && st.gps.GSKt >= 5 {
		h.Track(hdg, st.trackMag())
	}
	for i := 0; i < 2; i++ {
		if u.set.brg[i] != "" {
			h.BearingPointer(i, st.brg[i], hdg)
		}
	}
	h.Course(st.cdi, hdg)
	if !u.set.arcHSI {
		h.Aircraft()
	}
	h.Lubber()
	// the current heading box over the lubber line
	hb := image.Rect(hsiCX-30, hsiCY-hsiR-28, hsiCX+30, hsiCY-hsiR-2)
	if u.set.arcHSI {
		hb = image.Rect(hsiCX-30, 442, hsiCX+30, 468)
	}
	c.Fill(hb, efis.Black)
	c.Rect(hb, efis.White)
	c.TextC(hsiCX, hb.Min.Y+2, efis.Deg3(hdg), efis.White, fMid)
	// heading and course boxes (PG 2.1)
	hdgV := "---"
	if st.apOK {
		hdgV = efis.Deg3(float64(st.ap.HeadingLock))
	}
	labelBox(c, hdgBox, "HDG", hdgV, efis.Cyan)
	crsV, col := "---", color.Color(efis.Magenta)
	if st.cdi.OK {
		crsV = efis.Deg3(st.cdi.Crs)
		if st.cdi.VLOC {
			col = efis.Green
		}
	}
	labelBox(c, crsBox, "CRS", crsV, col)
}

// labelBox draws a label and value box (HDG, CRS).
func labelBox(c *gfx.Canvas, r image.Rectangle, label, value string, col color.Color) {
	c.Fill(r, efis.Black)
	c.Rect(r, winRim)
	c.Text(r.Min.X+4, r.Min.Y+5, label, efis.White, fBody)
	c.TextR(r.Max.X-4, r.Min.Y+2, value, col, fMid)
}

// drawPFDFields draws OAT, the wind, DME and bearing information, the
// transponder and the clock (PG 2.2, 4.4).
func (u *Unit) drawPFDFields(c *gfx.Canvas, st *state) {
	c.Fill(oatBox, efis.Black)
	c.Rect(oatBox, winRim)
	c.Text(oatBox.Min.X+4, oatBox.Min.Y+5, "OAT", efis.White, fSmall)
	oat := "---°C"
	if st.airOK {
		oat = strconv.Itoa(int(math.Round(float64(st.air.OATC)))) + "°C"
	}
	c.TextR(oatBox.Max.X-6, oatBox.Min.Y+3, oat, efis.White, fBody)

	if u.set.wind > 0 {
		u.drawWind(c, st)
	}
	if u.set.dme {
		c.Fill(dmeRect, efis.Black)
		c.Rect(dmeRect, winRim)
		c.Text(dmeRect.Min.X+4, dmeRect.Min.Y+3, "DME", efis.White, fBody)
		src, freq, d := u.dmeInfo(st)
		c.Text(dmeRect.Min.X+4, dmeRect.Min.Y+22, src+" "+freq, efis.White, fSmall)
		c.Text(dmeRect.Min.X+4, dmeRect.Min.Y+40, d, efis.White, fBody)
	}
	for i, r := range []image.Rectangle{brg1Rect, brg2Rect} {
		src := u.set.brg[i]
		if src == "" {
			continue
		}
		b := st.brg[i]
		c.Fill(r, efis.Black)
		c.Rect(r, winRim)
		col := efis.Cyan
		c.Text(r.Min.X+4, r.Min.Y+3, src, col, fSmall)
		if !b.OK {
			c.Text(r.Min.X+4, r.Min.Y+24, "NO DATA", efis.White, fSmall)
			continue
		}
		c.Text(r.Min.X+4, r.Min.Y+20, trunc(b.Ident, 6), col, fBody)
		if b.DisOK {
			c.Text(r.Min.X+4, r.Min.Y+42, fmtNM(b.DisNM), efis.White, fBody)
		}
	}
	// transponder data box (PG 4.4): white in standby, green otherwise
	c.Fill(xpdrBox, efis.Black)
	c.Rect(xpdrBox, winRim)
	code := u.xcodeNow()
	if u.xcode != "" || u.path() == "XPDR/CODE" {
		code = u.xcode
		for len(code) < 4 {
			code += "_"
		}
	}
	mode := map[string]string{"xpdr_stby": "STBY", "xpdr_on": "ON", "xpdr_alt": "ALT", "xpdr_off": "OFF", "xpdr_tst": "TEST"}[u.xpdrMode()]
	if u.xgnd {
		mode = "GND"
	}
	if !u.identAt.IsZero() && u.now().Sub(u.identAt) < identTime {
		mode = "IDNT"
	}
	col := color.Color(efis.Green)
	if mode == "STBY" || mode == "" {
		col = efis.White
	}
	c.Text(xpdrBox.Min.X+4, xpdrBox.Min.Y+5, "XPDR", efis.White, fSmall)
	c.Text(xpdrBox.Min.X+42, xpdrBox.Min.Y+3, code, col, fBody)
	c.TextR(xpdrBox.Max.X-4, xpdrBox.Min.Y+3, mode, col, fBody)
	// clock
	c.Fill(timeBox, efis.Black)
	c.Rect(timeBox, winRim)
	t, label := u.clock(st)
	c.Text(timeBox.Min.X+4, timeBox.Min.Y+5, label, efis.White, fSmall)
	c.TextR(timeBox.Max.X-4, timeBox.Min.Y+3, t, efis.White, fBody)
}

// clock is the time shown in the clock box: the simulator's UTC, or local
// time (PG 1.7: AUX - System Setup).
func (u *Unit) clock(st *state) (string, string) {
	if u.set.timeLocal {
		return st.now.Format("15:04:05"), "LCL"
	}
	if st.simOK && st.sim.ZuluSec > 0 {
		s := int(st.sim.ZuluSec)
		return two(s/3600%24) + ":" + two(s/60%60) + ":" + two(s%60), "UTC"
	}
	return st.now.UTC().Format("15:04:05"), "UTC"
}

// drawWind draws the wind data (PG 2.2, Wind Data): option 1, the
// headwind and crosswind components; option 2, an arrow with the speed;
// option 3, an arrow with the direction and speed. "NO WIND DATA" below
// 30 kt ground speed.
func (u *Unit) drawWind(c *gfx.Canvas, st *state) {
	r := windRect
	c.Fill(r, efis.Black)
	c.Rect(r, winRim)
	cx := r.Min.X + r.Dx()/2
	if !st.simOK || !st.gpsOK || !st.attOK || st.gps.GSKt < 30 {
		c.TextC(cx, r.Min.Y+16, "NO WIND", efis.White, fSmall)
		c.TextC(cx, r.Min.Y+34, "DATA", efis.White, fSmall)
		return
	}
	kt := float64(st.sim.WindKt)
	from := geo.Norm360(float64(st.sim.WindDir) - st.magVar())
	rel := geo.Norm180(from - float64(st.att.HeadingMag))
	if u.set.wind == 1 {
		head := kt * math.Cos(geo.Rad(rel))
		cross := kt * math.Sin(geo.Rad(rel))
		hs := "↓"
		if head < 0 {
			hs = "↑"
		}
		xs := "←"
		if cross < 0 {
			xs = "→"
		}
		c.Text(r.Min.X+8, r.Min.Y+10, hs+" "+strconv.Itoa(int(math.Abs(math.Round(head)))), efis.White, fBody)
		c.Text(r.Min.X+8, r.Min.Y+38, xs+" "+strconv.Itoa(int(math.Abs(math.Round(cross)))), efis.White, fBody)
		return
	}
	blow := rel + 180
	ax, ay := float64(r.Min.X+24), float64(r.Min.Y+r.Dy()/2)
	tx, ty := efis.Polar(ax, ay, 16, blow)
	bx, by := efis.Polar(ax, ay, -16, blow)
	c.ThickLine(int(bx), int(by), int(tx), int(ty), 3, efis.White)
	lx, ly := efis.Polar(tx, ty, 9, blow+150)
	rx, ry := efis.Polar(tx, ty, 9, blow-150)
	efis.Tri(c, tx, ty, lx, ly, rx, ry, efis.White)
	if u.set.wind == 3 {
		c.TextR(r.Max.X-5, r.Min.Y+10, efis.Deg3(from), efis.White, fBody)
	}
	c.TextR(r.Max.X-5, r.Min.Y+38, efis.Itoa(kt, 1)+"KT", efis.White, fBody)
}

// drawAFCS draws the AFCS status box (PG 7.2): the lateral modes left,
// AP and FD in the middle, the vertical modes and their references
// right; active modes green, armed modes white. It reads fshub's own
// autopilot when there is one, else the simulator's.
func drawAFCS(c *gfx.Canvas, st *state) {
	r := image.Rect(244, 30, 780, 54)
	var lat, latArm, vert, vertArm, mid string
	if st.afcsOK {
		a := st.afcs
		if !a.FD && !a.AP && !a.YD {
			return
		}
		lat, latArm, vert = a.LatActive, a.LatArmed, a.VertActive
		vertArm = a.VertArm1
		if a.VertArm2 != "" {
			vertArm += " " + a.VertArm2
		}
		switch vert {
		case "ALT":
			vert += " " + strconv.Itoa(int(a.SelAltFt)) + "FT"
		case "VS":
			vert += " " + strconv.Itoa(int(a.VSRefFPM)) + "FPM"
		case "IAS":
			vert += " " + strconv.Itoa(int(a.IASRefKt+0.5)) + "KT"
		}
		switch {
		case a.AP:
			mid = "AP"
		case a.FD:
			mid = "FD"
		}
		if a.YD {
			mid += " YD"
		}
	} else if st.apOK {
		a := st.ap
		if !a.Master && !a.FDActive {
			return
		}
		switch {
		case a.ApproachHold:
			lat = "GPS"
			if st.cdi.VLOC {
				lat = "LOC"
			}
		case a.NavHold:
			lat = "GPS"
			if st.cdi.VLOC {
				lat = "VOR"
			}
		case a.HeadingHold:
			lat = "HDG"
		default:
			lat = "ROL"
		}
		switch {
		case a.NavArm:
			latArm = "GPS"
		case a.ApproachArm:
			latArm = "LOC"
		}
		switch {
		case a.AltitudeHold:
			vert = "ALT " + strconv.Itoa(int(a.AltitudeLock)) + "FT"
		case a.VsHold:
			vert = "VS " + strconv.Itoa(int(a.VerticalHoldLock)) + "FPM"
		case a.FLC:
			vert = "FLC"
			if a.AirspeedTarget > 0 {
				vert += " " + strconv.Itoa(int(math.Round(float64(a.AirspeedTarget)))) + "KT"
			}
		default:
			vert = "PIT"
		}
		switch {
		case a.AltitudeArm:
			vertArm = "ALTS"
		case a.ApproachArm && st.cdi.GSOK:
			vertArm = "GS"
		}
		mid = "FD"
		if a.Master {
			mid = "AP"
		}
	} else {
		return
	}
	c.Fill(r, barBg)
	c.Rect(r, barLine)
	c.Text(r.Min.X+8, r.Min.Y+3, lat, efis.Green, fBody)
	c.Text(r.Min.X+70, r.Min.Y+3, latArm, efis.White, fBody)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+3, mid, efis.Green, fBody)
	c.TextR(r.Max.X-8, r.Min.Y+3, vert, efis.Green, fBody)
	c.TextR(r.Max.X-8-gfx.TextW(vert, fBody)-14, r.Min.Y+3, vertArm, efis.White, fBody)
}
