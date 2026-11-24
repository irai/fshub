package unit

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// The demo database starts the aircraft at Bankstown (YSBK), as on the
// trainer.
func newTestUnit(t *testing.T) *Unit {
	t.Helper()
	db := navdb.Demo()
	u := New(db)
	ysbk := db.Find("YSBK", geo.LatLon{})
	if len(ysbk) == 0 {
		t.Fatal("demo data has no YSBK")
	}
	u.Update(nav.State{Valid: true, Pos: ysbk[0].Pos, GSKt: 0, TrackTrue: 284, MagVar: 12.5, AltFt: 30, Time: time.Now().UTC()})
	return u
}

// shot saves the screen when GTN_SCREENSHOTS names a folder.
func shot(t *testing.T, u *Unit, name string) {
	dir := os.Getenv("GTN_SCREENSHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, u.DrawScaled(2))
}

func planIdents(u *Unit) []string {
	var s []string
	if fp := u.Nav.Plan(); fp != nil {
		for _, w := range fp.Waypoints {
			s = append(s, w.Ident)
		}
	}
	return s
}

func centre(r image.Rectangle) (int, int) { return r.Min.X + r.Dx()/2, r.Min.Y + r.Dy()/2 }

func imagePt(x, y int) image.Point { return image.Pt(x, y) }

// tapTile touches a Home/Nearest tile by row and column of the visible grid.
func tapTile(u *Unit, row, col int) {
	u.Touch(tileX[col]+tileW/2, tileY[row]+tileH/2)
}

// typeIdent types s on the keypad.
func typeIdent(t *testing.T, u *Unit, s string) {
	t.Helper()
	rows := []string{"QWERTYUIOP", "ASDFGHJKL", "ZXCVBNM"}
	x0 := []int{68, 86, 140}
	ys := []int{78, 129, 180}
	for _, ch := range s {
		found := false
		for ri, row := range rows {
			if i := strings.IndexRune(row, ch); i >= 0 {
				u.Touch(x0[ri]+i*kpPitch+kpKeyW/2, ys[ri]+kpGTN.keyH/2)
				found = true
			}
		}
		if !found {
			t.Fatalf("no key for %q", ch)
		}
	}
}

func TestHomeAndPages(t *testing.T) {
	u := newTestUnit(t)
	if u.Page() != "Home" {
		t.Fatalf("starts on %q, want Home", u.Page())
	}
	shot(t, u, "01-home")
	tapTile(u, 0, 0)
	if u.Page() != "Map" {
		t.Fatalf("Map tile opened %q", u.Page())
	}
	shot(t, u, "02-map")
	u.Touch(centre(slotBack))
	if u.Page() != "Home" {
		t.Fatalf("Back went to %q", u.Page())
	}
	tapTile(u, 1, 0)
	if u.Page() != "Default Navigation" {
		t.Fatalf("Default NAV tile opened %q", u.Page())
	}
	shot(t, u, "03-dnav")
	u.Press(KeyHome)
	// Down shows the third row
	u.Touch(rightKeys.Max.X-20, rightKeys.Min.Y+20)
	shot(t, u, "04-home-down")
	tapTile(u, 1, 3)
	if u.Page() != "System" {
		t.Fatalf("after Down, tile (1,3) opened %q", u.Page())
	}
	u.Hold(KeyHome)
	if u.Page() != "Default Navigation" {
		t.Fatalf("HOME held shows %q", u.Page())
	}
}

func TestDirectToByKeypad(t *testing.T) {
	u := newTestUnit(t)
	u.Press(KeyDirect)
	if u.Page() != "Direct To" {
		t.Fatalf("Direct-To key shows %q", u.Page())
	}
	shot(t, u, "10-direct")
	u.Touch(centre(dtGTN.wpt))
	if u.Page() != "Waypoint Identifier" {
		t.Fatalf("touching the identifier shows %q", u.Page())
	}
	shot(t, u, "11-keypad")
	typeIdent(t, u, "YSCN")
	shot(t, u, "12-typed")
	u.Press(KeyPush) // Enter
	if u.Page() != "Direct To" {
		t.Fatalf("Enter returned to %q", u.Page())
	}
	shot(t, u, "13-direct-yscn")
	u.Press(KeyPush) // Activate
	if u.Page() != "Map" {
		t.Fatalf("Activate shows %q, want Map (trainer)", u.Page())
	}
	sol := u.Solution()
	if !sol.Active || sol.ToIdent != "YSCN" {
		t.Fatalf("navigating to %q (active %v), want YSCN", sol.ToIdent, sol.Active)
	}
	// trainer: Direct-To YSCN from YSBK, 16.6 NM (its own database); the
	// demo data gives 16.5
	if sol.DISNM < 16 || sol.DISNM > 17 {
		t.Fatalf("distance %.1f NM", sol.DISNM)
	}
	shot(t, u, "14-map-direct")
	u.Hold(KeyHome)
	shot(t, u, "15-dnav-direct")
}

func TestFlightPlanAddWaypoints(t *testing.T) {
	u := newTestUnit(t)
	tapTile(u, 1, 1)
	if u.Page() != "Active Flight Plan" {
		t.Fatalf("Flight Plan tile opened %q", u.Page())
	}
	for _, id := range []string{"YSBK", "YSCN"} {
		u.Touch(fplRow.Min.X+50, fplRow.Min.Y+fplPitch*len(planIdents(u))+20)
		if u.Page() != "Waypoint Identifier" {
			t.Fatalf("Add Waypoint shows %q", u.Page())
		}
		typeIdent(t, u, id)
		u.Press(KeyPush)
	}
	fp := u.Nav.Plan()
	if fp == nil || len(fp.Waypoints) != 2 || fp.Waypoints[1].Ident != "YSCN" {
		t.Fatalf("plan %v", planIdents(u))
	}
	if s := u.Solution(); !s.Active || s.ToIdent != "YSCN" {
		t.Fatalf("plan not navigating: to %q", s.ToIdent)
	}
	shot(t, u, "20-fpl")
	// waypoint options, then Remove
	u.Touch(fplRow.Min.X+40, fplRow.Min.Y+20)
	shot(t, u, "21-fpl-options")
}

func TestNearestAirports(t *testing.T) {
	u := newTestUnit(t)
	tapTile(u, 1, 3)
	if u.Page() != "Nearest" {
		t.Fatalf("Nearest tile opened %q", u.Page())
	}
	shot(t, u, "30-nearest")
	tapTile(u, 0, 0)
	if u.Page() != "Nearest Airport" {
		t.Fatalf("Airport tile opened %q", u.Page())
	}
	shot(t, u, "31-nearest-apt")
	u.Touch(nrstRow.Min.X+40, nrstRow.Min.Y+30)
	if u.Page() != "Waypoint Info YSBK" {
		t.Fatalf("touching an airport shows %q", u.Page())
	}
	shot(t, u, "32-wptinfo")
}

func TestMapZoomAndPan(t *testing.T) {
	u := newTestUnit(t)
	tapTile(u, 0, 0)
	r := u.mapRange
	u.Touch(rightKeys.Min.X+20, rightKeys.Min.Y+20) // In
	if u.mapRange != r-1 {
		t.Fatalf("In: range %d -> %d", r, u.mapRange)
	}
	u.Drag(273, 135, 40, 0)
	if p := u.top().(*mapPage); !p.panned {
		t.Fatal("drag did not pan")
	}
	shot(t, u, "40-map-pan")
	u.Touch(centre(slotBack))
	if p, ok := u.top().(*mapPage); !ok || p.panned {
		t.Fatal("Back should leave pan mode and stay on the map")
	}
}
