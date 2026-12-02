package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/irai/fshub/bus"
)

// "Show controls" is on by default for a panel with a bezel, is saved, and
// does not exist for a panel that draws its whole front.
func TestControlsSetting(t *testing.T) {
	store := bus.NewMemStore()
	a := newTestApp(t, store, false)
	h := a.Handler()
	if !a.Controls("garmin.gtn625") {
		t.Fatal("GTN 625 controls off by default")
	}
	if a.Controls("fshub.audio") {
		t.Fatal("the audio panel has no bezel to show")
	}
	post(t, h, "/controls?type=garmin.gtn625") // the tick cleared: no "on"
	if a.Controls("garmin.gtn625") {
		t.Fatal("controls still on after the tick was cleared")
	}
	if v, _ := store.Get(controlsKey("garmin.gtn625")); v != "0" {
		t.Fatalf("saved %q, want 0", v)
	}
	post(t, h, "/controls?type=garmin.gtn625&on=1")
	if !a.Controls("garmin.gtn625") {
		t.Fatal("controls not back on")
	}
}

// From another device, or with -display none, opening a panel opens its
// browser page: a window would appear on this host, not where the person
// is. The page then offers no window ticks.
func TestOpenInBrowserFromElsewhere(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	h := a.Handler()
	rec := get(t, h, "/open/garmin.gtn625") // httptest requests come from 192.0.2.1
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/panel/") {
		t.Fatalf("open from another device: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if page := get(t, h, "/").Body.String(); strings.Contains(page, "/controls?") || strings.Contains(page, "in=browser") {
		t.Fatal("window choices offered to another device")
	}

	a.Opts.Display = "none"
	req := httptest.NewRequest(http.MethodGet, "/open/garmin.gtn625", nil)
	req.RemoteAddr = "127.0.0.1:50000"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if !strings.HasPrefix(rec.Header().Get("Location"), "/panel/") {
		t.Fatalf("open with -display none: %s", rec.Header().Get("Location"))
	}
}

func TestIsLocal(t *testing.T) {
	for addr, want := range map[string]bool{"127.0.0.1:5": true, "[::1]:5": true, "192.0.2.1:5": false, "bad": false} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = addr
		if got := isLocal(r); got != want {
			t.Errorf("isLocal(%s) = %v, want %v", addr, got, want)
		}
	}
}
