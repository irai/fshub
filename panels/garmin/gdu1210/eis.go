package gdu1210

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
)

// drawEIS draws the engine indication strip for a piston single (PG section 9,
// 9-20): manifold pressure and RPM dials, the fuel flow tape, EGT, oil
// pressure and temperature, fuel pressure, fuel quantity and the
// electrical readouts. Values the bus does not carry yet show dashes.
func drawEIS(c *gfx.Canvas, st state) {
	b := c.Bounds()
	c.Fill(b, eisBg)
	pr := st.profile
	var e engine
	if st.engOK {
		e = st.eng[0]
	} else {
		n := math.NaN()
		e = engine{rpm: n, mapInHg: n, ffGPH: n, egtF: n, chtF: n, oilPSI: n, oilF: n, fuelPSI: n}
	}
	x0 := b.Min.X
	fl := flashOn(st.now)
	if pr.hasMAP {
		dial(c, float64(x0+82), 74, 66, pr.mapRange, e.mapInHg, "MAP", "IN", 1, white, fl)
		dial(c, float64(x0+82), 238, 72, pr.rpmRange, e.rpm, "RPM", "", 0, green, fl)
	} else {
		// fixed-pitch propeller: the tachometer alone, larger
		dial(c, float64(x0+82), 150, 78, pr.rpmRange, e.rpm, "RPM", "", 0, green, fl)
	}
	ffTape(c, image.Rect(x0+168, 8, b.Max.X-4, 314), pr.ffRange, e.ffGPH)

	low := image.Rect(x0+4, 320, b.Max.X-4, b.Max.Y-2)
	c.FillRound(low, 6, eisPanel)
	y := low.Min.Y + 6
	egtBar(c, image.Rect(low.Min.X+8, y, low.Max.X-8, y+62), pr.egt, e.egtF)
	y += 70
	for _, g := range []struct {
		name string
		g    gauge
		v    float64
		dp   int
	}{{"Oil PSI", pr.oilPSI, e.oilPSI, 0}, {"Oil °F", pr.oilF, e.oilF, 0}, {"Fuel PSI", pr.fuelPSI, e.fuelPSI, 1}} {
		hbar(c, image.Rect(low.Min.X+8, y, low.Max.X-8, y+58), g.name, g.g, g.v, g.dp, fl)
		y += 64
	}
	fuelQty(c, image.Rect(low.Min.X+8, y, low.Max.X-8, y+120), pr, st)
	y += 124
	elec(c, image.Rect(low.Min.X+8, y, low.Max.X-8, low.Max.Y-4), st)
	if !st.engOK {
		// no engine data, or flagged failed: red X over the engine
		// gauges (PG section 10)
		failX(c, image.Rect(x0+8, 8, b.Max.X-8, 312), "ENGINE")
		failX(c, image.Rect(low.Min.X+8, low.Min.Y+6, low.Max.X-8, low.Min.Y+258), "")
	}
}

// valueText formats an engine value, or dashes when unknown.
func valueText(v float64, dp int) string {
	if math.IsNaN(v) {
		if dp > 0 {
			return "--.-"
		}
		return "---"
	}
	return strconv.FormatFloat(v, 'f', dp, 64)
}

// bandColour is the colour of the band v is in. Beyond a red line at
// either end of the scale it is red; elsewhere outside the bands (an idle
// RPM below the green arc, say) it is white.
func bandColour(g gauge, v float64) color.Color {
	for _, b := range g.bands {
		if v >= b.from && v <= b.to {
			return b.col
		}
	}
	if n := len(g.bands); n > 0 {
		if first := g.bands[0]; v < first.from && first.col == red {
			return red
		}
		if last := g.bands[n-1]; v > last.to && last.col == red {
			return red
		}
	}
	return white
}

