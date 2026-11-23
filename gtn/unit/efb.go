package unit

// EFB flight plan sync (MSFS 2024 with the fshub-bridge package), as on the
// GNS (gns/unit/efb.go). This is not a feature of the real GTN, which
// crossfills with other avionics instead: a route the player sends from the
// EFB ("Send Route To Avionics") pops up a window that activates it, and
// "Sync Route From Avionics" pops up a window that sends the active plan.
// The Flight Plan menu offers the same while the bridge is connected.

import (
	"image"
	"time"

	"github.com/irai/fshub/gns/efbroute"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/msfs/bridge"
)

// efbRequestTTL: the bridge forgets EFB route requests after 60 s.
const efbRequestTTL = 55 * time.Second

type efbState struct {
	connected bool

	offer *efbroute.Import // EFB route waiting to be activated

	reqPending bool
	reqAt      time.Time
	respond    func(bridge.Route)

	popup int // efbPopupNone, efbPopupOffer, efbPopupRequest
}

const (
	efbPopupNone = iota
	efbPopupOffer
	efbPopupRequest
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

// EFBRouteRequest offers to answer the EFB's "Sync Route From Avionics"
// with the active flight plan; respond runs (without the lock) if the
// pilot accepts in time. Nothing happens without a flight plan.
func (u *Unit) EFBRouteRequest(respond func(bridge.Route)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.efb.connected = true
	if fp := u.Nav.Plan(); fp == nil || len(fp.Waypoints) == 0 {
		return
	}
	u.efb.reqPending, u.efb.reqAt, u.efb.respond = true, u.now(), respond
	u.efb.popup = efbPopupRequest
}

func (u *Unit) efbRequestOpen() bool {
	return u.efb.reqPending && u.now().Sub(u.efb.reqAt) < efbRequestTTL
}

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
	u.efb.reqPending, u.efb.respond, u.efb.offer = false, nil, nil
	u.later(func() { respond(route) })
	u.msgs = append(u.msgs, "Flight plan sent to EFB")
}

var (
	efbPopupRect = image.Rect(96, 30, 456, 220)
	efbPopupKeys = [2]image.Rectangle{image.Rect(112, 120, 268, 200), image.Rect(284, 120, 440, 200)}
)

// drawEFBPopup draws the offer or request window over the page.
func (u *Unit) drawEFBPopup(c *gfx.Canvas) {
	if u.efb.popup == efbPopupRequest && !u.efbRequestOpen() {
		u.efb.popup = efbPopupNone
	}
	if u.efb.popup == efbPopupNone {
		return
	}
	r := efbPopupRect
	c.FillRound(r, 8, slateDk)
	c.RoundRect(r, 8, 2, keyRim)
	u.block(image.Rect(0, 0, ScreenW, barRect.Min.Y))
	close := func() { u.efb.popup = efbPopupNone }
	if u.efb.popup == efbPopupOffer && u.efb.offer != nil {
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+10, "EFB Flight Plan", white, gfx.Ident)
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+44, fplName(u.efb.offer.Plan, u.efb.offer.Plan.Name()), cyan, gfx.Body)
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+68, "Activate flight plan?", label, gfx.Body)
		u.drawKey(c, efbPopupKeys[0], &softKey{label: "Ignore", fn: close})
		u.drawKey(c, efbPopupKeys[1], &softKey{label: "Activate", fn: func() { close(); u.activateEFBOffer() }})
		return
	}
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+10, "EFB Request", white, gfx.Ident)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+50, "Send the active flight plan to the EFB?", label, gfx.Body)
	u.drawKey(c, efbPopupKeys[0], &softKey{label: "Ignore", fn: close})
	u.drawKey(c, efbPopupKeys[1], &softKey{label: "Send", fn: func() { close(); u.sendEFB() }})
}
