package navbus

import (
	"log/slog"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/airspace"
)

// ObjAirspace is the airspace around the aircraft (airspace.Encode), from
// the gateway's airspace file, for hosts that have no file of their own. The
// sim panel puts a new version as the aircraft moves on. It is held in memory
// only: the file is licensed with X-Plane, so no other host stores it
// (AGENTS.md, "Data licensing").
const (
	ObjAirspace    = "airspace/near"
	AirspaceSchema = 1
)

// Airspaces returns the airspace to draw and alert on: this host's own file,
// else what the gateway sent, else nil. A set is never changed; a new one
// takes its place, so compare the pointer to see a change.
func (e *Env) Airspaces() *airspace.Set {
	if e.Airspace != nil {
		return e.Airspace
	}
	e.airMu.Lock()
	defer e.airMu.Unlock()
	return e.nearAir
}

// watchAirspace takes the gateway's airspace, on a host with none.
func (e *Env) watchAirspace(port bus.Port) {
	if e.Airspace != nil {
		return
	}
	port.Objects().Watch(ObjAirspace, AirspaceSchema, func(o bus.Object) {
		e.airMu.Lock()
		defer e.airMu.Unlock()
		// every panel of the host watches it, and a gateway of before may
		// still have an old one
		if !o.Version.Newer(e.nearAirVer) {
			return
		}
		e.nearAirVer = o.Version
		s, err := airspace.Decode(o.Data, e.nearAir)
		if err != nil {
			slog.Warn("navbus: airspace from the gateway", "error", err)
			return
		}
		slog.Info("navbus: airspace from the gateway", "airspaces", s.Len())
		e.nearAir = s
	})
}
