package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels/webscreen"
)

// "Screen only" is off by default for a panel with a bezel, is saved, and
// does not exist for a panel that draws its whole front. The cockpit page
// offers it as a tick to every device, not only where windows open.
func TestScreenOnlySetting(t *testing.T) {
	store := bus.NewMemStore()
	a := newTestApp(t, store, false)
	h := a.Handler()
	if !a.Controls("garmin.gtn625") {
		t.Fatal("GTN 625 starts screen only")
	}
	if a.Controls("fshub.audio") {
		t.Fatal("the audio panel has no bezel to show")
	}
	page := get(t, h, "/").Body.String() // from another device
	if !strings.Contains(page, `action="/screenonly?type=garmin.gtn625"`) || strings.Contains(page, `href="/screen/`) {
		t.Fatalf("cockpit page: want the screen only tick and no screen page link:\n%s", page)
	}
	post(t, h, "/screenonly?type=garmin.gtn625&on=1")
	if a.Controls("garmin.gtn625") {
		t.Fatal("bezel still on after screen only was ticked")
	}
	if v, _ := store.Get(controlsKey("garmin.gtn625")); v != "0" {
		t.Fatalf("saved %q, want 0", v)
	}
	post(t, h, "/screenonly?type=garmin.gtn625") // the tick cleared: no "on"
	if !a.Controls("garmin.gtn625") {
		t.Fatal("bezel not back")
	}
}

// The panel's browser page follows "screen only": the screen-only page at
// the panel's own address, with its frames from /screen/, and a header on
// every reply so an open page reloads when the setting changes.
func TestScreenOnlyBrowserPage(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	h := a.Handler()
	key, err := a.OpenPanel("garmin.gtn625")
	if err != nil {
		t.Fatal(err)
	}
	rec := get(t, h, "/panel/"+key+"/")
	if v := rec.Header().Get(webscreen.ViewHeader); v != "false" {
		t.Fatalf("bezel page: view header %q", v)
	}
	bezelPage := rec.Body.String()
	if strings.Contains(bezelPage, "/screen/"+key+"/screen.png") {
		t.Fatal("bezel page is the screen-only page")
	}

	a.SetControls("garmin.gtn625", false)
	rec = get(t, h, "/panel/"+key+"/")
	page := rec.Body.String()
	if v := rec.Header().Get(webscreen.ViewHeader); v != "true" ||
		!strings.Contains(page, `'/screen/`+key+`/screen.png?s='`) || !strings.Contains(page, `src="/screen/`+key+`/screen.js"`) {
		t.Fatalf("screen only: header %q, page:\n%s", v, page)
	}
	// the frames it polls say the view too, so it goes back to the bezel
	if v := get(t, h, "/screen/"+key+"/screen.png").Header().Get(webscreen.ViewHeader); v != "true" {
		t.Fatalf("screen frames: view header %q", v)
	}
	a.SetControls("garmin.gtn625", true)
	if v := get(t, h, "/screen/"+key+"/screen.png").Header().Get(webscreen.ViewHeader); v != "false" {
		t.Fatalf("screen frames after the bezel came back: view header %q", v)
	}
	if rec := get(t, h, "/panel/"+key+"/"); rec.Body.String() != bezelPage {
		t.Fatal("bezel page not back")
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
	if page := get(t, h, "/").Body.String(); strings.Contains(page, "in=browser") {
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
