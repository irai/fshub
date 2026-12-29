package app

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"testing/synctest"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/panels/flightctl"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim/demo"
)

// The demo aircraft is switched on from the system screen. With it on, an
// instance started with -nosim becomes the gateway flying it, and the
// Demo Aircraft window, which turning the demo on opens, sees it.
func TestDemoAircraft(t *testing.T) { synctest.Test(t, testDemoAircraft) }

func testDemoAircraft(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := bus.NewMemStore()
	store.Set(keyTerrainDownload, "0")
	a := &App{Opts: Options{Store: store, Logger: quiet, NoSim: true, Env: navbus.EnvOptions{PlansDir: t.TempDir()}, TerrainCache: t.TempDir(), NavCache: "-"}}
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
	if a.DemoOn() {
		t.Fatal("the demo is on by default")
	}
	if err := a.PowerDemo(true); err != nil {
		t.Fatal(err)
	}
	if !a.DemoOn() {
		t.Fatal("demo switch did not turn it on")
	}
	// a restart on the same settings, also those of a version that saved the
	// switch, starts with the demo off
	store.Set("sim.demo", "1")
	if again := (&App{Opts: a.Opts}); again.DemoOn() {
		t.Fatal("the demo is on after a restart")
	}
	waitFor(t, "the demo gateway", a.IsGateway)
	for _, p := range in.Directory().ByRole("sim") {
		if p.Desc == nil || len(p.Desc.Caps) == 0 || p.Desc.Caps[0] != "sim."+demo.Name {
			t.Fatalf("sim panel %+v", p.Desc)
		}
	}
	key := a.keyOfType(flightctl.Type)
	if key == "" {
		t.Fatal("no Demo Aircraft window")
	}
	waitFor(t, "the Demo Aircraft window sees the demo", func() bool {
		p, _, _ := in.Panel(key)
		return p.(*flightctl.Panel).Speed() > 0 // the demo's airspeed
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
	if err := a.PowerDemo(false); err != nil {
		t.Fatal(err)
	}
	if a.DemoOn() {
		t.Fatal("demo switch did not turn it off")
	}
}
