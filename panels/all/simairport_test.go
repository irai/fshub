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
	"github.com/irai/fshub/panels/garmin/gtn635"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim/simtest"
)

// A GTN 635 on the gateway and one on another host each get the
// simulator's world airport list through the sim panel, so YBTH (not in the
// demo data) is spelled, and entering it brings its name from the simulator.
func TestGTN635SimAirport(t *testing.T) { synctest.Test(t, testGTN635SimAirport) }

func testGTN635SimAirport(t *testing.T) {
	ybth := geo.LatLon{Lat: -33.4094, Lon: 149.6519}
	r := newRig(t, 2)
	r.sim.Update(func(f *simtest.FakeSim) {
		f.Airports = map[string]*facility.Airport{
			"YBTH": {Ident: "YBTH", Region: "YM", Name: "Bathurst", Lat: ybth.Lat, Lon: ybth.Lon, MagVar: 348},
			"YORG": {Ident: "YORG", Region: "YM", Name: "Orange", Lat: -33.3817, Lon: 149.1333, MagVar: 348},
		}
	})
	for i := range r.ins {
		waitFor(t, "sim panel", 4*time.Second, func() bool { return len(r.ins[i].Directory().ByRole("sim")) == 1 })
		env, err := navbus.LoadEnv(navbus.EnvOptions{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
		if err != nil {
			t.Fatal(err)
		}
		p := gtn635.New(env, "screen")
		r.ins[i].AddPanel("screen", p)
		waitFor(t, "airport list loaded", 6*time.Second, func() bool {
			w := env.DB.SpellNFind("YOR", navdb.Airport)
			return w != nil && w.Ident == "YORG"
		})
		if w := env.DB.SpellNFind("YBT", navdb.Airport); w == nil || w.Ident != "YBTH" || !w.Partial {
			t.Fatalf("host %d: spelling YBT gives %+v", i, w)
		}
		if l := env.DB.FindOrFetch("YBTH", ybth, p.U.Procs); len(l) != 1 || l[0].Name != "Bathurst" || l[0].Partial {
			t.Fatalf("host %d: YBTH %+v", i, l)
		}
	}
}
