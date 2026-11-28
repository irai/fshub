package navdb

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irai/fshub/gns/geo"
)

// testdata/xp/KXMP.dat is a hand-written file in X-Plane's CIFP format for
// the fictional airport KXMP (N40 W100): an RNAV 36 with LPV and LNAV/VNAV
// minima, an ILS 36 and a STAR. Its fixes come from the database, as
// X-Plane's earth_fix.dat gives them.
func xpKXMPDB() *DB {
	db := New()
	db.Add(&Waypoint{Ident: "KXMP", Kind: Airport, Pos: geo.LatLon{Lat: 40, Lon: -100}, MagVar: math.NaN()})
	for _, f := range []struct {
		id       string
		lat, lon float64
	}{{"WESTT", 39 + 49.0/60, -100.1305}, {"INTMD", 39 + 49.0/60, -100}, {"FAFIX", 39 + 54.0/60, -100},
		{"WESTX", 39 + 49.0/60, -100.7811}} {
		db.Add(&Waypoint{Ident: f.id, Kind: Intersection, Pos: geo.LatLon{Lat: f.lat, Lon: f.lon}, MagVar: math.NaN()})
	}
	// a fix of the same name far away must not be picked
	db.Add(&Waypoint{Ident: "FAFIX", Kind: Intersection, Pos: geo.LatLon{Lat: 10, Lon: 10}, MagVar: math.NaN()})
	return db
}

func TestParseXPlaneCIFP(t *testing.T) {
	db := xpKXMPDB()
	ap, err := XPlaneCIFPFetcher("testdata/xp", db)("kxmp")
	if err != nil || ap == nil {
		t.Fatalf("fetch: %v", err)
	}
	a := ap()
	if a == nil {
		t.Fatal("no procedures")
	}
	var names []string
	for _, p := range a.Approaches {
		names = append(names, p.Name)
	}
	if got := strings.Join(names, ","); got != "ILS 36,RNAV 36" {
		t.Fatalf("approaches %q", got)
	}
	// from the ILS final course (357 magnetic) against the true bearing
	// FAFIX to RW36 (360)
	if math.Abs(a.MagVar-3) > 0.01 {
		t.Errorf("magnetic variation %v, want 3", a.MagVar)
	}
	if p, ok := a.Runways["RW36"]; !ok || math.Abs(p.Lat-(39+59.0/60)) > 1e-6 {
		t.Errorf("RW36 threshold %v %v", p, ok)
	}
	ils, rnav := a.Approaches[0], a.Approaches[1]
	if !rnav.GPS() || !rnav.SBAS || !rnav.LNAVVNAV || rnav.LP || ils.GPS() || ils.SBAS || ils.LocIdent != "IXMP" {
		t.Errorf("rnav gps %v sbas %v lnav/vnav %v lp %v; ils gps %v sbas %v loc %q",
			rnav.GPS(), rnav.SBAS, rnav.LNAVVNAV, rnav.LP, ils.GPS(), ils.SBAS, ils.LocIdent)
	}
	legs := rnav.Legs("WESTT", "")
	var seq []string
	for _, l := range legs {
		seq = append(seq, l.Type+":"+l.FixIdent)
	}
	if got := strings.Join(seq, " "); got != "IF:WESTT TF:INTMD TF:FAFIX TF:RW36 CA:" {
		t.Fatalf("legs %q", got)
	}
	faf, mapt, ca := legs[2], legs[3], legs[4]
	if !faf.FAF() || faf.AltDesc != '@' || faf.Alt1 != 3500 || faf.VertAngle != -3 || faf.Fix.Pos.Lat > 39.95 {
		t.Errorf("FAF %+v at %v", faf, faf.Fix.Pos)
	}
	if !mapt.MAP() || !mapt.Flyover() || mapt.Fix.SubType != "runway" || mapt.Alt1 != 2050 {
		t.Errorf("MAP %+v", mapt)
	}
	if !ca.MissedStart() || !ca.HasCourse || ca.Course != 357 || ca.Alt1 != 3000 {
		t.Errorf("CA %+v", ca)
	}
	if len(a.Arrivals) != 1 || a.Arrivals[0].Name != "WEST1" {
		t.Errorf("STARs %v", a.Arrivals)
	}
}

func TestXPlaneCIFPMissing(t *testing.T) {
	build, err := XPlaneCIFPFetcher("testdata/xp", New())("NONE")
	if err != nil || build != nil {
		t.Fatalf("missing airport: %v %v", build != nil, err)
	}
	if build, _ := XPlaneCIFPFetcher("testdata/xp", New())("../xp/KXMP"); build != nil {
		t.Fatal("a path was accepted as an airport ident")
	}
}

func TestXPlaneCIFPDirFromInstallList(t *testing.T) {
	root := t.TempDir()
	cifp := filepath.Join(root, "Resources", "default data", "CIFP")
	if err := os.MkdirAll(cifp, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := t.TempDir()
	os.WriteFile(filepath.Join(settings, "x-plane_install_12.txt"), []byte(root+"\n"), 0o644)
	roots := xplaneRoots([]string{settings})
	if len(roots) != 1 || roots[0] != root {
		t.Fatalf("roots %v", roots)
	}
}
