package efis

import (
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/gns/gfx"
)

// ADI is the geometry of an attitude display: the sky and ground, the
// pitch scale, the roll scale and pointer with the slip/skid indicator,
// and the aircraft symbol (TXi PG 3-17 to 3-19, GI 275D PG 2-9, 2-10).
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

// Ladder draws the pitch scale on c, which the caller clips: a line every
// 2.5° up to fine degrees from the horizon and every 5° beyond it (GI
// 275D PG 2-9: "generally ±20°"), the 5° lines labelled, out to window
// degrees from the present pitch.
func (a ADI) Ladder(c *gfx.Canvas, pitch, roll, fine, window float64) {
	for i := -36; i <= 36; i++ {
		d := float64(i) * 2.5
		if i == 0 || math.Abs(d-pitch) > window || (i%2 != 0 && math.Abs(d) > fine) {
			continue
		}
		half := 15.0
		switch {
		case i%4 == 0:
			half = 50
		case i%2 == 0:
			half = 36
		}
		half = a.k(half)
		x0, y0 := a.Point(pitch, roll, -half, d)
		x1, y1 := a.Point(pitch, roll, half, d)
		c.ThickLine(int(x0), int(y0), int(x1), int(y1), a.w(2), White)
		if i%2 == 0 {
			s := strconv.Itoa(int(math.Abs(d)))
			lx, ly := a.Point(pitch, roll, -half-a.k(22), d)
			rx, ry := a.Point(pitch, roll, half+a.k(22), d)
			c.TextC(int(lx), int(ly)-gfx.LineH(a.Font)/2, s, White, a.Font)
			c.TextC(int(rx), int(ry)-gfx.LineH(a.Font)/2, s, White, a.Font)
		}
	}
}

// RollScale draws the roll scale: major ticks at 30° and 60°, minor ones
// at 10° and 20°, hollow triangles at 45° and the zero index (GI 275D PG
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
// (GI 275D PG 2-9, TXi PG 3-18). turn is the turn coordinator's ball, ±6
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
// 3-19; GI 275D PG 2-10: "Chevron").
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

// Standard draws the standard aircraft symbol (GI 275D PG 2-10): two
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
