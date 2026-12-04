package unit

import "github.com/irai/fshub/gns/nav"

// SharedPlan returns the active flight plan for crossfill with other
// navigators (panels/navbus).
func (u *Unit) SharedPlan() nav.SharedPlan {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.Nav.Share()
}

// LoadSharedPlan makes a crossfilled plan active, as GTN crossfill does
// with crossfill on (no confirmation). Resolve it with nav.Resolve first,
// outside the lock.
func (u *Unit) LoadSharedPlan(r nav.ResolvedPlan) {
	u.mu.Lock()
	u.Nav.Load(r)
	if u.state.Valid {
		u.recompute()
	}
	u.mu.Unlock()
}

// DropLeading removes a mirrored simulator leg from the start of the plan
// once the pilot has taken the plan over (nav.Engine.DropLeading). It
// reports whether to try again later.
func (u *Unit) DropLeading(ws []nav.SharedWaypoint, comment string) (wait bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	removed, wait := u.Nav.DropLeading(ws, comment)
	if removed && u.state.Valid {
		u.recompute()
	}
	return wait
}

// recompute brings the navigation solution up to date after the pilot
// changes the plan or guidance between updates.
func (u *Unit) recompute() { u.sol = u.Nav.Update(u.state) }
