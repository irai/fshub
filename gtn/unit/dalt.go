package unit

import (
	"fmt"
	"image"
	"math"

	"github.com/irai/fshub/gns/gfx"
)

// ---- DALT / TAS / Winds (guide 14.6) ----

// daltInputs: indicated altitude, altimeter setting, calibrated airspeed,
// total air temperature, track, heading and ground speed. ok marks values
// entered.
type daltInputs struct {
	altFt, baroIn, casKt, tatC, trk, hdg, gsKt float64
	ok                                         [7]bool
}

type daltPage struct{ computed bool }

func (p *daltPage) title() string { return "DALT / TAS / Winds" }

func (p *daltPage) keys(u *Unit) frameKeys {
	if p.computed {
		return frameKeys{right: []*softKey{{label: "Edit Input\nData", fn: func() { p.computed = false }}}}
	}
	return frameKeys{right: []*softKey{{label: "Compute\nData", fn: func() { p.computed = true }}}}
}

// geometry (trainer, scaled)
var daltKeys = [7]image.Rectangle{
	image.Rect(214, 34, 332, 94), image.Rect(351, 34, 467, 94), // Indicated ALT, BARO
	image.Rect(214, 105, 332, 165), image.Rect(351, 105, 467, 165), // CAS, TAT
	image.Rect(78, 176, 195, 244), image.Rect(214, 176, 332, 244), image.Rect(351, 176, 467, 244), // TRK, HDG, GS
}

var daltSensor = image.Rect(78, 105, 195, 165)

func (p *daltPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	utilTitle(c, r, iconDALT, "DALT / TAS / Winds")
	in := &u.dalt
	if p.computed {
		p.drawResults(u, c, r)
		return
	}
	for i, s := range []string{"FOR PLANNING", "PURPOSES", "ONLY"} {
		c.TextC(daltSensor.Min.X+daltSensor.Dx()/2, r.Min.Y+38+i*16, s, label, gfx.Label)
	}
	// no air data in the simulator interface: sensor data is unavailable
	u.toggleKey(c, daltSensor, "Use Sensor\nData", false, false, nil)

	type field struct {
		lbl, unit, format string
		max               int
		signed            bool
		v                 *float64
		scale             float64 // digits / scale = value
		show              string  // printf format
		blank             string
		to                func(float64) float64 // stored to shown units (nil: same)
		from              func(float64) float64
	}
	spd := func(v float64) float64 { return v * u.distK() }
	spdBack := func(v float64) float64 { return v / u.distK() }
	fields := []field{
		{"Indicated ALT", "FT", "", 5, true, &in.altFt, 1, "%.0f", "_____", nil, nil},
		{"BARO", "IN", "##.##", 0, false, &in.baroIn, 100, "%.2f", "__.__", nil, nil},
		{"CAS", u.spdU(), "", 3, false, &in.casKt, 1, "%.0f", "___", spd, spdBack},
		{"TAT", u.tempU(), "", 3, true, &in.tatC, 1, "%.0f", "___", u.toTemp, u.fromTemp},
		{"TRK", "°", "", 3, false, &in.trk, 1, "%03.0f", "___", nil, nil},
		{"HDG", "°", "", 3, false, &in.hdg, 1, "%03.0f", "___", nil, nil},
		{"Ground Speed", u.spdU(), "", 3, false, &in.gsKt, 1, "%.0f", "___", spd, spdBack},
	}
	for i, f := range fields {
		val := f.blank
		if f.to == nil {
			f.to, f.from = func(v float64) float64 { return v }, func(v float64) float64 { return v }
		}
		if in.ok[i] {
			val = fmt.Sprintf(f.show, f.to(*f.v))
		}
		i, f := i, f
		u.valueKey(c, daltKeys[i], f.lbl, val, f.unit, true, func() {
			cur := ""
			if in.ok[i] {
				cur = fmt.Sprintf("%.0f", math.Abs(f.to(*f.v)*f.scale))
			}
			np := newNumPage(f.lbl, f.unit, f.format, f.max, cur, func(d string, neg bool) {
				v := float64(atoi(d)) / f.scale
				if neg {
					v = -v
				}
				if (i == 4 || i == 5) && v >= 360 {
					return
				}
				*f.v, in.ok[i] = f.from(v), true
			})
			np.signed = f.signed
			np.neg = in.ok[i] && f.to(*f.v) < 0
			u.push(np)
		})
	}
}

