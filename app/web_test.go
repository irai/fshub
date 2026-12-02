package app

import (
	"context"
	"fmt"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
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

// Nothing runs until opened; an opened panel stays on across a restart;
// turning one off stops it and is remembered; opening it turns it back on.
func TestPanelsStartWhenOpened(t *testing.T) {
	store := bus.NewMemStore()
	a := newTestApp(t, store, false)
	h := a.Handler()
	if len(a.Instance.LocalKeys()) != 0 {
		t.Fatalf("panels running before anything was opened: %v", a.Instance.LocalKeys())
	}
	page := get(t, h, "/").Body.String()
	if !strings.Contains(page, `href="/open/garmin.gtn625"`) || !strings.Contains(page, "turn on") {
		t.Fatalf("cockpit page lacks the GTN link or switch:\n%s", page)
	}
	for _, typ := range []string{"garmin.gtn625", "fshub.audio"} {
		if rec := get(t, h, "/open/"+typ); rec.Code != http.StatusSeeOther {
			t.Fatalf("open %s: %d", typ, rec.Code)
		}
	}
	if a.keyOfType("garmin.gtn625") == "" || a.keyOfType("fshub.audio") == "" {
		t.Fatalf("opened panels not running: %v", a.Instance.LocalKeys())
	}
	if page := get(t, h, "/").Body.String(); !strings.Contains(page, "turn off") {
		t.Fatalf("cockpit page lacks the switch to turn a running panel off:\n%s", page)
	}

	post(t, h, "/enable?type=garmin.gtn625&on=0")
	if a.keyOfType("garmin.gtn625") != "" {
		t.Fatal("GTN still runs after it was turned off")
	}
	b := newTestApp(t, store, false) // restart with the same settings
	if b.keyOfType("garmin.gtn625") != "" || b.keyOfType("fshub.audio") == "" {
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

// A panel with a screen has a screen-only page: no bezel, the native size
// on the page, frames at the asked render scale, and taps reaching the
// panel. The cockpit page links to it.
func TestScreenOnlyPage(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	h := a.Handler()
	key, err := a.OpenPanel("garmin.gtn625")
	if err != nil {
		t.Fatal(err)
	}
	if page := get(t, h, "/").Body.String(); !strings.Contains(page, `href="/screen/`+key+`/"`) {
		t.Fatalf("cockpit page lacks the screen-only link:\n%s", page)
	}
	if rec := get(t, h, "/screen/"+key); rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/screen/"+key+"/" {
		t.Fatalf("no trailing slash: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	page := get(t, h, "/screen/"+key+"/").Body.String()
	if !strings.Contains(page, "const W = 600, H = 266;") || strings.Contains(page, "bezel") {
		t.Fatalf("screen-only page:\n%s", page)
	}
	for _, s := range []int{1, 2} {
		rec := get(t, h, fmt.Sprintf("/screen/%s/screen.png?s=%d", key, s))
		img, err := png.Decode(rec.Body)
		if err != nil {
			t.Fatalf("s=%d: %v", s, err)
		}
		if b := img.Bounds(); b.Dx() != 600*s || b.Dy() != 266*s {
			t.Fatalf("s=%d: frame is %v", s, b)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/screen/"+key+"/touch?x=10&y=10", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("touch: %d", rec.Code)
	}
	if rec := get(t, h, "/screen/"+key+"/touch?x=1&y=1"); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("touch by GET: %d", rec.Code)
	}
	if rec := get(t, h, "/screen/nosuch/"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown panel: %d", rec.Code)
	}
}

// The cockpit page has a stop button; a POST to /stop answers with a page
// and then ends Run's context. A GET does not stop anything.
func TestStopFromCockpit(t *testing.T) { synctest.Test(t, testStopFromCockpit) }

func testStopFromCockpit(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	h := a.Handler()
	if page := get(t, h, "/").Body.String(); !strings.Contains(page, `action="/stop"`) {
		t.Fatalf("cockpit page lacks the stop button:\n%s", page)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/stop", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("stop before Run: %d", rec.Code)
	}

	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	a.stop = func() { cancel(); close(stopped) }
	if rec := get(t, h, "/stop"); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("stop by GET: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/stop", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "fshub stopped") {
		t.Fatalf("stop: %d %s", rec.Code, rec.Body)
	}
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not end the app")
	}
	if ctx.Err() == nil {
		t.Fatal("context not cancelled")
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
