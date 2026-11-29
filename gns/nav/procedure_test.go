package nav

import (
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// kxmp loads the hand-written CIFP excerpt (fictional airport KXMP, N40
// W100, variation 3°E; see gns/navdb/testdata/kxmp.cifp).
func kxmp(t *testing.T) *navdb.AirportProcs {
	t.Helper()
	f, err := os.Open("../navdb/testdata/kxmp.cifp")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	pdb, err := navdb.LoadCIFP(f, nil)
	if err != nil {
		t.Fatal(err)
	}
	return pdb.Airport("KXMP")
}

// Altitude-terminated legs end where a 200 ft/NM climb from the previous
// altitude reaches the target, not at a fixed distance.
func TestAltitudeLegLength(t *testing.T) {
	apt := &navdb.Waypoint{Ident: "KALT", Kind: navdb.Airport, Pos: geo.LatLon{Lat: 40, Lon: -100}, ElevFt: 500, MagVar: 0}
	fix := func(id string, lat float64) *navdb.Waypoint {
		return &navdb.Waypoint{Ident: id, Kind: navdb.Intersection, Pos: geo.LatLon{Lat: lat, Lon: -100}, MagVar: math.NaN()}
	}
	ca := func(alt float64, desc string) navdb.Leg {
		return navdb.Leg{Type: "CA", Course: 360, HasCourse: true, AltDesc: '+', Alt1: alt, Desc: desc}
	}
	legDist := func(wps []*navdb.Waypoint, ident string) float64 {
		prev := apt.Pos // a SID starts at the runway
		for _, w := range wps {
			if w.Ident == ident {
				return geo.Distance(prev, w.Pos)
			}
			prev = w.Pos
		}
		t.Fatalf("no %s in %d waypoints", ident, len(wps))
		return 0
	}
	near := func(name string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 0.01 {
			t.Errorf("%s: %.2f NM, want %.2f", name, got, want)
		}
	}

	// SID: from the runway (500 ft) to 1500 ft = 5 NM, then 1500 -> 1600 is
	// already nearly there: the 0.5 NM minimum
	sid := &navdb.Procedure{Kind: navdb.Departure, Airport: apt, Ident: "ALT1", Name: "ALT1",
		Common: []navdb.Leg{ca(1500, "    "), ca(1600, "    ")}}
	wps, _ := BuildProcedure(ProcRef{Proc: sid}, apt.Pos, true)
	near("SID 1500ft", legDist(wps, "1500ft"), 5)
	near("SID 1600ft", legDist(wps, "1600ft"), 0.5)

	// missed approach from a MAP crossed at 520 ft: 2000 ft is 7.4 NM on
	appr := func(mapAlt float64) *navdb.Procedure {
		mapLeg := navdb.Leg{Type: "TF", Fix: fix("RW36", 39.98), FixIdent: "RW36", Desc: "   M"}
		if mapAlt > 0 {
			mapLeg.AltDesc, mapLeg.Alt1 = ' ', mapAlt
		}
		return &navdb.Procedure{Kind: navdb.Approach, Airport: apt, Ident: "R36", Name: "RNAV 36", RouteType: 'R',
			Common: []navdb.Leg{
				{Type: "IF", Fix: fix("FAFIX", 39.9), FixIdent: "FAFIX", Desc: "   F", AltDesc: '+', Alt1: 2200},
				mapLeg,
				ca(2000, "  M "),
			}}
	}
	wps, _ = BuildProcedure(ProcRef{Proc: appr(520)}, geo.LatLon{}, false)
	near("missed from MAP altitude", legDist(wps, "2000ft"), 7.4)
	// MAP without an altitude: climb from the airport elevation, not the FAF's 2200 ft
	wps, _ = BuildProcedure(ProcRef{Proc: appr(0)}, geo.LatLon{}, false)
	near("missed from airport elevation", legDist(wps, "2000ft"), 7.5)
}

func findProc(t *testing.T, list []*navdb.Procedure, name string) *navdb.Procedure {
	t.Helper()
	for _, p := range list {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("procedure %s not found", name)
	return nil
}

// sim is a coupled autopilot flying the engine's steering at a fixed ground
// speed, turning at most 3°/s (standard rate).
type sim struct {
	t   *testing.T
	e   *Engine
	s   State
	sol Solution
	log bool
}

func newSim(t *testing.T, e *Engine, pos geo.LatLon, track, gs float64) *sim {
	return &sim{t: t, e: e, s: State{Valid: true, Pos: pos, GSKt: gs, TrackTrue: track, MagVar: 3, Time: time.Unix(0, 0).UTC()},
		log: os.Getenv("GNS_FLIGHTLOG") != ""}
}

func (m *sim) step() Solution {
	m.sol = m.e.Update(m.s)
	sol := m.sol
	if m.log {
		m.t.Logf("t=%4.0fs %-6s>%-7s dis=%5.2f dtk=%03.0f trk=%03.0f xtk=%+.3f fsd=%.3f %-6s %-4s %-4s %q",
			m.s.Time.Sub(time.Unix(0, 0)).Seconds(), sol.FromIdent, sol.ToIdent, sol.DISNM, sol.DTKMag, sol.TRKMag,
			sol.XTKNM, sol.CDIScaleNM, sol.Mode, sol.ToFrom, sol.OBSAnnun, sol.Alert)
	}
	corr := math.Max(-30, math.Min(30, -sol.SteerXTKNM*60))
	want := geo.Norm360(sol.SteerMag + m.s.MagVar + corr)
	d := math.Max(-3, math.Min(3, geo.Norm180(want-m.s.TrackTrue)))
	m.s.TrackTrue = geo.Norm360(m.s.TrackTrue + d)
	m.s.Pos = geo.Destination(m.s.Pos, m.s.TrackTrue, m.s.GSKt/3600)
	m.s.Time = m.s.Time.Add(time.Second)
	return sol
}

// TestFlyRNAVApproach flies the RNAV 36 (LPV) at KXMP from the WESTT
// transition through the missed approach, checking the behaviour described
// in pilot guide section 5: TERM then approach mode at the FAF with CDI
// tightening over the last 2 NM, "Arriving at waypoint" and SUSP at the MAP,
// OBS to start the missed approach (MAPR), SUSP again on the CA leg, the
// holding entry advisory and the manual hold at the MAHP.
func TestFlyRNAVApproach(t *testing.T) {
	ap := kxmp(t)
	rnav := findProc(t, ap.Approaches, "RNAV 36")
	e := New()
	e.DirectTo(ap.Airport)
	if err := e.LoadProcedure(ProcRef{Proc: rnav, Trans: "WESTT"}); err != nil {
		t.Fatal(err)
	}
	var idents []string
	for _, w := range e.Plan().Waypoints {
		idents = append(idents, w.Ident)
	}
	if got := strings.Join(idents, " "); got != "KXMP WESTT INTMD FAFIX RW36 3000ft MISSD MISSD" {
		t.Fatalf("plan %q", got)
	}
	// Loaded, not active: still direct to the airport.
	m := newSim(t, e, geo.LatLon{Lat: 39.55, Lon: -100.45}, 45, 120)
	if sol := m.step(); sol.ToIdent != "KXMP" || e.ApproachActive() {
		t.Fatalf("after Load: to %s, approach active %v", sol.ToIdent, e.ApproachActive())
	}
	if !e.ActivateApproach() {
		t.Fatal("ActivateApproach failed")
	}

	type event struct{ to, what string }
	var (
		seen        []string
		lastTo      string
		aprAt       = -1.0 // distance to FAF when approach mode started
		fsdAt1NM    float64
		fsdAtFAF    float64
		arriving    bool
		maxFinalXTK float64
		suspAtMAP   bool
	)
	for i := 0; i < 3600; i++ {
		sol := m.step()
		if sol.ToIdent != lastTo {
			seen = append(seen, sol.ToIdent)
			lastTo = sol.ToIdent
		}
		switch sol.ToIdent {
		case "WESTT":
			// 34 NM out at activation: ENR until within 31 NM of KXMP
			if want := ModeENR; geo.Distance(m.s.Pos, ap.Airport.Pos) < 30.9 {
				want = ModeTERM
				if sol.Mode != want {
					t.Fatalf("mode %s within 31 NM, want TERM", sol.Mode)
				}
			}
		case "INTMD":
			if sol.Mode != ModeTERM {
				t.Fatalf("mode %s before the FAF, want TERM", sol.Mode)
			}
		case "FAFIX":
			if sol.Mode == ModeLPV && aprAt < 0 {
				aprAt = sol.DISNM
			}
			if sol.Mode != ModeLPV && sol.Mode != ModeTERM {
				t.Fatalf("mode %s to the FAF", sol.Mode)
			}
			if sol.DISNM > 2.2 && sol.Mode == ModeLPV && math.Abs(sol.CDIScaleNM-1) > 1e-9 {
				t.Errorf("FSD %.3f at %.2f NM from FAF, want 1.0", sol.CDIScaleNM, sol.DISNM)
			}
			if math.Abs(sol.DISNM-1) < 0.02 {
				fsdAt1NM = sol.CDIScaleNM
			}
			fsdAtFAF = sol.CDIScaleNM
		case "RW36":
			if sol.Mode != ModeLPV {
				t.Fatalf("mode %s on final, want LPV", sol.Mode)
			}
			if sol.ToFrom == "TO" {
				maxFinalXTK = math.Max(maxFinalXTK, math.Abs(sol.XTKNM))
			}
			if sol.Alert == "Arriving at waypoint" {
				arriving = true
			}
			if sol.ToFrom == "FROM" && sol.OBSAnnun == "SUSP" {
				suspAtMAP = true
			}
		}
		if suspAtMAP {
			break
		}
	}
	if got := strings.Join(seen, " "); got != "WESTT INTMD FAFIX RW36" {
		t.Fatalf("sequence %q", got)
	}
	if aprAt < 0 || aprAt < 2 {
		t.Errorf("approach mode started %.2f NM before the FAF; want before the 2 NM tightening", aprAt)
	}
	// 1 NM out: halfway between 1.0 and the FAF value. On an LPV that is the
	// 350 ft course width at the threshold plus 2° over the 5 NM final:
	// 0.232 NM.
	atFAF := minFSDNM + 5*math.Tan(2*math.Pi/180)
	if want := atFAF + (1-atFAF)/2; math.Abs(fsdAt1NM-want) > 0.03 {
		t.Errorf("FSD 1 NM before FAF = %.3f, want %.3f", fsdAt1NM, want)
	}
	if math.Abs(fsdAtFAF-atFAF) > 0.03 {
		t.Errorf("FSD at FAF = %.3f, want %.3f", fsdAtFAF, atFAF)
	}
	if !arriving {
		t.Error("no \"Arriving at waypoint\" before the MAP")
	}
	if maxFinalXTK > 0.05 {
		t.Errorf("max cross-track on final %.3f NM", maxFinalXTK)
	}
	if !suspAtMAP || !e.PastMAP() {
		t.Fatal("no SUSP at the MAP")
	}
	// Guidance continues on the extended final, FROM, no sequencing.
	for i := 0; i < 20; i++ {
		if sol := m.step(); sol.ToIdent != "RW36" || sol.ToFrom != "FROM" || sol.OBSAnnun != "SUSP" ||
			math.Abs(geo.Norm180(sol.DTKMag-357)) > 1 || sol.CDIScaleNM > minFSDNM+1e-9 {
			t.Fatalf("past MAP: to %s %s %s dtk %.0f fsd %.3f", sol.ToIdent, sol.ToFrom, sol.OBSAnnun, sol.DTKMag, sol.CDIScaleNM)
		}
	}

	// OBS starts the missed approach: CA leg to 3000 ft, which suspends again
	// (no baro altitude).
	e.PressOBS()
	sol := m.step()
	if sol.ToIdent != "3000ft" || sol.Mode != ModeMAPR || sol.CDIScaleNM != 0.3 || sol.OBSAnnun != "SUSP" {
		t.Fatalf("missed: to %s mode %s fsd %.2f annun %q", sol.ToIdent, sol.Mode, sol.CDIScaleNM, sol.OBSAnnun)
	}
	if math.Abs(geo.Norm180(sol.DTKMag-357)) > 0.5 || sol.ToFrom != "FROM" {
		t.Errorf("CA leg dtk %.0f %s", sol.DTKMag, sol.ToFrom)
	}
	for i := 0; i < 30; i++ {
		m.step()
	}
	if sol := m.step(); sol.ToIdent != "3000ft" {
		t.Fatalf("CA leg sequenced without OBS (to %s)", sol.ToIdent)
	}
	// With a baro altitude the CA leg would sequence on its own.
	m.s.BaroValid, m.s.BaroAltFt = true, 3100
	m.step()
	m.s.BaroValid = false
	if sol := m.step(); sol.ToIdent != "MISSD" || sol.OBSAnnun == "SUSP" {
		t.Fatalf("after reaching 3000 ft: to %s %q", sol.ToIdent, sol.OBSAnnun)
	}
	var holdAlert string
	for i := 0; i < 600; i++ {
		sol := m.step()
		if strings.HasPrefix(sol.Alert, "Hold ") {
			holdAlert = sol.Alert
		}
		if l := e.activeLeg(); l != nil && l.Type == "HM" {
			break
		}
	}
	// Arriving northbound for a hold inbound 090° true, right turns (holding
	// side to the south): the parallel sector.
	if holdAlert != "Hold parallel" {
		t.Errorf("hold advisory %q, want \"Hold parallel\"", holdAlert)
	}
	if sol := m.step(); sol.ToIdent != "MISSD" || sol.OBSAnnun != "SUSP" || sol.Mode != ModeMAPR {
		t.Errorf("in hold: to %s %q mode %s", sol.ToIdent, sol.OBSAnnun, sol.Mode)
	}
}

// TestVectorsToFinal: approach mode (2° angular, max 1 NM) as soon as VTF is
// activated, "VTF" on the active leg, and intercept of the final course.
func TestVectorsToFinal(t *testing.T) {
	ap := kxmp(t)
	rnav := findProc(t, ap.Approaches, "RNAV 36")
	e := New()
	e.DirectTo(ap.Airport)
	if err := e.LoadProcedure(ProcRef{Proc: rnav, Trans: "WESTT"}); err != nil {
		t.Fatal(err)
	}
	if !e.ActivateVTF() {
		t.Fatal("ActivateVTF failed")
	}
	// 3 NM east of final, 15 NM from the runway, heading for an intercept.
	m := newSim(t, e, geo.LatLon{Lat: 39 + 44.0/60, Lon: -100 + 3.0/46.1}, 315, 120)
	sol := m.step()
	// 2° angular from the threshold (~0.54 NM full scale here).
	dThr := sol.DISNM + 5
	if sol.FromIdent != "VTF" || sol.ToIdent != "FAFIX" || sol.Mode != ModeLPV || sol.CDI != -1 ||
		math.Abs(sol.CDIScaleNM-(minFSDNM+dThr*math.Tan(2*math.Pi/180))) > 0.01 {
		t.Fatalf("VTF: %s>%s mode %s fsd %.2f cdi %.2f", sol.FromIdent, sol.ToIdent, sol.Mode, sol.CDIScaleNM, sol.CDI)
	}
	// Further out the scale is capped at 1.0 NM.
	far := New()
	far.DirectTo(ap.Airport)
	far.LoadProcedure(ProcRef{Proc: rnav, Trans: "WESTT"})
	far.ActivateVTF()
	if s := far.Update(State{Valid: true, Pos: geo.LatLon{Lat: 39.3, Lon: -100}, GSKt: 120, MagVar: 3}); s.CDIScaleNM != 1.0 {
		t.Errorf("VTF 40 NM out: fsd %.2f, want 1.0", s.CDIScaleNM)
	}
	reached := false
	for i := 0; i < 900 && !reached; i++ {
		sol = m.step()
		if sol.ToIdent == "RW36" {
			reached = true
		}
		if sol.Mode != ModeLPV {
			t.Fatalf("mode %s during VTF", sol.Mode)
		}
	}
	if !reached {
		t.Fatal("never sequenced the FAF")
	}
	if math.Abs(sol.XTKNM) > 0.05 {
		t.Errorf("xtk at FAF %.3f", sol.XTKNM)
	}
}

// TestGlidepath: the RNAV 36 (LPV) gives a vertical deviation from the 3°
// path through RW36 at 2050 ft in approach mode. Full scale is a quarter of
// the path angle (0.75°) from where the path meets the ground, 954 ft
// behind the threshold for a 50 ft crossing height, never under 49 ft
// (15 m) on an LPV. The VOR 36 (no vertical guidance) and the transition
// before approach mode give none.
func TestGlidepath(t *testing.T) {
	ap := kxmp(t)
	rnav := findProc(t, ap.Approaches, "RNAV 36")
	rw36 := 39 + 59.0/60
	path := func(nm float64) float64 { return 2050 + nm*6076.12*math.Tan(3*math.Pi/180) }
	at := func(e *Engine, nm, alt float64) Solution {
		return e.Update(State{Valid: true, Pos: geo.LatLon{Lat: rw36 - nm/60, Lon: -100}, GSKt: 120, TrackTrue: 0, MagVar: 3, AltFt: alt})
	}
	e := New()
	e.DirectTo(ap.Airport)
	if err := e.LoadProcedure(ProcRef{Proc: rnav, Trans: "WESTT"}); err != nil {
		t.Fatal(err)
	}
	if s := at(e, 6, path(6)); s.GPValid {
		t.Fatalf("glidepath before the approach is active: %+v", s)
	}
	e.ActivateVTF()
	quarter := math.Tan(0.75 * math.Pi / 180)
	origin := 50 / math.Tan(3*math.Pi/180)
	for _, c := range []struct{ nm, above, fs float64 }{
		{6, 100, (6*6076.12 + origin) * quarter}, // 490 ft
		{3, -40, (3*6076.12 + origin) * quarter}, // 251 ft
		{1, 0, (1*6076.12 + origin) * quarter},   // 92 ft
		{0.3, 0, 49},                             // the LPV's lower limit
	} {
		s := at(e, c.nm, path(c.nm)+c.above)
		if !s.GPValid || math.Abs(s.GPDevFt-c.above) > 15 || math.Abs(s.GPFullScaleFt-c.fs) > 2 || s.GPAngleDeg != 3 {
			t.Errorf("%.0f NM, %+.0f ft: valid %v dev %.0f fs %.0f angle %v", c.nm, c.above, s.GPValid, s.GPDevFt, s.GPFullScaleFt, s.GPAngleDeg)
		}
	}
	vor := New()
	vor.DirectTo(ap.Airport)
	vor.LoadProcedure(ProcRef{Proc: findProc(t, ap.Approaches, "VOR 36"), Trans: navdb.VectorsOption})
	vor.ActivateVTF()
	if s := at(vor, 3, 3000); s.GPValid {
		t.Errorf("VOR 36 gives a glidepath: mode %s", s.Mode)
	}
}

// TestFinalScale: the CDI's full scale on the final segment, by level of
// service, as a Garmin pilot's guide draws it (190-03123-01, CDI Scaling).
// LPV and LP narrow at 2° to the 350 ft course width exactly at the
// threshold, with no 0.3 NM limit. LNAV and LNAV+V are the smaller of
// 0.3 NM and the angle, and reach 350 ft before the threshold. LNAV/VNAV
// has the LPV's shape, held to 0.3 NM.
func TestFinalScale(t *testing.T) {
	const ft = 1 / 6076.12
	tan := math.Tan(2 * math.Pi / 180)
	for _, c := range []struct {
		mode Mode
		d    float64 // NM before the threshold
		want float64
	}{
		{ModeLPV, 0, 350 * ft},
		{ModeLPV, -0.2, 350 * ft}, // alongside the runway
		{ModeLPV, 1, 350*ft + tan},
		{ModeLPV, 5, 350*ft + 5*tan},
		{ModeLPV, 10, 350*ft + 10*tan}, // 0.407 NM: no 0.3 NM limit
		{ModeLPV, 40, 1.0},
		{ModeLP, 5, 350*ft + 5*tan},
		{ModeLVNAV, 5, 350*ft + 5*tan},
		{ModeLVNAV, 10, 0.3},
		{ModeLNAV, 0, 350 * ft},
		{ModeLNAV, 1, 350 * ft}, // 2° is under 350 ft inside 1.65 NM
		{ModeLNAV, 5, 5 * tan},
		{ModeLNAV, 10, 0.3},
		{ModeLNAVV, 5, 5 * tan},
	} {
		if got := finalScaleNM(c.mode, c.d); math.Abs(got-c.want) > 0.0005 {
			t.Errorf("%s %v NM before the threshold: full scale %.4f NM, want %.4f", c.mode, c.d, got, c.want)
		}
	}
	// the two nominal values give 0.3 NM at 6.9 NM: the "more than seven
	// nautical miles" of the 2011 bulletin about this scale
	if d := (0.3 - 350*ft) / tan; math.Abs(d-6.94) > 0.02 {
		t.Errorf("0.3 NM at %.2f NM from the threshold, want 6.94", d)
	}
}

// TestGlidepathFullScale: the limits of the glidepath's full-scale
// deflection, as a Garmin pilot's guide gives them (190-03123-01, Glidepath
// - GPS Source): never over 492 ft (150 m); never under 49 ft (15 m) on an
// LPV or 148 ft (45 m) on LNAV/VNAV and LNAV+V. Between them it is a quarter
// of the path angle, so a steeper path has a wider scale.
func TestGlidepathFullScale(t *testing.T) {
	const nm = 6076.12
	for _, c := range []struct {
		mode  Mode
		d     float64 // NM before the threshold
		angle float64
		want  float64
	}{
		{ModeLPV, 20, 3, 492},
		{ModeLVNAV, 20, 3, 492},
		{ModeLPV, 0, 3, 49},
		{ModeLPV, 0.5, 3, 52.3}, // still angular half a mile out
		{ModeLVNAV, 0.5, 3, 148},
		{ModeLNAVV, 1, 3, 148},
		{ModeLVNAV, 3, 3, 251.1},
		{ModeLPV, 3, 3, 251.1},
		{ModeLPV, 3, 4, 330.7},
	} {
		if got := gpFullScaleFt(c.mode, c.d*nm, c.angle, 50); math.Abs(got-c.want) > 0.5 {
			t.Errorf("%s %v NM on a %v° path: full scale %.1f ft, want %.1f", c.mode, c.d, c.angle, got, c.want)
		}
	}
}

// TestDMEArc flies the VOR/DME 18 ARCIA transition: the 10 DME arc, then
// the course to the FAF. The approach is not GPS-approved, so the unit stays
// in TERM (VLOC is primary).
func TestDMEArc(t *testing.T) {
	ap := kxmp(t)
	p := findProc(t, ap.Approaches, "VOR/DME 18")
	if p.GPS() {
		t.Fatal("VOR/DME 18 should not have the GPS designation")
	}
	e := New()
	e.DirectTo(ap.Airport)
	if err := e.LoadProcedure(ProcRef{Proc: p, Trans: "ARCIA"}); err != nil {
		t.Fatal(err)
	}
	e.ActivateApproach()
	xmp := geo.LatLon{Lat: 40, Lon: -100}
	m := newSim(t, e, geo.LatLon{Lat: 39.9, Lon: -99.6}, 0, 150)
	var maxArcErr float64
	var arcAlert string
	var seen []string
	last := ""
	for i := 0; i < 1500; i++ {
		sol := m.step()
		if sol.ToIdent != last {
			seen = append(seen, sol.ToIdent)
			last = sol.ToIdent
		}
		// TERM until the FAF is the TO waypoint, then LNAV although the
		// approach is not GPS-approved (trainer, YSSY ILS 34L)
		want := ModeTERM
		if sol.ToIdent == "FAF18" && math.Abs(sol.TKE) < 45 || sol.ToIdent == "RW18" {
			want = ModeLNAV
		}
		if sol.Mode != want && !(sol.ToIdent == "FAF18" && sol.Mode == ModeTERM) {
			t.Fatalf("to %s: mode %s, want %s", sol.ToIdent, sol.Mode, want)
		}
		if sol.ToIdent == "DMARC" && e.activeLeg() != nil && e.activeLeg().Arc {
			if b := geo.Bearing(xmp, m.s.Pos); b > 10 && b < 80 { // established on the arc
				maxArcErr = math.Max(maxArcErr, math.Abs(geo.Distance(xmp, m.s.Pos)-10))
			}
			if sol.Alert != "" {
				arcAlert = sol.Alert
			}
		}
		if sol.ToIdent == "RW18" {
			break
		}
	}
	if got := strings.Join(seen, " "); got != "ARCIA DMARC FAF18 RW18" {
		t.Fatalf("sequence %q", got)
	}
	if maxArcErr > 0.15 {
		t.Errorf("max deviation from the 10 DME arc %.2f NM", maxArcErr)
	}
	// End of the arc (tangent 270°) onto the 180° course: not anticipated,
	// "Next DTK" counts down to the fix (trainer, D163P on YSSY ILS 34L).
	if !strings.HasPrefix(arcAlert, "Next DTK 177°") {
		t.Errorf("end of arc advisory %q", arcAlert)
	}
}

// TestProcedureTurn: the PI leg is expanded to an outbound leg and the
// procedure turn leg; it sequences to the final course once the aircraft
// has turned back inbound.
func TestProcedureTurn(t *testing.T) {
	ap := kxmp(t)
	p := findProc(t, ap.Approaches, "VOR/DME 18")
	e := New()
	e.DirectTo(ap.Airport)
	if err := e.LoadProcedure(ProcRef{Proc: p, Trans: "DMARC"}); err != nil {
		t.Fatal(err)
	}
	var idents []string
	for _, w := range e.Plan().Waypoints {
		idents = append(idents, w.Ident)
	}
	if got := strings.Join(idents, " "); got != "KXMP DMARC D3.0 PTURN FAF18 RW18 man seq" {
		t.Fatalf("plan %q", got)
	}
	e.ActivateApproach()
	dmarc := e.Plan().Waypoints[1].Pos
	m := newSim(t, e, geo.Destination(dmarc, 180, 3), 0, 120)
	turnAlert := ""
	for i := 0; i < 600; i++ {
		sol := m.step()
		// PT leg 315° true = 312° magnetic (variation 3°E)
		if sol.ToIdent == "D3.0" && strings.HasPrefix(sol.Alert, "Left to 312°") {
			turnAlert = sol.Alert
		}
		if sol.ToIdent == "PTURN" {
			break
		}
	}
	if turnAlert == "" {
		t.Error("no turn advisory onto the procedure turn leg")
	}
	// Fly the 45° leg a minute, then the 180° right turn back.
	for i := 0; i < 60; i++ {
		if sol := m.step(); sol.ToIdent != "PTURN" {
			t.Fatalf("left the PT leg early (to %s)", sol.ToIdent)
		}
	}
	// steering after the minute: a 180° turn the other way (right), i.e. the
	// requested course is about 179° to the right of the 45° leg
	m.s.Time = m.s.Time.Add(2 * time.Second)
	if sol := e.Update(m.s); geo.Norm180(sol.SteerMag+m.s.MagVar-315) < 170 {
		t.Errorf("PT steering %.0f°M after one minute, want ~179° right of 312°M", sol.SteerMag)
	}
	for i := 0; i < 60; i++ {
		m.s.TrackTrue = geo.Norm360(m.s.TrackTrue + 3)
		m.s.Pos = geo.Destination(m.s.Pos, m.s.TrackTrue, m.s.GSKt/3600)
		if sol := e.Update(m.s); sol.ToIdent == "FAF18" {
			if d := math.Abs(geo.Norm180(m.s.TrackTrue - 180)); d >= 90 {
				t.Errorf("sequenced inbound at track %.0f", m.s.TrackTrue)
			}
			return
		}
	}
	t.Fatal("never sequenced to the inbound course")
}

func TestHoldEntry(t *testing.T) {
	for _, c := range []struct {
		track, inbound float64
		turn           byte
		want           string
	}{
		{0, 0, 'R', "direct"},
		{90, 0, 'R', "direct"},
		{290, 0, 'R', "direct"},
		{160, 0, 'R', "teardrop"},
		{200, 0, 'R', "parallel"},
		{270, 0, 'R', "parallel"},
		{200, 0, 'L', "teardrop"},
		{160, 0, 'L', "parallel"},
		{70, 0, 'L', "direct"},
	} {
		if got := HoldEntry(c.track, c.inbound, c.turn); got != c.want {
			t.Errorf("HoldEntry(%v, %v, %c) = %s, want %s", c.track, c.inbound, c.turn, got, c.want)
		}
	}
}

// TestHoldInLieuHF: the INTMD transition holds once at INTMD (HF), then
// continues to the FAF.
func TestHoldInLieuHF(t *testing.T) {
	ap := kxmp(t)
	rnav := findProc(t, ap.Approaches, "RNAV 36")
	e := New()
	e.DirectTo(ap.Airport)
	if err := e.LoadProcedure(ProcRef{Proc: rnav, Trans: "INTMD"}); err != nil {
		t.Fatal(err)
	}
	e.ActivateApproach()
	intmd := e.Plan().Waypoints[1].Pos
	s := State{Valid: true, GSKt: 120, MagVar: 3, TrackTrue: 270, Time: time.Unix(0, 0)}
	at := func(p geo.LatLon, trk float64) Solution {
		s.Pos, s.TrackTrue = p, trk
		s.Time = s.Time.Add(time.Second)
		return e.Update(s)
	}
	// Westbound into INTMD: hold inbound 360° true, right turns -> parallel.
	sol := at(geo.Destination(intmd, 90, 0.25), 270)
	if sol.ToIdent != "INTMD" || sol.Alert != "Hold parallel" {
		t.Fatalf("to %s alert %q", sol.ToIdent, sol.Alert)
	}
	at(geo.Destination(intmd, 270, 0.05), 270) // passed: hold leg active
	if l := e.activeLeg(); l == nil || l.Type != "HF" {
		t.Fatalf("hold leg not active")
	}
	// entry and outbound, then inbound to the fix
	at(geo.Destination(intmd, 225, 2), 180)
	at(geo.Destination(intmd, 180, 2), 0)
	sol = at(geo.Destination(intmd, 180, 0.1), 0)
	if sol.ToIdent != "INTMD" || sol.ToFrom != "TO" || sol.OBSAnnun == "SUSP" {
		t.Fatalf("inbound in hold: %s %s %q", sol.ToIdent, sol.ToFrom, sol.OBSAnnun)
	}
	at(geo.Destination(intmd, 0, 0.1), 0)
	if sol = at(geo.Destination(intmd, 0, 0.2), 0); sol.ToIdent != "FAFIX" {
		t.Fatalf("HF hold did not end after one circuit (to %s)", sol.ToIdent)
	}
}

func TestDepartureAndArrival(t *testing.T) {
	ap := kxmp(t)
	sid, star := ap.Departures[0], ap.Arrivals[0]
	e := New()
	far := &navdb.Waypoint{Ident: "FAR", Kind: navdb.Intersection, Pos: geo.LatLon{Lat: 41, Lon: -99}}
	e.ActivatePlan(&FlightPlan{Waypoints: []*navdb.Waypoint{ap.Airport, far}})
	if err := e.LoadProcedure(ProcRef{Proc: sid, Trans: "EASTX", Runway: "RW36"}); err != nil {
		t.Fatal(err)
	}
	if err := e.LoadProcedure(ProcRef{Proc: star, Trans: "WESTX"}); err != nil {
		t.Fatal(err)
	}
	if err := e.LoadProcedure(ProcRef{Proc: findProc(t, ap.Approaches, "RNAV 36"), Trans: "WESTT"}); err != nil {
		t.Fatal(err)
	}
	var idents []string
	for _, w := range e.Plan().Waypoints {
		idents = append(idents, w.Ident)
	}
	want := "KXMP 1500ft NORTH EASTX FAR WESTX WESTT INTMD KXMP WESTT INTMD FAFIX RW36 3000ft MISSD MISSD"
	if got := strings.Join(idents, " "); got != want {
		t.Fatalf("plan\n got %q\nwant %q", got, want)
	}
	if r := e.Plan().Procedure(navdb.Departure); r.Name() != "KXMP-XMP1.EASTX" {
		t.Errorf("departure name %q", r.Name())
	}
	// Departing: on the CA leg, SUSP and DPRT (0.3 NM); OBS sequences to
	// NORTH (DF).
	rw := ap.Runways["RW36"]
	e.ActivateLeg(1)
	sol := e.Update(State{Valid: true, Pos: rw, GSKt: 90, TrackTrue: 0, MagVar: 3})
	if sol.ToIdent != "1500ft" || sol.OBSAnnun != "SUSP" || sol.Mode != ModeDPRT || sol.CDIScaleNM != 0.3 {
		t.Fatalf("SID CA leg: to %s %q %s %.1f", sol.ToIdent, sol.OBSAnnun, sol.Mode, sol.CDIScaleNM)
	}
	e.PressOBS()
	if sol = e.Update(State{Valid: true, Pos: geo.Destination(rw, 0, 2), GSKt: 90, TrackTrue: 0, MagVar: 3}); sol.ToIdent != "NORTH" {
		t.Fatalf("after OBS: to %s", sol.ToIdent)
	}
	// Replacing the arrival keeps a single copy; removing it restores the plan.
	if err := e.LoadProcedure(ProcRef{Proc: star, Trans: "WESTX"}); err != nil {
		t.Fatal(err)
	}
	e.RemoveProcedure(navdb.Arrival)
	e.RemoveProcedure(navdb.Departure)
	idents = nil
	for _, w := range e.Plan().Waypoints {
		idents = append(idents, w.Ident)
	}
	if got := strings.Join(idents, " "); got != "KXMP FAR KXMP WESTT INTMD FAFIX RW36 3000ft MISSD MISSD" {
		t.Fatalf("after remove %q", got)
	}
	if fp := e.Plan().WithoutProcedures(); len(fp.Waypoints) != 3 {
		t.Errorf("WithoutProcedures kept %d waypoints", len(fp.Waypoints))
	}
}
