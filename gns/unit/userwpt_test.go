package unit

import (
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

func userPageOf(u *Unit) *userPage {
	for _, p := range u.groups[GroupWPT] {
		if up, ok := p.(*userPage); ok {
			return up
		}
	}
	return nil
}

func TestUserWaypoints(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plans.json")
	u := newTestUnit(t)
	if err := u.LoadCatalog(path); err != nil {
		t.Fatal(err)
	}
	here := geo.LatLon{Lat: -33.93, Lon: 151.0}

	// WPT group, last page: USER WPT
	u.Turn(RightOuter, 1)
	u.Turn(RightInner, 9)
	if _, title := u.Page(); title != "USER WPT" {
		t.Fatalf("page %s", title)
	}
	// MENU > Create New Wpt? at present position, default name USR001
	u.Press(KeyMENU)
	u.Press(KeyENT)
	u.Press(KeyENT) // name
	u.Press(KeyENT) // source: present position
	u.Press(KeyENT) // Create?
	w1 := u.DB.Find("USR001", here)
	if len(w1) != 1 || w1[0].Kind != navdb.User || geo.Distance(w1[0].Pos, here) > 0.01 {
		t.Fatalf("USR001 = %v", w1)
	}

	// second: from SY VOR, radial 090, 5.0 NM, named HOME
	u.Press(KeyMENU)
	u.Press(KeyENT)
	up := userPageOf(u)
	u.mu.Lock()
	up.name = nameEdit{}
	u.mu.Unlock()
	for i, ch := range "HOME" {
		if i > 0 {
			u.Turn(RightOuter, 1)
		}
		u.Turn(RightInner, int(ch-'A')+1)
	}
	u.Press(KeyENT)
	u.Turn(RightInner, 1) // Ref / Radial / Dist
	u.Press(KeyENT)
	u.mu.Lock()
	up.refW = u.DB.Find("SY", here)[0]
	u.mu.Unlock()
	u.Press(KeyENT)
	u.Turn(RightInner, 90)
	u.Press(KeyENT)
	u.Turn(RightInner, 50)
	u.Press(KeyENT)
	u.Press(KeyENT) // Create?
	home := u.DB.Find("HOME", here)
	if len(home) != 1 {
		t.Fatalf("HOME not created (msgs %v)", u.msgs)
	}
	sy := u.DB.Find("SY", here)[0]
	if d := geo.Distance(sy.Pos, home[0].Pos); math.Abs(d-5) > 0.01 {
		t.Fatalf("HOME is %.2f NM from SY", d)
	}
	if b := geo.Norm360(geo.Bearing(sy.Pos, home[0].Pos) - sy.MagVar); math.Abs(geo.Norm180(b-90)) > 0.1 {
		t.Fatalf("HOME is on the %.1f° radial", b)
	}

	// NRST USER lists them; Direct-To works
	u.Update(nav.State{Valid: true, Pos: here, GSKt: 0, MagVar: 12.8, Time: time.Unix(1, 0)})
	u.mu.Lock()
	n := u.nearest.List(navdb.User)
	u.mu.Unlock()
	if len(n) != 2 || n[0].W.Ident != "USR001" {
		t.Fatalf("nearest user %v", n)
	}
	u.Draw()

	// persisted with the catalog: a fresh unit loads them into its database
	u2 := New(navdb.Demo())
	if err := u2.LoadCatalog(path); err != nil {
		t.Fatal(err)
	}
	if len(u2.DB.Find("HOME", here)) != 1 || u2.userWpts.Len() != 2 {
		t.Fatal("user waypoints not reloaded")
	}

	// delete HOME: MENU > Delete User Wpt? > Yes?
	u.mu.Lock()
	u.wptSel[navdb.User] = home[0]
	u.mu.Unlock()
	u.Press(KeyMENU)
	u.Turn(RightOuter, 1)
	u.Press(KeyENT)
	u.Press(KeyENT)
	if len(u.DB.Find("HOME", here)) != 0 || u.userWpts.Len() != 1 {
		t.Fatal("HOME not deleted")
	}
	// duplicate names are refused
	u.mu.Lock()
	u.addUserWpt("DUP", here)
	u.mu.Unlock()
	u.Press(KeyMENU)
	u.Press(KeyENT)
	u.mu.Lock()
	up.name = nameEdit{text: []byte("DUP")}
	u.mu.Unlock()
	u.Press(KeyENT)
	u.Press(KeyENT)
	u.Press(KeyENT)
	if len(u.DB.Find("DUP", here)) != 1 {
		t.Fatal("duplicate user waypoint created")
	}

	// a waypoint of the active plan is not deleted (shared with the GTN, PG 7.7.4)
	u.mu.Lock()
	dup := u.DB.Find("DUP", here)[0]
	u.Nav.SetPlan(&nav.FlightPlan{Waypoints: []*navdb.Waypoint{dup}})
	ok := u.deleteUserWpt(dup)
	u.mu.Unlock()
	if ok || len(u.DB.Find("DUP", here)) != 1 {
		t.Fatal("user waypoint in the active plan deleted")
	}
}
