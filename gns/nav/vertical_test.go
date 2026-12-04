package nav

import (
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

func TestPathMaths(t *testing.T) {
	near := func(a, b, tol float64) bool { return math.Abs(a-b) <= tol }
	// 3° at 120 kt is about 637 fpm; 3000 ft takes about 9.4 NM
	if v := PathVS(120, 3); !near(v, 637, 1) {
		t.Errorf("PathVS(120, 3) = %v", v)
	}
	if d := PathNM(-3000, 3); !near(d, 9.43, 0.01) {
		t.Errorf("PathNM(-3000, 3) = %v", d)
	}
	if a := PathAngle(3000, PathNM(3000, 3)); !near(a, 3, 1e-9) {
		t.Errorf("PathAngle round trip %v", a)
	}
	if v := VSRequired(-3000, 10, 120); !near(v, -600, 1e-9) {
		t.Errorf("VSRequired = %v", v)
	}
	if d := FlyTime(30, 120); d != 15*time.Minute {
		t.Errorf("FlyTime = %v", d)
	}
	if FlyTime(30, 0) != 0 {
		t.Error("FlyTime at 0 kt")
	}
}

func TestVCalc(t *testing.T) {
	apt := &navdb.Waypoint{Ident: "APT", Kind: navdb.Airport, ElevFt: 500}
	// 1000 ft above the airport, 4 NM before it, at 500 fpm down
	v := VCalc{TargetFt: 1000, AboveWpt: true, OffsetNM: 4, VSFpm: -500}
	r, ok := v.At(apt, 24, 5500, 120)
	if !ok || r.DistNM != 20 || r.TargetMSL != 1500 || r.DiffFt != -4000 {
		t.Fatalf("result %+v %v", r, ok)
	}
	if math.Abs(r.VSRequired+400) > 1e-9 { // 4000 ft in 10 minutes
		t.Errorf("VSRequired %v", r.VSRequired)
	}
	// 8 minutes of descent cover 16 NM: start in 4 NM, two minutes
	if r.ToStart != 2*time.Minute {
		t.Errorf("ToStart %v", r.ToStart)
	}
	// after the waypoint
	v.After = true
	if r, _ := v.At(apt, 24, 5500, 120); r.DistNM != 28 {
		t.Errorf("after: %v", r.DistNM)
	}
	// a climb profile never starts a descent
	v.After, v.VSFpm = false, 500
	if r, _ := v.At(apt, 24, 5500, 120); r.ToStart != 0 {
		t.Errorf("climb profile for a descent started in %v", r.ToStart)
	}
	// target point behind the aircraft
	if _, ok := v.At(apt, 3, 5500, 120); ok {
		t.Error("target point behind: ok")
	}
}

func TestPlanDistance(t *testing.T) {
	w := func(lat float64) *navdb.Waypoint {
		return &navdb.Waypoint{Kind: navdb.Intersection, Pos: geo.LatLon{Lat: lat, Lon: 151}}
	}
	fp := &FlightPlan{Waypoints: []*navdb.Waypoint{w(-34), w(-33.5), w(-33)}}
	whole := fp.Distance(0, 2)
	if math.Abs(whole-fp.LegDistance(1)-fp.LegDistance(2)) > 1e-9 || whole < 59 || whole > 61 {
		t.Fatalf("Distance(0, 2) = %v", whole)
	}
	if fp.Distance(1, 1) != 0 || fp.Distance(2, 0) != 0 || fp.Distance(1, 9) != fp.LegDistance(2) {
		t.Fatal("Distance edges")
	}
}
