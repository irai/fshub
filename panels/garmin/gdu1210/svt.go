package gdu1210

import (
	"image/color"
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain/relief"
	"github.com/irai/fshub/panels/garmin/efis"
)

// Synthetic vision (PG 4-13): the ground on the attitude display is drawn
// from terrain heights instead of a flat brown, through the shared terrain
// renderer (gns/terrain/relief.View). Hills nearer the aircraft hide the
// ground behind them, high ground stands up above the horizon, slopes are
// lit, and the terrain fades with distance. Without terrain data, a
// position or air data, the plain ground stays.

// SVT tuning.
const (
	svtFarNM  = 25.0 // farthest terrain drawn
	svtNearNM = 0.02 // first sample
	svtSteps  = 110  // distance samples a column, spaced geometrically
	// svtTolNM is how far a sample may be from its exact position: the
	// columns use a flat chart around the aircraft (geo.Local), as exact
	// positions cost most of a frame
	svtTolNM = 0.1
)

// svtGround is the colour of land by height: the trainer's green low,
// through olive, to brown and grey-brown on high ground.
var svtGround = relief.Ramp([]relief.Stop{
	{Ft: 0, Col: color.RGBA{0x3d, 0x6d, 0x41, 0xff}},
	{Ft: 2000, Col: color.RGBA{0x58, 0x72, 0x42, 0xff}},
	{Ft: 5000, Col: color.RGBA{0x7a, 0x70, 0x48, 0xff}},
	{Ft: 10000, Col: color.RGBA{0x86, 0x7c, 0x68, 0xff}},
})

var (
	svtWater = color.RGBA{0x10, 0x28, 0x9a, 0xff}
	svtHaze  = color.RGBA{0x6a, 0x8a, 0x86, 0xff} // distance fade, toward the sky's colour
)

// drawSVT shades the ground of the attitude display from terrain. It
// reports whether it drew anything.
func drawSVT(c *gfx.Canvas, st state, pitch, roll float64) bool {
	if !st.svt || st.terrain == nil || !st.gpsOK || !st.airOK || !st.attOK {
		return false
	}
	v := relief.View{
		Here: geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}, AltFt: float64(st.air.AltIndFt),
		Heading: float64(st.att.HeadingTrue), Pitch: pitch, Roll: roll,
		CX: attCX, CY: attCY, PxPerDeg: pxPerDeg,
		FarNM: svtFarNM, NearNM: svtNearNM, Steps: svtSteps, ShadeTolNM: svtTolNM,
		Ground: svtGround, Water: svtWater, Haze: svtHaze, HazeMax: 0.3, Exaggeration: 6,
		Cache: st.terrCache,
	}
	return v.Draw(c, st.terrain)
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
