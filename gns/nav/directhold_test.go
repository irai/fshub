package nav

import (
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// TestDirectHoldOffPlan: a direct-to off the plan with a hold leaves the plan
// alone, enters the hold, stays in it, and a partner that loads it flies it
// too (trainer: the strip shows the hold after the waypoint, the flight plan
// does not change).
func TestDirectHoldOffPlan(t *testing.T) {
	db := navdb.New()
	ws := lineWpts()
	x := &navdb.Waypoint{Ident: "XXX", Kind: navdb.Intersection, Pos: geo.Destination(ws[0].Pos, 90, 12), MagVar: math.NaN()}
	for _, w := range append(lineWpts(), x) {
		db.Add(w)
	}
	e, p := New(), New()
	e.HoldCues, p.HoldCues = true, true
	e.ActivatePlan(&FlightPlan{Waypoints: ws})
	m := newSim(t, e, ws[0].Pos, 90, 150)
	m.step()
	e.DirectToHold(x, UserHold{Course: 270, Time: time.Minute}) // arriving on 090: a parallel or teardrop entry
	if got := planIdents(e.Plan()); got != "AAA, BBB, CCC, DDD" || e.ActiveIndex() != -1 {
		t.Fatalf("plan %s, active %d", got, e.ActiveIndex())
	}
	if h := e.MapHolds(); len(h) != 1 || h[0].Index != -1 || h[0].Active || h[0].Entry == nil {
		t.Fatalf("holds to draw before the fix: %+v", h)
	}
	in, maxXTK := -1, 0.0
	for i := 0; i < 1200; i++ {
		sol := m.step()
		if e.InHold() && in < 0 {
			in = i
		}
		if i%5 == 0 {
			if sp := e.Share(); !p.Share().Equal(sp) {
				p.Load(Resolve(sp, db, nil))
			}
		}
		p.Update(e.last)
		if in >= 0 && i > in+3 {
			if sol.OBSAnnun != "SUSP" || !e.InHold() || !p.InHold() {
				t.Fatalf("%d s: %q, in the hold %v, partner %v", i, sol.OBSAnnun, e.InHold(), p.InHold())
			}
			if i > in+30 {
				maxXTK = math.Max(maxXTK, math.Abs(sol.SteerXTKNM))
			}
		}
	}
	if in < 0 {
		t.Fatal("never held")
	}
	if maxXTK > 0.6 {
		t.Errorf("steering error %.2f NM", maxXTK)
	}
	if h := e.MapHolds(); len(h) != 1 || !h[0].Active || h[0].Entry != nil {
		t.Errorf("holds to draw in the hold: %+v", h)
	}
	e.PressOBS()
	if sol := m.step(); sol.OBSAnnun != "" {
		t.Errorf("after UNSUSP %q", sol.OBSAnnun)
	}
	// another direct-to forgets the hold
	e.DirectTo(ws[2])
	if e.InHold() || e.DirectHold() != nil {
		t.Error("the hold outlived its direct-to")
	}
	if to := m.step().ToIdent; to != "CCC" {
		t.Errorf("TO %s", to)
	}
}

// TestDirectHoldOnPlan: on the plan the hold goes in the plan (trainer).
func TestDirectHoldOnPlan(t *testing.T) {
	e := New()
	ws := lineWpts()
	e.ActivatePlan(&FlightPlan{Waypoints: ws})
	m := newSim(t, e, ws[0].Pos, 0, 150)
	m.step()
	e.DirectToHold(ws[2], UserHold{Course: 10, Time: time.Minute})
	if got := planIdents(e.Plan()); got != "AAA, BBB, CCC, (CCC), DDD" || e.ActiveIndex() != 2 || e.DirectTarget() != ws[2] {
		t.Fatalf("plan %s, active %d", got, e.ActiveIndex())
	}
	if h := e.MapHolds(); len(h) != 1 || h[0].Index != 3 {
		t.Errorf("holds to draw %+v", h)
	}
}
