package gdu1210

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/gns/gfx"
)

// Colours. The TXi uses the usual glass-cockpit code (PG 3-27, 3-51): cyan
// for pilot selections (bugs, selected values), magenta for GPS guidance
// and trends, green for VLOC and normal engine ranges, yellow for caution,
// red for warnings and failures.
var (
	bezelBg  = color.RGBA{0x0a, 0x0a, 0x0c, 0xff}
	sky      = color.RGBA{0x3a, 0x66, 0xff, 0xff} // near the horizon
	skyHigh  = color.RGBA{0x00, 0x33, 0xff, 0xff}
	ground   = color.RGBA{0x7a, 0x52, 0x28, 0xff}
	white    = color.RGBA{0xff, 0xff, 0xff, 0xff}
	black    = color.RGBA{0x00, 0x00, 0x00, 0xff}
	grey     = color.RGBA{0x9a, 0x9a, 0xa0, 0xff}
	darkGrey = color.RGBA{0x30, 0x30, 0x34, 0xff}
	cyan     = color.RGBA{0x30, 0xe0, 0xf0, 0xff}
	magenta  = color.RGBA{0xf0, 0x30, 0xf0, 0xff}
	green    = color.RGBA{0x30, 0xe0, 0x30, 0xff}
	yellow   = color.RGBA{0xff, 0xe0, 0x10, 0xff}
	red      = color.RGBA{0xff, 0x20, 0x20, 0xff}
	symbol   = color.RGBA{0xf0, 0xe0, 0x20, 0xff} // aircraft symbol yellow
	tapeBg   = color.RGBA{0x00, 0x00, 0x00, 0x99} // translucent: 60% black, as the trainer's tapes
	fieldBg  = color.RGBA{0x00, 0x00, 0x00, 0x99} // data fields: the same, rounded
	fieldRim = color.RGBA{0x6c, 0x72, 0x7a, 0xff}
	// control fields (HDG, CRS, VS, selected speed and altitude, baro): a
	// translucent black gradient, light at the top, with a light rim
	// (trainer: about 30% black at the top to 73% at the foot)
	ctlTop   = color.RGBA{0x00, 0x00, 0x00, 0x4c}
	ctlBot   = color.RGBA{0x00, 0x00, 0x00, 0xba}
	ctlRim   = color.RGBA{0x66, 0x66, 0x66, 0x66} // white at 40%, premultiplied
	ctlEdge  = color.RGBA{0x00, 0x00, 0x00, 0x60}
	eisBg    = color.RGBA{0x3b, 0x3c, 0x42, 0xff}
	barBg    = color.RGBA{0x28, 0x28, 0x28, 0xff} // the knob function bar
	paneSep  = color.RGBA{0x73, 0x79, 0x80, 0xff} // the lines between the panes
	keyTop   = color.RGBA{0x34, 0x44, 0x56, 0xff} // on-screen keys: slate to black
	keyMid   = color.RGBA{0x0d, 0x11, 0x15, 0xff}
	keyBot   = color.RGBA{0x00, 0x00, 0x00, 0xff}
	keyRim   = color.RGBA{0x62, 0x6f, 0x7b, 0xff}
	eisPanel = color.RGBA{0x06, 0x06, 0x08, 0xff}
	mapBg    = color.RGBA{0x06, 0x0a, 0x10, 0xff}
)

// Text sizes, from the gfx bold faces: the TXi's type is heavy (trainer).
const (
	small = gfx.BoldLabel // 13 px: units, small labels
	body  = gfx.BoldBody  // 16 px: labels
	mid   = gfx.BoldIdent // 22 px: values
	big   = gfx.BoldValue // 31 px: the airspeed, altitude and heading readouts
)

// fieldRad is the corner radius of data fields and keys.
const fieldRad = 6

// field draws a data field (TAS/GS, SAT, wind): a rounded box of 60% black
// over whatever is behind it, without a rim (trainer).
func field(c *gfx.Canvas, r image.Rectangle) {
	c.ShadeRound(r, fieldRad, fieldBg)
}

// pill is a one-line data field with fully rounded ends (the G-meter and
// SAT on the trainer).
func pill(c *gfx.Canvas, r image.Rectangle) {
	c.ShadeRound(r, r.Dy()/2, fieldBg)
}

// selField is a control field the PFD knob can select: a translucent
// gradient with a thin dark edge and a light rim, and a cyan rim when
// selected (trainer).
func selField(c *gfx.Canvas, r image.Rectangle, selected bool) {
	c.FillRoundGrad(r, fieldRad, ctlTop, ctlBot)
	c.RoundRect(r, fieldRad, 1, ctlEdge)
	in := r.Inset(1)
	if selected {
		c.RoundRect(in, fieldRad-1, 2, cyan)
		return
	}
	c.RoundRect(in, fieldRad-1, 1, ctlRim)
}

// keyBox draws the body of an on-screen key (trainer): a slate rim, a
// black line inside it, and slate shading to black over the top part.
func keyBox(c *gfx.Canvas, r image.Rectangle) {
	c.FillRound(r, fieldRad, keyRim)
	in := r.Inset(1)
	c.FillRound(in, fieldRad-1, black)
	// the shading's foot is near black, so its rounded lower corners don't show
	top := in.Inset(1)
	top.Max.Y = top.Min.Y + max(10, top.Dy()/2)
	c.FillRoundGrad(top, fieldRad-2, keyTop, keyMid)
}

