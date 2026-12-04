package efis

import (
	"image/color"
	"math"
	"strconv"
	"time"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
)

// ADI is the geometry of an attitude display: the sky and ground, the
// pitch scale, the roll scale and pointer with the slip/skid indicator,
// and the aircraft symbol (TXi PG 3-17 to 3-19, GI 275 PG 2-9, 2-10).
// The sizes of the marks are the GDU 1210's times K, so one drawing serves
// every display.
type ADI struct {
	CX, CY   float64 // the aircraft symbol: the centre of the display
	PxPerDeg float64 // pitch scale
	RollR    float64 // roll scale radius
	K        float64 // mark size, the GDU 1210's = 1
	Font     int     // pitch scale labels
}

func (a ADI) k(v float64) float64 { return v * a.K }

// w is a line width scaled by K, at least 1.
func (a ADI) w(v float64) int { return max(1, int(math.Round(v*a.K))) }

// Point returns the screen point u pixels along the horizon's direction
// and d degrees of pitch above the horizon.
func (a ADI) Point(pitch, roll, u, d float64) (float64, float64) {
	sin, cos := math.Sincos(roll * math.Pi / 180)
	o := (pitch - d) * a.PxPerDeg
	return a.CX + o*sin + u*cos, a.CY + o*cos - u*sin
}

// SkyGround fills the canvas with the sky, a gradient lighter towards the
// horizon, and the ground below the horizon.
func (a ADI) SkyGround(c *gfx.Canvas, pitch, roll float64) {
	b := c.Bounds()
	c.FillGrad(b, SkyHigh, Sky)
	sin, cos := math.Sincos(roll * math.Pi / 180)
	far := float64(b.Dx() + b.Dy())
	ax, ay := a.Point(pitch, roll, -far, 0)
	bx, by := a.Point(pitch, roll, far, 0)
	c.FillPoly([][2]float64{{ax, ay}, {bx, by}, {bx + far*sin, by + far*cos}, {ax + far*sin, ay + far*cos}}, Ground)
}

// Horizon draws the white horizon line.
func (a ADI) Horizon(c *gfx.Canvas, pitch, roll float64) {
	far := float64(c.Bounds().Dx() + c.Bounds().Dy())
	ax, ay := a.Point(pitch, roll, -far, 0)
	bx, by := a.Point(pitch, roll, far, 0)
	c.ThickLine(int(ax), int(ay), int(bx), int(by), a.w(2), White)
}

// LadderStyle is how a display draws its pitch scale: the half widths of
// its 2.5°, 5° and 10° lines, which lines are labelled, and how far the
// labels' centres sit beyond the lines' ends. Sizes are the GDU 1210's
// pixels, times the ADI's K.
type LadderStyle struct {
	Short, Mid, Long float64 // half widths of the 2.5°, 5° and 10° lines
	LabelEvery       float64 // degrees between labelled lines: 5 or 10
	LabelGap         float64
}

// Pitch scale styles.
var (
	// LadderTXi labels every 5° line (TXi PG 3-18, trainer).
	LadderTXi = LadderStyle{Short: 15, Mid: 36, Long: 50, LabelEvery: 5, LabelGap: 22}
	// LadderGI275 has a long line every 10°, labelled at each end, and a
	// shorter one at the 5° between, as the GI 275 guide's figures show
	// (GI 275 PG 2-9).
	LadderGI275 = LadderStyle{Short: 16, Mid: 34, Long: 61, LabelEvery: 10, LabelGap: 20.5}
)

// Ladder draws the pitch scale on c, which the caller clips: a line every
// 2.5° up to fine degrees from the horizon and every 5° beyond it (GI
// 275D PG 2-9: "generally ±20°"), out to window degrees from the present
// pitch, in style s.
func (a ADI) Ladder(c *gfx.Canvas, pitch, roll, fine, window float64, s LadderStyle) {
	every := max(1, int(math.Round(s.LabelEvery/2.5)))
	for i := -36; i <= 36; i++ {
		d := float64(i) * 2.5
		if i == 0 || math.Abs(d-pitch) > window || (i%2 != 0 && math.Abs(d) > fine) {
			continue
		}
		half := s.Short
		switch {
		case i%4 == 0:
			half = s.Long
		case i%2 == 0:
			half = s.Mid
		}
		half = a.k(half)
		x0, y0 := a.Point(pitch, roll, -half, d)
		x1, y1 := a.Point(pitch, roll, half, d)
		c.ThickLine(int(x0), int(y0), int(x1), int(y1), a.w(2), White)
		if i%every == 0 {
			l := strconv.Itoa(int(math.Abs(d)))
			for _, u := range []float64{-half - a.k(s.LabelGap), half + a.k(s.LabelGap)} {
				x, y := a.Point(pitch, roll, u, d)
				c.TextC(int(x), int(y)-gfx.LineH(a.Font)/2, l, White, a.Font)
			}
		}
	}
}

