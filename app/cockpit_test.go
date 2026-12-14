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
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navbus"
)

// The setup page shows the profile and changes it; the flight and status
// pages name the running GTN with its model.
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
	for _, c := range []struct {
		path string
		want []string
	}{
		{"/setup", []string{"Cockpit setup", "shared by all navigators", "HSI 1 shows", "GPS navigators", "GTN625#1"}},
		{"/", []string{"GTN 625 navigator</a><div class=sub><span>GTN625#1", "<h3>Navigators</h3>"}}, // the panel card, in its group
		{"/status", []string{"<tr><td>GTN625#1</td>"}},                                               // the bus list
	} {
		page := get(t, h, c.path).Body.String()
		for _, want := range c.want {
			if !strings.Contains(page, want) {
				t.Fatalf("%s lacks %q:\n%s", c.path, want, page)
			}
		}
		if strings.Contains(page, "GTN#1") {
			t.Fatalf("%s names the GTN by its bus name somewhere:\n%s", c.path, page)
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

// The setup page names a panel with its model where the type adds one.
func TestModelName(t *testing.T) {
	for _, c := range []struct {
		code  labels.TypeCode
		short string
		want  string
	}{
		{0x0102, "GTN", "GTN625#2"},
		{0x0105, "GTN", "GTN635#2"},
		{0x0101, "GNS", "GNS530#2"},
		{0x0103, "GDU", "GDU#2"},     // garmin.gdu: no model
		{0x0205, "AP", "AP#2"},       // fshub.ap
		{0x0402, "XPUDP", "XPUDP#2"}, // adapter.xplaneudp
		{0xfff0, "HW", "HW#2"},       // not registered
	} {
		if got := modelName(bus.PanelInfo{TypeCode: c.code, Short: c.short, Unit: 2}); got != c.want {
			t.Errorf("%#x %s: got %s, want %s", c.code, c.short, got, c.want)
		}
	}
}

// Pass-through adapters are told apart by kind and roles, not by type.
func TestPassThrough(t *testing.T) {
	all := []string{}
	for _, fn := range avsys.AllControls {
		all = append(all, avsys.Role(fn))
	}
	for _, c := range []struct {
		name string
		desc *bus.Descriptor
		want bool
	}{
		{"no descriptor yet", nil, false},
		{"CSV panel", &bus.Descriptor{Kind: bus.KindHardwareCSV}, true},
		{"X-Plane UDP facade", &bus.Descriptor{Kind: bus.KindAdapter, Roles: all}, true},
		{"MobiFlight COM board", &bus.Descriptor{Kind: bus.KindAdapter, Roles: []string{avsys.Role(avsys.COM)}}, false},
		{"software panel", &bus.Descriptor{Kind: bus.KindSoftware, Roles: all}, false},
	} {
		if got := passThrough(bus.PanelInfo{Desc: c.desc}); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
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