// labelValue draws a control field as above the HSI: a small white label
// over a large coloured value (PG 3-50: HDG, CRS, VS).
func labelValue(c *gfx.Canvas, r image.Rectangle, label, value string, col color.Color, selected bool) {
	selField(c, r, selected)
	cx := r.Min.X + r.Dx()/2
	c.TextC(cx, r.Min.Y+1, label, white, body)
	c.TextC(cx, r.Max.Y-gfx.LineH(mid)-1, value, col, mid)
}

// failX draws the red X used for failed or missing data (PG section 10).
func failX(c *gfx.Canvas, r image.Rectangle, what string) {
	c.ThickLine(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y, 3, red)
	c.ThickLine(r.Min.X, r.Max.Y, r.Max.X, r.Min.Y, 3, red)
	if what != "" {
		w := gfx.TextW(what, body) + 8
		cx, cy := r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2
		box := image.Rect(cx-w/2, cy-gfx.LineH(body)/2-2, cx+w/2, cy+gfx.LineH(body)/2+2)
		c.Fill(box, black)
		c.TextC(cx, box.Min.Y+2, what, red, body)
	}
}

// deg3 formats a heading or course as three digits with a degree sign,
// 360 for north (PG 3-50).
func deg3(v float64) string {
	n := int(math.Round(v))
	n = ((n % 360) + 360) % 360
	if n == 0 {
		n = 360
	}
	s := strconv.Itoa(n)
	for len(s) < 3 {
		s = "0" + s
	}
	return s + "°"
}

// itoa rounds v to a multiple of step and formats it.
func itoa(v float64, step float64) string {
	return strconv.Itoa(int(math.Round(v/step) * step))
}

// polar returns the point at angle a (degrees clockwise from up) and
// radius r from the centre.
func polar(cx, cy, r, a float64) (float64, float64) {
	s, co := math.Sincos(a * math.Pi / 180)
	return cx + r*s, cy - r*co
}

// tri fills a triangle.
func tri(c *gfx.Canvas, x0, y0, x1, y1, x2, y2 float64, col color.Color) {
	c.FillPoly([][2]float64{{x0, y0}, {x1, y1}, {x2, y2}}, col)
}

// outline draws a closed polygon's edges.
func outline(c *gfx.Canvas, pts [][2]float64, w int, col color.Color) {
	for i := range pts {
		a, b := pts[i], pts[(i+1)%len(pts)]
		c.ThickLine(int(math.Round(a[0])), int(math.Round(a[1])), int(math.Round(b[0])), int(math.Round(b[1])), w, col)
	}
}

// profile holds the installation settings the real unit gets from its
// configuration: airspeed markings and reference speeds (PG 3-29, 3-32)
// and engine gauge ranges (PG section 9). profileFor picks one by
// aircraft (profiles.go).
type profile struct {
	name                       string
	vso, vs1, vfe, vno, vne    float64 // knots
	vx, vy, vr, glide          float64 // reference speed bugs, knots
	vsiRange                   float64 // fpm, ±
	hasMAP                     bool    // constant-speed propeller: a MAP gauge
	mapRange, rpmRange         gauge
	ffRange                    gauge
	egt, oilPSI, oilF, fuelPSI gauge
	tanks                      []tank
	tankGal                    float64 // full scale of each tank bar
}

// gauge is an engine instrument's scale and its coloured ranges.
type gauge struct {
	min, max float64
	bands    []band
	ticks    float64 // major tick spacing
}

// band is a coloured range of a gauge.
type band struct {
	from, to float64
	col      color.Color
}

var defaultProfile = profile{
	name: "default", hasMAP: true,
	vso: 55, vs1: 62, vfe: 123, vno: 165, vne: 203, vx: 84, vy: 100, vr: 70, glide: 110,
	vsiRange: 2000,
	mapRange: gauge{min: 10, max: 35, ticks: 5, bands: []band{{15, 29.6, green}, {29.6, 30.1, red}}},
	rpmRange: gauge{min: 0, max: 2800, ticks: 500, bands: []band{{1000, 2600, green}, {2600, 2700, red}}},
	ffRange:  gauge{min: 0, max: 30, ticks: 5},
	egt:      gauge{min: 1100, max: 1650, ticks: 50},
	oilPSI:   gauge{min: 0, max: 110, bands: []band{{10, 12, red}, {12, 30, yellow}, {30, 60, green}, {60, 100, green}, {100, 102, red}}},
	oilF:     gauge{min: 75, max: 250, bands: []band{{75, 100, white}, {100, 240, green}, {240, 243, red}}},
	fuelPSI:  gauge{min: 0, max: 40, bands: []band{{3, 4, red}, {4, 12, yellow}, {12, 34, green}, {34, 35, red}}},
	tanks:    []tank{{"AUX1", tankLeftAux}, {"MAIN", tankLeftMain}, {"MAIN", tankRightMain}, {"AUX2", tankRightAux}},
	tankGal:  40,
}
