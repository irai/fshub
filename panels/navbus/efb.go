package navbus

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/msfs/bridge"
)

// EFBUnit is a navigator with MSFS 2024 EFB flight plan sync.
type EFBUnit interface {
	SetEFBConnected(bool)
	OfferEFBRoute(r bridge.Route, query bool)
	EFBRouteRequest(respond func(bridge.Route))
}

// DecodeRoute decodes a bridge ROUTE message carried in EFB commands.
func DecodeRoute(b []byte) (bridge.RouteSource, bridge.Route, error) {
	m, err := bridge.DecodeMessage(b)
	if err != nil {
		return 0, bridge.Route{}, err
	}
	return bridge.DecodeRouteMsg(m)
}

// efbPlanner is the part of a navigator ServeEFB uses to keep the EFB's
// copy of the plan current. The fshub navigators all have it.
type efbPlanner interface {
	SharedPlan() nav.SharedPlan
	AddMessage(string)
}

// EFBStaleMessage is shown when the flight plan changes after the EFB took
// it: the aircraft's avionics only get the new plan through the two EFB
// buttons, which MSFS leaves to the pilot.
const EFBStaleMessage = "Flight plan changed: sync the EFB"

// efbKey is what the route sent to the EFB depends on: the waypoints, the
// procedures and a direct-to, not the active leg, which moves as the
// aircraft flies.
func efbKey(sp nav.SharedPlan) string {
	var b strings.Builder
	for _, w := range sp.Waypoints {
		b.WriteString(w.Ident + "," + w.Kind + ";")
	}
	b.WriteString("|")
	for _, p := range sp.Procs {
		fmt.Fprintf(&b, "%d,%s,%s,%s,%s;", p.Kind, p.Airport, p.Ident, p.Trans, p.Runway)
	}
	if sp.Direct != nil {
		b.WriteString("|D" + sp.Direct.Ident)
	}
	return b.String()
}

// efbSync remembers the plan last sent to the EFB, to say once when it is
// out of date.
type efbSync struct {
	mu       sync.Mutex
	sent     string // efbKey of the plan the EFB took; "" none
	notified bool
}

func (s *efbSync) sentPlan(key string) {
	s.mu.Lock()
	s.sent, s.notified = key, false
	s.mu.Unlock()
}

// check reports whether to show EFBStaleMessage for the plan now shown.
func (s *efbSync) check(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sent == "" {
		return false
	}
	if key == s.sent {
		s.notified = false // changed back
		return false
	}
	if s.notified {
		return false
	}
	s.notified = true
	return true
}

// ServeEFB answers the sim panel's EFB commands. prefetch (may be nil)
// starts fetching an airport's procedures.
//
// The EFB's "Sync Route From Avionics" is answered at once with the
// navigator's plan (all the fshub navigators share one through crossfill),
// unless that plan only mirrors the simulator's GPS leg: then the aircraft's
// own avionics answer. After a sync, a change to the plan shows
// EFBStaleMessage on this navigator once.
func ServeEFB(ctx context.Context, port bus.Port, u EFBUnit, prefetch func(ident string)) {
	pl, _ := u.(efbPlanner)
	es := &efbSync{}
	if pl != nil {
		go func() {
			tk := time.NewTicker(time.Second)
			defer tk.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-tk.C:
				}
				if EFBConnected(port) && es.check(efbKey(pl.SharedPlan())) {
					pl.AddMessage(EFBStaleMessage)
				}
			}
		}()
	}
	port.Serve(labels.CmdEFBRouteOffer, func(c bus.Cmd) bus.Result {
		e := labels.DecodeEFBRoute(c.Rec)
		src, r, err := DecodeRoute(e.Route)
		if err != nil {
			return bus.Result{Status: labels.StatusError}
		}
		if prefetch != nil {
			prefetch(r.DepartureAirport.Ident)
			prefetch(r.DestinationAirport.Ident)
		}
		go u.OfferEFBRoute(r, src == bridge.SourceEFBQuery)
		return bus.OK
	})
	port.Serve(labels.CmdEFBRouteRequest, func(c bus.Cmd) bus.Result {
		id := labels.DecodeEFBRoute(c.Rec).RequestID
		from := c.From
		var key string
		if pl != nil {
			sp := pl.SharedPlan()
			if sp.Comment == SimLegComment {
				return bus.OK // the simulator's own leg: its avionics answer
			}
			key = efbKey(sp)
		}
		go u.EFBRouteRequest(func(r bridge.Route) {
			cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			rec := labels.EFBRouteCmd{RequestID: id, Route: bridge.EncodeRoute(0, r)}.Append(nil)
			if _, err := port.Command(cctx, bus.To(from), labels.CmdEFBRouteResponse, rec); err != nil {
				slog.Error("navbus: sending the flight plan to the EFB", "error", err)
				return
			}
			if key != "" {
				es.sentPlan(key)
			}
		})
		return bus.OK
	})
}

// EFBConnected reports whether the sim panel has the EFB bridge.
func EFBConnected(port bus.Port) bool {
	s, ok := port.Latest(labels.SimInfo, 0)
	return ok && labels.DecodeSimInfo(s.Rec).EFB
}
