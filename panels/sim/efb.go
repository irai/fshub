package sim

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/msfs"
	"github.com/irai/fshub/msfs/bridge"
	"github.com/irai/fshub/panels/navbus"
)

// EFB connects the MSFS 2024 EFB (through the fshub-bridge package) to the
// nav source navigator: routes the player sends from the EFB become
// EFB_ROUTE_OFFER, "Sync Route From Avionics" becomes EFB_ROUTE_REQUEST,
// and the navigator answers with EFB_ROUTE_RESPONSE.
type EFB struct{}

// Describe implements Extension.
func (EFB) Describe(d *bus.Descriptor) {
	d.Accepts = append(d.Accepts, labels.CmdEFBRouteResponse)
	d.Caps = append(d.Caps, "efb")
}

// efbUp is set once the bridge says hello (read by publishSlow).
var efbUp atomic.Bool

// Run implements Extension.
func (EFB) Run(ctx context.Context, p *Panel, port bus.Port) {
	f, ok := p.Sim.(*msfs.FS2020)
	if !ok {
		return
	}
	efbUp.Store(false)
	send := func(id labels.Cmd, rec []byte) {
		go func() {
			to := navSourceAddr(port)
			if to == 0 {
				slog.Info("sim: EFB route but no navigator on the bus")
				return
			}
			cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			if _, err := port.Command(cctx, bus.To(to), id, rec); err != nil {
				slog.Error("sim: EFB to navigator", "cmd", labels.CmdName(id), "error", err)
			}
		}()
	}
	f.SetEFBRouteHandlers(msfs.EFBRouteHandlers{
		Hello: func(bridge.Hello) { efbUp.Store(true) },
		Route: func(src bridge.RouteSource, r bridge.Route) {
			send(labels.CmdEFBRouteOffer, labels.EFBRouteCmd{Source: uint8(src), Route: bridge.EncodeRoute(src, r)}.Append(nil))
		},
		Request: func(id int64) {
			send(labels.CmdEFBRouteRequest, labels.EFBRouteCmd{RequestID: id}.Append(nil))
		},
		Result: func(res bridge.Result) {
			if res.Ref != bridge.MsgRouteResponse {
				return
			}
			text := "EFB did not take flight plan"
			if res.Status == bridge.StatusOK {
				text = "Flight plan sent to EFB"
			}
			send(labels.CmdMessage, labels.TextCmd{Text: text}.Append(nil))
		},
	})
	port.Serve(labels.CmdEFBRouteResponse, func(c bus.Cmd) bus.Result {
		e := labels.DecodeEFBRoute(c.Rec)
		_, r, err := navbus.DecodeRoute(e.Route)
		if err != nil {
			return fail(err)
		}
		if err := f.RespondEFBRouteRequest(e.RequestID, r); err != nil {
			return fail(err)
		}
		return bus.OK
	})
	<-ctx.Done()
	f.SetEFBRouteHandlers(msfs.EFBRouteHandlers{})
}

// navSourceAddr is the navigator the EFB talks to: the coupled nav source,
// else the #1 navigator.
func navSourceAddr(port bus.Port) bus.Addr {
	if s, ok := port.Latest(labels.CDISource, 0); ok {
		if a := bus.Addr(labels.DecodeCDISource(s.Rec).Src); a != 0 {
			return a
		}
	}
	if l := navbus.NavSources(port.Directory()); len(l) > 0 {
		return l[0].Addr
	}
	return 0
}
