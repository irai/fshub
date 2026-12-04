package gdu1210

import (
	"image"
	"image/color"
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/efis"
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
	// svtTolNM is how far a sample may be from its exact position: the
	// rays use a flat chart around the aircraft (geo.Local), as exact
	// positions cost most of a frame
	svtTolNM = 0.1
)

var (
	svtLow   = color.RGBA{0x3d, 0x6d, 0x41, 0xff} // low ground: the trainer's green
	svtHigh  = color.RGBA{0x7a, 0x70, 0x48, 0xff} // high ground
	svtWater = color.RGBA{0x10, 0x28, 0x9a, 0xff}
	svtHaze  = color.RGBA{0x5a, 0x7e, 0x6a, 0xff} // distance fade, slight as on the trainer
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
	here := geo.NewLocal(geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}, svtTolNM)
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
			c.FillRGBA(image.Rect(x, y, x+svtBlock, y+svtBlock), col)
			drew = true
		}
	}
	return drew
}

// svtRay marches a ray from the aircraft at altFt, on bearing brg and
// dep degrees below the horizon, and returns the colour of the terrain it
// meets.
func svtRay(elev func(geo.LatLon) (float64, bool), here geo.Local, altFt, brg, dep float64) (color.RGBA, bool) {
	slope := math.Tan(dep*math.Pi/180) * 6076.12 // feet of descent per NM
	east, north := math.Sincos(brg * math.Pi / 180)
	known := false
	for d := svtNearNM; d <= svtFarNM; d *= svtStepFactor {
		h, ok := elev(here.Offset(d*east, d*north))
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
			col = efis.LerpRGBA(svtLow, svtHigh, math.Min(1, h/6000))
		}
		return efis.LerpRGBA(col, svtHaze, math.Min(0.4, d/svtFarNM)), true
	}
	if !known {
		return color.RGBA{}, false
	}
	return svtHaze, true // beyond the terrain drawn
}

// svtPoint is the screen point of a direction az degrees right of the
// heading and el degrees above the horizon, with the attitude display's
// pitch and roll (as drawAttitude's pitch scale).
func svtPoint(pitch, roll, az, el float64) (float64, float64) {
	sin, cos := math.Sincos(roll * math.Pi / 180)
	u, o := az*pxPerDeg, (pitch-el)*pxPerDeg
	return attCX + o*sin + u*cos, attCY + o*cos - u*sin
}

// svtRunwayNM is how far away SVT draws runways.
const svtRunwayNM = 10.0

var svtRunwayCol = color.RGBA{0xb4, 0xb4, 0xb8, 0xff}

// drawSVTRunways draws nearby runways on the synthetic terrain (PG 4-13).
// Like the map, a runway is drawn through the airport's reference point
// along the heading its name gives (the database has no runway ends).
func drawSVTRunways(c *gfx.Canvas, st state, pitch, roll float64) {
	if !st.svt || st.terrain == nil || st.db == nil || !st.gpsOK || !st.airOK || !st.attOK {
		return
	}
	here := geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}
	alt, hdg := float64(st.air.AltIndFt), float64(st.att.HeadingTrue)
	for _, w := range st.db.InBox(here, svtRunwayNM) {
		if w.Kind != navdb.Airport || geo.Distance(here, w.Pos) > svtRunwayNM {
			continue
		}
		mv := w.MagVar
		if math.IsNaN(mv) {
			mv = 0
		}
		for _, r := range w.Runways {
			rh, ok := efis.RunwayHeading(r.Name)
			if !ok || r.LengthFt <= 0 {
				continue
			}
			rh += mv
			half := float64(r.LengthFt) / 2 / 6076.12
			wid := float64(max(r.WidthFt, 75)) / 2 / 6076.12
			var poly [][2]float64
			visible := true
			for _, k := range [][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
				p := geo.Destination(geo.Destination(w.Pos, rh, k[0]*half), rh+90, k[1]*wid)
				d := geo.Distance(here, p)
				az := geo.Norm180(geo.Bearing(here, p) - hdg)
				if d < 0.02 || math.Abs(az) > 80 {
					visible = false
					break
				}
				el := math.Atan((w.ElevFt-alt)/(d*6076.12)) * 180 / math.Pi
				x, y := svtPoint(pitch, roll, az, el)
				poly = append(poly, [2]float64{x, y})
			}
			if visible {
				c.FillPoly(poly, svtRunwayCol)
			}
		}
	}
}

// drawFPM draws the flight path marker with SVT (PG 4-13): a green circle
// with wings where the aircraft is going, offset from the aircraft symbol
// by the drift (track against heading) and by the flight path angle
// against the pitch. It needs a ground speed to have a path.
func drawFPM(c *gfx.Canvas, st state) {
	if !st.svt || !st.gpsOK || !st.airOK || !st.attOK || st.gps.GSKt < 30 {
		return
	}
	az := geo.Norm180(float64(st.gps.TrackTrue) - float64(st.att.HeadingTrue))
	el := math.Atan(float64(st.air.VSFPM)/(float64(st.gps.GSKt)*101.27)) * 180 / math.Pi
	x, y := svtPoint(float64(st.att.Pitch), float64(st.att.Roll), az, el)
	xi, yi := int(math.Round(x)), int(math.Round(y))
	c.Ring(xi, yi, 9, 3, efis.Green)
	c.ThickLine(xi-22, yi, xi-9, yi, 3, efis.Green)
	c.ThickLine(xi+9, yi, xi+22, yi, 3, efis.Green)
	c.ThickLine(xi, yi-9, xi, yi-17, 3, efis.Green)
}
