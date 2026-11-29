package sim

import (
	"testing"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim/simtest"
)

// bare is a simulator with no optional services.
type bare struct{ fs.FSEmpty }

func (*bare) Name() string { return "BARE" }

func TestCapabilitiesFollowTheSimulator(t *testing.T) {
	caps := func(s fs.FlightSimulatorInterface) map[string]bool {
		p := &Panel{Sim: s}
		for _, e := range DefaultExtensions() {
			p.AddExtension(e)
		}
		out := map[string]bool{}
		for _, c := range p.Descriptor().Caps {
			out[c] = true
		}
		return out
	}
	full := caps(simtest.New())
	for _, c := range []string{navbus.CapProcs, CapAirportList, CapWaypointList, CapTraffic} {
		if !full[c] {
			t.Errorf("fake simulator lacks %s: %v", c, full)
		}
	}
	if full[CapCalc] {
		t.Error("fake simulator claims calculator code")
	}
	none := caps(&bare{})
	for _, c := range []string{navbus.CapProcs, CapAirportList, CapWaypointList, CapTraffic, CapCalc} {
		if none[c] {
			t.Errorf("bare simulator claims %s", c)
		}
	}
}
