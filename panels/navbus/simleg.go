package navbus

import (
	"math"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// SimLegComment marks a plan that mirrors the simulator's GPS leg. It is
// the plan comment, so it also marks a mirrored plan that crossfill copied
// to a partner, which then keeps following the sim too.
const SimLegComment = "SIM GPS LEG"

// simLegMatchNM is how close a database fix must be to a sim waypoint
// position to give it its name. The sim publishes the fix's own position,
// so a real match is within a few metres.
const simLegMatchNM = 0.1

// SimLeg mirrors the active leg of the simulator's own GPS plan
// (SIM_GPS_LEG) into a navigator that has no plan of its own. MSFS 2024
// avionics publish only the FROM and TO positions of the leg, not the
// waypoint list or names, so the navigator shows one leg at a time, named
// after the database fix at each position. It moves to the next leg when
// the sim does. A plan the pilot builds (more waypoints, a procedure, a
// direct-to) stops the mirroring until the plan is deleted, and the
// mirrored leg is then removed from that plan, once the aircraft is no
// longer flying it, so an old sim leg is not left on the map.
//
// This is an fshub addition, not 530W or GTN behaviour.
type SimLeg struct {
	U  Planner
	DB *navdb.DB
	// Crossfill, if set, takes each mirrored plan as its baseline: every
	// navigator mirrors the sim itself, so the leg is not crossfilled.
	Crossfill *Crossfill

	mu        sync.Mutex
	last      labels.SimGPSLegRec
	following bool
	mirrored  []nav.SharedWaypoint // the leg last put in the plan
	stale     []nav.SharedWaypoint // a leg to remove once the pilot took over
}

// legDropper is a navigator that can remove the mirrored leg from its plan
// (gtn/unit, gns/unit).
type legDropper interface {
	DropLeading(ws []nav.SharedWaypoint, comment string) (wait bool)
}

// Tick checks the sim leg (call every update, after Crossfill.Tick).
func (m *SimLeg) Tick(port bus.Port) {
	cur := m.U.SharedPlan()
	if !mirrorable(cur) {
		// the pilot took the plan over (a direct-to off the leg, a
		// procedure, more waypoints): the mirrored leg is no longer the
		// sim's and would stay on the map, so remove it
		m.mu.Lock()
		if m.following {
			m.stale = m.mirrored
		}
		m.following = false
		stale := m.stale
		m.mu.Unlock()
		if stale != nil {
			wait := false
			if d, ok := m.U.(legDropper); ok {
				wait = d.DropLeading(stale, SimLegComment)
			}
			if !wait {
				m.mu.Lock()
				m.stale = nil
				m.mu.Unlock()
			}
		}
		return
	}
	m.mu.Lock()
	m.stale = nil
	m.mu.Unlock()
	sig, ok := port.Latest(labels.SimGPSLeg, 0)
	if !ok || time.Since(sig.At) > 5*time.Second {
		return // no sim, or it went away: keep what is shown
	}
	rec := labels.DecodeSimGPSLeg(sig.Rec)
	m.mu.Lock()
	same := m.following && rec == m.last
	m.mu.Unlock()
	if same {
		return
	}
	if !rec.Valid {
		if cur.Comment == SimLegComment {
			m.U.LoadSharedPlan(nav.ResolvedPlan{}) // the sim plan was removed
			m.adopt()
		}
		m.mu.Lock()
		m.last, m.following = rec, false
		m.mu.Unlock()
		return
	}
	r := m.resolve(rec)
	m.U.LoadSharedPlan(r)
	m.adopt()
	mirrored := m.U.SharedPlan().Waypoints
	m.mu.Lock()
	was := m.following
	m.last, m.following, m.mirrored = rec, true, mirrored
	m.mu.Unlock()
	if !was {
		m.U.AddMessage("Following simulator GPS flight plan leg")
	}
}

// adopt tells crossfill the shown plan is a baseline, not an edit.
func (m *SimLeg) adopt() {
	if m.Crossfill != nil {
		m.Crossfill.Adopt()
	}
}

// mirrorable reports whether the plan is empty or a mirrored sim leg the
// pilot has not added to.
func mirrorable(sp nav.SharedPlan) bool {
	empty := len(sp.Waypoints) == 0 && len(sp.Procs) == 0 && sp.Direct == nil
	if empty {
		return true
	}
	if sp.Comment != SimLegComment || len(sp.Waypoints) > 2 || len(sp.Procs) > 0 {
		return false
	}
	if sp.Direct != nil { // a direct-to off the leg is the pilot's
		for _, w := range sp.Waypoints {
			if w == *sp.Direct {
				return true
			}
		}
		return false
	}
	return true
}

// resolve builds the leg's plan: FROM and TO as a two-waypoint plan with
// TO active, or a direct-to TO when the sim has no FROM.
func (m *SimLeg) resolve(rec labels.SimGPSLegRec) nav.ResolvedPlan {
	next := m.fixAt(geo.LatLon{Lat: rec.NextLat, Lon: rec.NextLon}, "SIMTO")
	if !rec.HasPrev {
		return nav.ResolvedPlan{Plan: &nav.FlightPlan{Comment: SimLegComment, Waypoints: []*navdb.Waypoint{next}}, Direct: next}
	}
	prev := m.fixAt(geo.LatLon{Lat: rec.PrevLat, Lon: rec.PrevLon}, "SIMFR")
	return nav.ResolvedPlan{
		Plan:   &nav.FlightPlan{Comment: SimLegComment, Waypoints: []*navdb.Waypoint{prev, next}},
		Active: next.Ident,
	}
}

// fixAt returns the database fix at p (airports first, then navaids and
// intersections), or a user waypoint named name.
func (m *SimLeg) fixAt(p geo.LatLon, name string) *navdb.Waypoint {
	if m.DB != nil {
		var best *navdb.Waypoint
		bestD := simLegMatchNM
		for _, k := range []navdb.Kind{navdb.Airport, navdb.VOR, navdb.NDB, navdb.Intersection} {
			for _, n := range m.DB.Nearest(p, k, 1, simLegMatchNM, nil) {
				if n.DistNM < bestD {
					best, bestD = n.W, n.DistNM
				}
			}
		}
		if best != nil {
			return best
		}
	}
	return &navdb.Waypoint{Ident: name, Name: "Simulator waypoint", Kind: navdb.User, Pos: p, MagVar: math.NaN()}
}
