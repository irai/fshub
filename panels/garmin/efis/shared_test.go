package efis

import (
	"math"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
)

// TestKeypadEntry: the TXi refuses a digit past the field's size, the GI
// 275 pushes the first one out; the first key replaces the value the
// keypad opened on, +/- keeps it.
func TestKeypadEntry(t *testing.T) {
	type press struct {
		keys []string
		want string
	}
	for _, tc := range []struct {
		name  string
		open  string
		rules KeypadRules
		press
	}{
		{"TXi refuses", "100", KeypadRules{Digits: 3}, press{[]string{"1", "2", "3", "4"}, "123"}},
		{"GI rolls", "00500", KeypadRules{Digits: 3, Roll: true}, press{[]string{"1", "2", "3", "4"}, "234"}},
		{"BKSP", "100", KeypadRules{Digits: 3}, press{[]string{"1", "2", "BKSP"}, "1"}},
		{"leading zero", "100", KeypadRules{Digits: 3}, press{[]string{"0", "5"}, "5"}},
		{"sign keeps the value", "250", KeypadRules{Digits: 3, Signed: true}, press{[]string{"+/-"}, "-250"}},
		{"sign then digits", "250", KeypadRules{Digits: 3, Signed: true}, press{[]string{"+/-", "1"}, "-250"}},
		{"unsigned", "250", KeypadRules{Digits: 3}, press{[]string{"+/-"}, "250"}},
		{"point not a digit", "29.92", KeypadRules{Digits: 4}, press{[]string{"3", "0", ".", "1", "2", "9"}, "30.12"}},
	} {
		e := NewKeypadEntry(tc.open)
		for _, k := range tc.keys {
			e.Press(k, tc.rules)
		}
		if e.Text != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, e.Text, tc.want)
		}
	}
}

// TestDestDistance: along the plan from the active waypoint; on a
// Direct-To to a waypoint of the plan, to it and then along the plan; on
// one off the plan, to it only.
func TestDestDistance(t *testing.T) {
	wp := func(id string, lat float64) nav.SharedWaypoint { return nav.SharedWaypoint{Ident: id, Lat: lat} }
	plan := nav.SharedPlan{Waypoints: []nav.SharedWaypoint{wp("A", 0), wp("B", 1), wp("C", 2), wp("D", 3)}, Active: "C"}
	here := geo.LatLon{Lat: 1.5}
	deg := 60.0 // NM in a degree of latitude, near enough
	for _, tc := range []struct {
		name   string
		direct *nav.SharedWaypoint
		want   float64
	}{
		{"active C", nil, 1.5 * deg},
		{"direct to B on the plan", &nav.SharedWaypoint{Ident: "B", Lat: 1}, 2.5 * deg},
		{"direct off the plan", &nav.SharedWaypoint{Ident: "X", Lat: 2.5}, 1 * deg},
	} {
		sp := plan
		sp.Direct = tc.direct
		d, ok := DestDistance(sp, here)
		if !ok || math.Abs(d-tc.want) > 1 {
			t.Errorf("%s: %.1f %v, want %.1f", tc.name, d, ok, tc.want)
		}
	}
	if _, ok := DestDistance(nav.SharedPlan{}, here); ok {
		t.Error("a distance with no plan")
	}
}
