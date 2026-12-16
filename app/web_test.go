package app

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/simtest"
)

// simHooks connect to a fake simulator, so the instance becomes the
// gateway.
type simHooks struct{}

func (simHooks) Connect(context.Context) (bus.SimPanel, error) { return sim.New(simtest.New()), nil }

func newTestApp(t *testing.T, store bus.Store, withSim bool) *App {
	t.Helper()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := bus.Config{Transport: bus.NewMemNet().Endpoint("a"), Store: store, App: "fshub test", Host: "test", Timing: bus.FastTiming(), Logger: quiet}
	if withSim {
		cfg.Sim = simHooks{}
	}
	in, err := bus.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go in.Run(ctx)
	if _, ok := store.Get(keyTerrainDownload); !ok {
		store.Set(keyTerrainDownload, "0") // tests never download
	}
	a := &App{Opts: Options{Store: store, Logger: quiet, Env: navbus.EnvOptions{PlansDir: t.TempDir()}, TerrainCache: t.TempDir()}, Instance: in}
	t.Cleanup(a.closeTerrain)
	a.syncPanels()
	go a.watchGateway(ctx)
	return a
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

// set changes a setting of an app's own host.
func set(t *testing.T, a *App, id, value string) {
	t.Helper()
	if _, err := a.SetSetting(id, value); err != nil {
		t.Fatalf("set %s %q: %v", id, value, err)
	}
}

// setting finds one of an app's own settings.
func setting(a *App, id string) (cockpit.Setting, bool) {
	return settingIn(a.HostSettings().Sections, id)
}

// settingIn finds a setting, or a tick box, in sections.
func settingIn(secs []cockpit.Section, id string) (cockpit.Setting, bool) {
	for _, s := range secs {
		for _, it := range s.Items {
			if it.ID == id {
				return it, true
			}
		}
		if s.Checks == nil {
			continue
		}
		for _, r := range s.Checks.Rows {
			for _, b := range r.Boxes {
				if b.ID == id {
					return cockpit.Setting{ID: id, Title: r.Title, On: b.On}, true
				}
			}
		}
	}
	return cockpit.Setting{}, false
}

// section finds a section of an app's own settings by its title.
func section(a *App, title string) (cockpit.Section, bool) {
	for _, s := range a.HostSettings().Sections {
		if s.Title == title {
			return s, true
		}
	}
	return cockpit.Section{}, false
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for " + what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Nothing runs until turned on; a panel that is on stays on across a
// restart; turning one off stops it and is remembered.
func TestPanelsStartWhenTurnedOn(t *testing.T) {
	store := bus.NewMemStore()
	a := newTestApp(t, store, false)
	if len(a.Instance.LocalKeys()) != 0 {
		t.Fatalf("panels running before anything was turned on: %v", a.Instance.LocalKeys())
	}
	for _, typ := range []string{"garmin.gtn625", "garmin.gma340"} {
		if err := a.PowerPanel(typ, true); err != nil {
			t.Fatal(err)
		}
	}
	if a.keyOfType("garmin.gtn625") == "" || a.keyOfType("garmin.gma340") == "" {
		t.Fatalf("panels that are on not running: %v", a.Instance.LocalKeys())
	}
	if err := a.PowerPanel("garmin.gtn625", false); err != nil || a.keyOfType("garmin.gtn625") != "" {
		t.Fatalf("GTN still runs after it was turned off: %v", err)
	}
	b := newTestApp(t, store, false) // restart with the same settings
	if b.keyOfType("garmin.gtn625") != "" || b.keyOfType("garmin.gma340") == "" {
		t.Fatalf("after restart: %v", b.Instance.LocalKeys())
	}
	if _, err := b.OpenPanel("garmin.gtn625"); err != nil || !b.Enabled("garmin.gtn625") || len(b.keysOfType("garmin.gtn625")) != 1 {
		t.Fatalf("opening a panel that is off does not turn it on once: %v", err)
	}
}

// The browser has links to the panels that are on and nothing to change:
// the control pages are gone.
func TestBrowserOnlyShowsPanels(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	h := a.Handler()
	if page := get(t, h, "/").Body.String(); !strings.Contains(page, "No panel is on here") {
		t.Fatalf("page with nothing on:\n%s", page)
	}
	key, err := a.OpenPanel("garmin.gtn625")
	if err != nil {
		t.Fatal(err)
	}
	page := get(t, h, "/").Body.String()
	if !strings.Contains(page, `href="/panel/`+key+`/">GTN 625<`) {
		t.Fatalf("no link to the GTN:\n%s", page)
	}
	if strings.Contains(page, "<form") || strings.Contains(page, "<button") {
		t.Fatalf("the page changes something:\n%s", page)
	}
	if rec := get(t, h, "/panel/"+key+"/"); rec.Code != http.StatusOK {
		t.Fatalf("the GTN's page: %d", rec.Code)
	}
	for _, gone := range []string{"/setup", "/status", "/open/garmin.gtn625", "/enable", "/cockpit", "/terrain", "/mirror", "/realsimgear", "/screenonly", "/demo", "/stop", "/aircraft"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, gone, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s still answers: %d", gone, rec.Code)
		}
	}
}

// Services are listed and run only on the gateway.
func TestServicesOnlyOnGateway(t *testing.T) {
	const efb = setService + "adapter.efbout"
	a := newTestApp(t, bus.NewMemStore(), false)
	if _, err := a.SetSetting(efb, "1"); err == nil || a.keyOfType("adapter.efbout") != "" {
		t.Fatal("a service runs on an instance that is not the gateway")
	}
	if _, ok := section(a, "Services"); ok {
		t.Fatal("services can be switched on an instance that is not the gateway")
	}

	g := newTestApp(t, bus.NewMemStore(), true)
	waitFor(t, "the gateway", g.IsGateway)
	if it, ok := setting(g, efb); !ok || it.On || g.keyOfType("adapter.efbout") != "" {
		t.Fatalf("the service at the start: %+v %t", it, ok)
	}
	set(t, g, efb, "1")
	if it, _ := setting(g, efb); !it.On || it.Bad || g.keyOfType("adapter.efbout") == "" {
		t.Fatalf("the service did not start on the gateway: %+v", it)
	}
	set(t, g, efb, "0")
	if g.keyOfType("adapter.efbout") != "" {
		t.Fatal("the service still runs")
	}
	if _, err := g.SetSetting(setService+"garmin.gtn625", "1"); err == nil {
		t.Fatal("a panel turned on as a service")
	}
}

// Stop fshub answers, and then ends Run's context. It asks first.
func TestStopFromSettings(t *testing.T) { synctest.Test(t, testStopFromSettings) }

func testStopFromSettings(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	if it, ok := setting(a, setStop); !ok || it.Confirm == "" {
		t.Fatalf("stop: %+v %t", it, ok)
	}
	if _, err := a.SetSetting(setStop, ""); err == nil {
		t.Fatal("stopped before Run")
	}
	stopped := make(chan struct{})
	a.stop = func() { close(stopped) }
	set(t, a, setStop, "")
	select {
	case <-stopped:
		t.Fatal("stopped before the answer left")
	default:
	}
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not end the app")
	}
}

// The bridge install result is in the settings.
func TestSettingsShowBridgeNotes(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	if _, ok := section(a, "MSFS bridge"); ok {
		t.Fatal("a bridge section with nothing to say")
	}
	a.bridgeNotes = []string{"Installed the fshub bridge 0.1.0 for MSFS 2024."}
	if s, _ := section(a, "MSFS bridge"); s.Note != a.bridgeNotes[0] {
		t.Fatalf("section %+v", s)
	}
}
