package unit

import (
	"testing"

	"github.com/irai/fshub/gns/link"
)

func TestVLOCFromSimulator(t *testing.T) {
	u := newTestUnit(t)
	var got []NavSource
	u.OnSource = func(s NavSource) { got = append(got, s) }
	u.SetVLOC(VLOC{Valid: true, Ident: "IKS", CDI: -0.4, ToFrom: "TO", CourseMag: 158, BearingMag: 160, DistNM: 7.2, GSValid: true, GS: 0.1})

	// GPS source: the CDI follows the GPS solution
	u.mu.Lock()
	_, defl, _ := u.cdiInputs()
	gpsDefl := u.sol.CDI
	u.mu.Unlock()
	if defl != gpsDefl {
		t.Fatalf("GPS CDI %v, solution %v", defl, gpsDefl)
	}

	u.Press(KeyCDI)
	if len(got) != 1 || got[0] != SourceVLOC {
		t.Fatalf("OnSource calls %v", got)
	}
	u.mu.Lock()
	active, defl, tf := u.cdiInputs()
	u.mu.Unlock()
	if !active || defl != -0.4 || tf != "TO" {
		t.Fatalf("VLOC CDI %v %v %s", active, defl, tf)
	}
	in := u.LinkInput(90)
	if !in.VLOC {
		t.Fatal("link input not flagged VLOC")
	}
	u.Draw() // station window from the simulator

	// AUX Setup 2: AP coupling course only and HSI course on
	u.mu.Lock()
	u.setup.simOut, u.setup.hsiCourse = link.CourseOnly, true
	u.mu.Unlock()
	if in := u.LinkInput(90); in.Mode != link.CourseOnly || !in.HSICourse {
		t.Fatalf("link input %+v", in)
	}
	u.Press(KeyCDI)
	if len(got) != 2 || got[1] != SourceGPS {
		t.Fatalf("OnSource calls %v", got)
	}
}
