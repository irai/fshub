package unit

// EFB flight plan sync (MSFS 2024 with the fshub-bridge package). This is
// not a feature of the real 530W, which has no data link to an EFB: it is
// shaped like the unit's own flight plan transfers. A route the player sends
// from the EFB ("Send Route To Avionics") pops up an EFB FLIGHT PLAN window
// that activates it; when the window can't open (another menu is up,
// power-up), a message is queued instead and the FPL page menu offers it.
// The player's "Sync Route From Avionics" is answered at once with the
// active flight plan, so syncing takes only the two EFB buttons.

import (
	"github.com/irai/fshub/gns/efbroute"
	"github.com/irai/fshub/msfs/bridge"
)

type efbState struct {
	connected bool

	offer *efbroute.Import // EFB route waiting to be activated
}

// SetEFBConnected tells the unit whether the fshub bridge is connected. The
// FPL page menu shows the EFB items only then.
func (u *Unit) SetEFBConnected(ok bool) {
	u.mu.Lock()
	u.efb.connected = ok
	u.mu.Unlock()
}

// OfferEFBRoute converts a route received from the EFB and offers to
// activate it. query is true for the EFB's current route fetched on
// connection, which is only offered when the unit has no flight plan. A
// route equal to the active plan (the unit's own plan coming back) is
// ignored. It may wait for airport procedures from the simulator, so don't
// call it from the simulator's dispatch goroutine.
func (u *Unit) OfferEFBRoute(r bridge.Route, query bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.efb.connected = true
	imp, msgs := efbroute.Received(r, query, u.Nav.Plan(), u.DB, u.Procs, u.state.Pos)
	u.msgs = append(u.msgs, msgs...)
	if imp == nil {
		return
	}
	u.efb.offer = imp
	if u.menu != nil || u.startup != startupDone {
		u.msgs = append(u.msgs, "EFB flight plan received")
		return
	}
	u.openEFBOffer()
}

func (u *Unit) openEFBOffer() {
	imp := u.efb.offer
	if imp == nil {
		return
	}
	u.openConfirm("EFB FLIGHT PLAN", []string{imp.Plan.Name(), "Activate flight plan?"}, func() {
		u.activateEFBOffer()
	})
}

func (u *Unit) activateEFBOffer() {
	imp := u.efb.offer
	if imp == nil {
		return
	}
	u.efb.offer = nil
	u.Nav.ActivatePlan(imp.Plan)
	u.sol = u.Nav.Update(u.state)
	u.msgs = append(u.msgs, imp.Notes...)
	u.setOverlay(newFPLGroup())
}

// EFBRouteRequest answers the EFB's "Sync Route From Avionics" at once
// with the active flight plan: respond is called, without the unit's lock,
// with the route. Nothing happens without an active flight plan, so the
// aircraft's own avionics can answer instead.
func (u *Unit) EFBRouteRequest(respond func(bridge.Route)) {
	u.mu.Lock()
	u.efb.connected = true
	route, ok := efbroute.Requested(u.Nav.Plan())
	if !ok {
		u.mu.Unlock()
		return
	}
	u.efb.offer = nil // the EFB now has the unit's plan
	u.mu.Unlock()
	respond(route)
}

// efbMenuItems are the FPL page menu items for EFB sync (bridge connected).
func (u *Unit) efbMenuItems() []menuItem {
	if !u.efb.connected {
		return nil
	}
	return []menuItem{
		{label: "Activate EFB FPL?", disabled: u.efb.offer == nil, fn: func() { u.openEFBOffer() }},
	}
}
