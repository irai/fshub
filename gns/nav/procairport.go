package nav

import (
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// ProcAirport chooses the airport whose procedures of kind k the PROC pages
// offer. A loaded procedure's airport comes first: kind k's, then the
// approach's, then the arrival's. Otherwise departures come from the
// plan's first waypoint when it is an airport and no direct-to is active,
// and arrivals and approaches from the destination (the direct-to airport,
// else the last airport of the plan). With none of these it is nearest,
// the nearest airport (may be nil). The GTN trainer offered YSBK departures
// and YSCN approaches while parked at YSBK going direct to YSCN.
func (e *Engine) ProcAirport(k navdb.ProcKind, nearest *navdb.Waypoint) *navdb.Waypoint {
	fp := e.plan
	loaded := []navdb.ProcKind{navdb.Departure} // never the destination's
	if k != navdb.Departure {
		loaded = []navdb.ProcKind{k, navdb.Approach, navdb.Arrival}
	}
	for _, kind := range loaded {
		if r := fp.Procedure(kind); r != nil && r.Proc != nil && r.Proc.Airport != nil {
			return r.Proc.Airport
		}
	}
	if k == navdb.Departure {
		if fp != nil && len(fp.Waypoints) > 0 && fp.Waypoints[0].Kind == navdb.Airport && e.direct == nil {
			return fp.Waypoints[0]
		}
		return nearest
	}
	if d := e.direct; d != nil && d.Kind == navdb.Airport {
		return d
	}
	if fp != nil {
		for i := len(fp.Waypoints) - 1; i >= 1; i-- {
			if w := fp.Waypoints[i]; w.Kind == navdb.Airport && fp.Leg(w) == nil {
				return w
			}
		}
	}
	return nearest
}

// NearApproachAirport reports whether an approach is loaded in fp and p is
// within nm of its airport (the airspace message quiet zone,
// airspace.ApproachQuietNM). fp may be nil.
func (fp *FlightPlan) NearApproachAirport(p geo.LatLon, nm float64) bool {
	r := fp.Procedure(navdb.Approach)
	return r != nil && r.Proc != nil && r.Proc.Airport != nil && geo.Distance(p, r.Proc.Airport.Pos) <= nm
}
