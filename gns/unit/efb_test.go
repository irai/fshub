package unit

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/efbroute"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/msfs/bridge"
)

// efbUnit is a unit with two fictional airports, a few fixes and
// simulator-style procedures (names as simnav gives them).
func efbUnit(t *testing.T) *Unit {
	t.Helper()
	db := navdb.New()
	wp := func(ident string, k navdb.Kind, lat, lon float64) *navdb.Waypoint {
		w := &navdb.Waypoint{Ident: ident, Kind: k, Pos: geo.LatLon{Lat: lat, Lon: lon}, MagVar: math.NaN()}
		db.Add(w)
		return w
	}
	dep := wp("YDEP", navdb.Airport, -34.0, 151.0)
	dst := wp("YDST", navdb.Airport, -35.0, 149.0)
	wp("ABC", navdb.VOR, -34.3, 150.5)
	wp("ABC", navdb.VOR, 10, 10) // same ident far away: not chosen
	fixaa := wp("FIXAA", navdb.Intersection, -34.6, 149.8)
	d1 := wp("DEPX1", navdb.Intersection, -34.1, 150.9)
	a2 := wp("ARRX2", navdb.Intersection, -34.8, 149.5)
	fafx := wp("FAFXX", navdb.Intersection, -35.1, 149.1)
	miss := wp("MISSX", navdb.Intersection, -34.9, 148.9)
	rw16 := &navdb.Waypoint{Ident: "RW16", Kind: navdb.Intersection, SubType: "runway", Pos: geo.LatLon{Lat: -33.99, Lon: 150.99}}
	rw34 := &navdb.Waypoint{Ident: "RW34", Kind: navdb.Intersection, SubType: "runway", Pos: geo.LatLon{Lat: -35.01, Lon: 149.0}}

	tf := func(w *navdb.Waypoint, desc string) navdb.Leg {
		return navdb.Leg{Type: "TF", Fix: w, FixIdent: w.Ident, Desc: desc}
	}
	ifl := func(w *navdb.Waypoint) navdb.Leg {
		return navdb.Leg{Type: "IF", Fix: w, FixIdent: w.Ident, Desc: "    "}
	}

	airports := map[string]*navdb.AirportProcs{}
	ap := navdb.NewAirportProcs(dep, 12, map[string]geo.LatLon{"RW16": rw16.Pos})
	ap.Add(&navdb.Procedure{Kind: navdb.Departure, Ident: "DEP1", Name: "DEP1",
		Runways: []*navdb.Transition{{Name: "RW16", Legs: []navdb.Leg{ifl(rw16), tf(d1, "    ")}}},
		Common:  []navdb.Leg{tf(d1, "    ")}})
	airports["YDEP"] = ap
	ap = navdb.NewAirportProcs(dst, 12, map[string]geo.LatLon{"RW34": rw34.Pos})
	ap.Add(&navdb.Procedure{Kind: navdb.Arrival, Ident: "ARR1", Name: "ARR1",
		Transitions: []*navdb.Transition{{Name: "FIXAA", Legs: []navdb.Leg{ifl(fixaa), tf(a2, "    ")}}},
		Common:      []navdb.Leg{tf(a2, "    ")}})
	ap.Add(&navdb.Procedure{Kind: navdb.Approach, Ident: "R34Z", Name: "RNAV 34 Z", RouteType: 'R',
		Transitions: []*navdb.Transition{{Name: "ARRX2", Legs: []navdb.Leg{ifl(a2), tf(fafx, "    ")}}},
		Common:      []navdb.Leg{tf(fafx, "   F"), tf(rw34, "   M"), tf(miss, "  M ")}})
	airports["YDST"] = ap

	u := New(db)
	u.Procs = navdb.NewFetchProcDB(func(ident string) (func() *navdb.AirportProcs, error) {
		a := airports[ident]
		if a == nil {
			return nil, nil
		}
		return func() *navdb.AirportProcs { return a }, nil
	}, time.Second, nil)
	u.Update(nav.State{Valid: true, Pos: geo.LatLon{Lat: -34.0, Lon: 151.0}, GSKt: 0, MagVar: 12, Time: time.Unix(0, 0).UTC()})
	return u
}

