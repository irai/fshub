package app

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/irai/fshub/app/sysui"
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navbus"
)

// The Home and Systems pages show the profile and change it; the status names the
// running GTN with its model.
func TestWiring(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	a.Instance.AddPanel(CockpitKey, cockpit.New(a.Opts.Store))
	cp, ok := a.cockpitPanel()
	if !ok {
		t.Fatal("no cockpit panel")
	}
	act := systemActions{a}
	if _, err := a.OpenPanel("garmin.gtn635"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the GTN on the bus", func() bool { return cp.Port() != nil && len(navbus.NavSources(a.Instance.Directory())) == 1 })
	page := func(k sysui.PageKind) []sysui.Section {
		secs, ok := act.Settings(sysui.Page{Kind: k})
		if !ok {
			t.Fatalf("no page %d", k)
		}
		return secs
	}
	change := func(id, value string) {
		t.Helper()
		if _, err := act.Set(sysui.Page{Kind: sysui.PageSystems}, id, value); err != nil {
			t.Fatalf("%s %s: %v", id, value, err)
		}
	}

	nav := page(sysui.PageHome)[1]
	if it := nav.Items[0]; it.ID != setPlan || it.Value != "shared" {
		t.Fatalf("flight plan %+v", it)
	}
	if it := nav.Items[1]; it.ID != setHSI || len(it.Options) != 1 || it.Options[0].Title != "GTN635#1" {
		t.Fatalf("HSI source %+v", it)
	}
	change(setHSI, nav.Items[1].Options[0].Value)
	change(setPlan, "independent")
	if cp.Profile().Group(navbus.Family).Mode != cockpit.Independent {
		t.Fatalf("profile %+v", cp.Profile())
	}

	com := func() sysui.GridRow {
		for _, s := range page(sysui.PageSystems) {
			if s.Title == functionTitles[avsys.COM] {
				if len(s.Grid.Cols) < 2 {
					t.Fatalf("no system to move to: %+v", s.Grid.Cols)
				}
				return s.Grid.Rows[0]
			}
		}
		t.Fatal("no COM grid")
		return sysui.GridRow{}
	}
	if r := com(); r.Name != "GTN635#1" || r.At != "1" {
		t.Fatalf("COM row %+v", r)
	}
	change(com().ID, "2")
	if r := com(); r.At != "2" {
		t.Fatalf("COM row after the move %+v", r)
	}

	for _, bad := range [][2]string{{setPlan, "sideways"}, {"system|xpdr|GTN#1", "2"}, {"system|com|GTN#1", "x"}, {"nosuch", "1"}} {
		if _, err := act.Set(sysui.Page{Kind: sysui.PageSystems}, bad[0], bad[1]); err == nil {
			t.Errorf("%s %q taken", bad[0], bad[1])
		}
	}

	found := false
	for _, r := range page(sysui.PageStatus)[1].Table.Rows {
		found = found || r[0] == "GTN635#1"
	}
	if !found {
		t.Fatal("the status does not list the GTN by its model")
	}
}

// The settings name a panel with its model where the type adds one.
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
