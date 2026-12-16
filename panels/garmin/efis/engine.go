package efis

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
)

// Engine indication shared by the Garmin displays with an EIS: the
// engine in display units, the gauge ranges of each aircraft type and the
// gauges themselves (TXi PG section 9; GI 275 PG section 8).

// Engine is one engine in display units. Values the sender does not have
// are NaN and show as dashes.
type Engine struct {
	RPM                   float64
	MAPInHg               float64
	FFGPH                 float64
	EGTF, CHTF            float64
	OilPSI, OilF, FuelPSI float64
	VacInHg               float64 // suction: the 0..1 gauge position over 0 to 8 inHg
}

// NoEngine is an engine with every value unknown.
func NoEngine() Engine {
	n := math.NaN()
	return Engine{RPM: n, MAPInHg: n, FFGPH: n, EGTF: n, CHTF: n, OilPSI: n, OilF: n, FuelPSI: n, VacInHg: n}
}

// EngineFrom converts an ENGINES item. With Units set it uses the real
// units. Older senders only have 0..1 gauge positions for oil, fuel flow
// and EGT over the MSFS binding's fixed ranges (msfs/vars.go), so those
// are scaled back and the rest is unknown.
func EngineFrom(e labels.EngineRec) Engine {
	nan := math.NaN()
	if e.Units {
		return Engine{RPM: float64(e.RPM), MAPInHg: float64(e.ManifoldInHg), FFGPH: float64(e.FuelFlowGPH),
			EGTF: float64(e.EGTF), CHTF: float64(e.CHTF), OilPSI: float64(e.OilPSI), OilF: float64(e.OilF),
			FuelPSI: float64(e.FuelPSI), VacInHg: float64(e.Vacuum) * 8}
	}
	return Engine{
		RPM:     float64(e.RPM),
		MAPInHg: nan,
		FFGPH:   float64(e.FuelFlow) * 20,     // 0..20 GPH
		EGTF:    float64(e.EGT)*2000 - 459.67, // 0..2000 °R
		CHTF:    nan,
		OilPSI:  float64(e.OilPressure) * 120,               // 0..120 psi
		OilF:    (40+float64(e.OilTemperature)*80)*9/5 + 32, // 40..120 °C
		FuelPSI: nan,
	}
}

// Gauge is an engine instrument's scale and its coloured ranges.
type Gauge struct {
	Min, Max float64
	Bands    []Band
	Ticks    float64 // major tick spacing
}

// ok reports whether the gauge has a scale to draw: a zero Gauge (no
// profile) has none, and its tick loop would never end.
func (g Gauge) ok() bool { return g.Max > g.Min && g.Ticks > 0 }

// Band is a coloured range of a gauge.
type Band struct {
	From, To float64
	Col      color.Color
}

// Tank names a fuel tank bar and the AIRFRAME field it shows.
type Tank struct {
	Label string
	Which int // TankLeftMain...
}

// Fuel tanks, as AIRFRAME fields.
const (
	TankLeftMain = iota
	TankRightMain
	TankLeftAux
	TankRightAux
	TankCenter
)

// TankGal returns one tank's quantity from AIRFRAME.
func TankGal(a labels.AirframeRec, which int) float64 {
	switch which {
	case TankLeftMain:
		return float64(a.LeftMainGal)
	case TankRightMain:
		return float64(a.RightMainGal)
	case TankLeftAux:
		return float64(a.LeftAuxGal)
	case TankRightAux:
		return float64(a.RightAuxGal)
	case TankCenter:
		return float64(a.CenterGal)
	}
	return 0
}

// EngineProfile is the engine side of an installation: the gauge ranges
// and the fuel tanks. The real unit takes them from its configuration;
// here EngineFor picks them by the flight instrument profile's name. The
// numbers are the usual published limits for each type, rounded; they
// are for the display only.
type EngineProfile struct {
	HasMAP                     bool // constant-speed propeller: a MAP gauge
	MAPRange, RPMRange         Gauge
	FFRange                    Gauge
	EGT, OilPSI, OilF, FuelPSI Gauge
	CHT                        Gauge
	Tanks                      []Tank
	TankGal                    float64 // full scale of each tank bar
}

