package efis

import (
	"math"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// Traffic and terrain alerting.
//
// The real units take traffic advisories from a traffic system and terrain
// alerts from a terrain function. The simulators have neither, so the
// displays work them out themselves:
//
//   - traffic: a TA when a target is close (inside the protected range and
//     height) or will be within about 30 seconds horizontally and
//     vertically, as a TCAS I or TAS does; proximate within 6 NM and
//     ±1200 ft;
//   - terrain: forward-looking terrain alerting (FLTA): the path projected
//     along the track at the present ground speed and vertical speed for
//     60 seconds. A caution when it comes within 300 ft of the terrain, a
//     warning when it reaches the terrain within 30 seconds. Inhibited on
//     the ground and within 3 NM of an airport (the real units reduce
//     their clearances near the destination runway instead).

// Threat is how a traffic target is rated.
type Threat int

// Threat levels.
const (
	ThreatOther Threat = iota
	ThreatProximate
	ThreatTA
)

// Traffic advisory thresholds.
const (
	taTauSec = 30.0  // time to closest approach, horizontally and vertically
	taDmodNM = 0.55  // protected range: a TA however slow the closure
	taZthrFt = 800.0 // protected height
	taMaxFt  = 1200.0
	proxNM   = 6.0 // proximate: filled white diamond
	proxFt   = 1200.0
)

// Own is what the alerting needs of the aircraft.
type Own struct {
	Pos      geo.LatLon
	AltFt    float64 // GPS altitude: terrain and traffic heights are true heights
	VSFPM    float64
	GSKt     float64
	TrkTrue  float64
	Airborne bool
}

// OwnFrom builds Own from the GPS and air data. ok is false unless both
// are usable (gpsOK, airOK): the alerting then has no aircraft to work
// from.
func OwnFrom(gps labels.GPSPositionRec, gpsOK bool, air labels.AirDataRec, airOK bool) (Own, bool) {
	if !gpsOK || !airOK {
		return Own{}, false
	}
	return Own{
		Pos: geo.LatLon{Lat: gps.Lat, Lon: gps.Lon}, AltFt: float64(gps.AltFt), VSFPM: float64(air.VSFPM),
		GSKt: float64(gps.GSKt), TrkTrue: float64(gps.TrackTrue), Airborne: float64(air.IAS) > 40,
	}, true
}

// Classify rates one target.
func Classify(o Own, t labels.TrafficRec) Threat {
	if t.OnGround {
		return ThreatOther
	}
	// flat earth around the aircraft, NM and NM/s
	cos := math.Cos(o.Pos.Lat * math.Pi / 180)
	rx, ry := (t.Lon-o.Pos.Lon)*60*cos, (t.Lat-o.Pos.Lat)*60
	r := math.Hypot(rx, ry)
	h := float64(t.AltFt) - o.AltFt
	vel := func(kt, trk float64) (float64, float64) {
		a := trk * math.Pi / 180
		return kt / 3600 * math.Sin(a), kt / 3600 * math.Cos(a)
	}
	ox, oy := vel(o.GSKt, o.TrkTrue)
	tx, ty := vel(float64(t.GSKt), float64(t.TrackTrue))
	vx, vy := tx-ox, ty-oy
	closure := 0.0 // NM/s, positive closing
	if r > 0 {
		closure = -(rx*vx + ry*vy) / r
	}
	hdot := (float64(t.VSFpm) - o.VSFPM) / 60 // ft/s, of the height difference
	horiz := r <= taDmodNM || (closure > 0 && r/closure <= taTauSec)
	vert := math.Abs(h) <= taZthrFt ||
		(math.Abs(h) <= taMaxFt && h*hdot < 0 && math.Abs(h/hdot) <= taTauSec)
	switch {
	case o.Airborne && horiz && vert:
		return ThreatTA
	case r <= proxNM && math.Abs(h) <= proxFt:
		return ThreatProximate
	}
	return ThreatOther
}

// TACount is the number of traffic advisories.
func TACount(o Own, ts []labels.TrafficRec) int {
	n := 0
	for _, t := range ts {
		if Classify(o, t) == ThreatTA {
			n++
		}
	}
	return n
}

// Terrain alert levels.
const (
	TerrainNone = iota
	TerrainCaution
	TerrainWarning
)

// FLTA parameters.
const (
	fltaLookSec     = 60.0
	fltaWarnSec     = 30.0
	fltaCautionFt   = 300.0
	fltaStepSec     = 5.0
	fltaInhibitNM   = 3.0
	fltaMinGroundKt = 40.0
)

// TerrainAlert projects the flight path and compares it with the terrain.
func TerrainAlert(o Own, elev func(geo.LatLon) (float64, bool), db *navdb.DB) int {
	if elev == nil || !o.Airborne || o.GSKt < fltaMinGroundKt {
		return TerrainNone
	}
	if db != nil && len(db.Nearest(o.Pos, navdb.Airport, 1, fltaInhibitNM, nil)) > 0 {
		return TerrainNone
	}
	level := TerrainNone
	for s := 0.0; s <= fltaLookSec; s += fltaStepSec {
		p := geo.Destination(o.Pos, o.TrkTrue, o.GSKt*s/3600)
		ground, ok := elev(p)
		if !ok {
			continue
		}
		clear := o.AltFt + o.VSFPM*s/60 - ground
		switch {
		case clear <= 0 && s <= fltaWarnSec:
			return TerrainWarning
		case clear < fltaCautionFt:
			level = TerrainCaution
		}
	}
	return level
}
