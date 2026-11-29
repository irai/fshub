package nav

import (
	"slices"
	"testing"

	"github.com/irai/fshub/gns/geo"
)

var (
	sbasOK    = Integrity{Known: true, SBAS: true, HPLm: 8, VPLm: 12}
	noSBAS    = Integrity{Known: true, HPLm: 250, VPLm: 99999}
	noBounds  = Integrity{Known: true, HPLm: 99999, VPLm: 99999}
	wideVert  = Integrity{Known: true, SBAS: true, HPLm: 8, VPLm: 60}
	wideHoriz = Integrity{Known: true, SBAS: true, HPLm: 45, VPLm: 12}
)

// lpvFinal sets up the KXMP RNAV 36 (LPV, FAF 5 NM from RW36 on course
// 000) with vectors to final, and returns a function that puts the
// aircraft nm before the runway on the final course at 120 kt.
func lpvFinal(t *testing.T) (*Engine, func(nm float64, in Integrity) Solution) {
	t.Helper()
	ap := kxmp(t)
	e := New()
	e.DirectTo(ap.Airport)
	if err := e.LoadProcedure(ProcRef{Proc: findProc(t, ap.Approaches, "RNAV 36"), Trans: "WESTT"}); err != nil {
		t.Fatal(err)
	}
	e.ActivateVTF()
	rw36 := 39 + 59.0/60
	return e, func(nm float64, in Integrity) Solution {
		alt := 2050 + nm*6076.12*0.0524 // on the 3° path
		return e.Update(State{Valid: true, Pos: geo.LatLon{Lat: rw36 - nm/60, Lon: -100}, GSKt: 120, TrackTrue: 0, MagVar: 3, AltFt: alt, Integrity: in})
	}
}

// TestApproachDowngrade: sixty seconds before the FAF the unit checks the
// alarm limits; without the integrity for LPV the approach becomes LNAV,
// with the message, and the glidepath goes (500W PG, section 5). Before the
// check nothing changes, and a downgrade stays when integrity comes back.
func TestApproachDowngrade(t *testing.T) {
	e, at := lpvFinal(t)
	// 10 NM out: 5 NM (150 s) before the FAF. SBAS is lost, not yet checked.
	if s := at(10, noSBAS); s.Mode != ModeLPV || s.Downgraded || len(e.TakeMessages()) != 0 {
		t.Fatalf("150 s before the FAF without SBAS: mode %s downgraded %v", s.Mode, s.Downgraded)
	}
	// 6.5 NM out: 45 s before the FAF
	s := at(6.5, noSBAS)
	if s.Mode != ModeLNAV || !s.Downgraded || s.GPValid || s.LOI {
		t.Fatalf("45 s before the FAF without SBAS: mode %s downgraded %v glidepath %v LOI %v", s.Mode, s.Downgraded, s.GPValid, s.LOI)
	}
	if m := e.TakeMessages(); !slices.Equal(m, []string{MsgApproachDowngraded}) {
		t.Fatalf("messages %q, want the downgrade once", m)
	}
	// SBAS comes back: the approach stays LNAV, with no second message
	if s := at(3, sbasOK); s.Mode != ModeLNAV || s.GPValid || len(e.TakeMessages()) != 0 {
		t.Fatalf("after SBAS came back: mode %s glidepath %v", s.Mode, s.GPValid)
	}
	// the LNAV scale: the smaller of 0.3 NM and 2° from the threshold
	if s := at(3, sbasOK); s.CDIScaleNM > 0.106 {
		t.Errorf("downgraded scale %.3f NM at 3 NM, want the LNAV shape (0.105)", s.CDIScaleNM)
	}
	// the approach flown again is checked again
	e.ActivateVTF()
	if s := at(3, sbasOK); s.Mode != ModeLPV || s.Downgraded || !s.GPValid {
		t.Fatalf("approach activated again with SBAS: mode %s glidepath %v", s.Mode, s.GPValid)
	}
}

