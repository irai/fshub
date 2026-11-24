package app

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/bus"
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
	a := &App{Opts: Options{Store: store, Logger: quiet, Env: navbus.EnvOptions{PlansDir: t.TempDir()}}, Instance: in}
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

func post(t *testing.T, h http.Handler, path string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST %s: %d %s", path, rec.Code, rec.Body)
	}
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

// Panels run without being added; turning one off stops it and is
// remembered across a restart; opening it turns it back on.
func TestPanelsOnByDefault(t *testing.T) {
	store := bus.NewMemStore()
	a := newTestApp(t, store, false)
	h := a.Handler()
	if a.keyOfType("garmin.gtn625") == "" || a.keyOfType("fshub.radio") == "" {
		t.Fatalf("panels not started by default: %v", a.Instance.LocalKeys())
	}
	page := get(t, h, "/").Body.String()
	if !strings.Contains(page, `href="/open/garmin.gtn625"`) || !strings.Contains(page, "turn off") {
		t.Fatalf("cockpit page lacks the GTN link or switch:\n%s", page)
	}

	post(t, h, "/enable?type=garmin.gtn625&on=0")
	if a.keyOfType("garmin.gtn625") != "" {
		t.Fatal("GTN still runs after it was turned off")
	}
	b := newTestApp(t, store, false) // restart with the same settings
	if b.keyOfType("garmin.gtn625") != "" || b.keyOfType("fshub.radio") == "" {
		t.Fatalf("after restart: %v", b.Instance.LocalKeys())
	}

	rec := get(t, b.Handler(), "/open/garmin.gtn625")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/panel/gtn625-1/" {
		t.Fatalf("open: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if !b.Enabled("garmin.gtn625") || len(b.keysOfType("garmin.gtn625")) != 1 {
		t.Fatal("opening a panel that is off does not turn it on once")
	}
	if rec := get(t, h, "/open/nosuch"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown type: %d", rec.Code)
	}
}

// Services are listed and run only on the gateway.
func TestServicesOnlyOnGateway(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	h := a.Handler()
	post(t, h, "/enable?type=adapter.efbout&on=1")
	if a.keyOfType("adapter.efbout") != "" {
		t.Fatal("a service runs on an instance that is not the gateway")
	}
	if page := get(t, h, "/").Body.String(); strings.Contains(page, "type=adapter.") {
		t.Fatal("services can be switched on an instance that is not the gateway")
	}

	g := newTestApp(t, bus.NewMemStore(), true)
	waitFor(t, "the gateway", g.IsGateway)
	if g.keyOfType("adapter.efbout") != "" {
		t.Fatal("a service is on by default")
	}
	post(t, g.Handler(), "/enable?type=adapter.efbout&on=1")
	if g.keyOfType("adapter.efbout") == "" {
		t.Fatal("the service did not start on the gateway")
	}
	if page := get(t, g.Handler(), "/").Body.String(); !strings.Contains(page, "type=adapter.efbout&amp;on=0") {
		t.Fatalf("gateway page lacks the service switch:\n%s", page)
	}
}

// The bridge install result shows on the cockpit page, escaped.
func TestCockpitShowsBridgeNotes(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	a.bridgeNotes = []string{"Installed the fshub bridge 0.1.0 for MSFS 2024. If MSFS is running, restart it to load the bridge.", "<b>x</b>"}
	page := get(t, a.Handler(), "/").Body.String()
	if !strings.Contains(page, `<p class=note>Installed the fshub bridge 0.1.0`) {
		t.Fatalf("no install note:\n%s", page)
	}
	if strings.Contains(page, "<b>x</b>") {
		t.Fatal("note not escaped")
	}
}