// chtGauge is the cylinder head temperature scale of a piston single.
var chtGauge = Gauge{Min: 100, Max: 500, Bands: []Band{{100, 150, White}, {150, 435, Green}, {435, 460, Yellow}, {460, 463, Red}}}

// DefaultEngine is the fallback: a high-performance single, like the TXi
// trainer's aircraft.
var DefaultEngine = EngineProfile{
	HasMAP:   true,
	MAPRange: Gauge{Min: 10, Max: 35, Ticks: 5, Bands: []Band{{15, 29.6, Green}, {29.6, 30.1, Red}}},
	RPMRange: Gauge{Min: 0, Max: 2800, Ticks: 500, Bands: []Band{{1000, 2600, Green}, {2600, 2700, Red}}},
	FFRange:  Gauge{Min: 0, Max: 30, Ticks: 5},
	EGT:      Gauge{Min: 1100, Max: 1650, Ticks: 50},
	OilPSI:   Gauge{Min: 0, Max: 110, Bands: []Band{{10, 12, Red}, {12, 30, Yellow}, {30, 60, Green}, {60, 100, Green}, {100, 102, Red}}},
	OilF:     Gauge{Min: 75, Max: 250, Bands: []Band{{75, 100, White}, {100, 240, Green}, {240, 243, Red}}},
	FuelPSI:  Gauge{Min: 0, Max: 40, Bands: []Band{{3, 4, Red}, {4, 12, Yellow}, {12, 34, Green}, {34, 35, Red}}},
	CHT:      chtGauge,
	Tanks:    []Tank{{"AUX1", TankLeftAux}, {"MAIN", TankLeftMain}, {"MAIN", TankRightMain}, {"AUX2", TankRightAux}},
	TankGal:  40,
}

var twoTanks = []Tank{{"LEFT", TankLeftMain}, {"RIGHT", TankRightMain}}

// engines are the engine profiles, by Profile name.
var engines = map[string]EngineProfile{
	"C172": {
		RPMRange: Gauge{Min: 0, Max: 2800, Ticks: 500, Bands: []Band{{1000, 2700, Green}, {2700, 2750, Red}}},
		FFRange:  Gauge{Min: 0, Max: 20, Ticks: 5},
		EGT:      Gauge{Min: 1100, Max: 1650, Ticks: 50},
		OilPSI:   Gauge{Min: 0, Max: 115, Bands: []Band{{20, 22, Red}, {22, 50, Yellow}, {50, 90, Green}, {90, 115, Yellow}, {115, 117, Red}}},
		OilF:     Gauge{Min: 75, Max: 250, Bands: []Band{{75, 100, White}, {100, 245, Green}, {245, 248, Red}}},
		FuelPSI:  Gauge{Min: 0, Max: 10, Bands: []Band{{0.5, 0.6, Red}, {0.6, 2, Yellow}, {2, 6, Green}, {6, 8, Yellow}, {8, 8.1, Red}}},
		CHT:      chtGauge,
		Tanks:    twoTanks, TankGal: 28},
	"SR22": {HasMAP: true,
		MAPRange: Gauge{Min: 10, Max: 30, Ticks: 5, Bands: []Band{{13, 29.5, Green}, {29.5, 30, Red}}},
		RPMRange: Gauge{Min: 0, Max: 2800, Ticks: 500, Bands: []Band{{500, 2700, Green}, {2700, 2750, Red}}},
		FFRange:  Gauge{Min: 0, Max: 30, Ticks: 5},
		EGT:      Gauge{Min: 1100, Max: 1650, Ticks: 50},
		OilPSI:   Gauge{Min: 0, Max: 100, Bands: []Band{{10, 12, Red}, {12, 30, Yellow}, {30, 60, Green}, {60, 100, Yellow}, {100, 102, Red}}},
		OilF:     Gauge{Min: 75, Max: 250, Bands: []Band{{75, 100, White}, {100, 240, Green}, {240, 243, Red}}},
		FuelPSI:  Gauge{Min: 0, Max: 40, Bands: []Band{{3, 4, Red}, {4, 12, Yellow}, {12, 34, Green}, {34, 35, Red}}},
		CHT:      chtGauge,
		Tanks:    twoTanks, TankGal: 46},
	"PA-28": {
		RPMRange: Gauge{Min: 0, Max: 2800, Ticks: 500, Bands: []Band{{500, 2700, Green}, {2700, 2750, Red}}},
		FFRange:  Gauge{Min: 0, Max: 20, Ticks: 5},
		EGT:      Gauge{Min: 1100, Max: 1650, Ticks: 50},
		OilPSI:   Gauge{Min: 0, Max: 115, Bands: []Band{{25, 27, Red}, {25, 60, Yellow}, {60, 90, Green}, {90, 100, Yellow}, {100, 102, Red}}},
		OilF:     Gauge{Min: 75, Max: 250, Bands: []Band{{75, 100, White}, {100, 245, Green}, {245, 248, Red}}},
		FuelPSI:  Gauge{Min: 0, Max: 10, Bands: []Band{{0.5, 0.6, Red}, {0.6, 2, Yellow}, {2, 6, Green}, {6, 8, Yellow}, {8, 8.1, Red}}},
		CHT:      chtGauge,
		Tanks:    twoTanks, TankGal: 24},
	"DA40": {
		RPMRange: Gauge{Min: 0, Max: 2800, Ticks: 500, Bands: []Band{{500, 2400, Green}, {2400, 2450, Red}}},
		FFRange:  Gauge{Min: 0, Max: 20, Ticks: 5},
		EGT:      Gauge{Min: 1100, Max: 1650, Ticks: 50},
		OilPSI:   Gauge{Min: 0, Max: 115, Bands: []Band{{25, 27, Red}, {25, 55, Yellow}, {55, 95, Green}, {95, 115, Yellow}, {115, 117, Red}}},
		OilF:     Gauge{Min: 75, Max: 250, Bands: []Band{{75, 100, White}, {100, 245, Green}, {245, 248, Red}}},
		FuelPSI:  Gauge{Min: 0, Max: 40, Bands: []Band{{3, 4, Red}, {4, 12, Yellow}, {12, 34, Green}, {34, 35, Red}}},
		CHT:      chtGauge,
		Tanks:    twoTanks, TankGal: 20},
	"G36": {HasMAP: true,
		MAPRange: DefaultEngine.MAPRange, RPMRange: DefaultEngine.RPMRange, FFRange: DefaultEngine.FFRange,
		EGT: DefaultEngine.EGT, OilPSI: DefaultEngine.OilPSI, OilF: DefaultEngine.OilF, FuelPSI: DefaultEngine.FuelPSI,
		CHT:   chtGauge,
		Tanks: twoTanks, TankGal: 37},
}

