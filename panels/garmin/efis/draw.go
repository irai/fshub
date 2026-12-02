// Package efis holds what the Garmin-style electronic flight instruments
// share: the colours and type, the drawing helpers, the attitude display
// (ADI), the air data maths, the aircraft profiles with their airspeed
// markings, and reading the sensors and the NAV receiver from the bus.
//
// The GDU 1210 (panels/garmin/gdu1210) and the GI 275D
// (panels/garmin/gi275d) are built on it. Each panel keeps its own layout,
// geometry and controls; this package draws what looks the same on both,
// to the panel's scale. It is clean-room code (gns/README.md): the shapes
// and colours follow the pilot's guides and what the trainers show, and
// nothing is copied from them.
package efis

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/gns/gfx"
)

// Colours. Garmin's glass displays use the usual code (TXi PG 3-27, 3-51;
// GI 275D PG 2-16): cyan for pilot selections, magenta for GPS guidance
// and trends, green for VLOC and normal ranges, yellow for caution, red
// for warnings and failures.
var (
	Sky      = color.RGBA{0x3a, 0x66, 0xff, 0xff} // near the horizon
	SkyHigh  = color.RGBA{0x00, 0x33, 0xff, 0xff}
	Ground   = color.RGBA{0x7a, 0x52, 0x28, 0xff}
	White    = color.RGBA{0xff, 0xff, 0xff, 0xff}
	Black    = color.RGBA{0x00, 0x00, 0x00, 0xff}
	Grey     = color.RGBA{0x9a, 0x9a, 0xa0, 0xff}
	DarkGrey = color.RGBA{0x30, 0x30, 0x34, 0xff}
	Cyan     = color.RGBA{0x30, 0xe0, 0xf0, 0xff}
	Magenta  = color.RGBA{0xf0, 0x30, 0xf0, 0xff}
	Green    = color.RGBA{0x30, 0xe0, 0x30, 0xff}
	Yellow   = color.RGBA{0xff, 0xe0, 0x10, 0xff}
	Red      = color.RGBA{0xff, 0x20, 0x20, 0xff}
	Symbol   = color.RGBA{0xf0, 0xe0, 0x20, 0xff} // aircraft symbol yellow
	TapeBg   = color.RGBA{0x00, 0x00, 0x00, 0x99} // translucent: 60% black, as the TXi trainer's tapes
	// ExceedRed is the readout's background above VNE (TXi PG 3-31, GI 275D
	// PG 2-12).
	ExceedRed = color.RGBA{0xc0, 0x10, 0x10, 0xff}
)

// Text sizes, from the gfx bold faces: Garmin's display type is heavy.
const (
	Small = gfx.BoldLabel // 13 px: units, small labels
	Body  = gfx.BoldBody  // 16 px: labels
	Mid   = gfx.BoldIdent // 22 px: values
	Big   = gfx.BoldValue // 31 px: the airspeed, altitude and heading readouts
)

// FailX draws the red X used for failed or missing data (TXi PG section
// 10, GI 275D PG 2-19), with what failed in a black box at its centre.
func FailX(c *gfx.Canvas, r image.Rectangle, what string) {
	c.ThickLine(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y, 3, Red)
	c.ThickLine(r.Min.X, r.Max.Y, r.Max.X, r.Min.Y, 3, Red)
	if what != "" {
		w := gfx.TextW(what, Body) + 8
		cx, cy := r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2
		box := image.Rect(cx-w/2, cy-gfx.LineH(Body)/2-2, cx+w/2, cy+gfx.LineH(Body)/2+2)
		c.Fill(box, Black)
		c.TextC(cx, box.Min.Y+2, what, Red, Body)
	}
}

// Deg3 formats a heading or course as three digits with a degree sign,
// 360 for north (TXi PG 3-50).
func Deg3(v float64) string {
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

// Itoa rounds v to a multiple of step and formats it.
func Itoa(v float64, step float64) string {
	return strconv.Itoa(int(math.Round(v/step) * step))
}

// Polar returns the point at angle a (degrees clockwise from up) and
// radius r from the centre.
func Polar(cx, cy, r, a float64) (float64, float64) {
	s, co := math.Sincos(a * math.Pi / 180)
	return cx + r*s, cy - r*co
}

// Rotate turns the point (x, y) by a degrees clockwise about (cx, cy).
func Rotate(cx, cy, x, y, a float64) (float64, float64) {
	s, co := math.Sincos(a * math.Pi / 180)
	dx, dy := x-cx, y-cy
	return cx + dx*co - dy*s, cy + dx*s + dy*co
}

// Tri fills a triangle.
func Tri(c *gfx.Canvas, x0, y0, x1, y1, x2, y2 float64, col color.Color) {
	c.FillPoly([][2]float64{{x0, y0}, {x1, y1}, {x2, y2}}, col)
}

// Outline draws a closed polygon's edges.
func Outline(c *gfx.Canvas, pts [][2]float64, w int, col color.Color) {
	for i := range pts {
		a, b := pts[i], pts[(i+1)%len(pts)]
		c.ThickLine(int(math.Round(a[0])), int(math.Round(a[1])), int(math.Round(b[0])), int(math.Round(b[1])), w, col)
	}
}

// RollDigits draws a rolling counter column centred on x and on the
// canvas's vertical centre: values are multiples of step, spacing pixels
// apart, and v scrolls them (higher values above, as on a tape).
func RollDigits(c *gfx.Canvas, x int, v, step float64, spacing int, label func(k int) string, col color.Color, size int) {
	b := c.Bounds()
	cy := float64(b.Min.Y+b.Dy()/2) - float64(gfx.LineH(size))/2
	base := math.Floor(v / step)
	for k := base - 2; k <= base+2; k++ {
		y := cy - (k-v/step)*float64(spacing)
		c.TextC(x, int(math.Round(y)), label(int(k)), col, size)
	}
}

// NormDeg normalises an angle to 0..360.
func NormDeg(d float64) float64 {
	d = math.Mod(d, 360)
	if d < 0 {
		d += 360
	}
	return d
}

// NormSigned normalises an angle to -180..180.
func NormSigned(d float64) float64 {
	d = NormDeg(d)
	if d > 180 {
		d -= 360
	}
	return d
}
