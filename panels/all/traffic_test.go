package all

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/gnc355"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim/simtest"
)

// The simulator's AI aircraft reach a GNC on another instance over the
// TRAFFIC label, nearest first; a simulator with no list sends none.
func TestTrafficReachesTheGNC(t *testing.T) { synctest.Test(t, testTrafficReachesTheGNC) }

func testTrafficReachesTheGNC(t *testing.T) {
	r := newRig(t, 2)
	env := &navbus.Env{DB: navdb.Demo()}
	gnc := gnc355.New(env, "screen")
	r.ins[1].AddPanel("screen", gnc)

	time.Sleep(500 * time.Millisecond)
	if n := len(gnc.U.Traffic()); n != 0 {
		t.Fatalf("%d targets before the simulator has a list", n)
	}
	r.sim.Update(func(f *simtest.FakeSim) {
		f.TrafficOK = true
		f.Targets = []fs.TrafficTarget{
			{ID: "FAR", Lat: -33.5, Lon: 151.0, AltFt: 5000, TrackTrue: 180, GSKt: 200},
			{ID: "NEAR", Lat: -33.91, Lon: 151.01, AltFt: 3000, TrackTrue: 90, GSKt: 110, VSFpm: 700},
		}
	})
	waitFor(t, "the GNC gets the traffic", 5*time.Second, func() bool { return len(gnc.U.Traffic()) == 2 })
	tg := gnc.U.Traffic()
	if tg[0].ID != "NEAR" || tg[1].ID != "FAR" {
		t.Fatalf("order %s, %s; want nearest first", tg[0].ID, tg[1].ID)
	}
	if tg[0].VSFpm != 700 || tg[0].GSKt != 110 {
		t.Fatalf("NEAR decoded as %+v", tg[0])
	}
}