// EngineFor is the engine profile for a flight instrument profile name.
func EngineFor(name string) EngineProfile {
	if p, ok := engines[name]; ok {
		return p
	}
	return DefaultEngine
}

// EISPanel is the background of the engine gauges.
var EISPanel = color.RGBA{0x06, 0x06, 0x08, 0xff}

// ValueText formats an engine value, or dashes when unknown.
func ValueText(v float64, dp int) string {
	if math.IsNaN(v) {
		if dp > 0 {
			return "--.-"
		}
		return "---"
	}
	return strconv.FormatFloat(v, 'f', dp, 64)
}

// BandColour is the colour of the band v is in. Beyond a red line at
// either end of the scale it is red; elsewhere outside the bands (an idle
// RPM below the green arc, say) it is white.
func BandColour(g Gauge, v float64) color.Color {
	for _, b := range g.Bands {
		if v >= b.From && v <= b.To {
			return b.Col
		}
	}
	if n := len(g.Bands); n > 0 {
		if first := g.Bands[0]; v < first.From && first.Col == Red {
			return Red
		}
		if last := g.Bands[n-1]; v > last.To && last.Col == Red {
			return Red
		}
	}
	return White
}

// Dial draws a round gauge (MAP, RPM) on a 260° arc with its coloured
// bands, a needle and the digital value below.
func Dial(c *gfx.Canvas, cx, cy, r float64, g Gauge, v float64, name, unit string, dp int, numCol color.Color, flash bool) {
	if !g.ok() {
		return
	}
	const a0, sweep = -130.0, 260.0
	ang := func(x float64) float64 {
		f := (x - g.Min) / (g.Max - g.Min)
		return a0 + sweep*math.Max(0, math.Min(1, f))
	}
	c.Disc(int(cx), int(cy), int(r)+4, color.RGBA{0x50, 0x52, 0x58, 0xff})
	c.Disc(int(cx), int(cy), int(r), EISPanel)
	for _, b := range g.Bands {
		for a := ang(b.From); a < ang(b.To); a += 1.5 {
			x0, y0 := Polar(cx, cy, r-3, a)
			x1, y1 := Polar(cx, cy, r-9, a)
			c.ThickLine(int(x0), int(y0), int(x1), int(y1), 3, b.Col)
		}
	}
	for t := g.Min; t <= g.Max+0.001; t += g.Ticks {
		x0, y0 := Polar(cx, cy, r-2, ang(t))
		x1, y1 := Polar(cx, cy, r-14, ang(t))
		c.ThickLine(int(x0), int(y0), int(x1), int(y1), 2, White)
		lab := t
		if g.Max > 1000 {
			lab = t / 100
		}
		tx, ty := Polar(cx, cy, r-27, ang(t))
		c.TextC(int(tx), int(ty)-gfx.LineH(Small)/2, strconv.Itoa(int(lab)), White, Small)
	}
	c.TextC(int(cx), int(cy)+8, name, White, Small)
	if unit != "" {
		c.TextC(int(cx), int(cy)-24, unit, White, Small)
	}
	if !math.IsNaN(v) {
		nx, ny := Polar(cx, cy, r-10, ang(v))
		c.ThickLine(int(cx), int(cy), int(nx), int(ny), 3, White)
		c.Disc(int(cx), int(cy), 5, White)
		col := numCol
		if bc := BandColour(g, v); bc == Red || bc == Yellow {
			col = bc
		}
		s := ValueText(v, dp)
		col = Exceed(c, int(cx)-gfx.TextW(s, Big)/2, int(cy+r*0.38), s, Big, col, flash)
		c.TextC(int(cx), int(cy+r*0.38), s, col, Big)
	} else {
		c.TextC(int(cx), int(cy+r*0.38), ValueText(v, dp), White, Big)
	}
}

