package unit

// EFB flight plan sync (MSFS 2024 with the fshub-bridge package), as on the
// GNS (gns/unit/efb.go). This is not a feature of the real GTN, which
// crossfills with other avionics instead: a route the player sends from the
// EFB ("Send Route To Avionics") pops up a window that activates it, which
// the Flight Plan menu also offers while the bridge is connected. "Sync
// Route From Avionics" is answered at once with the active plan, so syncing
// takes only the two EFB buttons.

import (
	"image"

	"github.com/irai/fshub/gns/efbroute"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/msfs/bridge"
)

type efbState struct {
	connected bool

	offer *efbroute.Import // EFB route waiting to be activated

	popup int // efbPopupNone, efbPopupOffer
}

const (
	efbPopupNone = iota
	efbPopupOffer
)

// SetEFBConnected tells the unit whether the fshub bridge is connected.
func (u *Unit) SetEFBConnected(ok bool) {
	u.mu.Lock()
	u.efb.connected = ok
	u.mu.Unlock()
}

// OfferEFBRoute converts a route from the EFB and offers to activate it.
// query is true for the EFB's route fetched on connection, offered only
// when the unit has no flight plan. The unit's own plan coming back is
// ignored. It may wait for simulator procedures: not on the dispatch
// goroutine.
func (u *Unit) OfferEFBRoute(r bridge.Route, query bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.efb.connected = true
	if fp := u.Nav.Plan(); fp != nil && len(fp.Waypoints) > 0 {
		if query || efbroute.Key(efbroute.FromPlan(fp)) == efbroute.Key(r) {
			return
		}
	}
	if len(r.Legs) == 0 && r.DepartureAirport.IsZero() && r.DestinationAirport.IsZero() {
		return
	}
	imp := efbroute.ToPlan(r, u.DB, u.Procs, u.state.Pos)
	if len(imp.Plan.Waypoints) == 0 {
		u.msgs = append(u.msgs, imp.Notes...)
		u.msgs = append(u.msgs, "EFB flight plan not usable")
		return
	}
	u.efb.offer = &imp
	u.efb.popup = efbPopupOffer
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
	u.showFromHome(newFPLPage())
}

// EFBRouteRequest answers the EFB's "Sync Route From Avionics" at once
// with the active flight plan: respond is called, without the unit's lock,
// with the route. Nothing happens without a flight plan, so the aircraft's
// own avionics can answer instead.
func (u *Unit) EFBRouteRequest(respond func(bridge.Route)) {
	u.mu.Lock()
	u.efb.connected = true
	fp := u.Nav.Plan()
	if fp == nil || len(fp.Waypoints) == 0 {
		u.mu.Unlock()
		return
	}
	route := efbroute.FromPlan(fp)
	u.efb.offer = nil // the EFB now has the unit's plan
	if u.efb.popup == efbPopupOffer {
		u.efb.popup = efbPopupNone
	}
	u.mu.Unlock()
	respond(route)
}

var (
	efbPopupRect = image.Rect(96, 30, 456, 220)
	efbPopupKeys = [2]image.Rectangle{image.Rect(112, 120, 268, 200), image.Rect(284, 120, 440, 200)}
)

// drawEFBPopup draws the offer window over the page.
func (u *Unit) drawEFBPopup(c *gfx.Canvas) {
	if u.efb.popup != efbPopupOffer || u.efb.offer == nil {
		u.efb.popup = efbPopupNone
		return
	}
	r, keys := u.fitPopup(efbPopupRect, efbPopupKeys)
	c.FillRound(r, 8, slateDk)
	c.RoundRect(r, 8, 2, keyRim)
	u.blockMain()
	close := func() { u.efb.popup = efbPopupNone }
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+10, "EFB Flight Plan", white, gfx.Ident)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+44, fplName(u.efb.offer.Plan, u.efb.offer.Plan.Name()), cyan, gfx.Body)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+68, "Activate flight plan?", label, gfx.Body)
	u.drawKey(c, keys[0], &softKey{label: "Ignore", fn: close})
	u.drawKey(c, keys[1], &softKey{label: "Activate", fn: func() { close(); u.activateEFBOffer() }})
}
