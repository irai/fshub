package unit

import (
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// ilsUnit loads an ILS 36 at KXMP (the fixture's RNAV 36 legs flown as an
// ILS on 110.30) with vectors to final, activated.
func ilsUnit(t *testing.T, freqKHz int) (*Unit, geo.LatLon, *[]NavSource) {
	t.Helper()
	u := procUnit(t)
	var rnav *navdb.Procedure
	for _, p := range u.Procs.Airport("KXMP").Approaches {
		if p.Name == "RNAV 36" {
			rnav = p
		}
	}
	ils := *rnav
	ils.Name, ils.Ident, ils.RouteType, ils.LocFreqKHz, ils.SBAS = "ILS 36", "I36", 'I', 110300, false
	if err := u.Nav.LoadProcedure(nav.ProcRef{Proc: &ils, Trans: navdb.VectorsOption}); err != nil {
		t.Fatal(err)
	}
	if !u.Nav.ActivateApproach() {
		t.Fatal("approach not activated")
	}
	u.Radio.NavActive = freqKHz
	var faf geo.LatLon
	for _, l := range ils.Common {
		if l.FAF() {
			faf = l.Fix.Pos
		}
	}
	var calls []NavSource
	u.OnSource = func(s NavSource) { calls = append(calls, s) }
	return u, faf, &calls
}

func (u *Unit) fly(p geo.LatLon) {
	s := u.state
	s.Pos, s.TrackTrue, s.GSKt = p, 0, 100
	u.Update(s)
}

func hasMsg(u *Unit, m string) bool {
	for _, x := range u.msgs {
		if x == m {
			return true
		}
	}
	return false
}

func TestILSCDICapture(t *testing.T) {
	u, faf, calls := ilsUnit(t, 110300)
	u.fly(geo.Destination(faf, 180, 20)) // beyond 15 NM: no switch
	if u.Source != SourceGPS {
		t.Fatal("switched beyond 15 NM")
	}
	u.fly(geo.Destination(geo.Destination(faf, 180, 6), 90, 2)) // 2 NM right of the final course
	if u.Source != SourceGPS {
		t.Fatal("switched 2 NM off the final course")
	}
	u.fly(geo.Destination(geo.Destination(faf, 180, 6), 90, 1)) // 1 NM right, 6 NM out
	if u.Source != SourceVLOC || len(*calls) != 1 || (*calls)[0] != SourceVLOC {
		t.Fatalf("not switched to VLOC: source %v calls %v", u.Source, *calls)
	}
	// back to GPS by hand: no second automatic switch for this activation
	u.Press(KeyCDI)
	u.fly(geo.Destination(faf, 180, 4))
	if u.Source != SourceGPS {
		t.Fatal("switched again after the pilot selected GPS")
	}
	// within 3 NM of the FAF on GPS on an ILS: VLOC reminder
	u.fly(geo.Destination(faf, 180, 2.5))
	if !hasMsg(u, "Select VLOC on CDI for approach") {
		t.Fatalf("no VLOC reminder: %v", u.msgs)
	}
	// reactivating the approach re-arms the capture
	u.Nav.ActivateApproach()
	u.fly(geo.Destination(faf, 180, 5))
	if u.Source != SourceVLOC {
		t.Fatal("not switched after reactivating the approach")
	}
}

func TestILSCDICaptureNeedsFrequencyAndAuto(t *testing.T) {
	u, faf, _ := ilsUnit(t, 108000) // wrong frequency
	u.fly(geo.Destination(faf, 180, 6))
	if u.Source != SourceGPS {
		t.Fatal("switched with the wrong frequency tuned")
	}
	u.fly(geo.Destination(faf, 180, 2.5))
	if !hasMsg(u, "Select appropriate frequency for approach") {
		t.Fatalf("no frequency message: %v", u.msgs)
	}

	u, faf, _ = ilsUnit(t, 110300)
	u.setup.ilsManual = true
	u.fly(geo.Destination(faf, 180, 6))
	if u.Source != SourceGPS {
		t.Fatal("switched with ILS CDI Capture Manual")
	}

	u, faf, _ = ilsUnit(t, 110300)
	u.fly(geo.Destination(faf, 180, 1.5)) // intercept inside 2 NM: manual
	if u.Source != SourceGPS {
		t.Fatal("switched inside 2 NM of the FAF")
	}
}
