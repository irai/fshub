package app

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels/navbus"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	store := bus.NewMemStore()
	in, err := bus.New(bus.Config{Transport: bus.NewMemNet().Endpoint("a"), Store: store, App: "fshub test", Host: "test"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go in.Run(ctx)
	return &App{Opts: Options{Store: store, Logger: slog.Default(), Env: navbus.EnvOptions{PlansDir: t.TempDir()}}, Instance: in}
}

// Opening a panel type starts it once; opening it again goes to the same
// panel.
func TestOpenOnDemand(t *testing.T) {
	a := newTestApp(t)
	h := a.Handler()
	open := func() string {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/open/garmin.gtn625", nil))
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("open: %d %s", rec.Code, rec.Body)
		}
		return rec.Header().Get("Location")
	}
	first, second := open(), open()
	if first != "/panel/gtn625-1/" || second != first {
		t.Fatalf("opened %q then %q", first, second)
	}
	if n := len(a.Instance.LocalKeys()); n != 1 {
		t.Fatalf("%d local panels, want 1", n)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	page := rec.Body.String()
	if !strings.Contains(page, `href="/open/garmin.gtn625"`) || !strings.Contains(page, "(running)") {
		t.Fatalf("cockpit page lacks the open link or running note:\n%s", page)
	}
	if strings.Contains(page, `href="/open/adapter.`) {
		t.Fatal("services are listed as panels to open")
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/open/nosuch", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown type: %d", rec.Code)
	}
}