// StandardRate draws the standard rate turn bank pointers on the roll
// scale: small white wedges inside the arc at bank degrees each side,
// pointing at it, so they stay distinct from the 10° and 20° ticks
// outside it, where a standard rate bank often falls (TXi PG 3-17, GI 275
// PG p. 40). They turn with the scale; with a sky pointer the scale is
// fixed. StandardRateBank says the bank and whether they show.
func (a ADI) StandardRate(c *gfx.Canvas, roll, bank float64, sky bool) {
	rot := -roll
	if sky {
		rot = 0
	}
	for _, s := range []float64{-1, 1} {
		ang := s*bank + rot
		tx, ty := Polar(a.CX, a.CY, a.RollR-1, ang)
		lx, ly := Polar(a.CX, a.CY, a.RollR-a.k(18), ang-3)
		rx, ry := Polar(a.CX, a.CY, a.RollR-a.k(18), ang+3)
		Tri(c, tx, ty, lx, ly, rx, ry, White)
		Outline(c, [][2]float64{{tx, ty}, {lx, ly}, {rx, ry}}, 1, Black)
	}
}

// FDCommand is the flight director's commanded pitch and bank: fshub's
// own autopilot's (garmin.gfc600, AFCS_STATE) when there is one, else the
// simulator's (AP_STATE). ok is false with the flight director off or no
// valid command.
func FDCommand(afcs labels.AFCSStateRec, afcsOK bool, ap labels.APStateRec, apOK bool) (pitch, bank float64, ok bool) {
	switch {
	case afcsOK:
		return float64(afcs.FDPitch), float64(afcs.FDBank), afcs.FD
	case apOK && ap.FDActive:
		return float64(ap.FDPitch), float64(ap.FDBank), true
	}
	return 0, 0, false
}

// FlightDirector draws the flight director's single-cue command bars (TXi
// PG 4-22): a magenta chevron as long as the chevron symbol's wings, at
// the commanded pitch and bank relative to the aircraft, at most 15° of
// pitch away. Its underside is the shape of the symbol's top, so the
// symbol flown into it fits inside with a hairline between them and
// neither covers the other.
func (a ADI) FlightDirector(c *gfx.Canvas, pitch, roll, fdPitch, fdBank float64) {
	dp := math.Max(-15, math.Min(15, fdPitch-pitch))
	sin, cos := math.Sincos(-(fdBank - roll) * math.Pi / 180)
	ox, oy := a.CX, a.CY-dp*a.PxPerDeg
	rot := func(x, y float64) [2]float64 { return [2]float64{ox + x*cos - y*sin, oy + x*sin + y*cos} }
	// the symbol's wing runs from the centre to 68 across and 26 down
	// (Chevron): the bar lies along it, just above
	w, h := a.k(68), a.k(26)
	for _, s := range []float64{-1, 1} {
		bar := [][2]float64{rot(0, -a.k(2)), rot(s*w, h-a.k(2)), rot(s*w, h-a.k(13)), rot(0, -a.k(11))}
		c.FillPoly(bar, Magenta)
		Outline(c, bar, 1, Black)
	}
}

// MinimumsColour is the minimums bug's colour (TXi PG 3-44, GI 275 PG p.
// 61): cyan more than 100 ft above the minimums, white within 100 ft,
// yellow at or below them.
func MinimumsColour(altFt, minFt float64) color.Color {
	switch d := altFt - minFt; {
	case d <= 0:
		return Yellow
	case d <= 100:
		return White
	}
	return Cyan
}

// MinimumsBug draws the minimums bug on an altitude tape's inner edge: a
// bracket whose corner is at x, y (TXi PG 3-37, GI 275 PG p. 61).
func MinimumsBug(c *gfx.Canvas, x, y int, col color.Color) {
	c.ThickLine(x, y, x+14, y, 3, col)
	c.ThickLine(x, y, x, y+12, 3, col)
	c.ThickLine(x+14, y, x+20, y-6, 3, col)
}

// FlashOn is the phase of flashing text and symbols: on for half of each
// second.
func FlashOn(now time.Time) bool { return now.UnixMilli()%1000 < 500 }

