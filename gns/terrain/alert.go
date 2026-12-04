package terrain

import (
	"math"

	"github.com/irai/fshub/gns/geo"
)

// Relative is how terrain stands against the aircraft's altitude, the way
// both navigators colour their terrain pages: red within 100 ft below the
// aircraft or above it, yellow within 1000 ft below, black further down.
type Relative int

// Relative terrain bands.
const (
	Clear  Relative = iota // more than 1000 ft below
	Near                   // within 1000 ft below
	Hazard                 // within 100 ft below, or above
)

// RelativeTo returns the band of terrain elevFt for an aircraft at altFt.
func RelativeTo(elevFt, altFt float64) Relative {
	switch {
	case elevFt >= altFt-100:
		return Hazard
	case elevFt >= altFt-1000:
		return Near
	}
	return Clear
}

// Alert is a forward-looking terrain alert.
type Alert int

// Alerts, least urgent first.
const (
	NoAlert Alert = iota
	Caution
	Warning
)

// Aircraft is what ForwardAlert needs to know about the aircraft.
type Aircraft struct {
	Pos       geo.LatLon
	AltFt     float64 // MSL
	TrackTrue float64
	GSKt      float64
	// ClearanceFt is the flight phase's caution clearance
	// (nav.TerrainClearance).
	ClearanceFt float64
	// AirportNM is the distance to the nearest airport; +Inf if none.
	AirportNM float64
}

// Alert thresholds.
const (
	alertMinGSKt      = 30  // no alerts on the ground
	alertWarnSec      = 30  // a warning looks 30 s ahead
	alertCautionSec   = 60  // a caution 60 s ahead
	alertWarnFt       = 100 // terrain within 100 ft of the aircraft warns
	alertAirportNM    = 2   // near an airport...
	alertAirportAGLFt = 300 // ...and this low, no alerts (landing or taking off)
	alertHalfWidthNM  = 0.25
)

// ForwardAlert looks ahead along the track at the ground speed: a warning
// when terrain within 30 s rises to within 100 ft below the aircraft, a
// caution when terrain within 60 s is inside the flight phase clearance.
// There is none on the ground, or near an airport at low height (the guides
// inhibit alerts close to the runway). The caller handles the pilot's
// inhibit and terrain coverage.
func (d *DB) ForwardAlert(a Aircraft) Alert {
	if d == nil || a.GSKt < alertMinGSKt {
		return NoAlert
	}
	if elev, ok := d.Elevation(a.Pos); ok && a.AltFt-elev < alertAirportAGLFt && a.AirportNM < alertAirportNM {
		return NoAlert
	}
	ahead := func(sec float64) float64 {
		end := geo.Destination(a.Pos, a.TrackTrue, a.GSKt*sec/3600)
		h, ok := d.MaxAlong([]geo.LatLon{a.Pos, end}, alertHalfWidthNM)
		if !ok {
			return math.Inf(-1)
		}
		return h
	}
	if ahead(alertWarnSec) >= a.AltFt-alertWarnFt {
		return Warning
	}
	if ahead(alertCautionSec) >= a.AltFt-a.ClearanceFt {
		return Caution
	}
	return NoAlert
}