func efbRoute() bridge.Route {
	return bridge.Route{
		DepartureAirport:   bridge.ICAO{Type: 'A', Region: "YS", Ident: "YDEP"},
		DepartureRunway:    "16",
		Departure:          "DEP1",
		DestinationAirport: bridge.ICAO{Type: 'A', Region: "YM", Ident: "YDST"},
		DestinationRunway:  "34",
		Arrival:            "ARR1",
		ArrivalTransition:  "FIXAA",
		Approach:           bridge.Approach{Type: bridge.ApproachRNAV, Runway: "34", Suffix: "Z"},
		ApproachTransition: "ARRX2",
		Cruise:             bridge.Altitude{Kind: bridge.AltFeet, Value: 9000},
		Legs: []bridge.Leg{
			{Kind: bridge.LegFix, Fix: bridge.ICAO{Type: 'V', Region: "YS", Ident: "ABC"}},
			{Kind: bridge.LegFix, Fix: bridge.ICAO{Type: 'W', Region: "YS", Ident: "FIXAA"}, Via: "H65"},
			{Kind: bridge.LegLatLon, Lat: -34.7, Lon: 149.6, Name: "MY POI"},
			{Kind: bridge.LegFix, Fix: bridge.ICAO{Type: 'W', Region: "YS", Ident: "NOWHERE"}},
		},
	}
}

func TestEFBToPlan(t *testing.T) {
	u := efbUnit(t)
	imp := efbroute.ToPlan(efbRoute(), u.DB, u.Procs, u.state.Pos)
	var idents []string
	for _, w := range imp.Plan.Waypoints {
		idents = append(idents, w.Ident)
	}
	// procedures around the plain waypoints; the POI kept as a user waypoint
	// named from the EFB name; NOWHERE dropped
	if got := strings.Join(idents, " "); got != "YDEP RW16 DEPX1 ABC FIXAA MYPOI FIXAA ARRX2 YDST ARRX2 FAFXX RW34 MISSX" {
		t.Errorf("plan %q", got)
	}
	plain := []string{}
	for _, w := range imp.Plan.Waypoints {
		if imp.Plan.Leg(w) == nil {
			plain = append(plain, w.Ident)
		}
	}
	if got := strings.Join(plain, " "); got != "YDEP ABC FIXAA MYPOI YDST" {
		t.Errorf("plain waypoints %q", got)
	}
	if w := imp.Plan.Waypoints[0]; w.Kind != navdb.Airport || w.Ident != "YDEP" {
		t.Errorf("first waypoint %+v", w)
	}
	for _, w := range imp.Plan.Waypoints {
		if w.Ident == "ABC" && w.Pos.Lat > 0 {
			t.Errorf("chose the far ABC")
		}
		if w.Ident == "MYPOI" && (w.Kind != navdb.User || w.Name != "MY POI") {
			t.Errorf("POI %+v", w)
		}
	}
	for k, name := range map[navdb.ProcKind]string{navdb.Departure: "YDEP-DEP1", navdb.Arrival: "YDST-ARR1.FIXAA", navdb.Approach: "YDST-RNAV 34 Z.ARRX2"} {
		if got := imp.Plan.Procedure(k).Name(); got != name {
			t.Errorf("%s: %q, want %q", k, got, name)
		}
	}
	if r := imp.Plan.Procedure(navdb.Departure).Runway; r != "RW16" {
		t.Errorf("SID runway %q", r)
	}
	notes := strings.Join(imp.Notes, "|")
	if !strings.Contains(notes, "NOWHERE not found") || !strings.Contains(notes, "airway H65 flown direct") {
		t.Errorf("notes %q", notes)
	}
}

func TestPlanToEFBRoundTrip(t *testing.T) {
	u := efbUnit(t)
	in := efbRoute()
	in.Legs = in.Legs[:3] // without the unknown fix
	imp := efbroute.ToPlan(in, u.DB, u.Procs, u.state.Pos)
	out := efbroute.FromPlan(imp.Plan)

	if out.DepartureAirport.Ident != "YDEP" || out.DestinationAirport.Ident != "YDST" {
		t.Errorf("airports %+v %+v", out.DepartureAirport, out.DestinationAirport)
	}
	if out.Departure != "DEP1" || out.DepartureRunway != "16" || out.Arrival != "ARR1" || out.ArrivalTransition != "FIXAA" {
		t.Errorf("procedures %+v", out)
	}
	if out.Approach != (bridge.Approach{Type: bridge.ApproachRNAV, Runway: "34", Suffix: "Z"}) || out.ApproachTransition != "ARRX2" {
		t.Errorf("approach %+v %q", out.Approach, out.ApproachTransition)
	}
	if len(out.Legs) != 3 || out.Legs[0].Kind != bridge.LegLatLon || out.Legs[0].Name != "ABC" {
		t.Fatalf("legs %+v", out.Legs)
	}
	if math.Abs(out.Legs[0].Lat+34.3) > 1e-9 || out.Legs[2].Name != "MYPOI" {
		t.Errorf("legs %+v", out.Legs)
	}
	// the unit's own plan coming back from the EFB is recognised
	if efbroute.Key(efbroute.FromPlan(imp.Plan)) != efbroute.Key(out) {
		t.Errorf("key mismatch")
	}
	// and converts back to the same waypoints (lat/lon legs match the database)
	back := efbroute.ToPlan(out, u.DB, u.Procs, u.state.Pos)
	if len(back.Plan.Waypoints) != len(imp.Plan.Waypoints) {
		t.Fatalf("back: %d waypoints, want %d", len(back.Plan.Waypoints), len(imp.Plan.Waypoints))
	}
	for i, w := range imp.Plan.Waypoints {
		if b := back.Plan.Waypoints[i]; b.Ident != w.Ident || geo.Distance(b.Pos, w.Pos) > 0.01 {
			t.Errorf("waypoint %d: %s vs %s", i, b.Ident, w.Ident)
		}
	}
}

