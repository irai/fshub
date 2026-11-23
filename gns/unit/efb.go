package unit

// EFB flight plan sync (MSFS 2024 with the fshub-bridge package). This is
// not a feature of the real 530W, which has no data link to an EFB: it is
// shaped like the unit's own flight plan transfers. A route the player sends
// from the EFB ("Send Route To Avionics") pops up an EFB FLIGHT PLAN window
// that activates it. The player's "Sync Route From Avionics" pops up a window
// that sends the active flight plan. When a window can't open (another menu
// is up, power-up), a message is queued instead and the FPL page menu offers
// the same actions.

import (
	"time"

	"github.com/irai/fshub/gns/efbroute"
	"github.com/irai/fshub/msfs/bridge"
)

// efbRequestTTL: the bridge forgets EFB route requests after 60 s.
const efbRequestTTL = 55 * time.Second

type efbState struct {
	connected bool

	offer    *efbroute.Import // EFB route waiting to be activated
	offerKey string

	reqPending bool
	reqAt      time.Time
	respond    func(bridge.Route)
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
	key := efbroute.Key(r)
	if fp := u.Nav.Plan(); fp != nil && len(fp.Waypoints) > 0 {
		if query || efbroute.Key(efbroute.FromPlan(fp)) == key {
			return
		}
	}
	if len(r.Legs) == 0 && r.DepartureAirport.IsZero() && r.DestinationAirport.IsZero() {
		return // empty EFB route
	}
	imp := efbroute.ToPlan(r, u.DB, u.Procs, u.state.Pos)
	if len(imp.Plan.Waypoints) == 0 {
		u.msgs = append(u.msgs, imp.Notes...)
		u.msgs = append(u.msgs, "EFB flight plan not usable")
		return
	}
	u.efb.offer, u.efb.offerKey = &imp, key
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

// EFBRouteRequest offers to answer the EFB's "Sync Route From Avionics"
// with the active flight plan. respond is called (without the unit's lock)
// with the route if the pilot accepts within the request's lifetime.
// Nothing happens without an active flight plan, so the aircraft's own
// avionics can answer instead.
func (u *Unit) EFBRouteRequest(respond func(bridge.Route)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.efb.connected = true
	if fp := u.Nav.Plan(); fp == nil || len(fp.Waypoints) == 0 {
		return
	}
	u.efb.reqPending, u.efb.reqAt, u.efb.respond = true, time.Now(), respond
	if u.menu != nil || u.startup != startupDone {
		u.msgs = append(u.msgs, "EFB requests flight plan")
		return
	}
	u.openConfirm("EFB REQUEST", []string{"Send active flight plan", "to the EFB?"}, func() { u.sendEFB() })
}

func (u *Unit) efbRequestOpen() bool {
	return u.efb.reqPending && time.Since(u.efb.reqAt) < efbRequestTTL
}

// sendEFB answers the pending request (lock held; respond runs after).
func (u *Unit) sendEFB() {
	if !u.efbRequestOpen() {
		u.efb.reqPending = false
		u.msgs = append(u.msgs, "EFB request expired")
		return
	}
	fp := u.Nav.Plan()
	if fp == nil || len(fp.Waypoints) == 0 {
		return
	}
	route, respond := efbroute.FromPlan(fp), u.efb.respond
	u.efb.reqPending, u.efb.respond = false, nil
	u.efb.offer = nil // the EFB now has the unit's plan
	u.pendingCall = func() { respond(route) }
}

// efbMenuItems are the FPL page menu items for EFB sync (bridge connected).
func (u *Unit) efbMenuItems() []menuItem {
	if !u.efb.connected {
		return nil
	}
	fp := u.Nav.Plan()
	return []menuItem{
		{label: "Activate EFB FPL?", disabled: u.efb.offer == nil, fn: func() { u.openEFBOffer() }},
		{label: "Send FPL to EFB?", disabled: !u.efbRequestOpen() || fp == nil || len(fp.Waypoints) == 0,
			fn: func() { u.sendEFB() }},
	}
}
