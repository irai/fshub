package avsys

import (
	"testing"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels/cockpit"
)

func TestCapRoundTrip(t *testing.T) {
	for _, a := range []Aircraft{
		{Fn: GPS, N: 1, Modes: []Mode{Replace}},
		{Fn: AP, N: 1, Modes: []Mode{Replace, Sync}},
		{Fn: AP, N: 2, Modes: []Mode{Sync}},
	} {
		got, ok := ParseCap(a.Cap())
		if !ok || got.Fn != a.Fn || got.N != a.N || len(got.Modes) != len(a.Modes) {
			t.Fatalf("%s: got %+v", a.Cap(), got)
		}
		for _, m := range a.Modes {
			if !got.Can(m) {
				t.Fatalf("%s: lost mode %s", a.Cap(), m)
			}
		}
	}
	for _, bad := range []string{"servo", "sys:gps", "sys:gps:x:replace", "sys:gps:0:replace"} {
		if _, ok := ParseCap(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

// Every panel is on system 1, as in a GA aircraft, unless the profile moves
// it.
func TestNumber(t *testing.T) {
	gtn2 := bus.PanelInfo{Short: "GTN", Unit: 2}
	var prof cockpit.Profile
	if n := Number(prof, gtn2, GPS); n != 1 {
		t.Fatalf("GTN#2 on GPS %d, want 1", n)
	}
	if err := prof.Apply(cockpit.Edit{Op: "system", Panel: "GTN#2", Function: GPS, System: 2}); err != nil {
		t.Fatal(err)
	}
	if n := Number(prof, gtn2, GPS); n != 2 {
		t.Fatalf("moved GTN#2 on GPS %d, want 2", n)
	}
	if n := Number(prof, gtn2, AP); n != 1 {
		t.Fatalf("the move changed its AP system: %d", n)
	}
	if err := prof.Apply(cockpit.Edit{Op: "system", Panel: "GTN#2", Function: GPS, System: 1}); err != nil {
		t.Fatal(err)
	}
	if n := Number(prof, gtn2, GPS); n != 1 || len(prof.Systems) != 0 {
		t.Fatalf("after moving back: GPS %d, entries %v", n, prof.Systems)
	}
	if err := prof.Apply(cockpit.Edit{Op: "system", Panel: "GTN#2", Function: GPS, System: cockpit.MaxSystem + 1}); err == nil {
		t.Fatal("accepted a system past the maximum")
	}
}