// RollScale draws the roll scale: major ticks at 30° and 60°, minor ones
// at 10° and 20°, hollow triangles at 45° and the zero index (GI 275 PG
// 2-9, TXi PG 3-17). With a fixed pointer the scale turns with the sky;
// with a sky pointer (sky) the scale is fixed and the pointer turns.
// arc also draws the roll arc line between the ±60° ticks.
func (a ADI) RollScale(c *gfx.Canvas, roll float64, sky, arc bool) {
	rot := -roll
	if sky {
		rot = 0
	}
	scale := func(ang, r float64) (float64, float64) { return Polar(a.CX, a.CY, r, ang+rot) }
	if arc {
		for ang := -60.0; ang < 60; ang += 2 {
			x0, y0 := scale(ang, a.RollR)
			x1, y1 := scale(ang+2, a.RollR)
			c.ThickLine(int(x0), int(y0), int(x1), int(y1), a.w(2), White)
		}
	}
	for _, ang := range []float64{-60, -30, -20, -10, 10, 20, 30, 60} {
		l := 12.0
		if math.Abs(ang) == 30 || math.Abs(ang) == 60 {
			l = 22
		}
		x0, y0 := scale(ang, a.RollR)
		x1, y1 := scale(ang, a.RollR+a.k(l))
		c.ThickLine(int(x0), int(y0), int(x1), int(y1), a.w(3), White)
	}
	for _, ang := range []float64{-45, 45} {
		x0, y0 := scale(ang, a.RollR)
		x1, y1 := scale(ang-3, a.RollR+a.k(14))
		x2, y2 := scale(ang+3, a.RollR+a.k(14))
		Outline(c, [][2]float64{{x0, y0}, {x1, y1}, {x2, y2}}, a.w(2), White)
	}
	x0, y0 := scale(0, a.RollR)
	x1, y1 := scale(-4.5, a.RollR+a.k(24))
	x2, y2 := scale(4.5, a.RollR+a.k(24))
	Tri(c, x0, y0, x1, y1, x2, y2, White)
}

// RollPointer draws the roll pointer and the slip/skid trapezoid under it
// (GI 275 PG 2-9, TXi PG 3-18). turn is the turn coordinator's ball, ±6
// at full deflection. A sky pointer turns with the bank; a fixed one stays
// at the top.
func (a ADI) RollPointer(c *gfx.Canvas, roll, turn float64, sky bool, col color.Color) {
	rot := 0.0
	if sky {
		rot = -roll
	}
	pt := func(x, y float64) [2]float64 {
		rx, ry := Rotate(a.CX, a.CY, a.CX+a.k(x), a.CY-a.RollR+a.k(y), rot)
		return [2]float64{rx, ry}
	}
	// the pointer's tip sits 2 px inside the scale whatever K is
	tip := pt(0, 2/a.K)
	l, r := pt(-11, 20), pt(11, 20)
	Tri(c, tip[0], tip[1], l[0], l[1], r[0], r[1], col)
	slip := math.Max(-1, math.Min(1, turn/6)) * 22
	c.FillPoly([][2]float64{pt(slip-12, 23), pt(slip+12, 23), pt(slip+14, 29), pt(slip-14, 29)}, col)
}

// Chevron draws the chevron aircraft symbol with its wing bars (TXi PG
// 3-19; GI 275 PG 2-10: "Chevron").
func (a ADI) Chevron(c *gfx.Canvas, col color.Color) {
	x, y := a.CX, a.CY
	k := a.k
	for _, s := range []float64{-1, 1} {
		wing := [][2]float64{{x, y}, {x + s*k(68), y + k(26)}, {x + s*k(50), y + k(26)}, {x, y + k(9)}}
		c.FillPoly(wing, col)
		Outline(c, wing, 1, Black)
		bar := [][2]float64{{x + s*k(85), y - k(4)}, {x + s*k(112), y - k(4)}, {x + s*k(112), y + k(4)}, {x + s*k(85), y + k(4)}, {x + s*k(80), y}}
		c.FillPoly(bar, col)
		Outline(c, bar, 1, Black)
	}
}

// Standard draws the standard aircraft symbol (GI 275 PG 2-10): two
// wing bars that bend down at the inner end, with a square dot between
// them.
func (a ADI) Standard(c *gfx.Canvas, col color.Color) {
	x, y := a.CX, a.CY
	k := a.k
	for _, s := range []float64{-1, 1} {
		wing := [][2]float64{{x + s*k(112), y - k(5)}, {x + s*k(40), y - k(5)}, {x + s*k(40), y + k(22)},
			{x + s*k(30), y + k(22)}, {x + s*k(30), y + k(5)}, {x + s*k(112), y + k(5)}}
		c.FillPoly(wing, col)
		Outline(c, wing, 1, Black)
	}
	dot := [][2]float64{{x - k(5), y - k(5)}, {x + k(5), y - k(5)}, {x + k(5), y + k(5)}, {x - k(5), y + k(5)}}
	c.FillPoly(dot, col)
	Outline(c, dot, 1, Black)
}