func TestApproachNames(t *testing.T) {
	for _, a := range []bridge.Approach{
		{Type: bridge.ApproachRNAV, Runway: "16R", Suffix: "Y"},
		{Type: bridge.ApproachILS, Runway: "22L"},
		{Type: bridge.ApproachVOR, Suffix: "A"},
		{Type: bridge.ApproachLOCBackCourse, Runway: "34"},
		{Type: bridge.ApproachVORDME, Runway: "05"},
	} {
		n := efbroute.ApproachName(a)
		got, ok := efbroute.ParseApproachName(n)
		if !ok || got != a {
			t.Errorf("%q -> %+v", n, got)
		}
	}
}

func TestEFBOfferAndRequest(t *testing.T) {
	u := efbUnit(t)
	u.SetEFBConnected(true)

	u.OfferEFBRoute(efbRoute(), false)
	u.mu.Lock()
	open := u.menu != nil && u.menu.title == "EFB FLIGHT PLAN"
	u.mu.Unlock()
	if !open {
		t.Fatal("no EFB FLIGHT PLAN window")
	}
	u.Press(KeyENT) // Yes?
	if got := u.planIdents(); !strings.HasPrefix(got, "YDEP") || !strings.Contains(got, "YDST") {
		t.Fatalf("plan %q", got)
	}

	// the same route again (the EFB echoing the unit's plan) is ignored,
	// and so is the EFB's route on connection while a plan is active
	u.OfferEFBRoute(efbRoute(), true)
	u.mu.Lock()
	open = u.menu != nil
	u.mu.Unlock()
	if open {
		t.Fatal("query route offered over an active plan")
	}

	// "Sync Route From Avionics" is answered at once, with no window
	var sent []bridge.Route
	u.EFBRouteRequest(func(r bridge.Route) { sent = append(sent, r) })
	u.mu.Lock()
	open = u.menu != nil
	u.mu.Unlock()
	if open {
		t.Fatal("a window opened for the EFB request")
	}
	if len(sent) != 1 || sent[0].DepartureAirport.Ident != "YDEP" || sent[0].Approach.Type != bridge.ApproachRNAV {
		t.Fatalf("sent %+v", sent)
	}
}

// Without a flight plan the request is left for the aircraft's avionics.
func TestEFBRequestNoPlan(t *testing.T) {
	u := efbUnit(t)
	u.SetEFBConnected(true)
	called := false
	u.EFBRouteRequest(func(bridge.Route) { called = true })
	if called {
		t.Fatal("answered without a flight plan")
	}
}

// With a menu up, the offer waits: a message, and the FPL menu item.
func TestEFBOfferWhileBusy(t *testing.T) {
	u := efbUnit(t)
	u.SetEFBConnected(true)
	u.mu.Lock()
	u.openMenu(pageMenu, menuItem{label: "x"})
	u.mu.Unlock()
	u.OfferEFBRoute(efbRoute(), false)
	u.mu.Lock()
	msgs := strings.Join(u.msgs, "|")
	title := u.menu.title
	items := u.efbMenuItems()
	u.mu.Unlock()
	if !strings.Contains(msgs, "EFB flight plan received") || title != pageMenu {
		t.Fatalf("msgs %q menu %q", msgs, title)
	}
	if items[0].disabled {
		t.Fatal("Activate EFB FPL? disabled")
	}
}

// Without the bridge the FPL menu is unchanged.
func TestEFBMenuHiddenWithoutBridge(t *testing.T) {
	u := efbUnit(t)
	u.mu.Lock()
	defer u.mu.Unlock()
	if items := u.efbMenuItems(); items != nil {
		t.Fatalf("items %+v", items)
	}
}
