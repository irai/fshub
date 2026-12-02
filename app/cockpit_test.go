package app

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navbus"
)

// The cockpit page shows the profile and changes it.
func TestCockpitSetup(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	a.Instance.AddPanel(CockpitKey, cockpit.New(a.Opts.Store))
	cp, ok := a.cockpitPanel()
	if !ok {
		t.Fatal("no cockpit panel")
	}
	h := a.Handler()
	if _, err := a.OpenPanel("garmin.gtn625"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the GTN on the bus", func() bool { return len(navbus.NavSources(a.Instance.Directory())) == 1 })
	page := get(t, h, "/").Body.String()
	for _, want := range []string{"Cockpit setup", "shared by all navigators", "HSI 1 shows", "GPS navigators", "GTN#1"} {
		if !strings.Contains(page, want) {
			t.Fatalf("cockpit page lacks %q:\n%s", want, page)
		}
	}
	waitFor(t, "cockpit panel running", func() bool {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/cockpit?op=group&group=garmin&mode=independent", nil))
		return rec.Code == http.StatusSeeOther
	})
	if cp.Profile().Group(navbus.Family).Mode != cockpit.Independent {
		t.Fatalf("profile %+v", cp.Profile())
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/cockpit?op=group&group=garmin&mode=sideways", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad edit: %d", rec.Code)
	}
}

// A mirror shows a panel's screen fetched over HTTP by its bus address.
func TestMirror(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	key, err := a.OpenPanel("garmin.gtn625")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	_, p, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	old := peerWebPort
	peerWebPort, _ = strconv.Atoi(p)
	defer func() { peerWebPort = old }()

	var name string
	waitFor(t, "the GTN on the bus", func() bool {
		_, port, ok := a.Instance.Panel(key)
		if !ok || port.Addr() == 0 {
			return false
		}
		if rec := get(t, a.Handler(), "/addr/"+strconv.Itoa(int(port.Addr()))+"/screen.png"); rec.Code != http.StatusOK {
			return false
		}
		name = port.Descriptor().Name()
		return true
	})
	if rec := get(t, a.Handler(), "/addr/250/screen.png"); rec.Code != http.StatusNotFound {
		t.Fatalf("no panel at 250: %d", rec.Code)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := a.NewMirror(ctx, name)
	waitFor(t, "the mirror shows the GTN's screen", func() bool {
		b := m.Draw().Bounds()
		return b.Dx() == 600 && b.Dy() == 266
	})
}
