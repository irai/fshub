package navbus

import (
	"context"
	"log/slog"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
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

// ServeEFB answers the sim panel's EFB commands. prefetch (may be nil)
// starts fetching an airport's procedures.
func ServeEFB(ctx context.Context, port bus.Port, u EFBUnit, prefetch func(ident string)) {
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
		go u.EFBRouteRequest(func(r bridge.Route) {
			cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			rec := labels.EFBRouteCmd{RequestID: id, Route: bridge.EncodeRoute(0, r)}.Append(nil)
			if _, err := port.Command(cctx, bus.To(from), labels.CmdEFBRouteResponse, rec); err != nil {
				slog.Error("navbus: sending the flight plan to the EFB", "error", err)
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
