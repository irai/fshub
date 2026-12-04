package unit

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

func TestDensityAltTAS(t *testing.T) {
	// 5000 ft, 29.92, 15°C (ISA+9.9): DA ≈ 6176 ft; CAS 120 -> TAS ≈ 131.6 kt
	pa, da, tas := densityAltTAS(5000, 29.92, 120, 15)
	if pa != 5000 || math.Abs(da-6176) > 2 || math.Abs(tas-131.6) > 0.3 {
		t.Fatalf("pa %.0f da %.0f tas %.1f", pa, da, tas)
	}
	// baro 30.92 lowers pressure altitude by 1000 ft
	if pa, _, _ := densityAltTAS(5000, 30.92, 120, 15); math.Abs(pa-4000) > 0.01 {
		t.Fatalf("pa %.1f", pa)
	}
}

func TestWindFrom(t *testing.T) {
	// straight headwind
	if d, s := windFrom(100, 0, 90, 0); math.Abs(geo.Norm180(d)) > 0.01 || math.Abs(s-10) > 0.01 {
		t.Fatalf("headwind %.1f/%.1f", d, s)
	}
	// heading 000, tracking 010 at 100 kt: wind from the west (~275°) at ~17 kt
	if d, s := windFrom(100, 0, 100, 10); math.Abs(d-275) > 1 || math.Abs(s-17.4) > 0.2 {
		t.Fatalf("crosswind %.1f/%.1f", d, s)
	}
}

func TestFuelPlanningAndFlowField(t *testing.T) {
	u := newTestUnit(t)
	u.Turn(RightOuter, 2) // AUX
	u.Press(KeyRightPush)
	u.Press(KeyENT) // Fuel Planning
	u.Turn(RightInner, 40)
	u.Turn(RightOuter, 1)
	u.Turn(RightInner, 85) // 8.5 gph
	u.mu.Lock()
	f := u.fuel
	flow := u.itemValue(itemFLOW)
	u.mu.Unlock()
	if f.fobGal != 40 || math.Abs(f.flowGPH-8.5) > 1e-9 || flow != "8.5gh" {
		t.Fatalf("fuel %+v flow field %q", f, flow)
	}
	u.Draw()
	u.Press(KeyCLR) // back to the planning menu
	u.mu.Lock()
	sub := u.groups[GroupAUX][0].(*auxPlanningPage).sub
	u.mu.Unlock()
	if sub != -1 {
		t.Fatal("CLR did not return to the menu")
	}
}

func TestArrivalAlarmAndTrip(t *testing.T) {
	u := New(navdb.Demo())
	yscn := u.DB.Find("YSCN", geo.LatLon{})[0]
	start := geo.Destination(yscn.Pos, 90, 12)
	st := nav.State{Valid: true, Pos: start, GSKt: 120, TrackTrue: 270, MagVar: 12.8, Time: time.Unix(1000, 0).UTC()}
	u.Update(st)
	u.mu.Lock()
	u.Nav.DirectTo(yscn)
	u.setup.arrivalOn, u.setup.arrivalNM = true, 10
	u.mu.Unlock()
	for i := 0; i < 90; i++ { // 3 NM at 120 kt
		st.Pos = geo.Destination(st.Pos, 270, 120.0/3600)
		st.Time = st.Time.Add(time.Second)
		u.Update(st)
	}
	u.mu.Lock()
	msgs := strings.Join(u.msgs, "|")
	odo := u.trip.odometer
	dep := u.trip.departed
	u.mu.Unlock()
	if strings.Count(msgs, "Arrival at YSCN") != 1 {
		t.Fatalf("messages %q", msgs)
	}
	if math.Abs(odo-3) > 0.05 || !dep.Equal(time.Unix(1000, 0).UTC()) {
		t.Fatalf("odometer %.2f departed %v", odo, dep)
	}
}

func TestNearestCriteria(t *testing.T) {
	u := newTestUnit(t)
	u.mu.Lock()
	u.setup.minRwyFt = 5000
	u.nearest.Stale()
	u.mu.Unlock()
	u.Update(nav.State{Valid: true, Pos: geo.LatLon{Lat: -33.93, Lon: 151.0}, GSKt: 0, MagVar: 12.8})
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, n := range u.nearest.List(navdb.Airport) {
		if longest(n.W) < 5000 {
			t.Fatalf("%s (%d ft) listed with 5000 ft minimum", n.W.Ident, longest(n.W))
		}
	}
	if len(u.nearest.List(navdb.Airport)) == 0 {
		t.Fatal("no airports at all")
	}
}
