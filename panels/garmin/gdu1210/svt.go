package gdu1210

import (
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// Synthetic vision (PG 4-13): the ground on the attitude display is drawn
// from terrain heights instead of a flat brown, with the nearby runways
// and the flight path marker. The drawing is shared with the other Garmin
// flight displays (efis.SVT).

// svt is synthetic vision for this frame, with the attitude display's
// pitch and roll.
func svt(st state, pitch, roll float64) efis.SVT {
	ground := st.terrain
	if st.svtGround != nil {
		ground = st.svtGround
	}
	return efis.SVT{
		OK:   st.svt && st.gpsOK && st.airOK && st.attOK,
		Here: geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}, AltFt: float64(st.gps.AltFt),
		HeadingTrue: float64(st.att.HeadingTrue), Pitch: pitch, Roll: roll,
		CX: attCX, CY: attCY, PxPerDeg: pxPerDeg,
		Terrain: ground, Cache: st.terrCache,
	}
}

// drawSVT shades the ground of the attitude display from terrain. It
// reports whether it drew anything.
func drawSVT(c *gfx.Canvas, st state, pitch, roll float64) bool {
	return svt(st, pitch, roll).DrawTerrain(c)
}

// svtPoint is the screen point of a direction az degrees right of the
// heading and el degrees above the horizon, with the attitude display's
// pitch and roll (as drawAttitude's pitch scale).
func svtPoint(pitch, roll, az, el float64) (float64, float64) {
	return efis.SVT{Pitch: pitch, Roll: roll, CX: attCX, CY: attCY, PxPerDeg: pxPerDeg}.Point(az, el)
}

// drawSVTRunways draws nearby runways on the synthetic terrain (PG 4-13).
func drawSVTRunways(c *gfx.Canvas, st state, pitch, roll float64) {
	svt(st, pitch, roll).Runways(c, st.runways, "", "")
}

// drawFPM draws the flight path marker with SVT (PG 4-13).
func drawFPM(c *gfx.Canvas, st state) {
	svt(st, float64(st.att.Pitch), float64(st.att.Roll)).FPM(c, float64(st.gps.TrackTrue), float64(st.gps.GSKt), float64(st.air.VSFPM))
}
