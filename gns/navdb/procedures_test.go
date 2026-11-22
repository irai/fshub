package navdb

import (
	"math"
	"os"
	"strings"
	"testing"

	"github.com/irai/fshub/gns/geo"
)

// testdata/kxmp.cifp is a hand-written ARINC 424 excerpt in FAA CIFP layout
// for a fictional airport, KXMP (N40 W100): an RNAV 36 with LPV, a VOR 36, a
// VOR/DME 18 with a DME arc and a procedure turn, a SID and a STAR.
func loadKXMP(t *testing.T) *AirportProcs {
	t.Helper()
	f, err := os.Open("testdata/kxmp.cifp")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	pdb, err := LoadCIFP(f, nil)
	if err != nil {
		t.Fatal(err)
	}
	ap := pdb.Airport("kxmp")
	if ap == nil {
		t.Fatal("KXMP not loaded")
	}
	return ap
}

func TestLoadCIFP(t *testing.T) {
	ap := loadKXMP(t)
	if ap.Airport.Kind != Airport || math.Abs(ap.MagVar-3) > 1e-9 {
		t.Errorf("airport %+v magvar %v", ap.Airport, ap.MagVar)
	}
	var names []string
	for _, p := range ap.Approaches {
		names = append(names, p.Name)
	}
	if got := strings.Join(names, ","); got != "RNAV 36,VOR 36,VOR/DME 18" {
		t.Errorf("approaches %q", got)
	}
	if len(ap.Departures) != 1 || ap.Departures[0].Name != "XMP1" || len(ap.Arrivals) != 1 || ap.Arrivals[0].Name != "WEST1" {
		t.Errorf("SIDs %v STARs %v", ap.Departures, ap.Arrivals)
	}
	if p, ok := ap.Runways["RW36"]; !ok || math.Abs(p.Lat-(39+59.0/60)) > 1e-6 {
		t.Errorf("RW36 threshold %v %v", p, ok)
	}

	rnav := ap.Approaches[0]
	if !rnav.GPS() || !rnav.SBAS || ap.Approaches[1].GPS() {
		t.Errorf("GPS designation / SBAS wrong: rnav gps=%v sbas=%v, vor gps=%v", rnav.GPS(), rnav.SBAS, ap.Approaches[1].GPS())
	}
	if got := strings.Join(rnav.TransitionNames(), ","); got != "VECTORS,EASTT,INTMD,WESTT" {
		t.Errorf("transitions %q", got)
	}
	legs := rnav.Legs("WESTT", "")
	var seq []string
	for _, l := range legs {
		seq = append(seq, l.Type+":"+l.FixIdent)
	}
	// the final's IF at INTMD joins the transition's TF to INTMD
	if got := strings.Join(seq, " "); got != "IF:WESTT TF:INTMD TF:FAFIX TF:RW36 CA: DF:MISSD HM:MISSD" {
		t.Errorf("legs %q", got)
	}
	if !legs[2].FAF() || !legs[3].MAP() || !legs[4].MissedStart() || MissedIndex(legs) != 4 {
		t.Errorf("FAF/MAP/missed flags wrong")
	}
	if legs[3].VertAngle != -3 || !legs[3].Flyover() {
		t.Errorf("RW36 vertical angle %v flyover %v", legs[3].VertAngle, legs[3].Flyover())
	}
	ca := legs[4]
	if !ca.HasCourse || ca.Course != 357 || ca.Alt1 != 3000 || ca.AltDesc != '+' {
		t.Errorf("CA leg %+v", ca)
	}
	if got := ca.CourseTrueDeg(rnav.MagVar); math.Abs(got-0) > 1e-9 && math.Abs(got-360) > 1e-9 {
		t.Errorf("CA true course %v, want 360", got)
	}
	hm := legs[6]
	if hm.Turn != 'R' || hm.HoldMin != 1 || hm.Course != 87 {
		t.Errorf("HM leg %+v", hm)
	}
	if v := rnav.Legs(VectorsOption, ""); v[0].Type != "IF" || v[0].FixIdent != "INTMD" {
		t.Errorf("vectors legs start %v", v[0])
	}

	vordme := ap.Approaches[2]
	arc := vordme.Legs("ARCIA", "")[1]
	if arc.Type != "AF" || arc.Turn != 'L' || arc.Rho != 10 || arc.Theta != 357 || arc.Navaid == nil || arc.Navaid.Ident != "XMP" {
		t.Errorf("AF leg %+v", arc)
	}
	if d := geo.Distance(arc.Navaid.Pos, arc.Fix.Pos); math.Abs(d-10) > 0.05 {
		t.Errorf("arc fix %.2f NM from XMP", d)
	}
	pi := vordme.Legs("DMARC", "")[1]
	if pi.Type != "PI" || pi.Turn != 'R' || pi.Course != 312 || pi.DistNM != 10 {
		t.Errorf("PI leg %+v", pi)
	}

	sid := ap.Departures[0]
	if got := strings.Join(sid.RunwayNames(), ","); got != "RW36" {
		t.Errorf("SID runways %q", got)
	}
	seq = nil
	for _, l := range sid.Legs("EASTX", "RW36") {
		seq = append(seq, l.Type+":"+l.FixIdent)
	}
	if got := strings.Join(seq, " "); got != "CA: DF:NORTH TF:EASTX" {
		t.Errorf("SID legs %q", got)
	}
	if _, ok := sid.RunwayThreshold("RW36"); !ok {
		t.Error("SID runway threshold not found")
	}
	seq = nil
	for _, l := range ap.Arrivals[0].Legs("WESTX", "") {
		seq = append(seq, l.Type+":"+l.FixIdent)
	}
	if got := strings.Join(seq, " "); got != "IF:WESTX TF:WESTT TF:INTMD" {
		t.Errorf("STAR legs %q", got)
	}
}

func TestLoadCIFPMatchesDB(t *testing.T) {
	db := New()
	vor := &Waypoint{Ident: "XMP", Kind: VOR, Name: "TEST", Pos: geo.LatLon{Lat: 40, Lon: -100}, MagVar: 3}
	db.Add(vor)
	f, err := os.Open("testdata/kxmp.cifp")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	pdb, err := LoadCIFP(f, db)
	if err != nil {
		t.Fatal(err)
	}
	arc := pdb.Airport("KXMP").Approaches[2].Legs("ARCIA", "")[1]
	if arc.Navaid != vor {
		t.Errorf("recommended navaid not matched to the database VOR")
	}
}

func TestApproachName(t *testing.T) {
	for in, want := range map[string]string{
		"R04": "RNAV 04", "I22L": "ILS 22L", "R16-Y": "RNAV 16 Y", "V-A": "VOR-A",
		"D22": "VOR/DME 22", "N10": "NDB 10", "L28R": "LOC 28R", "H34Z": "RNAV 34 Z",
	} {
		if got := approachName(in); got != want {
			t.Errorf("approachName(%q) = %q, want %q", in, got, want)
		}
	}
	if _, ok := parseLatLon("N36263750", "W079094200"); !ok {
		t.Error("lat/lon parse failed")
	}
	if p, _ := parseLatLon("S33563900", "E151103300"); math.Abs(p.Lat+33.9442) > 1e-3 || math.Abs(p.Lon-151.1758) > 1e-3 {
		t.Errorf("parse S/E = %v", p)
	}
	if v := parseMagVar("W0090"); v != -9 {
		t.Errorf("magvar %v", v)
	}
}
