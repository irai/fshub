package sim

import (
	"testing"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim/navcache"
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
	for _, c := range []string{navbus.CapProcs, CapAirportList, CapWaypointList, CapNavaidList, CapTraffic} {
		if !full[c] {
			t.Errorf("fake simulator lacks %s: %v", c, full)
		}
	}
	if full[CapCalc] {
		t.Error("fake simulator claims calculator code")
	}
	// a simulator with no facility records of its own (X-Plane) serves the
	// gateway's cache of the MSFS database once it has data
	c, err := navcache.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	cached := func() map[string]bool {
		p := &Panel{Sim: &bare{}}
		p.AddExtension(Procs{Cache: c})
		out := map[string]bool{}
		for _, cp := range p.Descriptor().Caps {
			out[cp] = true
		}
		return out
	}
	if got := cached(); got[navbus.CapProcs] || got[CapAirportList] {
		t.Errorf("an empty cache is served: %v", got)
	}
	c.PutAirport(&facility.Airport{Ident: "KXMP"}, 1, time.Now())
	c.SetAirportList([]byte("list"))
	if got := cached(); !got[navbus.CapProcs] || !got[CapAirportList] || got[CapWaypointList] {
		t.Errorf("a cache with an airport and the airport list: %v", got)
	}
	c.SetNavaidList([]byte("list"))
	if !cached()[CapNavaidList] {
		t.Error("the cached navaid list is not offered")
	}
	none := caps(&bare{})
	for _, c := range []string{navbus.CapProcs, CapAirportList, CapWaypointList, CapNavaidList, CapTraffic, CapCalc} {
		if none[c] {
			t.Errorf("bare simulator claims %s", c)
		}
	}
}
