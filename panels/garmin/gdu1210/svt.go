package gdu1210

import (
	"image"
	"image/color"
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
)

// Synthetic vision (PG 4-13): the ground on the attitude display is drawn
// from terrain heights instead of a flat brown. This is a basic version:
// each block of the screen below the horizon casts a ray from the
// aircraft along its line of sight, marches out until the ray meets the
// terrain, and is shaded by the height it hits, fading with distance.
// Without terrain data, a position or air data, the plain ground stays.

// SVT tuning.
const (
	svtBlock  = 8    // screen pixels per sample
	svtFarNM  = 25.0 // farthest terrain drawn
	svtNearNM = 0.03 // first sample
	svtSteps  = 30   // distance samples, spaced geometrically
)

var (
	svtLow   = color.RGBA{0x3a, 0x7a, 0x34, 0xff} // low ground
	svtHigh  = color.RGBA{0x9a, 0x86, 0x52, 0xff} // high ground
	svtWater = color.RGBA{0x20, 0x40, 0x9a, 0xff}
	svtHaze  = color.RGBA{0x7c, 0x9a, 0xb8, 0xff} // distance fade
)

// svtStepFactor is the ratio between successive sample distances.
var svtStepFactor = math.Pow(svtFarNM/svtNearNM, 1.0/svtSteps)

// drawSVT shades the ground of the attitude display from terrain. It
// reports whether it drew anything.
func drawSVT(c *gfx.Canvas, st state, pitch, roll float64) bool {
	if !st.svt || st.terrain == nil || !st.gpsOK || !st.airOK || !st.attOK {
		return false
	}
	alt := float64(st.air.AltIndFt)
	here := geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}
	hdg := float64(st.att.HeadingTrue)
	sin, cos := math.Sincos(roll * math.Pi / 180)
	b := c.Bounds()
	drew := false
	for y := b.Min.Y; y < b.Max.Y; y += svtBlock {
		for x := b.Min.X; x < b.Max.X; x += svtBlock {
			rx, ry := float64(x+svtBlock/2-attCX), float64(y+svtBlock/2-attCY)
			u := rx*cos - ry*sin      // along the horizon
			o := rx*sin + ry*cos      // below the aircraft's pitch line
			dep := o/pxPerDeg - pitch // degrees below the horizon
			if dep <= 0.05 {
				continue
			}
			col, ok := svtRay(st.terrain, here, alt, hdg+u/pxPerDeg, dep)
			if !ok {
				continue
			}
			c.Fill(image.Rect(x, y, x+svtBlock, y+svtBlock), col)
			drew = true
		}
	}
	return drew
}

// svtRay marches a ray from the aircraft at altFt, on bearing brg and
// dep degrees below the horizon, and returns the colour of the terrain it
// meets.
func svtRay(elev func(geo.LatLon) (float64, bool), here geo.LatLon, altFt, brg, dep float64) (color.Color, bool) {
	slope := math.Tan(dep*math.Pi/180) * 6076.12 // feet of descent per NM
	known := false
	for d := svtNearNM; d <= svtFarNM; d *= svtStepFactor {
		h, ok := elev(geo.Destination(here, brg, d))
		if !ok {
			continue
		}
		known = true
		if altFt-d*slope > h {
			continue
		}
		var col color.RGBA
		if h <= 0 {
			col = svtWater
		} else {
			col = lerpRGBA(svtLow, svtHigh, math.Min(1, h/6000))
		}
		return lerpRGBA(col, svtHaze, math.Min(0.85, d/svtFarNM)), true
	}
	if !known {
		return nil, false
	}
	return svtHaze, true // beyond the terrain drawn
}

func lerpRGBA(a, b color.RGBA, f float64) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*f) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 0xff}
}