// FFTape draws the fuel flow vertical tape with a pointer and the value
// in GPH below.
func FFTape(c *gfx.Canvas, r image.Rectangle, g Gauge, v float64) {
	if !g.ok() {
		return
	}
	c.FillRound(r, 6, EISPanel)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+4, "FF", White, Body)
	top, bot := float64(r.Min.Y+34), float64(r.Max.Y-74)
	y := func(x float64) float64 { return bot - (x-g.Min)/(g.Max-g.Min)*(bot-top) }
	sx := r.Min.X + 30
	c.ThickLine(sx, int(top), sx, int(bot), 2, White)
	for t := g.Min; t <= g.Max+0.001; t += g.Ticks {
		yy := int(y(t))
		c.ThickLine(sx, yy, sx+8, yy, 2, White)
		c.Text(sx+12, yy-gfx.LineH(Small)/2, strconv.Itoa(int(t)), White, Small)
	}
	if !math.IsNaN(v) {
		yy := y(math.Max(g.Min, math.Min(g.Max, v)))
		Tri(c, float64(sx)-2, yy, float64(sx)-18, yy-9, float64(sx)-18, yy+9, White)
	}
	c.TextC(r.Min.X+r.Dx()/2, r.Max.Y-66, "GPH", White, Body)
	c.TextC(r.Min.X+r.Dx()/2, r.Max.Y-40, ValueText(v, 1), White, Mid)
}

// EGTBar draws the EGT bar: a scale of 50 °F divisions with a pointer and
// the value.
func EGTBar(c *gfx.Canvas, r image.Rectangle, g Gauge, v float64) {
	if !g.ok() {
		return
	}
	c.Text(r.Min.X, r.Min.Y, "EGT 50 °F/DIV", White, Body)
	c.TextR(r.Max.X, r.Min.Y, ValueText(v, 0), White, Body)
	y := r.Min.Y + 40
	c.ThickLine(r.Min.X, y, r.Max.X, y, 2, White)
	n := int((g.Max - g.Min) / g.Ticks)
	for i := 0; i <= n; i++ {
		x := r.Min.X + i*r.Dx()/n
		c.ThickLine(x, y-6, x, y+6, 2, White)
	}
	if !math.IsNaN(v) {
		f := math.Max(0, math.Min(1, (v-g.Min)/(g.Max-g.Min)))
		x := float64(r.Min.X) + f*float64(r.Dx())
		Pointer(c, x, float64(y)-8)
	}
}

