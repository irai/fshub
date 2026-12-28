package nav

import (
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// A hold on a direct-to (GTN PG 5.8; GNC 355 PG "Direct-To", Hold). Going
// direct to a waypoint of the plan, it is a user hold in the plan at that
// waypoint. Going direct to any other waypoint leaves the plan as it is
// (trainer): the hold then belongs to the direct-to alone.
//
// Such a direct-to is flown by an engine of its own, whose plan is the
// waypoint and its hold, so the entry, the racetrack, SUSP and the advisories
// are those of a hold in a plan.
type directHold struct {
	fix *navdb.Waypoint
	eng *Engine
}

// DirectToHold goes direct to w and holds there as h says.
func (e *Engine) DirectToHold(w *navdb.Waypoint, h UserHold) {
	if w == nil {
		return
	}
	if i := e.planIndex(w); i >= 0 {
		if e.SetHold(i, h) {
			w = e.plan.Waypoints[i]
		}
		e.DirectTo(w)
		return
	}
	e.DirectTo(w)
	o := New()
	o.last = e.last
	fp := &FlightPlan{Waypoints: []*navdb.Waypoint{w}}
	fp.SetHold(0, h)
	o.plan = fp
	o.DirectTo(w)
	e.dhold = &directHold{fix: w, eng: o}
}

// offHold is the engine flying a direct-to with a hold off the plan, or nil.
func (e *Engine) offHold() *Engine {
	if e.dhold == nil || e.direct != e.dhold.fix || e.planNav {
		return nil
	}
	return e.dhold.eng
}

// updateOffHold is Update while such a direct-to is flown.
func (e *Engine) updateOffHold(s State, o *Engine) Solution {
	o.CDIScale, o.HoldCues = e.CDIScale, e.HoldCues
	sol := o.Update(s)
	e.msgs = append(e.msgs, o.TakeMessages()...)
	e.susp, e.obs, e.obsCourse = o.susp, o.obs, o.obsCourse
	if s.Valid {
		// the phase of flight comes from the real plan's airports too
		sol.Mode, sol.CDIScaleNM = e.phase(s), e.termScale(s)
		if e.CDIScale != CDIAuto {
			sol.CDIScaleNM = math.Min(sol.CDIScaleNM, e.CDIScale.nm())
		}
		sol.CDI = math.Max(-1, math.Min(1, -sol.XTKNM/sol.CDIScaleNM))
	}
	return sol
}

// DirectHold returns the hold leg of a direct-to off the plan, or nil.
func (e *Engine) DirectHold() *PlanLeg {
	if o := e.offHold(); o != nil {
		return o.plan.Leg(o.plan.Waypoints[1])
	}
	return nil
}

// ActiveHold returns the holding leg being flown, or nil.
func (e *Engine) ActiveHold() *PlanLeg {
	if o := e.offHold(); o != nil {
		return o.ActiveHold()
	}
	if l := e.activeLeg(); l != nil && l.IsHold() {
		return l
	}
	return nil
}

// ---- drawing ----

// MapHold is a hold as the maps draw it (PG 8.8, trainer). Lap is the
// racetrack from the fix round to the fix. Entry is the path of a teardrop or
// parallel entry, nil for a direct one and once the hold is established.
// Active is set for the hold being flown: its entry is magenta and then, with
// the entry gone, its racetrack. After Exit Hold, Lap is only what is still to
// fly.
type MapHold struct {
	Index      int // plan index, -1 for a direct-to off the plan
	Lap, Entry []geo.LatLon
	Active     bool
}

// MapHolds lists the holds ahead: those of the legs the maps draw (DrawFrom)
// and the one of a direct-to off the plan.
func (e *Engine) MapHolds() []MapHold {
	var out []MapHold
	if o := e.offHold(); o != nil {
		out = o.MapHolds()
		for i := range out {
			out[i].Index = -1
		}
	}
	if e.plan == nil {
		return out
	}
	for i := e.DrawFrom(); i < len(e.plan.Waypoints); i++ {
		l := e.plan.Leg(e.plan.Waypoints[i])
		if l == nil || !l.IsHold() {
			continue
		}
		h := MapHold{Index: i, Lap: HoldLap(l, e.last.GSKt, e.last.AltFt)}
		if h.Lap == nil {
			continue
		}
		h.Active = e.planNav && e.direct == nil && i == e.activeIdx
		h.Entry = e.HoldEntryPath(i)
		if h.Active && h.Entry == nil && e.holdEntered && !e.susp && e.HoldCues {
			h.Lap = e.lapAhead(l, h.Lap)
		}
		out = append(out, h)
	}
	return out
}

// lapAhead is the part of a racetrack from the aircraft on.
func (e *Engine) lapAhead(l *PlanLeg, lap []geo.LatLon) []geo.LatLon {
	if x, _ := newHold(l, e.last.GSKt, e.last.AltFt).local(e.last.Pos); x > 0 && e.holdLeaving {
		return nil // past the fix, on the way out
	}
	best, bestD := 0, math.Inf(1)
	for i, p := range lap {
		if d := geo.Distance(p, e.last.Pos); d <= bestD { // at the fix: the end of the lap
			best, bestD = i, d
		}
	}
	return lap[best:]
}
