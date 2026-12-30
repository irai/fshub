package nav

import "github.com/irai/fshub/gns/geo"

// LookupRef is where to look from when the pilot enters an ident that several
// waypoints have: the present position or, with none, the last one, else the
// last waypoint of the flight plan. It is zero when none is known
// (navdb.DB.Find has a rule for that). A State without a fix has a zero
// position, and "nearest" to latitude 0, longitude 0 picked waypoints on the
// wrong side of the world.
func (e *Engine) LookupRef() geo.LatLon {
	if e.lastFix != (geo.LatLon{}) {
		return e.lastFix
	}
	if e.plan != nil && len(e.plan.Waypoints) > 0 {
		return e.plan.Waypoints[len(e.plan.Waypoints)-1].Pos
	}
	return geo.LatLon{}
}
