package unit

import (
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// optsUnit flies a plan AAA (0,0) -> BBB (1,0) -> CCC (2,0); REFX lies 12 NM
// east of the leg BBB -> CCC.
func optsUnit(t *testing.T) *Unit {
	t.Helper()
	db := navdb.New()
	mk := func(id string, lat, lon float64) *navdb.Waypoint {
		w := &navdb.Waypoint{Ident: id, Kind: navdb.Intersection, Pos: geo.LatLon{Lat: lat, Lon: lon}, MagVar: math.NaN()}
		db.Add(w)
		return w
	}
	a, b, c := mk("AAA", 0, 0), mk("BBB", 1, 0), mk("CCC", 2, 0)
	mk("REFX", 1.5, 0.2)
	u := New(db)
	u.startup = startupDone
	u.Nav.ActivatePlan(&nav.FlightPlan{Waypoints: []*navdb.Waypoint{a, b, c}})
	u.Update(nav.State{Valid: true, Pos: geo.LatLon{Lat: 0.3}, GSKt: 120, TrackTrue: 0, Time: time.Unix(0, 0).UTC()})
	return u
}

func TestClosestPointWindow(t *testing.T) {
	u := optsUnit(t)
	u.mu.Lock()
	p := newClosestPage()
	u.setOverlay(p)
	p.ed.begin("REFX")
	u.mu.Unlock()
	u.Press(KeyENT)
	if p.sel != 1 || p.name != "REFX1" || math.Abs(p.cp.DistNM-12) > 0.1 {
		t.Fatalf("closest point: sel %d name %q dist %.2f", p.sel, p.name, p.cp.DistNM)
	}
	u.Press(KeyENT) // Load?
	if got := u.planIdents(); got != "AAA BBB REFX1 CCC" {
		t.Fatalf("plan %q", got)
	}
	if w := u.DB.Find("REFX1", geo.LatLon{}); len(w) != 1 || w[0].Kind != navdb.User {
		t.Fatal("REFX1 user waypoint not created")
	}

	// a reference beyond the ends of every leg
	u.mu.Lock()
	p = newClosestPage()
	u.setOverlay(p)
	p.ed.begin("AAA")
	u.mu.Unlock()
	u.Press(KeyENT)
	if p.sel != 0 || !hasMsg(u, "Invalid closest pt of FPL") {
		t.Fatalf("closest point of a plan endpoint: sel %d msgs %v", p.sel, u.msgs)
	}
}

func TestParallelTrackWindow(t *testing.T) {
	u := optsUnit(t)
	u.mu.Lock()
	u.setOverlay(newPTKPage(u))
	u.mu.Unlock()
	u.Turn(RightInner, 4) // 5 NM
	u.Press(KeyENT)       // to direction
	u.Turn(RightInner, 1) // Left
	u.Press(KeyENT)       // to Activate?
	u.Press(KeyENT)       // activate
	if got := u.Nav.ParallelTrack(); got != -5 {
		t.Fatalf("parallel track %v, want -5", got)
	}
	u.mu.Lock()
	src := u.Source.String()
	u.mu.Unlock()
	if src != "GPS" {
		t.Fatalf("source %s", src)
	}
	// cancel from the window
	u.mu.Lock()
	u.setOverlay(newPTKPage(u))
	u.mu.Unlock()
	u.Press(KeyENT)
	if u.Nav.ParallelTrack() != 0 {
		t.Fatal("parallel track not cancelled")
	}
}
