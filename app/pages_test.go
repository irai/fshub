package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels"
)

// The Flight page has what a pilot uses on every flight, with each
// panel's "screen only" tick for a panel in a case, and none of the other
// setup; the Setup and Status pages have the rest. Every page has the tabs.
func TestPagesSplit(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	h := a.Handler()
	if _, err := a.OpenPanel("garmin.gtn625"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		path      string
		want, not []string
	}{
		{"/", []string{`href="/open/garmin.gtn625"`, `action="/demo?on=1"`, "No simulator",
			`action="/screenonly?type=garmin.gtn625"`,                                                   // the bezel tick, next to the panel
			`action="/enable?type=garmin.gtn625&amp;on=0"`,                                              // its switch, on
			`<div class="card off" data-name="gfc 600`, `action="/enable?type=garmin.gfc600&amp;on=1"`}, // an off panel, in its group, with its switch
			[]string{"<h2>Terrain", "<h2>Services", `action="/stop"`, "<h2>On the bus"}},
		{"/setup", []string{"<h2>Terrain", "<h2>Services", `action="/screenonly?type=garmin.gtn625"`, `<a href="#terrain">`, `id=display`},
			[]string{`action="/stop"`, "<h2>On the bus", "role=switch"}},
		{"/status", []string{"<h2>On the bus", "<h2>Instances", `action="/stop"`},
			[]string{"<h2>Terrain", "role=switch"}},
	} {
		page := get(t, h, c.path).Body.String()
		for _, s := range append(c.want, `<nav class=tabs>`) {
			if !strings.Contains(page, s) {
				t.Errorf("%s lacks %q", c.path, s)
			}
		}
		for _, s := range c.not {
			if strings.Contains(page, s) {
				t.Errorf("%s has %q", c.path, s)
			}
		}
	}
}

// Panels are grouped by job, the groups in panels.Groups order, and a type
// with no group or an unknown one is under Other.
func TestByGroup(t *testing.T) {
	got := byGroup([]panels.Info{
		{Type: "x.b", Title: "B", Group: panels.GroupTools},
		{Type: "x.z", Title: "Z", Group: panels.GroupNavigators},
		{Type: "x.a", Title: "A", Group: panels.GroupNavigators},
		{Type: "x.n", Title: "N"},
		{Type: "x.q", Title: "Q", Group: "Quirky"},
	})
	var s []string
	for _, g := range got {
		var titles []string
		for _, i := range g {
			titles = append(titles, i.Title)
		}
		s = append(s, g[0].GroupOf()+":"+strings.Join(titles, ","))
	}
	if want := "Navigators:A,Z|Test and tools:B|Other:N,Q"; strings.Join(s, "|") != want {
		t.Fatalf("got %s, want %s", strings.Join(s, "|"), want)
	}
	for _, i := range panels.List() {
		if i.User && i.Viewable() && i.GroupOf() == panels.GroupOther {
			t.Errorf("%s has no group", i.Type)
		}
	}
}

// A form goes back to the tab that sent it, to its part of the Setup page;
// anything else goes to the Flight page.
func TestRedirectBack(t *testing.T) {
	h := newTestApp(t, bus.NewMemStore(), false).Handler()
	for referer, want := range map[string]string{
		"http://example.com/setup":           "/setup#display",
		"http://example.com/status?x=1":      "/status",
		"http://example.com/":                "/",
		"http://example.com/panel/gtn/":      "/",
		"http://elsewhere.example.org/setup": "/",
		"":                                   "/",
	} {
		r := httptest.NewRequest(http.MethodPost, "http://example.com/screenonly?type=garmin.gtn625", nil)
		if referer != "" {
			r.Header.Set("Referer", referer)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if got := rec.Header().Get("Location"); rec.Code != http.StatusSeeOther || got != want {
			t.Errorf("referer %q: %d %q, want %q", referer, rec.Code, got, want)
		}
	}
}
