package unit

import (
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

func TestWaypointAlert(t *testing.T) {
	u := newTestUnit(t)
	for _, id := range []string{"YSBK", "YSCN", "YSHW"} {
		u.Nav.InsertWaypoint(len(planIdents(u)), u.DB.Find(id, u.state.Pos)[0])
	}
	fp := u.Nav.Plan()
	// fly the leg to YSCN at 120 kt, on course: a turn advisory comes before
	// the turn. A steep turn (about 160° here) shows it only before the arc
	// starts, never inside it (nav.turnGeom.nowAfter), so start well out.
	brg := geo.Bearing(fp.Waypoints[0].Pos, fp.Waypoints[1].Pos)
	at := time.Unix(0, 0).UTC()
	for d := 3.0; d > 0 && u.sol.Alert == ""; d -= 120.0 / 3600 {
		at = at.Add(time.Second)
		p := geo.Destination(fp.Waypoints[1].Pos, brg+180, d)
		u.Update(nav.State{Valid: true, Pos: p, GSKt: 120, TrackTrue: brg, MagVar: 12.5, AltFt: 3000, Time: at})
	}
	if u.sol.Alert == "" {
		t.Fatal("no waypoint alert approaching YSCN")
	}
	tapTile(u, 0, 0) // Map
	shot(t, u, "180-alert")
	if !strings.Contains(u.sol.Alert, "to") && !strings.Contains(u.sol.Alert, "Arriving") {
		t.Fatalf("alert %q", u.sol.Alert)
	}
}

func TestMissedApproachPopup(t *testing.T) {
	u := procUnit(t)
	ap := u.Procs.Airport("KXMP")
	var rnav *navdb.Procedure
	for _, pr := range ap.Approaches {
		if pr.RouteType == 'R' {
			rnav = pr
		}
	}
	if err := u.Nav.LoadProcedure(nav.ProcRef{Proc: rnav, Trans: navdb.VectorsOption}); err != nil {
		t.Fatal(err)
	}
	u.Nav.ActivateVTF()
	fp := u.Nav.Plan()
	var faf, mapw *navdb.Waypoint
	for _, w := range fp.Waypoints {
		if l := fp.Leg(w); l != nil && l.FAF {
			faf = w
		}
		if l := fp.Leg(w); l != nil && l.MAP && mapw == nil {
			mapw = w
		}
	}
	if faf == nil || mapw == nil {
		t.Fatal("no FAF/MAP")
	}
	// fly the final course from the FAF past the MAP
	brg := geo.Bearing(faf.Pos, mapw.Pos)
	total := geo.Distance(faf.Pos, mapw.Pos) + 1
	at := time.Unix(0, 0).UTC()
	for d := 0.0; d <= total && !u.mapPopup; d += 0.05 {
		at = at.Add(1500 * time.Millisecond)
		u.Update(nav.State{Valid: true, Pos: geo.Destination(faf.Pos, brg, d), GSKt: 120, TrackTrue: brg, MagVar: 3, AltFt: 2000, Time: at})
	}
	if !u.mapPopup {
		t.Fatalf("no pop-up at the MAP (past MAP %v, %q)", u.Nav.PastMAP(), u.sol.OBSAnnun)
	}
	shot(t, u, "181-map-popup")
	// keys under the pop-up do not act
	before := u.Nav.ActiveIndex()
	u.Touch(centre(slotBack))
	if !u.mapPopup {
		t.Fatal("Back went through the pop-up")
	}
	u.Touch(centre(mapPopupKeys[1])) // Activate GPS Missed Approach
	// sequencing moves on to the missed approach (its first leg, a climb
	// to an altitude, waits for the pilot again without baro altitude)
	if u.mapPopup || u.Nav.ActiveIndex() <= before {
		t.Fatalf("missed approach not activated: popup %v, active %d -> %d", u.mapPopup, before, u.Nav.ActiveIndex())
	}
	if l := fp.Leg(fp.Waypoints[u.Nav.ActiveIndex()]); l == nil || l.Seg != nav.SegMissed {
		t.Fatal("the active leg should be in the missed approach")
	}
}