// dial draws a round gauge (MAP, RPM) on a 260° arc with its coloured
// bands, a needle and the digital value below.
func dial(c *gfx.Canvas, cx, cy, r float64, g gauge, v float64, name, unit string, dp int, numCol color.Color, flash bool) {
	const a0, sweep = -130.0, 260.0
	ang := func(x float64) float64 {
		f := (x - g.min) / (g.max - g.min)
		return a0 + sweep*math.Max(0, math.Min(1, f))
	}
	c.Disc(int(cx), int(cy), int(r)+4, color.RGBA{0x50, 0x52, 0x58, 0xff})
	c.Disc(int(cx), int(cy), int(r), eisPanel)
	for _, b := range g.bands {
		for a := ang(b.from); a < ang(b.to); a += 1.5 {
			x0, y0 := polar(cx, cy, r-3, a)
			x1, y1 := polar(cx, cy, r-9, a)
			c.ThickLine(int(x0), int(y0), int(x1), int(y1), 3, b.col)
		}
	}
	for t := g.min; t <= g.max+0.001; t += g.ticks {
		x0, y0 := polar(cx, cy, r-2, ang(t))
		x1, y1 := polar(cx, cy, r-14, ang(t))
		c.ThickLine(int(x0), int(y0), int(x1), int(y1), 2, white)
		lab := t
		if g.max > 1000 {
			lab = t / 100
		}
		tx, ty := polar(cx, cy, r-27, ang(t))
		c.TextC(int(tx), int(ty)-gfx.LineH(small)/2, strconv.Itoa(int(lab)), white, small)
	}
	c.TextC(int(cx), int(cy)+8, name, white, small)
	if unit != "" {
		c.TextC(int(cx), int(cy)-24, unit, white, small)
	}
	if !math.IsNaN(v) {
		nx, ny := polar(cx, cy, r-10, ang(v))
		c.ThickLine(int(cx), int(cy), int(nx), int(ny), 3, white)
		c.Disc(int(cx), int(cy), 5, white)
		col := numCol
		if bc := bandColour(g, v); bc == red || bc == yellow {
			col = bc
		}
		s := valueText(v, dp)
		col = exceed(c, int(cx)-gfx.TextW(s, big)/2, int(cy+r*0.38), s, big, col, flash)
		c.TextC(int(cx), int(cy+r*0.38), s, col, big)
	} else {
		c.TextC(int(cx), int(cy+r*0.38), valueText(v, dp), white, big)
	}
}

// ffTape draws the fuel flow vertical tape with a pointer and the value
// in GPH below.
func ffTape(c *gfx.Canvas, r image.Rectangle, g gauge, v float64) {
	c.FillRound(r, 6, eisPanel)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+4, "FF", white, body)
	top, bot := float64(r.Min.Y+34), float64(r.Max.Y-74)
	y := func(x float64) float64 { return bot - (x-g.min)/(g.max-g.min)*(bot-top) }
	sx := r.Min.X + 30
	c.ThickLine(sx, int(top), sx, int(bot), 2, white)
	for t := g.min; t <= g.max+0.001; t += g.ticks {
		yy := int(y(t))
		c.ThickLine(sx, yy, sx+8, yy, 2, white)
		c.Text(sx+12, yy-gfx.LineH(small)/2, strconv.Itoa(int(t)), white, small)
	}
	if !math.IsNaN(v) {
		yy := y(math.Max(g.min, math.Min(g.max, v)))
		tri(c, float64(sx)-2, yy, float64(sx)-18, yy-9, float64(sx)-18, yy+9, white)
	}
	c.TextC(r.Min.X+r.Dx()/2, r.Max.Y-66, "GPH", white, body)
	c.TextC(r.Min.X+r.Dx()/2, r.Max.Y-40, valueText(v, 1), white, mid)
}

// egtBar draws the EGT bar: a scale of 50 °F divisions with a pointer and
// the value.
func egtBar(c *gfx.Canvas, r image.Rectangle, g gauge, v float64) {
	c.Text(r.Min.X, r.Min.Y, "EGT 50 °F/DIV", white, body)
	c.TextR(r.Max.X, r.Min.Y, valueText(v, 0), white, body)
	y := r.Min.Y + 40
	c.ThickLine(r.Min.X, y, r.Max.X, y, 2, white)
	n := int((g.max - g.min) / g.ticks)
	for i := 0; i <= n; i++ {
		x := r.Min.X + i*r.Dx()/n
		c.ThickLine(x, y-6, x, y+6, 2, white)
	}
	if !math.IsNaN(v) {
		f := math.Max(0, math.Min(1, (v-g.min)/(g.max-g.min)))
		x := float64(r.Min.X) + f*float64(r.Dx())
		pointer(c, x, float64(y)-8)
	}
}

// pointer draws the white pentagon pointer of the bar gauges, its tip at
// (x, y).
func pointer(c *gfx.Canvas, x, y float64) {
	p := [][2]float64{{x, y}, {x + 8, y - 8}, {x + 8, y - 20}, {x - 8, y - 20}, {x - 8, y - 8}}
	c.FillPoly(p, white)
	outline(c, p, 1, black)
}

