package efis

import (
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/avsys"
)

// APBugs puts the autopilot references a display shows (the heading bug,
// the selected altitude, vertical speed and airspeed) from the display's
// unit of the autopilot system into ap, which holds the simulator's
// AP_STATE. The unit follows the simulator's read-back except for the
// fields the pilot just changed, which it holds for the settle time
// (AGENTS.md, "Systems and primaries", rule 4), so a fast knob builds on
// its own steps. Without a unit that knows its system's state, ap stays the
// simulator's.
func APBugs(ap *labels.APStateRec, ctl *avsys.Controls) {
	a, ok := ctl.APC()
	if !ok {
		return
	}
	ap.HeadingLock = uint32(a.Heading)
	ap.AltitudeTarget = uint32(a.Altitude)
	ap.VerticalHoldLock = int32(a.VS)
	ap.AirspeedTarget = float32(a.IAS)
}

// SelectedIAS is the airspeed reference a display shows, knots, from the
// autopilot's selected airspeed: 0 when unset. Aircraft without an
// airspeed hold report small numbers.
func SelectedIAS(ap labels.APStateRec) float64 {
	if v := float64(ap.AirspeedTarget); v >= 20 {
		return v
	}
	return 0
}
