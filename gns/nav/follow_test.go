package nav

import (
	"math"
	"os"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// kxmpShared loads the fictional KXMP procedures for crossfill tests: the
// airport's procedures, a database with the airport, and the procedure
// database partners resolve against.
func kxmpShared(t *testing.T) (*navdb.AirportProcs, *navdb.DB, *navdb.ProcDB) {
	t.Helper()
	f, err := os.Open("../navdb/testdata/kxmp.cifp")
	if err != nil {
		t.Fatal(err)
	}
	pdb, err := navdb.LoadCIFP(f, nil)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	ap := pdb.Airport("KXMP")
	db := navdb.New()
	db.Add(ap.Airport)
	return ap, db, pdb
}

// TestLoadSamePlanKeepsState: a partner's copy of the plan this unit
// already flies is not loaded again. Every navigator crossfills its plan
// when it sequences, and loading it anew reset what the unit keeps of the
// leg being flown, here an approach downgrade, which stays for the rest of
// the approach (integrity.go).
func TestLoadSamePlanKeepsState(t *testing.T) {
	ap, db, pdb := kxmpShared(t)
	e := approachEngine(t, ap)
	plan, idx, dir := e.Plan(), e.ActiveIndex(), e.DirectTarget()
	e.aprDown = true
	e.Load(Resolve(e.Share().WithoutLegs(), db, pdb))
	if e.Plan() != plan || e.ActiveIndex() != idx || e.DirectTarget() != dir {
		t.Fatalf("plan reloaded: same plan %v, active %d (was %d), direct %v (was %v)",
			e.Plan() == plan, e.ActiveIndex(), idx, e.DirectTarget(), dir)
	}
	if !e.aprDown {
		t.Error("the approach downgrade was reset")
	}

	// a plan that differs is loaded
	sp := e.Share().WithoutLegs()
	sp.Comment = "another plan"
	e.Load(Resolve(sp, db, pdb))
	if e.Plan() == plan {
		t.Error("a different plan was not loaded")
	}
}

// TestPartnerSequencedFirst: the partner passes the IAF's bisector first
// and its plan arrives while this unit is in the same turn. The unit
// sequences as it would itself, and rolls out on the arc it was flying;
// loading the plan anew lost the arc, and the cross-track jumped.
func TestPartnerSequencedFirst(t *testing.T) {
	ap, db, pdb := kxmpShared(t)
	for _, turn := range []float64{60, 90, 120} {
		a := approachEngine(t, ap)
		b := New()
		b.Load(Resolve(a.Share().WithoutLegs(), db, pdb))
		wps := a.Plan().Waypoints
		iaf, next := wps[1], wps[2]
		out := geo.Bearing(iaf.Pos, next.Pos)
		in := geo.Norm360(out - turn)
		m := newSim(t, a, geo.Destination(iaf.Pos, in+180, 15), in, 140)
		s := m.s
		m.step()
		b.Update(s)
		a.DirectTo(iaf)
		b.Load(Resolve(a.Share().WithoutLegs(), db, pdb))
		plan := b.Plan()
		sent := false
		var maxXTK float64
		for i := 0; i < 600; i++ {
			s := m.s
			m.step() // a sees s first
			if !sent && a.ActiveIndex() == 2 {
				sent = true
				if b.ActiveIndex() != 1 {
					t.Fatalf("%v° turn: the partner sequenced first", turn)
				}
				b.Load(Resolve(a.Share().WithoutLegs(), db, pdb))
				if b.ActiveIndex() != 2 || b.DirectTarget() != nil || b.Plan() != plan {
					t.Fatalf("%v° turn: active %d, direct %v, plan reloaded %v",
						turn, b.ActiveIndex(), b.DirectTarget(), b.Plan() != plan)
				}
			}
			sol := b.Update(s)
			if x := math.Abs(sol.XTKNM); x > maxXTK {
				maxXTK = x
			}
		}
		if !sent {
			t.Fatalf("%v° turn: the IAF did not sequence", turn)
		}
		if maxXTK > 0.05 {
			t.Errorf("%v° turn: the partner's cross-track went to %.2f NM", turn, maxXTK)
		}
	}
}

// TestApproachEntry: only the approach after the destination airport has no
// leg into its first fix. A STAR's first fix (WESTX) is reached on a leg
// from the en route plan, and a STAR fix that the approach also starts at
// (WESTT, twice) has a leg into it in the STAR. The active leg crossfills
// to the right WESTT.
func TestApproachEntry(t *testing.T) {
	ap, db, pdb := kxmpShared(t)
	e := New()
	far := &navdb.Waypoint{Ident: "FAR", Kind: navdb.Intersection, Pos: geo.LatLon{Lat: 41, Lon: -99}}
	e.ActivatePlan(&FlightPlan{Waypoints: []*navdb.Waypoint{ap.Airport, far}})
	if err := e.LoadProcedure(ProcRef{Proc: ap.Arrivals[0], Trans: "WESTX"}); err != nil {
		t.Fatal(err)
	}
	if err := e.LoadProcedure(ProcRef{Proc: findProc(t, ap.Approaches, "RNAV 36"), Trans: "WESTT"}); err != nil {
		t.Fatal(err)
	}
	// KXMP FAR WESTX WESTT INTMD KXMP WESTT INTMD FAFIX RW36 3000ft MISSD MISSD
	wps := e.Plan().Waypoints
	for i, w := range wps {
		want := i == 6
		if got := e.approachEntry(i); got != want {
			t.Errorf("approachEntry(%d) %s = %v", i, w.Ident, got)
		}
	}
	for _, i := range []int{3, 4, 6, 7} { // to WESTT and INTMD in the STAR, then in the approach
		e.ActivateLeg(i)
		b := New()
		b.Load(Resolve(e.Share().WithoutLegs(), db, pdb))
		if b.ActiveIndex() != i {
			t.Errorf("leg to %s (%d) crossfilled as leg %d", wps[i].Ident, i, b.ActiveIndex())
		}
	}
}