// TestApproachIntegrityCases: which loss does what. The limits are 40 m
// and 50 m for LPV; an LNAV needs only 0.3 NM.
func TestApproachIntegrityCases(t *testing.T) {
	for _, c := range []struct {
		name string
		in   Integrity
		mode Mode
		msg  string
	}{
		{"healthy", sbasOK, ModeLPV, ""},
		{"not reported", Integrity{}, ModeLPV, ""},
		{"vertical bound 60 m", wideVert, ModeLNAV, MsgApproachDowngraded},
		{"horizontal bound 45 m", wideHoriz, ModeLNAV, MsgApproachDowngraded},
		{"no SBAS", noSBAS, ModeLNAV, MsgApproachDowngraded},
	} {
		e, at := lpvFinal(t)
		s := at(3, c.in) // past the FAF
		var want []string
		if c.msg != "" {
			want = []string{c.msg}
		}
		if got := e.TakeMessages(); s.Mode != c.mode || !slices.Equal(got, want) {
			t.Errorf("%s: mode %s messages %q, want %s %q", c.name, s.Mode, got, c.mode, want)
		}
		if s.GPValid != (c.mode == ModeLPV) {
			t.Errorf("%s: glidepath valid %v in %s", c.name, s.GPValid, s.Mode)
		}
	}
}

// TestAbortApproach: with not even the 0.3 NM an LNAV needs, the unit says
// to abort and goes back to terminal limits (500W PG, section 5).
func TestAbortApproach(t *testing.T) {
	e, at := lpvFinal(t)
	if s := at(3, sbasOK); s.Mode != ModeLPV {
		t.Fatalf("mode %s", s.Mode)
	}
	s := at(2.5, noBounds)
	if s.Mode != ModeTERM || s.CDIScaleNM != 1.0 || s.GPValid || !s.LOI {
		t.Fatalf("integrity lost on final: mode %s scale %.2f glidepath %v LOI %v, want TERM 1.0 none true", s.Mode, s.CDIScaleNM, s.GPValid, s.LOI)
	}
	if m := e.TakeMessages(); !slices.Equal(m, []string{MsgAbortApproach}) {
		t.Fatalf("messages %q, want the abort once", m)
	}
	if s := at(2, noBounds); s.Mode != ModeTERM || len(e.TakeMessages()) != 0 {
		t.Fatalf("still aborted: mode %s", s.Mode)
	}
}

// TestLossOfIntegrityEnroute: en route the limit is 2 NM, in the terminal
// area 1 NM. Losing SBAS alone is no loss of integrity there; losing the
// bound is, with one message, and it clears when the bound returns.
func TestLossOfIntegrityEnroute(t *testing.T) {
	e := New()
	w := kxmp(t).Airport
	e.Update(State{Valid: true, Pos: geo.Destination(w.Pos, 180, 100), GSKt: 120, MagVar: 3})
	e.DirectTo(w)
	at := func(in Integrity) Solution {
		return e.Update(State{Valid: true, Pos: geo.Destination(w.Pos, 180, 100), GSKt: 120, TrackTrue: 0, MagVar: 3, Integrity: in})
	}
	if s := at(noSBAS); s.LOI || s.Mode != ModeENR || len(e.TakeMessages()) != 0 {
		t.Fatalf("en route without SBAS: LOI %v mode %s", s.LOI, s.Mode)
	}
	if s := at(Integrity{Known: true, HPLm: 3000}); s.LOI {
		t.Fatal("LOI with a 3000 m bound en route (the limit is 2 NM)")
	}
	if s := at(noBounds); !s.LOI {
		t.Fatal("no LOI with no bound")
	}
	at(noBounds)
	if m := e.TakeMessages(); !slices.Equal(m, []string{MsgLossOfIntegrity}) {
		t.Fatalf("messages %q, want loss of integrity once", m)
	}
	if s := at(sbasOK); s.LOI {
		t.Fatal("LOI stayed after integrity came back")
	}
}
