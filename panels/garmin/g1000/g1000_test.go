package g1000

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/navbus"
)

// clock is a settable time for the unit.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// ysbk is near Bankstown in the demo data.
var ysbk = geo.LatLon{Lat: -33.9244, Lon: 150.9883}

// newTest returns a display with the demo data, flying near pos.
func newTest(t *testing.T, role Role, env *navbus.Env, pos geo.LatLon) (*Unit, *clock) {
	t.Helper()
	if env == nil {
		env = &navbus.Env{DB: navdb.Demo()}
	}
	p := New(env, "", role)
	u := p.U
	clk := &clock{t: time.Date(2026, 12, 15, 2, 0, 0, 0, time.UTC)}
	u.now = clk.now
	u.Update(nav.State{Valid: true, Pos: pos, GSKt: 120, TrackTrue: 90, AltFt: 3500, Time: clk.t, BaroValid: true})
	return u, clk
}

// spell turns the FMS knobs to enter ident (PG 5.5): the small knob picks
// each character from a blank field, the large knob moves on.
func spell(u *Unit, ident string) {
	for i, c := range ident {
		if i > 0 {
			u.Knob("FMS_OUTER", 1)
		}
		u.Knob("FMS_INNER", strings.IndexRune(entryChars, c)+1)
	}
}

func keys(u *Unit) []string {
	k := u.Softkeys()
	return k[:]
}

func wantKeys(t *testing.T, u *Unit, what string, want ...string) {
	t.Helper()
	got := keys(u)
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s: softkeys\n got %q\nwant %q", what, got, want)
		}
	}
}

// The PFD softkeys at each level, as the guide lists them (PG 1.6,
// Figures 1-13 to 1-17; PG 4.4, Figure 4-30).
func TestPFDSoftkeyLevels(t *testing.T) {
	u, _ := newTest(t, PFD, nil, ysbk)
	wantKeys(t, u, "top", "", "INSET", "", "PFD", "OBS", "CDI", "DME", "XPDR", "IDENT", "TMR/REF", "NRST", "ALERTS")
	u.Key("SK2", false)
	wantKeys(t, u, "INSET", "OFF", "DCLTR", "WX LGND", "TRAFFIC", "TOPO", "TERRAIN", "STRMSCP", "NEXRAD", "XM LTNG", "METAR", "BACK", "ALERTS")
	u.Key("SK2", false) // DCLTR steps through its levels
	wantKeys(t, u, "DCLTR-1", "OFF", "DCLTR-1")
	u.Key("SK11", false)
	u.Key("SK4", false)
	wantKeys(t, u, "PFD", "SYN VIS", "DFLTS", "WIND", "DME", "BRG1", "HSI FRMT", "BRG2", "", "ALT UNIT", "STD BARO", "BACK", "ALERTS")
	u.Key("SK3", false)
	wantKeys(t, u, "WIND", "", "", "OPTN 1", "OPTN 2", "OPTN 3", "OFF", "", "", "", "", "BACK", "ALERTS")
	u.Key("SK5", false)
	if u.set.wind != 3 {
		t.Fatalf("wind option %d, want 3", u.set.wind)
	}
	u.Key("SK11", false)
	u.Key("SK6", false)
	wantKeys(t, u, "HSI FRMT", "", "", "", "", "", "360 HSI", "ARC HSI")
	u.Key("SK7", false)
	if !u.set.arcHSI {
		t.Fatal("ARC HSI not selected")
	}
	u.Key("SK11", false)
	u.Key("SK5", false) // BRG1: NAV1, GPS, ADF, off
	u.Key("SK5", false)
	if u.set.brg[0] != "GPS1" {
		t.Fatalf("BRG1 %q after two presses, want GPS1", u.set.brg[0])
	}
	u.Key("SK11", false)
	u.Key("SK11", false) // BACK at the top does nothing
	wantKeys(t, u, "back to top", "", "INSET", "", "PFD")
}

// Transponder code entry with the softkeys (PG 4.4): the digits 0 to 7,
// the code active five seconds after the fourth digit; IDENT returns to
// the top level.
func TestTransponderCode(t *testing.T) {
	u, clk := newTest(t, PFD, nil, ysbk)
	u.Key("SK8", false)
	wantKeys(t, u, "XPDR", "", "", "STBY", "ON", "ALT", "GND", "VFR", "CODE", "IDENT", "", "BACK", "ALERTS")
	u.Key("SK8", false)
	wantKeys(t, u, "CODE", "0", "1", "2", "3", "4", "5", "6", "7", "IDENT", "BKSP", "BACK", "ALERTS")
	for _, d := range "4527" {
		u.Key("SK"+string(rune(d+1)), false)
	}
	u.Key("SK10", false) // BKSP
	u.Key("SK2", false)  // 1
	if u.xcode != "4521" {
		t.Fatalf("code entered %q, want 4521", u.xcode)
	}
	clk.t = clk.t.Add(4 * time.Second)
	u.tick(nil)
	if u.xshown != "" {
		t.Fatal("code sent before five seconds")
	}
	clk.t = clk.t.Add(2 * time.Second)
	u.tick(nil)
	if u.xshown != "4521" || u.path() != "XPDR" {
		t.Fatalf("after 6 s: code sent %q, level %q; want 4521, XPDR", u.xshown, u.path())
	}
	u.Key("SK5", false) // ALT
	u.Key("SK9", false) // IDENT
	if u.path() != "" || u.identAt.IsZero() {
		t.Fatalf("IDENT: level %q, ident %v; want the top level and IDNT", u.path(), u.identAt)
	}
}

