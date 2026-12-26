package all

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
	"github.com/irai/fshub/panels/sim/navcache"
	"github.com/irai/fshub/panels/sim/simtest"
)

// countSim is the fake simulator, counting the airports asked for.
type countSim struct {
	*simtest.FakeSim
	fetches atomic.Int64
}

func (s *countSim) AirportFacility(ident string, d time.Duration) (*facility.Airport, error) {
	s.fetches.Add(1)
	return s.FakeSim.AirportFacility(ident, d)
}

// countHooks is the gateway of a simulator with a navigation cache.
type countHooks struct {
	s     *countSim
	cache *navcache.Store
}

func (h countHooks) Connect(context.Context) (bus.SimPanel, error) {
	p := sim.New(h.s)
	for _, e := range sim.DefaultExtensions() {
		if _, ok := e.(sim.Procs); ok {
			e = sim.Procs{Cache: h.cache}
		}
		p.AddExtension(e)
	}
	return p, nil
}

// xmpAirport is a fictional airport with an ILS approach.
func xmpAirport(ident string, lat, lon float64, runways int) *facility.Airport {
	a := &facility.Airport{Ident: ident, Region: "YM", Name: ident + " EXAMPLE", Lat: lat, Lon: lon, MagVar: 348,
		Approaches: []*facility.Approach{{Type: facility.ApproachRNAV, Runway: "17",
			Final: []facility.Leg{
				{Type: "IF", FixIdent: "XMPIF", FixType: 'W', FixLat: lat + 0.2, FixLon: lon, IAF: true},
				{Type: "TF", FixIdent: "XMPFF", FixType: 'W', FixLat: lat + 0.1, FixLon: lon, FAF: true},
				{Type: "TF", FixIdent: "RW17", FixType: 'R', FixLat: lat + 0.01, FixLon: lon, MAP: true}}}}}
	for i := 0; i < runways; i++ {
		a.Runways = append(a.Runways, facility.Runway{Lat: lat, Lon: lon, HeadingT: 170, Primary: "17", Secondary: "35", LengthFt: 5000 + float64(i)})
	}
	return a
}

// The gateway keeps the simulator's navigation database on disk while the
// simulator is connected: the whole airport list is fetched in the
// background, an airport that changed is replaced, one the simulator
// dropped is removed, and an up-to-date cache asks the simulator nothing.
// With the demo aircraft and no simulator, the gateway serves the cache, so
// a navigator on another host has the airports, fixes and procedures.
func TestGatewayNavCache(t *testing.T) { synctest.Test(t, testGatewayNavCache) }

func testGatewayNavCache(t *testing.T) {
	dir := t.TempDir()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	xmpa, xmpb := geo.LatLon{Lat: -33.4, Lon: 149.6}, geo.LatLon{Lat: -34.4, Lon: 148.6}

	// connect runs one gateway with the fake simulator until fn returns
	connect := func(airports map[string]*facility.Airport, fn func(c *navcache.Store, s *countSim)) {
		c, err := navcache.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		fake := simtest.New()
		fake.Airports = airports
		fake.Waypoints = []facility.ListWaypoint{{Ident: "XMPFX", Region: "YM", Lat: -33.9, Lon: 149.2}}
		fake.Navaids = []facility.ListNavaid{{Ident: "XVD", Region: "YM", Type: facility.NavaidVOR, Lat: -33.5, Lon: 149.5, FreqKHz: 112300}}
		cs := &countSim{FakeSim: fake}
		in, _ := bus.New(bus.Config{InstanceID: 1, Transport: bus.NewMemNet().Endpoint("0"), Timing: bus.FastTiming(), Logger: quiet,
			Sim: countHooks{cs, c}})
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go in.Run(ctx)
		fn(c, cs)
		cancel()
		time.Sleep(time.Second) // the crawl ends before the cache closes
	}

	// first connection: both airports are fetched
	connect(map[string]*facility.Airport{"XMPA": xmpAirport("XMPA", xmpa.Lat, xmpa.Lon, 1), "XMPB": xmpAirport("XMPB", xmpb.Lat, xmpb.Lon, 1)},
		func(c *navcache.Store, s *countSim) {
			waitFor(t, "both airports cached", 30*time.Second, func() bool { return c.Len() == 2 })
		})

	// second connection, same database: nothing is asked for
	connect(map[string]*facility.Airport{"XMPA": xmpAirport("XMPA", xmpa.Lat, xmpa.Lon, 1), "XMPB": xmpAirport("XMPB", xmpb.Lat, xmpb.Lon, 1)},
		func(c *navcache.Store, s *countSim) {
			time.Sleep(30 * time.Second)
			if n := s.fetches.Load(); n != 0 {
				t.Fatalf("an up-to-date cache asked the simulator for %d airports", n)
			}
		})

	// a database update: XMPA has a new runway, XMPB is gone, XMPC is new
	xmpc := geo.LatLon{Lat: -35.4, Lon: 147.6}
	connect(map[string]*facility.Airport{"XMPA": xmpAirport("XMPA", xmpa.Lat, xmpa.Lon, 2), "XMPC": xmpAirport("XMPC", xmpc.Lat, xmpc.Lon, 1)},
		func(c *navcache.Store, s *countSim) {
			waitFor(t, "the cache follows the update", 30*time.Second, func() bool {
				a, err := c.AirportFacility("XMPA", 0)
				_, errB := c.AirportFacility("XMPB", 0)
				_, errC := c.AirportFacility("XMPC", 0)
				return err == nil && len(a.Runways) == 2 && errB != nil && errC == nil
			})
		})

	// no simulator: the demo aircraft's gateway serves the cache to a GTN
	// on another host
	c, err := navcache.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	net := bus.NewMemNet()
	var ins []*bus.Instance
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = sim.Hooks{NoReal: true, DemoOn: func() bool { return true }, RealRunning: func() bool { return false },
				NavCache: func() *navcache.Store { return c },
				NewDemo: func() fs.FlightSimulatorInterface {
					return demo.New(demo.Options{Start: geo.LatLon{Lat: -33.9244, Lon: 150.9883}, HeadingMag: 90, IASKt: 120, AltFt: 3500})
				}}
		}
		in, _ := bus.New(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		ins = append(ins, in)
	}
	env := &navbus.Env{DB: navdb.Demo(), SimProcs: true}
	ins[1].AddPanel("screen", gtn625.New(env, "screen"))
	waitFor(t, "the cached airport, waypoint and navaid lists reach the GTN", 30*time.Second, func() bool {
		return len(env.DB.Find("XMPC", xmpc)) == 1 && len(env.DB.Find("XMPFX", xmpc)) == 1 && len(env.DB.FindKind("XVD", navdb.VOR, xmpc)) == 1
	})
	if l := env.DB.Find("XMPB", xmpb); len(l) != 0 {
		t.Fatalf("an airport the simulator dropped is still listed: %+v", l[0])
	}
	_, port, _ := ins[1].Panel("screen")
	procs := env.ProcDB(port)
	var ap *navdb.AirportProcs
	waitFor(t, "XMPA's procedures from the cache", 30*time.Second, func() bool {
		ap = procs.Airport("XMPA")
		return ap != nil && len(ap.Approaches) == 1
	})
	if len(ap.Airport.Runways) != 2 || len(ap.Approaches[0].Common) != 3 {
		t.Fatalf("XMPA from the cache: %d runways, %d legs", len(ap.Airport.Runways), len(ap.Approaches[0].Common))
	}
}
