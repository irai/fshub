package all

import (
	"io"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim/simtest"
)

// A GTN on another host gets the enroute fixes of the simulator's world
// waypoint list through the gateway's sim panel, so a fix that neither the
// open data nor X-Plane has can be entered. The position is made up.
func TestRemoteSimulatorFixes(t *testing.T) { synctest.Test(t, testRemoteSimulatorFixes) }

func testRemoteSimulatorFixes(t *testing.T) {
	gorpu := geo.LatLon{Lat: -33.5, Lon: 150.5}
	r := newRig(t, 2)
	r.sim.Update(func(f *simtest.FakeSim) {
		f.Waypoints = []facility.ListWaypoint{{Ident: "GORPU", Region: "YM", Lat: gorpu.Lat, Lon: gorpu.Lon}}
	})
	waitFor(t, "gateway sim panel", 4*time.Second, func() bool { return len(r.ins[1].Directory().ByRole("sim")) == 1 })

	env, err := navbus.LoadEnv(navbus.EnvOptions{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if l := env.DB.FindKind("GORPU", navdb.Intersection, gorpu); len(l) != 0 {
		t.Fatalf("GORPU before the simulator: %+v", l)
	}
	r.ins[1].AddPanel("screen", gtn625.New(env, "screen"))
	waitFor(t, "GORPU from the simulator", 8*time.Second, func() bool {
		l := env.DB.FindKind("GORPU", navdb.Intersection, gorpu)
		return len(l) == 1 && l[0].Source == navdb.SourceSimulator
	})
}
