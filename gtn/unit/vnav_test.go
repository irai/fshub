package unit

import (
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// vnavUnit flies YSBK -> YSCN (16.5 NM) at 120 kt with the given altitude.
func vnavUnit(t *testing.T, altFt float64) *Unit {
	t.Helper()
	u := newTestUnit(t)
	for _, id := range []string{"YSBK", "YSCN"} {
		u.Nav.InsertWaypoint(len(planIdents(u)), u.DB.Find(id, u.state.Pos)[0])
	}
	s := u.state
	s.GSKt, s.AltFt, s.TrackTrue = 120, altFt, 245
	u.Update(s)
	return u
}

func TestVNAVProfile(t *testing.T) {
	u := vnavUnit(t, 4000)
	yscn := u.Nav.Plan().Waypoints[1]
	if st := u.vnavCompute(); st.wpt != nil {
		t.Fatal("no constraint yet, no profile")
	}
	u.altCons[yscn] = &altCons{kind: '@', ft: 1000, user: true}
	st := u.vnavCompute()
	if !st.valid || st.wpt != yscn || st.descent {
		t.Fatalf("profile %+v", st)
	}
	// 3000 ft at 3°: 9.4 NM of descent, so TOD 7.1 NM ahead: 3.5 min at 120 kt
	if m := st.toTOD.Minutes(); m < 3.2 || m > 3.9 {
		t.Fatalf("time to TOD %.1f min", m)
	}
	// VS target for 3° at 120 kt: about -637 fpm
	if math.Abs(st.vsTarget+637) > 10 {
		t.Fatalf("VS target %.0f", st.vsTarget)
	}

	// higher: past the TOD, above the path
	u = vnavUnit(t, 7000)
	yscn = u.Nav.Plan().Waypoints[1]
	u.altCons[yscn] = &altCons{kind: '@', ft: 1000, user: true}
	st = u.vnavCompute()
	if !st.valid || !st.descent || st.devFt < 500 || st.devFt > 1000 {
		t.Fatalf("descent profile %+v (deviation should be about +750 ft)", st)
	}
	if st.vsrFpm > -650 || st.vsrFpm < -800 {
		t.Fatalf("VS required %.0f, want about -727", st.vsrFpm)
	}

	// invalid: a climb, and more than 6°
	u.altCons[yscn] = &altCons{kind: '@', ft: 9000, user: true}
	if st := u.vnavCompute(); st.valid || st.invalid == "" {
		t.Fatal("a climb constraint must be invalid")
	}
	u.altCons[yscn] = &altCons{kind: '@', ft: 0, user: true}
	s := u.state
	s.AltFt = 15000
	u.Update(s)
	if st := u.vnavCompute(); st.valid || st.invalid == "" {
		t.Fatalf("15000 ft to lose in 16.5 NM must be invalid: %+v", st)
	}
	// off: nothing
	u.vnav.on = false
	if st := u.vnavCompute(); st.wpt != nil {
		t.Fatal("VNAV off")
	}
}

func TestVNAVTODMessage(t *testing.T) {
	u := vnavUnit(t, 3000)
	yscn := u.Nav.Plan().Waypoints[1]
	// 2000 ft at 3°: TOD 6.3 NM before YSCN, 10.2 NM ahead: 5 min; then
	// fly closer so it is within a minute
	u.altCons[yscn] = &altCons{kind: '@', ft: 1000, user: true}
	s := u.state
	s.Pos = posAlong(u, 0.56) // 7.3 NM to go, TOD 1 NM ahead: 30 s
	s.Time = time.Now().UTC()
	u.Update(s)
	found := false
	for _, m := range u.msgs {
		if m == "Approaching top of descent" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no TOD message: %v (%+v)", u.msgs, u.vnavCompute())
	}
}

// posAlong is the point a fraction f of the way from YSBK to YSCN.
func posAlong(u *Unit, f float64) (p geo.LatLon) {
	fp := u.Nav.Plan()
	a, b := fp.Waypoints[0].Pos, fp.Waypoints[1].Pos
	p.Lat = a.Lat + (b.Lat-a.Lat)*f
	p.Lon = a.Lon + (b.Lon-a.Lon)*f
	return p
}

func TestFPLAltitudeColumn(t *testing.T) {
	u := vnavUnit(t, 4000)
	tapTile(u, 1, 1) // Flight Plan
	shot(t, u, "170-fpl-alt")
	// touch YSCN's ALT cell (second row), set At or Below 2500
	row := fplRow.Add(imagePt(0, fplPitch))
	u.Touch(row.Min.X+fplIdent+40, row.Min.Y+30)
	o, ok := u.top().(*altOptions)
	if !ok || o.w.Ident != "YSCN" {
		t.Fatalf("ALT cell opened %q", u.Page())
	}
	u.Touch(mainRect.Min.X+20+200+90, mainRect.Min.Y+34+40) // Altitude
	typeNum(u, "2500")
	u.Press(KeyPush)
	u.Touch(mainRect.Min.X+20+90, mainRect.Min.Y+34+40) // Type
	tapChoice(t, u, 2)                                  // At or Below
	a := u.altCons[o.w]
	if a == nil || a.ft != 2500 || a.kind != '-' || !a.user {
		t.Fatalf("constraint %+v", a)
	}
	shot(t, u, "171-vnav-options")
	u.Touch(centre(slotBack))
	shot(t, u, "172-fpl-alt-set")
	if st := u.vnavCompute(); !st.valid || st.cons.ft != 2500 {
		t.Fatalf("VNAV uses %+v", st)
	}
	// VNAV page from the Flight Plan menu
	u.Touch(centre(slotMenu))
	u.Touch(centre(gfmVNAV))
	if u.Page() != "VNAV Profile" {
		t.Fatalf("VNAV key opened %q", u.Page())
	}
	shot(t, u, "173-vnav")
}

func TestProcedureConstraints(t *testing.T) {
	u := procUnit(t)
	ap := u.Procs.Airport("KXMP")
	var rnav *navdb.Procedure
	for _, pr := range ap.Approaches {
		if pr.RouteType == 'R' {
			rnav = pr
		}
	}
	if err := u.Nav.LoadProcedure(nav.ProcRef{Proc: rnav, Trans: rnav.TransitionNames()[1]}); err != nil {
		t.Fatal(err)
	}
	fp := u.Nav.Plan()
	designated, reference := 0, 0
	for i := range fp.Waypoints {
		if _, use, ok := u.consAt(fp, i); ok {
			if use {
				designated++
			} else {
				reference++
			}
		}
	}
	if designated == 0 {
		t.Fatal("the approach's altitudes up to the FAF should be designated")
	}
	tapTile(u, 1, 1)
	u.top().(*fplPage).top = 2
	shot(t, u, "174-fpl-approach-alts")
}

// VertSolution is the profile for other displays: none before the top of
// descent, the deviation and required rate once descending.
func TestVertSolution(t *testing.T) {
	u := vnavUnit(t, 4000)
	yscn := u.Nav.Plan().Waypoints[1]
	u.altCons[yscn] = &altCons{kind: '@', ft: 1000, user: true}
	if ok, _, _, _ := u.VertSolution(); ok {
		t.Fatal("solution before the top of descent")
	}
	u = vnavUnit(t, 7000)
	yscn = u.Nav.Plan().Waypoints[1]
	u.altCons[yscn] = &altCons{kind: '@', ft: 1000, user: true}
	ok, dev, target, vsr := u.VertSolution()
	if !ok || dev < 500 || dev > 1000 || target != 1000 || vsr > -650 || vsr < -800 {
		t.Fatalf("solution %v dev %.0f target %.0f vsr %.0f", ok, dev, target, vsr)
	}
}

// The constraint's altitude is flown on the altimeter, so with one the
// profile goes by its reading, not the GPS altitude.
func TestVNAVUsesAltimeter(t *testing.T) {
	u := vnavUnit(t, 7000)
	yscn := u.Nav.Plan().Waypoints[1]
	u.altCons[yscn] = &altCons{kind: '@', ft: 1000, user: true}
	gps := u.vnavCompute().devFt
	s := u.state
	s.IndValid, s.IndAltFt = true, 6700
	u.Update(s)
	if d := gps - u.vnavCompute().devFt; math.Abs(d-300) > 1 {
		t.Fatalf("300 ft lower on the altimeter moved the deviation by %.0f ft", d)
	}
}
