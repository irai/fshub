package xplane

import (
	"fmt"

	"github.com/irai/fshub/fs"
)

// formatTransponderCode writes the code X-Plane reports as its four digits.
// The dataref holds the digits read as a decimal number (6543 for a squawk
// of 6543), not the code's octal value.
func formatTransponderCode(code int) string {
	if code < 0 {
		code = 0
	}
	return fmt.Sprintf("%04d", code)
}

func xplaneTransponderMode(mode int) string {
	switch mode {
	case 1:
		return fs.TransponderStateStby
	case 2:
		return fs.TransponderStateOn
	case 3:
		return fs.TransponderStateAlt
	case 4:
		return fs.TransponderStateTst
	case 5:
		return "xpdr_gnd"
	default:
		return fs.TransponderStateOff
	}
}

func (h *XPlane12) rebuildFlightPlan() fs.FlightPlan {
	idx := int(h.rref.destinationIndex)
	if idx < 0 {
		return fs.FlightPlan{}
	}
	if idx+1 > h.fplLegCount {
		h.fplLegCount = idx + 1
	}
	if h.fplLegCount > 50 {
		h.fplLegCount = 50
	}
	if h.fplLegCount == 0 {
		return fs.FlightPlan{}
	}
	legs := make([]fs.FlightPlanLeg, h.fplLegCount)
	for i := range legs {
		if ident, ok := h.fplIdents[i]; ok {
			legs[i].Ident = ident
		}
	}
	if idx < len(legs) {
		// the station ident is the GPS waypoint only while the GPS drives
		// the HSI (on NAV1/NAV2 it is the VOR or ILS)
		if legs[idx].Ident == "" && h.navigation.Source == "GPS" {
			legs[idx].Ident = h.navigation.StationIdent
		}
		legs[idx].DistanceNM = float64(h.rref.gpsDistance) / 1852
		if legs[idx].Ident != "" {
			h.fplIdents[idx] = legs[idx].Ident
		}
	}
	return fs.FlightPlan{ActiveLeg: idx, Scroll: 0, Legs: legs}
}

func flightPlanChanged(a, b fs.FlightPlan) bool {
	if a.ActiveLeg != b.ActiveLeg || a.Scroll != b.Scroll || len(a.Legs) != len(b.Legs) {
		return true
	}
	for i := range a.Legs {
		if a.Legs[i].Ident != b.Legs[i].Ident || a.Legs[i].DistanceNM != b.Legs[i].DistanceNM {
			return true
		}
	}
	return false
}
