package unit

import (
	"image"
	"os"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// openAirport opens WPT Info > Airport on ident.
func openAirport(t *testing.T, u *Unit, ident string) *gncWpt {
	t.Helper()
	u.Press(KeyHome)
	tapGNCTile(t, u, "Waypoint\nInfo")
	tapGNCTile(t, u, "Airport")
	p, ok := u.top().(*gncWpt)
	if !ok {
		t.Fatalf("Airport opened %q", u.Page())
	}
	p.set(u, u.DB.Find(ident, u.state.Pos)[0])
	return p
}

// TestGNCAirportPages: each airport key opens its own page titled with
// the identifier, and Back returns (trainer).
func TestGNCAirportPages(t *testing.T) {
	u := newGNC(t)
	openAirport(t, u, "YSSY")
	if u.Page() != "APT Info" {
		t.Fatalf("page %q", u.Page())
	}
	shot(t, u, "gnc-wpt-apt")
	for i, want := range []string{"YSSY", "", "YSSY", "YSSY", "Preview", "YSSY", "YSSY"} {
		touchIn(u, gwAptKeys[i])
		if want == "" { // PROC: no procedures in the demo data
			if u.Page() != "APT Info" {
				t.Fatalf("disabled PROC opened %q", u.Page())
			}
			continue
		}
		if u.Page() != want {
			t.Fatalf("key %d opened %q, want %q", i, u.Page(), want)
		}
		shot(t, u, "gnc-wpt-apt-"+[]string{"info", "proc", "rwy", "freq", "prev", "wx", "notam"}[i])
		touchIn(u, gncGeom.slotBack)
		if u.Page() != "APT Info" {
			t.Fatalf("Back from key %d went to %q", i, u.Page())
		}
	}
}

// TestGNCAirportFreq: touching a frequency loads the COM standby; touching
// its name shows the details; NAV frequencies cannot be loaded.
func TestGNCAirportFreq(t *testing.T) {
	u := newGNC(t)
	var sent []int
	u.SetCOMControl(COMControl{Standby: func(k int) { sent = append(sent, k) }})
	openAirport(t, u, "YSSY")
	touchIn(u, gwAptKeys[3])
	p := u.top().(*gwFreqPage)
	r := gncGeom.main
	// YSSY: ATIS 126.25, TWR 120.5, GND 121.7, APP 124.4
	touchIn(u, gwFreqKey(p.rowRect(r, 1)))
	if _, s := u.COM(); s != 120500 || len(sent) != 1 || sent[0] != 120500 {
		t.Fatalf("standby %d (sent %v), want 120500", s, sent)
	}
	// scroll to the last frequency with the inner knob and load it
	u.Turn(Small, 1)
	touchIn(u, gwFreqKey(p.rowRect(r, 2)))
	if _, s := u.COM(); s != 124400 {
		t.Fatalf("standby %d after scrolling, want 124400", s)
	}
	nk := p.rowRect(r, 0)
	nk.Max.X = gwFreqKey(nk).Min.X - 6
	touchIn(u, nk)
	if p.info != 1 {
		t.Fatalf("details for %d, want 1", p.info)
	}
	shot(t, u, "gnc-wpt-freq-info")
	if (navdb.Frequency{MHz: 110.3}).COMKHz() != 0 {
		t.Fatal("a NAV frequency is loadable")
	}
}

// TestGNCAirportProc: PROC lists the procedures; touching one opens its
// PROC page with it chosen, and loading it works.
func TestGNCAirportProc(t *testing.T) {
	f, err := os.Open("../../gns/navdb/testdata/kxmp.cifp")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	db := navdb.New()
	pdb, err := navdb.LoadCIFP(f, db)
	if err != nil {
		t.Fatal(err)
	}
	ap := pdb.Airport("KXMP")
	db.Add(ap.Airport)
	u := NewModel(db, GNC355)
	u.Procs = pdb
	u.Update(nav.State{Valid: true, Pos: geo.LatLon{Lat: 39.6, Lon: -100.4}, GSKt: 120, TrackTrue: 45, MagVar: 3, Time: time.Unix(0, 0).UTC()})
	openAirport(t, u, "KXMP")
	touchIn(u, gwAptKeys[1])
	pp, ok := u.top().(*gwProcPage)
	if !ok {
		t.Fatalf("PROC opened %q", u.Page())
	}
	shot(t, u, "gnc-wpt-proc")
	procs := airportProcs(u, ap.Airport)
	if len(procs) == 0 || procs[0].Kind != navdb.Approach {
		t.Fatalf("procedures %v", procs)
	}
	touchIn(u, pp.rowRect(gncGeom.main, 0))
	s, ok := u.top().(*procSelPage)
	if !ok || s.proc != procs[0] {
		t.Fatalf("row opened %q", u.Page())
	}
	shot(t, u, "gnc-wpt-proc-sel")
	// on screen the page is shifted up by the hidden title (gncTitleH)
	at := func(r image.Rectangle) image.Rectangle { return r.Sub(image.Pt(0, gncTitleH)) }
	// the approach field opens the list; its rows fit the screen
	touchIn(u, at(gncProcApprFields[1]))
	l, ok := u.top().(*listPage)
	if !ok {
		t.Fatalf("approach field opened %q", u.Page())
	}
	shot(t, u, "gnc-wpt-proc-list")
	row, pitch := u.listGeom()
	if last := row.Add(image.Pt(0, 2*pitch)); last.Max.Y > gncGeom.main.Max.Y {
		t.Fatalf("third list row ends at %d, below the screen", last.Max.Y)
	}
	touchIn(u, row.Add(image.Pt(0, pitch))) // VOR 36
	if s.proc != l.items[1].proc {
		t.Fatalf("list chose %v", s.proc)
	}
	// Load Approach is on screen and loads it
	touchIn(u, at(gncProcApprBottom[1]))
	if u.Page() != "Active Flight Plan" || !u.Nav.ApproachLoaded() {
		t.Fatalf("Load Approach: page %q, loaded %v", u.Page(), u.Nav.ApproachLoaded())
	}
}

// TestGNCNavaidPages: VOR, NDB and intersection pages and their Preview.
func TestGNCNavaidPages(t *testing.T) {
	u := newGNC(t)
	for _, tc := range []struct {
		tile, ident, title string
	}{{"VOR", "SY", "VOR Info"}, {"NDB", "BK", "NDB Info"}, {"INT", "PROSP", "INT Info"}} {
		u.Press(KeyHome)
		tapGNCTile(t, u, "Waypoint\nInfo")
		tapGNCTile(t, u, tc.tile)
		p := u.top().(*gncWpt)
		p.set(u, u.DB.Find(tc.ident, u.state.Pos)[0])
		if u.Page() != tc.title {
			t.Fatalf("%s page %q", tc.tile, u.Page())
		}
		shot(t, u, "gnc-wpt-"+tc.ident)
		touchIn(u, gwPreview)
		if u.Page() != "Preview" {
			t.Fatalf("%s Preview opened %q", tc.tile, u.Page())
		}
		touchIn(u, gncGeom.slotBack)
	}
	// Direct-To from a waypoint page offers its waypoint
	u.Press(KeyDirect)
	if d := u.top().(*directPage); d.wpt == nil || d.wpt.Ident != "PROSP" {
		t.Fatalf("Direct-To offers %v", d.wpt)
	}
}

// TestGNCUserWptNone: with no user waypoints, User WPT asks to create one
// (trainer); OK opens Create WPT.
func TestGNCUserWptNone(t *testing.T) {
	u := newGNC(t)
	tapGNCTile(t, u, "Waypoint\nInfo")
	tapGNCTile(t, u, "User WPT")
	if _, ok := u.top().(*noUserWptPage); !ok {
		t.Fatalf("User WPT opened %q", u.Page())
	}
	shot(t, u, "gnc-wpt-user-none")
	u.Press(KeyPush)
	if _, ok := u.top().(*userWptPage); !ok {
		t.Fatalf("OK opened %q", u.Page())
	}
}

// TestGNCNearestToWptInfo: an identifier on Nearest Airport opens the GNC
// airport page.
func TestGNCNearestToWptInfo(t *testing.T) {
	u := newGNC(t)
	u.Turn(Large, 3) // locator: NRST
	if u.Page() != "Nearest Airport" {
		t.Fatalf("locator gave %q", u.Page())
	}
	touchIn(u, image.Rect(nrstRow.Min.X, nrstRow.Min.Y, nrstRow.Min.X+nrstIdent, nrstRow.Max.Y))
	if _, ok := u.top().(*gncWpt); !ok {
		t.Fatalf("ident opened %q", u.Page())
	}
}