// daltResult holds the computed values.
type daltResult struct {
	densityAltFt, tasKt    float64
	windFrom, windKt       float64
	headwindKt             float64 // positive: headwind
	hasDALT, hasTAS, hasWx bool
}

// computeDALT: pressure altitude from the altimeter setting; the static
// temperature from TAT (compressibility heating removed); density altitude
// from pressure altitude and the temperature's deviation from standard;
// TAS from CAS by the density ratio; the wind as the ground vector minus
// the air vector.
func computeDALT(in daltInputs) daltResult {
	var res daltResult
	if !(in.ok[0] && in.ok[1] && in.ok[3]) {
		return res
	}
	pa := in.altFt + (29.92-in.baroIn)*1000
	tatK := in.tatC + 273.15
	satK := tatK
	if in.ok[2] {
		// TAS ~ CAS*sqrt(1/sigma); SAT = TAT - TAS^2/(2 cp); iterate
		for i := 0; i < 5; i++ {
			tas := tasFrom(in.casKt, pa, satK)
			v := tas * 0.514444 // m/s
			satK = tatK - v*v/(2*1005)
		}
	}
	isa := 15 - 1.98*pa/1000
	res.densityAltFt = pa + 120*((satK-273.15)-isa)
	res.hasDALT = true
	if in.ok[2] {
		res.tasKt = tasFrom(in.casKt, pa, satK)
		res.hasTAS = true
	}
	if res.hasTAS && in.ok[4] && in.ok[5] && in.ok[6] {
		rad := math.Pi / 180
		ax, ay := res.tasKt*math.Sin(in.hdg*rad), res.tasKt*math.Cos(in.hdg*rad)
		gx, gy := in.gsKt*math.Sin(in.trk*rad), in.gsKt*math.Cos(in.trk*rad)
		wx, wy := gx-ax, gy-ay // wind blowing towards
		res.windKt = math.Hypot(wx, wy)
		res.windFrom = math.Mod(math.Atan2(-wx, -wy)/rad+360, 360)
		// component along the heading: negative of the tailwind
		res.headwindKt = -(wx*math.Sin(in.hdg*rad) + wy*math.Cos(in.hdg*rad))
		res.hasWx = true
	}
	return res
}

// tasFrom converts calibrated airspeed at pressure altitude paFt and static
// temperature tK to true airspeed (density ratio, low speed).
func tasFrom(casKt, paFt, tK float64) float64 {
	pRatio := math.Pow(1-6.8756e-6*paFt, 5.2559)
	sigma := pRatio / (tK / 288.15)
	if sigma <= 0 {
		return 0
	}
	return casKt / math.Sqrt(sigma)
}

func (p *daltPage) drawResults(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	res := computeDALT(u.dalt)
	cx := r.Min.X + r.Dx()/2
	stat := func(x, y int, lbl, val, unit string) {
		c.TextC(x, y, lbl, label, gfx.Body)
		drawValueUnit(c, x, y+20, val, unit, white, gfx.Ident, 1)
	}
	da, tas, wind, hw := "_____", "___", "___° / __", "__"
	if res.hasDALT {
		da = fmt.Sprintf("%.0f", res.densityAltFt)
	}
	if res.hasTAS {
		tas = u.fmtSpd(res.tasKt)
	}
	hwLabel := "Head Wind"
	if res.hasWx {
		wind = fmt.Sprintf("%03.0f° / %s", res.windFrom, u.fmtSpd(res.windKt))
		hw = u.fmtSpd(math.Abs(res.headwindKt))
		if res.headwindKt < 0 {
			hwLabel = "Tail Wind"
		}
	}
	stat(cx-100, r.Min.Y+40, "Density ALT", da, "FT")
	stat(cx+100, r.Min.Y+40, "TAS", tas, u.spdU())
	stat(cx-100, r.Min.Y+120, "Wind", wind, u.spdU())
	stat(cx+100, r.Min.Y+120, hwLabel, hw, u.spdU())
	if !res.hasDALT {
		c.TextC(cx, r.Max.Y-30, "Enter Indicated ALT, BARO and TAT", label, gfx.Body)
	}
}
