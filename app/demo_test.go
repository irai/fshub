package app

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/panels/flightctl"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim/demo"
)

// The demo aircraft is switched on from the cockpit page. With it on, an
// instance started with -nosim becomes the gateway flying it, and the
// flight test panel, which turning the demo on starts, sees it.
func TestDemoAircraft(t *testing.T) { synctest.Test(t, testDemoAircraft) }

func testDemoAircraft(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := bus.NewMemStore()
	store.Set(keyTerrainDownload, "0")
	a := &App{Opts: Options{Store: store, Logger: quiet, NoSim: true, Env: navbus.EnvOptions{PlansDir: t.TempDir()}, TerrainCache: t.TempDir()}}
	t.Cleanup(a.closeTerrain)
	in, err := bus.New(bus.Config{Transport: bus.NewMemNet().Endpoint("a"), Store: store, App: "fshub test", Host: "test",
		Timing: bus.FastTiming(), Logger: quiet, Sim: a.simHooks()})
	if err != nil {
		t.Fatal(err)
	}
	a.Instance = in
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go in.Run(ctx)
	a.syncPanels()
	go a.watchGateway(ctx)
	h := a.Handler()

	if page := get(t, h, "/").Body.String(); !strings.Contains(page, `action="/demo?on=1"`) || !strings.Contains(page, "Flight test panel") {
		t.Fatalf("cockpit page lacks the demo switch or the flight test panel:\n%s", page)
	}
	if a.DemoOn() {
		t.Fatal("the demo is on by default")
	}
	post(t, h, "/demo?on=1")
	if !a.DemoOn() {
		t.Fatal("demo switch did not turn it on")
	}
	waitFor(t, "the demo gateway", a.IsGateway)
	for _, p := range in.Directory().ByRole("sim") {
		if p.Desc == nil || len(p.Desc.Caps) == 0 || p.Desc.Caps[0] != "sim."+demo.Name {
			t.Fatalf("sim panel %+v", p.Desc)
		}
	}
	key := a.keyOfType(flightctl.Type)
	if key == "" {
		t.Fatal("no flight test panel")
	}
	waitFor(t, "the flight test panel sees the demo", func() bool {
		p, _, _ := in.Panel(key)
		return p.(*flightctl.Panel).ModeText() == "ALT" // the demo starts holding its altitude
	})
	// the demo starts at the airport nearest Sydney's Bankstown in the data
	s, ok := in.Latest(labels.GPSPosition, 0)
	if !ok {
		t.Fatal("no position")
	}
	pos := labels.DecodeGPSPosition(s.Rec)
	if d := geo.Distance(demoStart, geo.LatLon{Lat: pos.Lat, Lon: pos.Lon}); d > 5 {
		t.Fatalf("demo started %.1f NM from Bankstown", d)
	}
	post(t, h, "/demo?on=0")
	if a.DemoOn() {
		t.Fatal("demo switch did not turn it off")
	}
}