// Pointer draws the white pentagon pointer of the bar gauges, its tip at
// (x, y).
func Pointer(c *gfx.Canvas, x, y float64) {
	p := [][2]float64{{x, y}, {x + 8, y - 8}, {x + 8, y - 20}, {x - 8, y - 20}, {x - 8, y - 8}}
	c.FillPoly(p, White)
	Outline(c, p, 1, Black)
}

// HBar draws a horizontal bar gauge with coloured bands, a pointer and the
// value coloured by its band.
func HBar(c *gfx.Canvas, r image.Rectangle, name string, g Gauge, v float64, dp int, flash bool) {
	c.HLine(r.Min.X, r.Max.X, r.Min.Y-3, DarkGrey)
	c.Text(r.Min.X, r.Min.Y, name, White, Body)
	y := r.Min.Y + 40
	bx1 := r.Max.X - 64
	xf := func(x float64) int {
		return r.Min.X + int(math.Max(0, math.Min(1, (x-g.Min)/(g.Max-g.Min)))*float64(bx1-r.Min.X))
	}
	c.ThickLine(r.Min.X, y, bx1, y, 2, White)
	for _, b := range g.Bands {
		x0, x1 := xf(b.From), xf(b.To)
		if b.Col == Red {
			c.ThickLine(x0+1, y-8, x0+1, y+8, 4, Red)
			continue
		}
		c.Fill(image.Rect(x0, y-2, x1, y+3), b.Col)
	}
	col := color.Color(White)
	if !math.IsNaN(v) {
		Pointer(c, float64(xf(v)), float64(y)-4)
		col = BandColour(g, v)
	}
	s := ValueText(v, dp)
	col = Exceed(c, r.Max.X-gfx.TextW(s, Mid), y-gfx.LineH(Mid)+4, s, Mid, col, flash)
	c.TextR(r.Max.X, y-gfx.LineH(Mid)+4, s, col, Mid)
}

// Exceed marks a reading beyond a red line (exceedances flash): while
// flash is on, a red box behind the value and the value in white. It
// returns the colour to draw the value in.
func Exceed(c *gfx.Canvas, x, y int, s string, size int, col color.Color, flash bool) color.Color {
	if col != Red || !flash {
		return col
	}
	c.Fill(image.Rect(x-4, y-1, x+gfx.TextW(s, size)+4, y+gfx.LineH(size)+1), Red)
	return White
}

// LowFuelFraction is where a tank bar turns yellow, then red at a
// quarter of that: the usual low fuel caution and warning levels.
const LowFuelFraction = 0.2

// FuelQty draws the fuel quantity bars, one per tank, filled to the
// quantity with the value above. Without AIRFRAME (ok false) the bars are
// empty with dashes.
func FuelQty(c *gfx.Canvas, r image.Rectangle, pr EngineProfile, afr labels.AirframeRec, ok bool) {
	c.HLine(r.Min.X, r.Max.X, r.Min.Y-3, DarkGrey)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y, "Fuel Quantity GAL", White, Body)
	n := len(pr.Tanks)
	if n == 0 {
		return
	}
	w := r.Dx() / n
	for i, t := range pr.Tanks {
		x := r.Min.X + i*w + w/2
		bar := image.Rect(x-9, r.Min.Y+42, x+9, r.Max.Y-24)
		c.Fill(bar, color.RGBA{0x18, 0x1c, 0x22, 0xff})
		txt := "--"
		if ok {
			g := TankGal(afr, t.Which)
			f := math.Max(0, math.Min(1, g/pr.TankGal))
			col := color.Color(color.RGBA{0x60, 0xb8, 0xf0, 0xff})
			switch {
			case f < LowFuelFraction/4:
				col = Red
			case f < LowFuelFraction:
				col = Yellow
			}
			top := bar.Max.Y - int(f*float64(bar.Dy()))
			c.Fill(image.Rect(bar.Min.X, top, bar.Max.X, bar.Max.Y), col)
			txt = strconv.Itoa(int(math.Round(g)))
		}
		c.Rect(bar, Grey)
		c.TextC(x, r.Min.Y+20, txt, White, Body)
		c.TextC(x, r.Max.Y-20, t.Label, White, Small)
	}
}
