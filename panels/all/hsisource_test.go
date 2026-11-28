package all

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/garmin/gns530"
	"github.com/irai/fshub/panels/navbus"
)

// A nav source with VLOC in the cockpit profile sets the simulator's HSI
// source, as a NAV_SOURCE_SELECT would: a new gateway after a failover
// applies the choice it finds. With no choice made, the simulator's HSI
// source is left alone.
func TestProfileHSISource(t *testing.T) { synctest.Test(t, testProfileHSISource) }

func testProfileHSISource(t *testing.T) {
	r := newRig(t, 2)
	cps := withCockpit(r)
	gns := gns530.New(&navbus.Env{DB: navdb.Demo()}, "screen")
	r.ins[1].AddPanel("screen", gns)
	waitFor(t, "GNS on the bus", 4*time.Second, func() bool { return len(navbus.NavSources(r.ins[0].Directory())) == 1 })
	time.Sleep(500 * time.Millisecond)
	for _, s := range r.sim.SetsCopy() {
		if s == "set NAV_SOURCE 1 0" || s == "set NAV_SOURCE 1 1" {
			t.Fatalf("HSI source set with no choice made: %s", s)
		}
	}
	name := navbus.NavSources(r.ins[0].Directory())[0].Name()
	waitFor(t, "edit accepted", 3*time.Second, func() bool {
		return cps[1].Edit(cockpit.Edit{Op: "navsource", HSI: 1, Panel: name, VLOC: true}) == nil
	})
	waitFor(t, "HSI source to NAV1", 5*time.Second, hasSet(r, "set NAV_SOURCE 1 0"))
	cps[1].Edit(cockpit.Edit{Op: "navsource", HSI: 1, Panel: name})
	waitFor(t, "HSI source back to GPS", 5*time.Second, hasSet(r, "set NAV_SOURCE 1 1"))
}
