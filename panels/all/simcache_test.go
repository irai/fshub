package all

import (
	"io"
	"log/slog"
	"path/filepath"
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

// A GTN on another host keeps the airports it fetched from the simulator
// in its own waypoint cache. When the simulator connects, the cache is
// refreshed through the gateway's sim panel: a runway added in an AIRAC
// update reaches the cached airport.
func TestRemoteWaypointCacheRefresh(t *testing.T) { synctest.Test(t, testRemoteWaypointCacheRefresh) }

func testRemoteWaypointCacheRefresh(t *testing.T) {
	path := filepath.Join(t.TempDir(), "simwaypoints.json")
	ybth := geo.LatLon{Lat: -33.4068, Lon: 149.6512}

	// a previous session fetched YBTH with one runway
	old, _ := navdb.OpenWaypointCache(path, 0)
	db := navdb.Demo()
	db.SetWaypointCache(old)
	db.FindOrFetch("YBTH", ybth, navdb.NewFetchProcDB(func(string) (func() *navdb.AirportProcs, error) {
		return func() *navdb.AirportProcs {
			w := db.Match("YBTH", navdb.Airport, "", ybth, 12)
			w.Name, w.Runways = "BATHURST", []navdb.Runway{{Name: "17/35", LengthFt: 5600}}
			return navdb.NewAirportProcs(w, 12, nil)
		}, nil
	}, time.Second, nil))

	r := newRig(t, 2)
	r.sim.Update(func(f *simtest.FakeSim) {
		f.Airports = map[string]*facility.Airport{"YBTH": {Ident: "YBTH", Name: "BATHURST", Lat: ybth.Lat, Lon: ybth.Lon, MagVar: 348,
			Runways: []facility.Runway{{Primary: "17", Secondary: "35", LengthFt: 5600}, {Primary: "08", Secondary: "26", LengthFt: 2300}}}}
	})
	waitFor(t, "gateway sim panel", 4*time.Second, func() bool { return len(r.ins[1].Directory().ByRole("sim")) == 1 })

	env, err := navbus.LoadEnv(navbus.EnvOptions{WaypointCache: path}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if l := env.DB.Find("YBTH", ybth); len(l) != 1 || len(l[0].Runways) != 1 {
		t.Fatalf("cached YBTH before the refresh: %+v", l)
	}
	r.ins[1].AddPanel("screen", gtn625.New(env, "screen"))
	waitFor(t, "YBTH refreshed from the simulator", 6*time.Second, func() bool {
		l := env.DB.Find("YBTH", ybth)
		return len(l) == 1 && len(l[0].Runways) == 2
	})
	waitFor(t, "cache saved", 2*time.Second, func() bool {
		c, _ := navdb.OpenWaypointCache(path, 0)
		d := navdb.Demo()
		d.SetWaypointCache(c)
		l := d.Find("YBTH", ybth)
		return len(l) == 1 && len(l[0].Runways) == 2
	})
}
