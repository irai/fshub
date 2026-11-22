package nav

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

func pw(id string, lat, lon float64) *navdb.Waypoint {
	return &navdb.Waypoint{Ident: id, Kind: navdb.Intersection, Pos: geo.LatLon{Lat: lat, Lon: lon}, MagVar: math.NaN()}
}

// a plan due north: A (0,0) -> B (1,0) -> C (2,0) -> D (2,1) east
func northPlan() *FlightPlan {
	return &FlightPlan{Waypoints: []*navdb.Waypoint{pw("AAA", 0, 0), pw("BBB", 1, 0), pw("CCC", 2, 0), pw("DDD", 2, 1)}}
}

func st(p geo.LatLon, trk float64) State {
	return State{Valid: true, Pos: p, GSKt: 120, TrackTrue: trk, Time: time.Unix(0, 0).UTC()}
}

func TestParallelTrack(t *testing.T) {
	e := New()
	fp := northPlan()
	e.ActivatePlan(fp)
	on := geo.LatLon{Lat: 0.5, Lon: 0}
	e.Update(st(on, 0))
	if !e.PTKAllowed() {
		t.Fatal("PTK not allowed on an en route leg")
	}
	if err := e.SetParallelTrack(120); err == nil {
		t.Fatal("120 NM offset accepted")
	}
	if err := e.SetParallelTrack(5); err != nil {
		t.Fatal(err)
	}
	// on the plan line the aircraft is 5 NM left of the parallel track
	sol := e.Update(st(on, 0))
	if math.Abs(sol.XTKNM+5) > 0.05 {
		t.Fatalf("on the plan: XTK %.2f, want -5 (left of the offset track)", sol.XTKNM)
	}
	// on the offset line: centred, distance to the offset point
	right := geo.Destination(on, 90, 5)
	sol = e.Update(st(right, 0))
	if math.Abs(sol.XTKNM) > 0.05 || math.Abs(sol.CDI) > 0.05 {
		t.Fatalf("on the offset track: XTK %.2f CDI %.2f", sol.XTKNM, sol.CDI)
	}
	if want := geo.Distance(right, geo.Destination(fp.Waypoints[1].Pos, 90, 5)); math.Abs(sol.DISNM-want) > 0.05 {
		t.Fatalf("DIS %.2f, want %.2f to the offset BBB", sol.DISNM, want)
	}
	if !e.PTKLeg(1) || !e.PTKLeg(3) || e.PTKLeg(0) {
		t.Fatal("PTKLeg marks")
	}
	// last leg C->D east: the parallel track ends the offset distance from
	// D, with "PTK end in" in the last minute before that
	e.ActivateLeg(3)
	nearEnd := geo.Destination(geo.Destination(fp.Waypoints[3].Pos, 270, 5+1.5), 180, 5) // 1.5 NM (45 s) from the end, on the right offset
	sol = e.Update(st(nearEnd, 90))
	if !strings.HasPrefix(sol.Alert, "PTK end in") {
		t.Fatalf("alert %q, want PTK end", sol.Alert)
	}
	past := geo.Destination(geo.Destination(fp.Waypoints[3].Pos, 270, 4), 180, 5)
	e.Update(st(past, 90))
	if e.ParallelTrack() != 0 {
		t.Fatal("parallel track not ended at the offset distance from the end")
	}
}

func TestParallelTrackNotOnApproach(t *testing.T) {
	e := New()
	fp := northPlan()
	e.ActivatePlan(fp)
	fp.legs = map[*navdb.Waypoint]*PlanLeg{fp.Waypoints[1]: {Seg: SegApproach, Type: "TF"}}
	e.Update(st(geo.LatLon{Lat: 0.5}, 0))
	if e.PTKAllowed() || e.SetParallelTrack(5) == nil {
		t.Fatal("parallel track allowed on an approach leg")
	}
}

func TestClosestPoint(t *testing.T) {
	fp := northPlan()
	ref := geo.LatLon{Lat: 1.5, Lon: 0.2} // east of leg B->C
	cp, err := fp.ClosestPoint(ref)
	if err != nil {
		t.Fatal(err)
	}
	if cp.Leg != 2 || math.Abs(cp.Pos.Lat-1.5) > 0.01 || math.Abs(cp.Pos.Lon) > 0.001 {
		t.Fatalf("closest point %+v", cp)
	}
	if math.Abs(cp.DistNM-12) > 0.1 || math.Abs(geo.Norm180(cp.BrgTrue-270)) > 1 {
		t.Fatalf("BRG %.1f DIS %.2f, want 270 / 12", cp.BrgTrue, cp.DistNM)
	}
	// beyond the limits of all legs (south of the first waypoint)
	if _, err := fp.ClosestPoint(geo.LatLon{Lat: -1, Lon: 0}); err != ErrClosestPoint {
		t.Fatalf("beyond the plan: %v", err)
	}
}

func TestCancelDirectClosestLeg(t *testing.T) {
	e := New()
	fp := northPlan()
	e.ActivatePlan(fp)
	e.Update(st(geo.LatLon{Lat: 0.2}, 0))
	e.DirectTo(pw("OFF", 1, 1))
	// now abeam leg C->D
	e.Update(st(geo.LatLon{Lat: 2.1, Lon: 0.5}, 90))
	e.CancelDirect()
	if got := e.ActiveIndex(); got != 3 {
		t.Fatalf("resumed on leg to %d, want 3 (closest leg C->D)", got)
	}
}

func TestDPRTAndLVNAV(t *testing.T) {
	apt := &navdb.Waypoint{Ident: "KDEP", Kind: navdb.Airport, Pos: geo.LatLon{Lat: 0, Lon: 0}, MagVar: 0}
	far := pw("FARR", 1, 0) // 60 NM north
	sid := &navdb.Procedure{Kind: navdb.Departure, Airport: apt, Ident: "DEP1", Name: "DEP1",
		Common: []navdb.Leg{{Type: "IF", Fix: pw("NEAR", 0.1, 0), FixIdent: "NEAR"}, {Type: "TF", Fix: far, FixIdent: "FARR"}}}
	e := New()
	if err := e.LoadProcedure(ProcRef{Proc: sid}); err != nil {
		t.Fatal(err)
	}
	e.ActivateLeg(1)
	if sol := e.Update(st(geo.LatLon{Lat: 0.05}, 0)); sol.Mode != ModeDPRT || sol.CDIScaleNM != 0.3 {
		t.Fatalf("near the airport: %s %.2f", sol.Mode, sol.CDIScaleNM)
	}
	e.ActivateLeg(2)
	if sol := e.Update(st(geo.LatLon{Lat: 0.6}, 0)); sol.Mode != ModeTERM {
		t.Fatalf("36 NM out on the SID: %s, want TERM", sol.Mode)
	}
	if m := e.approachAnnun(&navdb.Procedure{LNAVVNAV: true}); m != ModeLVNAV {
		t.Fatalf("LNAV/VNAV approach annunciates %s", m)
	}
	if m := e.approachAnnun(&navdb.Procedure{LNAVVNAV: true, SBAS: true}); m != ModeLPV {
		t.Fatalf("LPV approach annunciates %s", m)
	}
}
