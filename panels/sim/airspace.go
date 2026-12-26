package sim

import (
	"context"
	"log/slog"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/panels/navbus"
)

// Airspace gives the hosts that have no airspace file the airspace around
// the aircraft, from the gateway's file (navbus.ObjAirspace). Neither
// simulator gives airspace to fshub, and only the host with X-Plane has a
// file, so a navigator on any other host had none on its map.
type Airspace struct {
	// Source returns the gateway's airspace, or nil for none (Hooks.Airspace
	// fills it in). It may take a second.
	Source func() *airspace.Set
}

const (
	// airspaceNM is how far around the aircraft airspace is sent, and
	// airspaceMoveNM how far it flies before the next: so there are always
	// at least 225 NM, more than any map that draws airspace shows.
	airspaceNM     = 300
	airspaceMoveNM = 75
	airspaceCheck  = 2 * time.Second
)

// Describe implements Extension.
func (a Airspace) Describe(d *bus.Descriptor) {
	if a.Source != nil {
		d.Owns = append(d.Owns, bus.ObjectSchema{Name: navbus.ObjAirspace, Min: navbus.AirspaceSchema, Max: navbus.AirspaceSchema})
	}
}

// Run implements Extension.
func (a Airspace) Run(ctx context.Context, p *Panel, port bus.Port) {
	var set *airspace.Set
	if a.Source != nil {
		set = a.Source()
	}
	if set.Len() == 0 {
		<-ctx.Done()
		return
	}
	var centre geo.LatLon
	sent := false
	tk := time.NewTicker(airspaceCheck)
	defer tk.Stop()
	for {
		ci := p.Sim.GetCoreInstruments()
		here := geo.LatLon{Lat: ci.Latitude, Lon: ci.Longitude}
		known := here != geo.LatLon{} // 0, 0 is no position yet
		if known && (!sent || geo.Distance(centre, here) > airspaceMoveNM) {
			centre, sent = here, true
			near := set.InBox(here, airspaceNM)
			if b, err := airspace.Encode(near); err != nil {
				slog.Warn("sim: airspace", "error", err)
			} else {
				port.Objects().Put(navbus.ObjAirspace, navbus.AirspaceSchema, b)
				slog.Info("sim: airspace for the other hosts", "airspaces", len(near), "bytes", len(b))
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
	}
}
