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
		u.sol = u.Nav.Update(u.state)
	}
	u.mu.Unlock()
}