// Direct-To (PG 5.5): DCT, spell the identifier, ENT moves to ACTIVATE?,
// ENT activates.
func TestDirectTo(t *testing.T) {
	u, _ := newTest(t, PFD, nil, ysbk)
	u.Key("DCT", false)
	if !u.win.is(winDirect) {
		t.Fatal("Direct-To window not open")
	}
	spell(u, "YSCN")
	u.Key("ENT", false)
	if u.win == nil || u.win.wpt == nil || u.win.wpt.Ident != "YSCN" || u.win.row != 2 {
		t.Fatalf("after ENT: %+v, want YSCN with ACTIVATE? highlighted", u.win)
	}
	u.Key("ENT", false)
	if u.win != nil {
		t.Fatal("window still open after activating")
	}
	if d := u.Nav.DirectTarget(); d == nil || d.Ident != "YSCN" {
		t.Fatalf("direct-to %v, want YSCN", d)
	}
	// MENU in the window cancels the direct-to (PG 5.5)
	u.Key("DCT", false)
	u.Key("MENU", false)
	if u.menu == nil || u.menu.items[0].label != "Cancel Direct-To NAV" || u.menu.items[0].off {
		t.Fatalf("menu %+v, want Cancel Direct-To NAV", u.menu)
	}
	u.Key("ENT", false)
	if u.Nav.DirectTarget() != nil {
		t.Fatal("direct-to not cancelled")
	}
}

// Building and editing the active flight plan in the PFD's window (PG
// 5.6): waypoints go in above the cursor; CLR removes one after OK.
func TestFlightPlanWindow(t *testing.T) {
	u, _ := newTest(t, PFD, nil, ysbk)
	u.Key("FPL", false)
	for _, id := range []string{"YSBK", "WOL", "YSCN"} {
		spell(u, id)
		u.Key("ENT", false)
	}
	fp := u.Nav.Plan()
	if fp == nil || len(fp.Waypoints) != 3 || fp.Waypoints[1].Ident != "WOL" {
		t.Fatalf("plan %v, want YSBK WOL YSCN", fp)
	}
	if !u.Solution().Active {
		t.Fatal("the new plan is not active")
	}
	// up to WOL, then CLR, OK
	u.Knob("FMS_OUTER", -2)
	u.Key("CLR", false)
	if u.menu == nil || !strings.Contains(u.menu.lines[0], "WOL") {
		t.Fatalf("confirmation %+v, want Remove WOL?", u.menu)
	}
	u.Key("ENT", false)
	if fp := u.Nav.Plan(); len(fp.Waypoints) != 2 {
		t.Fatalf("plan has %d waypoints, want 2", len(fp.Waypoints))
	}
	// the menu: Delete Flight Plan, OK
	u.Key("MENU", false)
	var del int
	for i, it := range u.menu.items {
		if it.label == "Delete Flight Plan" {
			del = i
		}
	}
	u.menu.sel = del
	u.Key("ENT", false)
	u.Key("ENT", false)
	if fp := u.Nav.Plan(); fp != nil && len(fp.Waypoints) > 0 {
		t.Fatalf("plan not deleted: %v", fp.Waypoints)
	}
	u.Key("FPL", false)
	if u.win != nil {
		t.Fatal("FPL did not close the window")
	}
}

// kxmpEnv is the demo data with the fictional KXMP procedures.
func kxmpEnv(t *testing.T) *navbus.Env {
	t.Helper()
	f, err := os.Open("../../../gns/navdb/testdata/kxmp.cifp")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	db := navdb.Demo()
	pdb, err := navdb.LoadCIFP(f, db)
	if err != nil {
		t.Fatal(err)
	}
	db.Add(pdb.Airport("KXMP").Airport)
	return &navbus.Env{DB: db, CIFP: pdb}
}

