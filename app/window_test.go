package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/irai/fshub/bus"
)

// The bezel is on by default for a panel that has one, its switch is saved,
// and a panel that draws its whole front has no switch.
func TestBezelSetting(t *testing.T) {
	store := bus.NewMemStore()
	a := newTestApp(t, store, false)
	const gtn = setBezel + "garmin.gtn625"
	if it, ok := setting(a, gtn); !ok || !it.On || !a.Controls("garmin.gtn625") {
		t.Fatalf("the GTN 625 starts without its bezel: %+v %t", it, ok)
	}
	if _, ok := setting(a, setBezel+"garmin.gma340"); ok || a.Controls("garmin.gma340") {
		t.Fatal("the GMA 340 draws its whole front")
	}
	set(t, a, gtn, "0")
	if it, _ := setting(a, gtn); it.On || a.Controls("garmin.gtn625") {
		t.Fatal("bezel still on")
	}
	if v, _ := store.Get(controlsKey("garmin.gtn625")); v != "0" {
		t.Fatalf("saved %q, want 0", v)
	}
	set(t, a, gtn, "1")
	if !a.Controls("garmin.gtn625") {
		t.Fatal("bezel not back")
	}
}

// Always on top is off by default, is saved, and is there for every panel
// with a screen, with a bezel or not.
func TestOnTopSetting(t *testing.T) {
	store := bus.NewMemStore()
	a := newTestApp(t, store, false)
	for _, typ := range []string{"garmin.gtn625", "garmin.gma340"} {
		if a.OnTop(typ) {
			t.Fatalf("%s starts on top", typ)
		}
		for _, v := range []string{"1", "0"} {
			set(t, a, setOnTop+typ, v)
			if got, _ := store.Get(onTopKey(typ)); got != v || a.OnTop(typ) != (v == "1") {
				t.Fatalf("%s: saved %q, want %s", typ, got, v)
			}
			if it, ok := setting(a, setOnTop+typ); ok != a.windowsOK() || it.On != (ok && v == "1") {
				t.Fatalf("%s: shown as %+v %t, want %s", typ, it, ok, v)
			}
			for _, p := range a.HostState().Panels {
				if p.Type == typ && (p.Window != a.windowsOK() || p.OnTop != (p.Window && v == "1")) {
					t.Fatalf("%s: the host says %+v, want %s", typ, p, v)
				}
			}
		}
	}
	a.Opts.Display = "none"
	if _, ok := setting(a, setOnTop+"garmin.gtn625"); ok {
		t.Fatal("offered on a host without windows")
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
