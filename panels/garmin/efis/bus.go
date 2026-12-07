package efis

import (
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sensor"
)

// Latest returns the newest usable signal of a label: present, recent and
// not flagged failed. With src 0 it reads the sensor the cockpit profile
// binds to this display for that label (panels/sensor: GPS#1, ADC#1,
// AHRS#1 by default), so failing one sensor fails only its data.
func Latest(port bus.Port, l labels.Label, src bus.Addr) (bus.Signal, bool) {
	if port == nil {
		return bus.Signal{}, false
	}
	if src == 0 {
		src = sensor.Source(port, l)
	}
	s, ok := port.Latest(l, src)
	if !ok || s.Status == bus.FailureWarning || s.Status == bus.NoComputedData || time.Since(s.At) > navbus.MaxAge {
		return bus.Signal{}, false
	}
	return s, true
}

// Fresh is Latest's record.
func Fresh(port bus.Port, l labels.Label, src bus.Addr) ([]byte, bool) {
	s, ok := Latest(port, l, src)
	return s.Rec, ok
}

// AFCS returns the state of the flight control system flying AP 1: its
// active unit's AFCS_STATE (panels/avsys). A display must not take the
// newest AFCS_STATE from anyone: with two flight control systems on the bus
// (a GFC 600 in FD and an S-TEC in AP) the bar would flip between them.
// Where the gateway has named no active unit (an older gateway, or no unit
// sending), it reads the only unit that sends.
func AFCS(port bus.Port) (labels.AFCSStateRec, bool) {
	if port == nil {
		return labels.AFCSStateRec{}, false
	}
	if _, ok := avsys.ActiveUnit(port, avsys.AP, 1); ok {
		return avsys.ActiveAFCS(port, 1)
	}
	rec, ok := Fresh(port, labels.AFCSState, 0)
	if !ok {
		return labels.AFCSStateRec{}, false
	}
	return labels.DecodeAFCSState(rec), true
}

// VLOC is what a course deviation indicator shows for the NAV receiver:
// a VOR, or a localizer with its glideslope.
type VLOC struct {
	Crs    float64 // the selected course (OBS), magnetic
	Dev    float64 // full scale = ±1 (two dots), positive = the course is right
	Valid  bool    // the receiver has a usable deviation
	ToFrom uint8   // labels.ToFrom*
	Ident  string
	DisNM  float64
	DisOK  bool
	Brg    float64 // bearing to the station, magnetic, for CRS sync
	BrgOK  bool
	LOC    bool    // a localizer: the receiver has a glideslope
	GSOK   bool    // the glideslope is usable
	GSDev  float64 // glideslope diamond, ±1 full scale, positive = up (aircraft below the path)
}

// VLOCFrom reads a NAV_RECEIVER record.
func VLOCFrom(n labels.NavReceiverRec) VLOC {
	v := VLOC{Crs: float64(n.ObsCourseMag), Dev: float64(n.CdiNeedle) / 127, Valid: n.CdiValid,
		Ident: n.StationIdent, DisNM: float64(n.DistanceNM), DisOK: n.DistanceNM > 0,
		Brg: float64(n.BearingMag), BrgOK: n.BearingValid}
	v.ToFrom = map[string]uint8{"TO": labels.ToFromTo, "FROM": labels.ToFromFrom}[n.ToFrom]
	if n.GlideslopeValid {
		v.LOC, v.GSOK, v.GSDev = true, true, float64(n.GlideslopeDev)/119
	}
	return v
}
