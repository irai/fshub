package unit

import (
	"math"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// Open items from gns/checks/2026-11-22-fpl-fidelity.md, as observed on the
// trainer.

func buildYSBKPlan(t *testing.T, u *Unit, at nav.State) {
	t.Helper()
	u.Update(at)
	u.Press(KeyFPL)
	u.Press(KeyRightPush)
	u.Turn(RightOuter, 1)
	for _, id := range []string{"YSBK", "YSCN", "YWOL"} {
		spell(u, id)
		u.Press(KeyENT)
	}
	u.Update(at)
}

var atYSBK = nav.State{Valid: true, Pos: geo.LatLon{Lat: -33.924, Lon: 150.988}, MagVar: 12.8}

func TestFPLCommentLine(t *testing.T) {
	u := newTestUnit(t)
	u.Press(KeyFPL)
	u.Press(KeyRightPush) // empty plan: comment line
	// spell "AB": the first click on a blank line gives "A"
	u.Turn(RightInner, 1)
	u.Turn(RightOuter, 1)
	u.Turn(RightInner, 2)
	u.Press(KeyENT)
	fp := u.Nav.Plan()
	if fp == nil || fp.Comment != "AB" || planName(fp) != "AB" {
		t.Fatalf("comment %+v", fp)
	}
	u.Draw()
}

func TestFPLChangeFields(t *testing.T) {
	u := newTestUnit(t)
	buildYSBKPlan(t, u, atYSBK)
	if u.fplFields != defaultFPLFields {
		t.Fatalf("default fields %v", u.fplFields)
	}
	u.mu.Lock()
	data := u.fplData(u.Nav.Plan(), false)
	cum := u.fplValue(fldCUM, u.Nav.Plan(), data, 2)
	u.mu.Unlock()
	// CUM to YWOL: YSBK->YSCN (aircraft at YSBK) + YSCN->YWOL
	if cum != "48.2nm" && cum != "48.1nm" {
		t.Fatalf("CUM at YWOL %q", cum)
	}
	// MENU > Change Fields? : cursor on the first column title; small knob
	// opens SELECT FIELD TYPE on the current type (DTK); one up is DIS
	u.Press(KeyMENU)
	for i := 0; i < 20 && u.menu.items[u.menu.sel].label != "Change Fields?"; i++ {
		u.Turn(RightOuter, 1)
	}
	u.Press(KeyENT)
	u.Turn(RightInner, 1) // open the list
	u.mu.Lock()
	fe := u.overlay.(*fplGroup).active.fields
	if fe == nil || !fe.list || fieldChoices(0)[fe.idx] != fldDTK {
		t.Fatalf("field list %+v", fe)
	}
	u.mu.Unlock()
	u.Turn(RightInner, -1)
	u.Draw()
	u.Press(KeyENT)
	if u.fplFields[0] != fldDIS {
		t.Fatalf("column 1 = %v", u.fplFields[0])
	}
	// the last column also offers ESA
	if len(fieldChoices(2)) != 6 || fieldChoices(2)[3] != fldESA || len(fieldChoices(0)) != 5 {
		t.Fatal("field choices")
	}
	u.Press(KeyCLR) // leave Change Fields
	u.Press(KeyMENU)
	u.mu.Lock()
	last := u.menu.items[u.menu.sel].label
	u.mu.Unlock()
	if last != "Change Fields?" { // menu memory: last highlighted item
		t.Fatalf("menu reopened on %q", last)
	}
	u.Turn(RightOuter, 1) // Restore Defaults?
	u.Press(KeyENT)
	if u.fplFields != defaultFPLFields {
		t.Fatalf("after Restore Defaults %v", u.fplFields)
	}
}

func TestDirectToFieldsAndCourse(t *testing.T) {
	u := newTestUnit(t)
	buildYSBKPlan(t, u, atYSBK)
	u.Press(KeyFPL) // close FPL
	u.Press(KeyDirect)
	u.mu.Lock()
	d := u.overlay.(*directPage)
	u.mu.Unlock()
	// large knob order: ident, facility, city, FPL, NRST, CRS, Activate?
	u.Turn(RightOuter, dFPL)
	u.Turn(RightInner, 1) // FPL pop-up on the current waypoint
	if d.list != listFPL {
		t.Fatal("FPL pop-up not open")
	}
	u.Turn(RightInner, 1) // YWOL
	u.Draw()
	u.Press(KeyENT)
	if d.target.Ident != "YWOL" || d.sel != dActivate || d.list != listNone {
		t.Fatalf("after FPL pick: %s sel %d", d.target.Ident, d.sel)
	}
	// CRS: set 150° and activate: DTK follows the selected course
	u.Turn(RightOuter, -1)
	u.Turn(RightInner, 1)
	d.crs, d.crsSet = 150, true
	u.Press(KeyENT) // accept CRS -> Activate?
	u.Press(KeyENT)
	u.Update(atYSBK)
	if s := u.Solution(); !s.DirectTo || s.ToIdent != "YWOL" || math.Abs(geo.Norm180(s.DTKMag-150)) > 0.5 {
		t.Fatalf("direct-to with course: %+v", s)
	}

	// facility name search: "WOL..." finds a facility by name
	u.Press(KeyDirect)
	u.mu.Lock()
	d = u.overlay.(*directPage)
	u.mu.Unlock()
	u.Turn(RightOuter, dFacility)
	u.Turn(RightInner, 1) // the first click opens the field
	for _, ch := range "ILLA" {
		u.Turn(RightInner, int(ch-'A')+1)
		u.Turn(RightOuter, 1)
	}
	u.Draw()
	if d.target == nil || d.target.Name == "" || d.target.Name[:4] != "ILLA" {
		t.Fatalf("facility search found %v", d.target)
	}
}

func TestProcActivateNeedsFlight(t *testing.T) {
	u := newTestUnit(t)
	u.Update(atYSBK)
	u.mu.Lock()
	p := newProcPage(u, navdb.Approach, false)
	ground := p.enabled(u, optActivate)
	u.mu.Unlock()
	if ground {
		t.Fatal("Activate Approach? available with no approach loaded")
	}
}
