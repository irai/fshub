package aiinstructor

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/irai/fshub/gns/geo"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// The debrief keeps how the plate was flown for the page's graphs: the
// plate's fixes laid out from its end, its descent path, the aircraft once a
// second with what was off the profile there, and each finding at the
// point it was said. None of it is in the saved debrief.
func TestProfile(t *testing.T) {
	f := plateFlight(t, Step{Plate: "app", MinAltFt: 1200}, State{Pos: on(xIA, xIF, 1), AltFt: 4000})
	f.fly(22, nil)
	f.st.Pos, f.st.AltFt = on(xIA, xIF, 5.02), 3500
	f.fly(1, nil)
	f.st.Pos, f.st.AltFt = on(xIF, xFF, 5.02), 2400
	f.fly(1, nil)
	// on the final approach, on the path 3 NM out, then 0.4 NM right of
	// the track at 2.5 NM, long enough for the instructor to say it
	f.st.Pos, f.st.AltFt = on(xFF, xRW, 2), 1705
	f.fly(3, nil)
	f.st.Pos, f.st.AltFt = geo.Destination(on(xFF, xRW, 2.5), 90, 0.4), 1546
	f.fly(11, nil)
	f.st.Pos = on(xFF, xRW, 5.02)
	f.fly(2, nil)
	if !f.m.Done() {
		t.Fatal("the lesson did not end at the missed approach point")
	}

	d := f.m.Debrief(f.now)
	if len(d.Profiles) != 1 {
		t.Fatalf("profiles = %d", len(d.Profiles))
	}
	p := d.Profiles[0]
	if p.End != "RW35" || p.Kind != PlateApproach || len(p.Fixes) != 4 {
		t.Fatalf("profile = %q %q, %d fixes", p.End, p.Kind, len(p.Fixes))
	}
	// laid out from RW35: XMPIA 5 NM west and 10 south, 15 NM along the legs
	for i, want := range []struct{ x, y, dist float64 }{{-5, -10, 15}, {0, -10, 10}, {0, -5, 5}, {0, 0, 0}} {
		fx := p.Fixes[i]
		if !near(fx.X, want.x, 0.02) || !near(fx.Y, want.y, 0.02) || !near(fx.Dist, want.dist, 0.02) {
			t.Errorf("fix %s at %.3f,%.3f %.3f NM along, want %v", fx.Ident, fx.X, fx.Y, fx.Dist, want)
		}
	}
	if !p.Fixes[2].FAF || !p.Fixes[3].MAP || p.Fixes[0].MinFt != 4500 || p.Fixes[3].MaxFt != 750 {
		t.Errorf("fixes = %+v", p.Fixes)
	}
	// the 3 degree path from RW35 at 750 ft, 2342 ft at XMPFF: under its
	// 2400 ft, so no level part
	if len(p.Path) != 1 || len(p.Path[0]) != 2 || p.Path[0][0] != [2]float64{5, 2342} || p.Path[0][1] != [2]float64{0, 750} {
		t.Fatalf("path = %v", p.Path)
	}

	// the first point is 1 NM along the first leg: 14 NM from the end, held
	// to the lesson's 1 NM before the final approach fix
	if pt := p.Points[0]; !near(pt.Dist, 14, 0.02) || pt.AltFt != 4000 || pt.XtkLim != 1 || pt.FloorFt != 3500 {
		t.Fatalf("first point = %+v", pt)
	}
	var off *ProfilePoint
	for i := range p.Points {
		if q := &p.Points[i]; q.Xtk > 0.3 {
			off = q
		}
	}
	// the path is at its altitude 2.53 NM from RW35, the distance the
	// monitor checks it at
	if off == nil || !near(off.Xtk, 0.4, 0.01) || off.XtkLim != 0.3 || !near(off.Dist, 2.5, 0.02) ||
		!near(off.PathFt, 1556, 2) || off.PathLim != 100 || off.FloorFt != 1200 || strings.Join(off.Off, ",") != KindTrack {
		t.Fatalf("point off the track = %+v", off)
	}
	if len(p.Notes) != 1 || p.Notes[0].Kind != KindTrack || !strings.Contains(p.Notes[0].Text, "0.4 miles right") ||
		strings.Join(p.Points[p.Notes[0].I].Out, ",") != KindTrack {
		t.Fatalf("notes = %+v", p.Notes)
	}

	b, _ := json.Marshal(d)
	if strings.Contains(string(b), "RW35") || strings.Contains(string(b), `"points"`) {
		t.Fatalf("the saved debrief holds the plate: %s", b)
	}
}

// Two steps on one plate make one profile of the whole plate, with a run
// for each step, and the distances run on along it.
func TestProfileSteps(t *testing.T) {
	l := &Lesson{ID: "t", Title: "Test", Plates: map[string]Plate{"app": testPlate}, Parts: []Part{{ID: "p", Title: "Part", Steps: []Step{
		{ID: "a", Title: "Initial", Plate: "app", PlateTo: "XMPFF"},
		{ID: "b", Title: "Final", Plate: "app", PlateFrom: "XMPFF"},
	}}}}
	if err := l.check(); err != nil {
		t.Fatal(err)
	}
	f := newFlight(t, l, State{Pos: on(xIF, xFF, 1), AltFt: 3000})
	f.m.Plates = func(p Plate) (*PlateData, bool, error) {
		d, err := BuildPlate(testProcs(), p)
		return d, true, err
	}
	f.fly(3, nil)
	f.st.Pos = on(xIF, xFF, 5.02)
	f.fly(2, nil)
	f.st.Pos, f.st.AltFt = on(xFF, xRW, 1), 2000
	f.fly(3, nil)

	d := f.m.Debrief(f.now)
	if len(d.Profiles) != 1 || len(d.Profiles[0].Fixes) != 4 {
		t.Fatalf("profiles = %+v", d.Profiles)
	}
	pts := d.Profiles[0].Points
	first, last := pts[0], pts[len(pts)-1]
	if first.Run != 1 || !near(first.Dist, 9, 0.02) || last.Run != 2 || !near(last.Dist, 4, 0.02) || last.XtkLim != 0.3 {
		t.Fatalf("first %+v, last %+v", first, last)
	}
}
