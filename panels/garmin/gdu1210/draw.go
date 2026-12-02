package gdu1210

import (
	"image"
	"image/color"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// Colours. The TXi uses the usual glass-cockpit code (PG 3-27, 3-51): cyan
// for pilot selections (bugs, selected values), magenta for GPS guidance
// and trends, green for VLOC and normal engine ranges, yellow for caution,
// red for warnings and failures.
// The flight instrument colours are the shared ones (panels/garmin/efis).
var (
	bezelBg  = color.RGBA{0x0a, 0x0a, 0x0c, 0xff}
	sky      = efis.Sky
	skyHigh  = efis.SkyHigh
	ground   = efis.Ground
	white    = efis.White
	black    = efis.Black
	grey     = efis.Grey
	darkGrey = efis.DarkGrey
	cyan     = efis.Cyan
	magenta  = efis.Magenta
	green    = efis.Green
	yellow   = efis.Yellow
	red      = efis.Red
	symbol   = efis.Symbol
	tapeBg   = efis.TapeBg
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

// Text sizes, the shared ones: the TXi's type is heavy (trainer).
const (
	small = efis.Small // 13 px: units, small labels
	body  = efis.Body  // 16 px: labels
	mid   = efis.Mid   // 22 px: values
	big   = efis.Big   // 31 px: the airspeed, altitude and heading readouts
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

// The drawing helpers are the shared ones (panels/garmin/efis): the red X
// for failed or missing data (PG section 10), three-digit headings (PG
// 3-50), rounded numbers, points by angle, triangles and outlines.
var (
	failX   = efis.FailX
	deg3    = efis.Deg3
	itoa    = efis.Itoa
	polar   = efis.Polar
	tri     = efis.Tri
	outline = efis.Outline
)

// profile holds the installation settings the real unit gets from its
// configuration: the shared flight instrument profile, with the airspeed
// markings and reference speeds (PG 3-29, 3-32), and the shared engine
// gauge ranges (PG section 9). profileFor picks one by aircraft.
type profile struct {
	efis.Profile
	efis.EngineProfile
}

// gauge, band and engine are the shared engine types (efis/engine.go).
type (
	gauge  = efis.Gauge
	band   = efis.Band
	engine = efis.Engine
)