// Loading and activating an approach with PROC (PG 5.8).
func TestProcedureLoad(t *testing.T) {
	near := geo.LatLon{Lat: 40.3, Lon: -100.1}
	u, _ := newTest(t, PFD, kxmpEnv(t), near)
	u.Key("DCT", false)
	spell(u, "KXMP")
	u.Key("ENT", false)
	u.Key("ENT", false)
	u.Key("PROC", false)
	if !u.win.is(winProc) || u.win.row != 3 {
		t.Fatalf("Procedures window %+v, want SELECT APPROACH highlighted", u.win)
	}
	u.Key("ENT", false)
	if !u.win.is(winProcLoad) || u.win.pl.apt == nil || u.win.pl.apt.Ident != "KXMP" || len(u.win.pl.procs) == 0 {
		t.Fatalf("loading page apt %v procs %d direct %v, want KXMP's approaches", u.win.pl.apt, len(u.win.pl.procs), u.Nav.DirectTarget())
	}
	for u.win != nil && u.win.pl.cur() != plAction {
		u.Key("ENT", false)
	}
	if u.win == nil {
		t.Fatal("loading page closed early")
	}
	u.Key("ENT", false) // LOAD?
	if !u.Nav.ApproachLoaded() || u.Nav.ApproachActive() {
		t.Fatal("approach not loaded, or active")
	}
	u.Key("PROC", false)
	if u.win.row != 1 {
		t.Fatalf("PROC opened on line %d, want ACTIVATE APPROACH", u.win.row)
	}
	u.Key("ENT", false)
	if !u.Nav.ApproachActive() {
		t.Fatal("approach not active")
	}
}

// MFD page selection with the FMS knobs (PG 1.7); FPL goes to the active
// flight plan and back; CLR held gives the navigation map.
func TestMFDPages(t *testing.T) {
	u, _ := newTest(t, MFD, nil, ysbk)
	if u.page() != pgNavMap {
		t.Fatalf("start page %d, want the navigation map", u.page())
	}
	wantKeys(t, u, "map", "ENGINE", "", "MAP", "", "", "", "", "DCLTR", "SHW CHRT", "", "", "CHKLIST")
	u.Key("SK3", false)
	wantKeys(t, u, "MAP", "TRAFFIC", "PROFILE", "TOPO", "TERRAIN", "AIRWAYS", "STRMSCP", "NEXRAD", "XM LTNG", "METAR", "LEGEND", "BACK")
	u.Key("SK11", false)
	u.Knob("FMS_OUTER", 1)
	u.Knob("FMS_INNER", 3)
	if u.page() != pgVOR {
		t.Fatalf("page %d, want WPT VOR", u.page())
	}
	u.Key("FPL", false)
	if u.page() != pgActiveFPL {
		t.Fatalf("FPL: page %d, want the active flight plan", u.page())
	}
	u.Key("FPL", false)
	if u.page() != pgVOR {
		t.Fatalf("FPL again: page %d, want WPT VOR back", u.page())
	}
	u.Key("CLR", true)
	if u.page() != pgNavMap {
		t.Fatalf("CLR held: page %d, want the navigation map", u.page())
	}
	// the airport page: FMS push, spell, ENT
	u.Knob("FMS_OUTER", 1)
	u.Knob("FMS_INNER", -10)
	u.Key("FMS_PUSH", false)
	spell(u, "YSCN")
	u.Key("ENT", false)
	if w := u.pageWpt(); w == nil || w.Ident != "YSCN" {
		t.Fatalf("airport page shows %v, want YSCN", w)
	}
	// Direct-To from a waypoint page defaults to its waypoint (PG 5.5)
	u.Key("DCT", false)
	if u.win.wpt == nil || u.win.wpt.Ident != "YSCN" {
		t.Fatalf("Direct-To default %v, want YSCN", u.win.wpt)
	}
}

// MENU with nothing to offer shows NO OPTIONS (PG 1.7).
func TestMenuNoOptions(t *testing.T) {
	u, _ := newTest(t, PFD, nil, ysbk)
	u.Key("MENU", false)
	if u.menu == nil || len(u.menu.items) != 0 {
		t.Fatalf("menu %+v, want an empty one", u.menu)
	}
	u.Key("CLR", false)
	if u.menu != nil {
		t.Fatal("CLR did not remove the menu")
	}
}

// Both displays draw at their native size, with every window and page,
// and with no bus. GTN_SCREENSHOTS saves them.
func TestDraw(t *testing.T) {
	dir := os.Getenv("GTN_SCREENSHOTS")
	save := func(name string, u *Unit) {
		img := u.Draw()
		if b := img.Bounds(); b.Dx() != W || b.Dy() != H {
			t.Fatalf("%s: %v, want %dx%d", name, b, W, H)
		}
		if dir == "" {
			return
		}
		f, err := os.Create(filepath.Join(dir, "g1000-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		png.Encode(f, img)
	}
	u, _ := newTest(t, PFD, nil, ysbk)
	save("pfd", u)
	for _, k := range []winKind{winDirect, winFPL, winProc, winNrst, winTmrRef, winAlerts} {
		u.openWindow(k)
		save("pfd-win"+string(rune('0'+k)), u)
	}
	u.win = nil
	u.set.inset = true
	save("pfd-inset", u)
	m, _ := newTest(t, MFD, nil, ysbk)
	for g := 0; g < nGroups; g++ {
		for p := range pageNames[g] {
			m.setPage(g, p)
			save("mfd-"+groupNames[g]+string(rune('0'+p)), m)
		}
	}
}
