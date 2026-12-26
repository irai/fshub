package unit

import (
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// TestFlightPlanSimAirport: an airport the database lacks (YBTH, Bathurst,
// is not in the demo data) is taken from the simulator's navigation
// database when its ident is entered, as the pilot expects of an airport the
// simulator has.
func TestFlightPlanSimAirport(t *testing.T) {
	t.Run("GTN625", func(t *testing.T) { testFlightPlanSimAirport(t, newTestUnit(t)) })
	t.Run("GTN635", func(t *testing.T) { testFlightPlanSimAirport(t, newGTN635(t)) })
}

// TestKeypadPartialAirportName: an airport known only from the simulator's
// world list (YSHL, Shellharbour) shows its name beside the entry while
// the pilot types, before Enter, as the trainer shows the best match.
func TestKeypadPartialAirportName(t *testing.T) {
	for _, u := range []*Unit{newTestUnit(t), newGTN635(t)} {
		yshl := geo.LatLon{Lat: -34.5611, Lon: 150.7889}
		u.DB.AddPartial([]*navdb.Waypoint{{Ident: "YSHL", Region: "YM", Pos: yshl, MagVar: math.NaN()}})
		u.Procs = navdb.NewFetchProcDB(func(ident string) (func() *navdb.AirportProcs, error) {
			if ident != "YSHL" {
				return nil, nil
			}
			return func() *navdb.AirportProcs {
				w := u.DB.Match(ident, navdb.Airport, "", yshl, 12)
				w.Name, w.FromSim = "Shellharbour", true
				return navdb.NewAirportProcs(w, 12, nil)
			}, nil
		}, time.Second, nil)
		u.Press(KeyDirect)
		u.Touch(centre(dtGTN.wpt))
		typeIdent(t, u, "YSHL")
		kp := u.top().(*keypadPage)
		var m *navdb.Waypoint
		for i := 0; i < 100; i++ {
			u.Draw() // the screen redraws while the pilot looks at it
			u.mu.Lock()
			m = kp.match(u)
			u.mu.Unlock()
			if m != nil && m.Name != "" {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if m == nil || m.Ident != "YSHL" || m.Name != "Shellharbour" || m.Partial {
			t.Fatalf("%s: match beside the entry %+v", u.Page(), m)
		}
		shot(t, u, "keypad-partial-name")
	}
}

// TestKeypadGatewayFix: a fix the database lacks is looked up at the gateway
// while it is typed, shows as the best match, and goes into the flight plan
// on Enter. The fix is made up.
func TestKeypadGatewayFix(t *testing.T) {
	for _, u := range []*Unit{newTestUnit(t), newGTN635(t)} {
		pos := geo.LatLon{Lat: -33.77, Lon: 150.94}
		u.DB.SetFinder(func(ident string) ([]*navdb.Waypoint, error) {
			if ident != "XMPFX" {
				return nil, nil
			}
			return []*navdb.Waypoint{{Ident: "XMPFX", Pos: pos, Kind: navdb.Intersection, MagVar: math.NaN()}}, nil
		})
		tapTile(u, 1, 1)
		u.Touch(fplRow.Min.X+50, fplRow.Min.Y+20)
		typeIdent(t, u, "XMPFX")
		var m *navdb.Waypoint
		for i := 0; i < 100 && m == nil; i++ {
			u.Draw()
			u.mu.Lock()
			m = u.top().(*keypadPage).match(u)
			u.mu.Unlock()
			time.Sleep(10 * time.Millisecond)
		}
		if m == nil || m.Ident != "XMPFX" {
			t.Fatalf("match beside the entry: %+v", m)
		}
		u.Touch(555, 180+kpGTN.keyH/2) // Enter
		if fp := u.Nav.Plan(); fp == nil || len(fp.Waypoints) != 1 || fp.Waypoints[0].Ident != "XMPFX" {
			t.Fatalf("plan %v", planIdents(u))
		}
	}
}

func testFlightPlanSimAirport(t *testing.T, u *Unit) {
	ybth := geo.LatLon{Lat: -33.4068, Lon: 149.6512}
	u.Procs = navdb.NewFetchProcDB(func(ident string) (func() *navdb.AirportProcs, error) {
		if ident != "YBTH" {
			return nil, nil
		}
		return func() *navdb.AirportProcs {
			w := u.DB.Match(ident, navdb.Airport, "", ybth, 12)
			w.Name = "BATHURST"
			return navdb.NewAirportProcs(w, 12, nil)
		}, nil
	}, time.Second, nil)

	tapTile(u, 1, 1)
	for _, id := range []string{"YSBK", "YBTH"} {
		u.Touch(fplRow.Min.X+50, fplRow.Min.Y+fplPitch*len(planIdents(u))+20)
		if u.Page() != "Waypoint Identifier" {
			t.Fatalf("Add Waypoint shows %q", u.Page())
		}
		typeIdent(t, u, id)
		u.Touch(555, 180+kpGTN.keyH/2) // the Enter key, as the pilot taps it
	}
	fp := u.Nav.Plan()
	if fp == nil || len(fp.Waypoints) != 2 || fp.Waypoints[1].Ident != "YBTH" || fp.Waypoints[1].Kind != navdb.Airport {
		t.Fatalf("plan %v", planIdents(u))
	}
	if l := u.DB.Find("YBTH", ybth); len(l) != 1 || l[0] != fp.Waypoints[1] {
		t.Fatal("YBTH not added to the database")
	}
	shot(t, u, "fpl-sim-airport")
}
