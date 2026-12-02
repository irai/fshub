package gdu1210

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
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
		e = efis.NoEngine()
	}
	x0 := b.Min.X
	fl := flashOn(st.now)
	if pr.HasMAP {
		dial(c, float64(x0+82), 74, 66, pr.MAPRange, e.MAPInHg, "MAP", "IN", 1, white, fl)
		dial(c, float64(x0+82), 238, 72, pr.RPMRange, e.RPM, "RPM", "", 0, green, fl)
	} else {
		// fixed-pitch propeller: the tachometer alone, larger
		dial(c, float64(x0+82), 150, 78, pr.RPMRange, e.RPM, "RPM", "", 0, green, fl)
	}
	ffTape(c, image.Rect(x0+168, 8, b.Max.X-4, 314), pr.FFRange, e.FFGPH)

	low := image.Rect(x0+4, 320, b.Max.X-4, b.Max.Y-2)
	c.FillRound(low, 6, eisPanel)
	y := low.Min.Y + 6
	egtBar(c, image.Rect(low.Min.X+8, y, low.Max.X-8, y+62), pr.EGT, e.EGTF)
	y += 70
	for _, g := range []struct {
		name string
		g    gauge
		v    float64
		dp   int
	}{{"Oil PSI", pr.OilPSI, e.OilPSI, 0}, {"Oil °F", pr.OilF, e.OilF, 0}, {"Fuel PSI", pr.FuelPSI, e.FuelPSI, 1}} {
		hbar(c, image.Rect(low.Min.X+8, y, low.Max.X-8, y+58), g.name, g.g, g.v, g.dp, fl)
		y += 64
	}
	efis.FuelQty(c, image.Rect(low.Min.X+8, y, low.Max.X-8, y+120), pr.EngineProfile, st.afr, st.afrOK)
	y += 124
	elec(c, image.Rect(low.Min.X+8, y, low.Max.X-8, low.Max.Y-4), st)
	if !st.engOK {
		// no engine data, or flagged failed: red X over the engine
		// gauges (PG section 10)
		failX(c, image.Rect(x0+8, 8, b.Max.X-8, 312), "ENGINE")
		failX(c, image.Rect(low.Min.X+8, low.Min.Y+6, low.Max.X-8, low.Min.Y+258), "")
	}
}

// The gauges are the shared ones (efis/engine.go).
var (
	valueText  = efis.ValueText
	bandColour = efis.BandColour
	dial       = efis.Dial
	ffTape     = efis.FFTape
	egtBar     = efis.EGTBar
	hbar       = efis.HBar
)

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
