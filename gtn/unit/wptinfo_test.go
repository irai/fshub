package unit

import (
	"strings"
	"testing"

	"github.com/irai/fshub/gns/navdb"
)

// openWptInfo opens Home > Waypoint Info (third row of the Home page).
func openWptInfo(t *testing.T, u *Unit) {
	t.Helper()
	u.Press(KeyHome)
	u.Touch(rightKeys.Max.X-20, rightKeys.Min.Y+20) // Down
	tapTile(u, 1, 0)
	if u.Page() != "Waypoint Info" {
		t.Fatalf("Waypoint Info tile opened %q", u.Page())
	}
}

func TestWaypointInfoAirport(t *testing.T) {
	u := newTestUnit(t)
	openWptInfo(t, u)
	shot(t, u, "70-wpt-menu")
	tapTile(u, 0, 0) // Airport
	p, ok := u.top().(*wptPage)
	if !ok || p.w == nil || p.w.Ident != "YSBK" {
		t.Fatalf("Airport page shows %q, want the nearest airport YSBK", u.Page())
	}
	shot(t, u, "71-wpt-apt")

	u.Touch(centre(wptAptKeys[0])) // Info
	if p.popup != popInfo {
		t.Fatal("Info key did not open the Information window")
	}
	shot(t, u, "72-wpt-info")
	// a touch inside the window must not reach the keys under it
	u.Touch(centre(wptAptKeys[1]))
	if p.popup != popInfo {
		t.Fatal("touch went through the Information window to the PROC key")
	}
	u.Touch(centre(slotBack))
	if p.popup != popNone || u.top() != p {
		t.Fatal("Back should close the window and stay on the page")
	}

	u.Touch(centre(wptAptKeys[2])) // Runways
	if p.popup != popRunways {
		t.Fatal("Runways key")
	}
	shot(t, u, "73-wpt-runways")
	r := p.rng
	u.Touch(rightKeys.Min.X+20, rightKeys.Min.Y+20) // In
	if p.rng != r-1 {
		t.Fatalf("In: range %d -> %d", r, p.rng)
	}
	u.Touch(centre(slotBack))

	u.Touch(centre(wptAptKeys[3])) // FREQ
	if p.popup != popFreq {
		t.Fatal("FREQ key")
	}
	shot(t, u, "74-wpt-freq")
	u.Touch(centre(slotBack))
	u.Touch(centre(wptAptKeys[4])) // Preview
	shot(t, u, "75-wpt-preview")
	u.Touch(centre(slotBack))

	// change the airport with the keypad, then Direct-To offers it
	u.Touch(centre(wptIdentKey))
	typeIdent(t, u, "YSCN")
	u.Press(KeyPush)
	if p.w == nil || p.w.Ident != "YSCN" {
		t.Fatalf("airport %v after the keypad", p.w)
	}
	shot(t, u, "76-wpt-yscn")
	u.Press(KeyDirect)
	d, ok := u.top().(*directPage)
	if !ok || d.wpt == nil || d.wpt.Ident != "YSCN" {
		t.Fatalf("Direct-To from Waypoint Info shows %q", u.Page())
	}
	// the Airport page remembers YSCN
	openWptInfo(t, u)
	tapTile(u, 0, 0)
	if p := u.top().(*wptPage); p.w.Ident != "YSCN" {
		t.Fatalf("Airport page reopened on %s, want YSCN", p.w.Ident)
	}
}

func TestWaypointInfoNavaids(t *testing.T) {
	u := newTestUnit(t)
	for _, tc := range []struct {
		row, col int
		kind     navdb.Kind
		name     string
	}{{0, 2, navdb.VOR, "77-wpt-vor"}, {0, 1, navdb.Intersection, "78-wpt-int"}, {1, 0, navdb.NDB, "79-wpt-ndb"}} {
		openWptInfo(t, u)
		tapTile(u, tc.row, tc.col)
		p, ok := u.top().(*wptPage)
		if !ok || p.w == nil || p.w.Kind != tc.kind {
			t.Fatalf("%v tile opened %q", tc.kind, u.Page())
		}
		if near := u.nearest.List(tc.kind); len(near) == 0 || near[0].W != p.w {
			t.Fatalf("%v page opened on %s, want the nearest", tc.kind, p.w.Ident)
		}
		shot(t, u, tc.name)
		u.Touch(centre(wptPreviewKey))
		if p.popup != popPreview {
			t.Fatalf("%v Preview key", tc.kind)
		}
	}
}

func TestWaypointInfoProcedures(t *testing.T) {
	u := procUnit(t) // direct to KXMP
	openWptInfo(t, u)
	tapTile(u, 0, 0)
	p := u.top().(*wptPage)
	if p.w.Ident != "KXMP" {
		t.Fatalf("Airport page on %s, want the direct-to airport KXMP (trainer)", p.w.Ident)
	}
	u.Touch(centre(wptAptKeys[1])) // PROC
	if p.popup != popProc {
		t.Fatal("PROC key")
	}
	shot(t, u, "80-wpt-procs")
	procs := p.procItems(u)
	if len(procs) == 0 || procs[0].Kind != navdb.Approach {
		t.Fatal("approaches should be listed first")
	}
	u.Touch(centre(listRowRect(windowInside(), 0)))
	s, ok := u.top().(*procSelPage)
	if !ok || s.proc != procs[0] {
		t.Fatalf("touching a procedure opened %q", u.Page())
	}
	if !strings.HasPrefix(u.Page(), "PROC") {
		t.Fatal(u.Page())
	}
}
