package navbus

import (
	"log/slog"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/panels"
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
// else what the gateway sent, else nil. It is nil while airspace is off. A
// set is never changed; a new one takes its place, so compare the pointer to
// see a change.
func (e *Env) Airspaces() *airspace.Set {
	if e.Off()[panels.DataAirspace] {
		return nil
	}
	if s := e.OwnAirspace(); s != nil {
		return s
	}
	e.airMu.Lock()
	defer e.airMu.Unlock()
	return e.nearAir
}

// OwnAirspace returns the airspace of this host's own files that are on, or
// nil. The gateway shares it with the other hosts.
func (e *Env) OwnAirspace() *airspace.Set {
	if e.Off()[panels.DataAirspace] {
		return nil
	}
	if e.Airspace != nil {
		return e.Airspace
	}
	for _, src := range []string{panels.SourceFile, panels.SourceXPlane} {
		if s := e.AirspaceOf(panels.DataSource(panels.DataAirspace, src)); s != nil && e.On(panels.DataAirspace, src) {
			return s
		}
	}
	return nil
}

// watchAirspace takes the gateway's airspace. A host with a file of its own
// keeps it too, for when the file is switched off.
func (e *Env) watchAirspace(port bus.Port) {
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
