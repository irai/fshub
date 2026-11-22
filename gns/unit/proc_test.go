package unit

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
)

// procUnit is a unit near the fictional KXMP with the hand-written CIFP
// excerpt loaded (gns/navdb/testdata/kxmp.cifp), navigating direct to KXMP.
func procUnit(t *testing.T) *Unit {
	t.Helper()
	f, err := os.Open("../navdb/testdata/kxmp.cifp")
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
	u := New(db)
	u.Procs = pdb
	u.Update(nav.State{Valid: true, Pos: geo.LatLon{Lat: 39.6, Lon: -100.4}, GSKt: 120, TrackTrue: 45, MagVar: 3, Time: time.Unix(0, 0).UTC()})
	u.Nav.DirectTo(ap.Airport)
	u.Update(u.state)
	return u
}

func (u *Unit) planIdents() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	var s []string
	if fp := u.Nav.Plan(); fp != nil {
		for _, w := range fp.Waypoints {
			s = append(s, w.Ident)
		}
	}
	return strings.Join(s, " ")
}

func TestProcPage(t *testing.T) {
	u := procUnit(t)
	dir := os.Getenv("GNS_SCREENSHOTS")
	save := func(name string) {
		img := u.Draw()
		if dir == "" {
			return
		}
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		png.Encode(f, img)
	}

	u.Press(KeyPROC)
	if _, title := u.Page(); title != "PROC" {
		t.Fatalf("PROC key shows %q", title)
	}
	save("proc_main")
	// Select Approach? is highlighted (no approach loaded yet): ENT opens the
	// approach window for the direct-to airport.
	u.Press(KeyENT)
	pp := u.overlay.(*procPage)
	if pp.stage != stProc || len(pp.procs) != 3 || pp.procs[0].Name != "RNAV 36" {
		t.Fatalf("approach window: stage %d procs %d", pp.stage, len(pp.procs))
	}
	save("proc_approaches")
	u.Press(KeyENT) // RNAV 36
	if strings.Join(pp.trans, ",") != "VECTORS,EASTT,INTMD,WESTT" {
		t.Fatalf("transitions %v", pp.trans)
	}
	u.Turn(RightOuter, 3) // WESTT
	save("proc_transitions")
	u.Press(KeyENT)
	if pp.stage != stLoad {
		t.Fatalf("stage %d, want Load?/Activate?", pp.stage)
	}
	save("proc_load")
	u.Press(KeyENT) // Load?
	// trainer: the FPL page appears after Load?
	if _, ok := u.overlay.(*fplGroup); !ok {
		t.Errorf("after Load? overlay %T, want the FPL page", u.overlay)
	}
	if got := u.planIdents(); got != "KXMP WESTT INTMD FAFIX RW36 3000ft MISSD MISSD" {
		t.Fatalf("plan after Load %q", got)
	}
	if s := u.Solution(); s.ToIdent != "KXMP" {
		t.Errorf("Load? changed navigation: to %s", s.ToIdent)
	}

	// PROC again: "Activate Approach?" is offered first; it goes direct to the IAF.
	u.Press(KeyPROC)
	pp = u.overlay.(*procPage)
	if pp.sel != optActivate {
		t.Fatalf("highlighted option %d, want Activate Approach?", pp.sel)
	}
	save("proc_loaded")
	u.Press(KeyENT)
	if s := u.Solution(); s.ToIdent != "WESTT" || !s.DirectTo {
		t.Fatalf("after Activate Approach: to %s direct %v", s.ToIdent, s.DirectTo)
	}
	// Re-activating before the MAP asks to restart.
	u.Press(KeyPROC)
	u.Press(KeyENT)
	if u.menu == nil || u.menu.title != "Restart Approach?" {
		t.Fatalf("no restart confirmation")
	}
	u.Press(KeyCLR)
	u.Press(KeyCLR) // close the PROC page

	// Vectors-to-final from the PROC page.
	u.Press(KeyPROC)
	u.Turn(RightOuter, -5)
	u.Press(KeyENT)
	if s := u.Solution(); s.FromIdent != "VTF" || s.ToIdent != "FAFIX" || s.Mode != nav.ModeLPV {
		t.Fatalf("VTF: %s>%s %s", s.FromIdent, s.ToIdent, s.Mode)
	}

	// A non-GPS approach asks to confirm the monitoring-only reminder, and
	// replaces the loaded approach.
	u.Press(KeyPROC)      // opens on Activate Approach?
	u.Turn(RightOuter, 1) // Select Approach?
	u.Press(KeyENT)
	u.Turn(RightInner, 1) // VOR 36
	u.Press(KeyENT)       // transitions: VECTORS only
	u.Press(KeyENT)
	u.Press(KeyENT) // Load?
	if u.menu == nil || !strings.Contains(u.menu.title, "monitoring") {
		t.Fatalf("no GPS monitoring reminder for VOR 36")
	}
	u.Press(KeyENT) // Yes?
	if got := u.planIdents(); got != "KXMP INTMD FAFIX RW36 MISSD" {
		t.Fatalf("plan after VOR 36 %q", got)
	}

	// Arrival and departure from the PROC page; SIDs/STARs at KXMP.
	u.Press(KeyPROC)
	u.Turn(RightOuter, 2) // Select Arrival?
	u.Press(KeyENT)
	u.Press(KeyENT) // WEST1
	u.Press(KeyENT) // WESTX
	pp = u.overlay.(*procPage)
	if pp.stage != stLoad {
		t.Fatalf("arrival: stage %d", pp.stage)
	}
	u.Press(KeyENT)
	if got := u.planIdents(); got != "WESTX WESTT INTMD KXMP INTMD FAFIX RW36 MISSD" {
		t.Fatalf("plan after arrival %q", got)
	}
	save("proc_fpl")

	// Departures with no plan departure airport use the nearest airport;
	// the runway window follows the transition.
	u.Press(KeyPROC)
	u.Turn(RightOuter, 4) // Select Departure?
	u.Press(KeyENT)
	pp = u.overlay.(*procPage)
	if pp.apt == nil || pp.apt.Ident != "KXMP" || len(pp.procs) != 1 {
		t.Fatalf("departure airport %v procs %d", pp.apt, len(pp.procs))
	}
	u.Press(KeyENT) // XMP1
	u.Press(KeyENT) // EASTX
	if pp.stage != stRunway || pp.rwys[0] != "RW36" {
		t.Fatalf("runway window: stage %d %v", pp.stage, pp.rwys)
	}
	save("proc_runways")
	u.Press(KeyCLR)
	if pp.stage != stMain {
		t.Errorf("CLR did not return to the options")
	}
	u.Press(KeyPROC)
	if u.overlay != nil {
		t.Errorf("PROC did not close the page")
	}

	// FPL menu: Remove Approach?
	u.Press(KeyFPL)
	u.Press(KeyMENU)
	var labels []string
	for _, it := range u.menu.items {
		labels = append(labels, it.label)
	}
	all := strings.Join(labels, ",")
	if !strings.Contains(all, "Select Approach?") || !strings.Contains(all, "Remove Approach?") || !strings.Contains(all, "Remove Arrival?") {
		t.Fatalf("FPL menu %q", all)
	}
}

func TestProcPageNoData(t *testing.T) {
	u := newTestUnit(t)
	u.Press(KeyPROC)
	u.Press(KeyENT) // Select Approach? with no procedure data
	pp := u.overlay.(*procPage)
	if pp.stage != stProc || len(pp.procs) != 0 {
		t.Fatalf("stage %d procs %d", pp.stage, len(pp.procs))
	}
	u.Draw() // shows "NONE"
	u.Press(KeyENT)
	if pp.stage != stMain {
		t.Errorf("ENT on NONE should return to the options")
	}
}
