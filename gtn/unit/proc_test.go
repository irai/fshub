package unit

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// procUnit has the FAA CIFP excerpt for KXMP (gns/navdb/testdata: SID
// XMP1, STAR WEST1, approaches RNAV 36, VOR 36 and VOR/DME 18) and flies
// direct to KXMP from 20 NM south-west.
func procUnit(t *testing.T) *Unit {
	t.Helper()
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
	u := New(db)
	u.Procs = pdb
	u.Update(nav.State{Valid: true, Pos: geo.LatLon{Lat: 39.6, Lon: -100.4}, GSKt: 120, TrackTrue: 45, MagVar: 3, Time: time.Unix(0, 0).UTC()})
	u.Nav.DirectTo(ap.Airport)
	u.Update(u.state)
	return u
}

// tapList touches the list item whose text (or procedure name) contains s.
func tapList(t *testing.T, u *Unit, s string) {
	t.Helper()
	l, ok := u.top().(*listPage)
	if !ok {
		t.Fatalf("not a list: %q", u.Page())
	}
	for i, it := range l.items {
		name := it.text
		if it.proc != nil {
			name = it.proc.Name
		}
		if strings.Contains(name, s) {
			for i >= l.top+listRows {
				l.top++
			}
			for i < l.top {
				l.top--
			}
			u.Touch(centre(listRow.Add(imagePt(0, (i-l.top)*listPitch))))
			return
		}
	}
	t.Fatalf("no %q in %s", s, l.heading)
}

func TestProcLoadAndActivateApproach(t *testing.T) {
	u := procUnit(t)
	tapTile(u, 1, 2)
	if u.Page() != "Procedures" {
		t.Fatalf("PROC tile opened %q", u.Page())
	}
	shot(t, u, "50-proc")
	u.Touch(centre(procActKeys[0]))
	if u.Page() != "Procedures" {
		t.Fatal("Activate Approach should be unavailable with no approach loaded")
	}

	u.Touch(centre(procKindKeys[navdb.Approach]))
	if u.Page() != "PROC - Approach" {
		t.Fatalf("Approach key opened %q", u.Page())
	}
	sel := u.top().(*procSelPage)
	if sel.apt == nil || sel.apt.Ident != "KXMP" {
		t.Fatalf("approach airport %v, want the direct-to airport KXMP", sel.apt)
	}
	shot(t, u, "51-proc-appr")
	u.Touch(centre(procApprFields[1]))
	shot(t, u, "52-appr-list")
	tapList(t, u, "RNAV")
	if sel.proc == nil || !strings.HasPrefix(sel.proc.Name, "RNAV") {
		t.Fatalf("approach not selected: %v", sel.proc)
	}
	if sel.trans != navdb.VectorsOption {
		t.Fatalf("default transition %q, want Vectors (trainer)", sel.trans)
	}
	// choose a feeder transition instead of vectors
	u.Touch(centre(procApprFields[2]))
	shot(t, u, "53-trans-list")
	l := u.top().(*listPage)
	if len(l.items) < 2 || l.sel != 0 {
		t.Fatalf("transition list %d items, highlighted %d", len(l.items), l.sel)
	}
	u.Touch(centre(listRow.Add(imagePt(0, listPitch))))
	if sel.trans == navdb.VectorsOption || sel.trans == "" {
		t.Fatalf("transition still %q", sel.trans)
	}
	shot(t, u, "54-proc-appr-ready")
	u.Touch(centre(procApprBottom[0]))
	if u.Page() != "Preview" {
		t.Fatalf("Preview opened %q", u.Page())
	}
	shot(t, u, "55-preview")
	u.Touch(centre(slotBack))

	u.Touch(centre(procApprBottom[1])) // Load Approach
	if u.Page() != "Active Flight Plan" {
		t.Fatalf("Load Approach shows %q, want the flight plan (trainer)", u.Page())
	}
	if !u.Nav.ApproachLoaded() {
		t.Fatal("approach not loaded")
	}
	if u.Nav.ApproachActive() {
		t.Fatal("Load must not activate the approach")
	}
	// the flight plan shows an Approach header row
	hdr := false
	for _, it := range newFPLPage().items(u) {
		if it.wpt < 0 && !it.add && it.header == navdb.Approach {
			hdr = true
		}
	}
	if !hdr {
		t.Fatal("no approach header row in the flight plan")
	}
	shot(t, u, "56-fpl-approach")

	// Procedures page: the loaded approach, Activate Approach now available
	u.Press(KeyHome)
	tapTile(u, 1, 2)
	shot(t, u, "57-proc-loaded")
	u.Touch(centre(procActKeys[0]))
	if u.Page() != "Map" {
		t.Fatalf("Activate Approach shows %q", u.Page())
	}
	if !u.Nav.ApproachActive() {
		t.Fatal("approach not active")
	}
}

func TestProcLoadAndActivateVectors(t *testing.T) {
	u := procUnit(t)
	tapTile(u, 1, 2)
	u.Touch(centre(procKindKeys[navdb.Approach]))
	u.Touch(centre(procApprFields[1]))
	tapList(t, u, "RNAV")
	u.Touch(centre(procApprBottom[2])) // Load APPR & Activate with Vectors
	if !u.Nav.VTF() {
		t.Fatal("Load APPR & Activate with Vectors should activate vectors-to-final")
	}
}

func TestProcDeparture(t *testing.T) {
	u := procUnit(t)
	// parked at KXMP with no plan: departures are for the nearest airport
	u.Nav.CancelDirect()
	u.Update(nav.State{Valid: true, Pos: u.DB.Find("KXMP", geo.LatLon{})[0].Pos, MagVar: 3, Time: time.Unix(0, 0).UTC()})
	tapTile(u, 1, 2)
	u.Touch(centre(procKindKeys[navdb.Departure]))
	sel := u.top().(*procSelPage)
	// the only SID, its only runway and transition are chosen (trainer: BK9)
	if sel.proc == nil || sel.proc.Ident != "XMP1" || sel.rwy == "" || sel.trans == "" {
		t.Fatalf("departure %v rwy %q trans %q", sel.proc, sel.rwy, sel.trans)
	}
	shot(t, u, "60-proc-dep")
	u.Touch(centre(procDepBottom[1]))
	fp := u.Nav.Plan()
	if fp.Procedure(navdb.Departure) == nil || fp.Waypoints[0].Ident != "KXMP" {
		t.Fatalf("departure not loaded after KXMP: %v", planIdents(u))
	}
	shot(t, u, "61-fpl-dep")
}

func TestProcArrival(t *testing.T) {
	u := procUnit(t) // direct to KXMP
	tapTile(u, 1, 2)
	u.Touch(centre(procKindKeys[navdb.Arrival]))
	sel := u.top().(*procSelPage)
	if sel.proc == nil || sel.proc.Ident != "WEST1" {
		t.Fatalf("arrival %v", sel.proc)
	}
	shot(t, u, "62-proc-arr")
	u.Touch(centre(procDepBottom[1]))
	fp := u.Nav.Plan()
	if fp.Procedure(navdb.Arrival) == nil {
		t.Fatal("arrival not loaded")
	}
	if last := fp.Waypoints[len(fp.Waypoints)-1]; last.Ident != "KXMP" {
		t.Fatalf("arrival should come before the destination: %v", planIdents(u))
	}
	shot(t, u, "63-fpl-arr")
}