// hbar draws a horizontal bar gauge with coloured bands, a pointer and the
// value coloured by its band.
func hbar(c *gfx.Canvas, r image.Rectangle, name string, g gauge, v float64, dp int, flash bool) {
	c.HLine(r.Min.X, r.Max.X, r.Min.Y-3, darkGrey)
	c.Text(r.Min.X, r.Min.Y, name, white, body)
	y := r.Min.Y + 40
	bx1 := r.Max.X - 64
	xf := func(x float64) int {
		return r.Min.X + int(math.Max(0, math.Min(1, (x-g.min)/(g.max-g.min)))*float64(bx1-r.Min.X))
	}
	c.ThickLine(r.Min.X, y, bx1, y, 2, white)
	for _, b := range g.bands {
		x0, x1 := xf(b.from), xf(b.to)
		if b.col == red {
			c.ThickLine(x0+1, y-8, x0+1, y+8, 4, red)
			continue
		}
		c.Fill(image.Rect(x0, y-2, x1, y+3), b.col)
	}
	col := color.Color(white)
	if !math.IsNaN(v) {
		pointer(c, float64(xf(v)), float64(y)-4)
		col = bandColour(g, v)
	}
	s := valueText(v, dp)
	col = exceed(c, r.Max.X-gfx.TextW(s, mid), y-gfx.LineH(mid)+4, s, mid, col, flash)
	c.TextR(r.Max.X, y-gfx.LineH(mid)+4, s, col, mid)
}

// exceed marks a reading beyond a red line (PG section 9: exceedances
// flash): while flash is on, a red box behind the value and the value in
// white. It returns the colour to draw the value in.
func exceed(c *gfx.Canvas, x, y int, s string, size int, col color.Color, flash bool) color.Color {
	if col != red || !flash {
		return col
	}
	c.Fill(image.Rect(x-4, y-1, x+gfx.TextW(s, size)+4, y+gfx.LineH(size)+1), red)
	return white
}

// tankGal returns one tank's quantity from AIRFRAME.
func tankGal(a labels.AirframeRec, which int) float64 {
	switch which {
	case tankLeftMain:
		return float64(a.LeftMainGal)
	case tankRightMain:
		return float64(a.RightMainGal)
	case tankLeftAux:
		return float64(a.LeftAuxGal)
	case tankRightAux:
		return float64(a.RightAuxGal)
	case tankCenter:
		return float64(a.CenterGal)
	}
	return 0
}

// lowFuelFraction is where a tank bar turns yellow, then red at a
// quarter of that: the usual low fuel caution and warning levels.
const lowFuelFraction = 0.2

// fuelQty draws the fuel quantity bars, one per tank, filled to the
// quantity with the value above (PG section 9). Without AIRFRAME the bars
// are empty with dashes.
func fuelQty(c *gfx.Canvas, r image.Rectangle, pr profile, st state) {
	c.HLine(r.Min.X, r.Max.X, r.Min.Y-3, darkGrey)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y, "Fuel Quantity GAL", white, body)
	n := len(pr.tanks)
	w := r.Dx() / n
	for i, t := range pr.tanks {
		x := r.Min.X + i*w + w/2
		bar := image.Rect(x-9, r.Min.Y+42, x+9, r.Max.Y-24)
		c.Fill(bar, color.RGBA{0x18, 0x1c, 0x22, 0xff})
		txt := "--"
		if st.afrOK {
			g := tankGal(st.afr, t.which)
			f := math.Max(0, math.Min(1, g/pr.tankGal))
			col := color.Color(color.RGBA{0x60, 0xb8, 0xf0, 0xff})
			switch {
			case f < lowFuelFraction/4:
				col = red
			case f < lowFuelFraction:
				col = yellow
			}
			top := bar.Max.Y - int(f*float64(bar.Dy()))
			c.Fill(image.Rect(bar.Min.X, top, bar.Max.X, bar.Max.Y), col)
			txt = strconv.Itoa(int(math.Round(g)))
		}
		c.Rect(bar, grey)
		c.TextC(x, r.Min.Y+20, txt, white, body)
		c.TextC(x, r.Max.Y-20, t.label, white, small)
	}
}

// elec draws the alternator and battery ammeters and the bus voltmeter
// (PG section 9). Dashes without AIRFRAME.
func elec(c *gfx.Canvas, r image.Rectangle, st state) {
	c.HLine(r.Min.X, r.Max.X, r.Min.Y-3, darkGrey)
	alt, bat, volts := "--A", "--A", "--.-V"
	vcol := color.Color(white)
	if st.afrOK {
		alt = strconv.Itoa(int(math.Round(float64(st.afr.AltAmps)))) + "A"
		bat = strconv.Itoa(int(math.Round(float64(st.afr.BatAmps)))) + "A"
		v := float64(st.afr.BusVolts)
		volts = strconv.FormatFloat(v, 'f', 1, 64) + "V"
		if v < 25 || v > 30.5 { // a 28 V system outside its normal range
			vcol = yellow
		}
		if v < 1 {
			vcol = red
		}
	}
	c.Text(r.Min.X, r.Min.Y+2, alt, white, mid)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+6, "ALT  BAT", white, body)
	c.TextR(r.Max.X, r.Min.Y+2, bat, white, mid)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+34, "BUS", white, body)
	c.TextR(r.Max.X, r.Min.Y+30, volts, vcol, mid)
}
