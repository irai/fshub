package nav

import (
	"math"
	"os"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// directIAFRun flies a direct-to the IAF (WESTT, KXMP RNAV 36) that meets
// the next leg at turn degrees, coupled to the engine's steering, and
// returns how far before WESTT the turn started, the largest cross-track
// the engine showed from the direct-to until well after the turn, and the
// largest distance from the next leg once rolled out.
func directIAFRun(t *testing.T, e *Engine, turn float64, goDirect func(iaf *navdb.Waypoint)) (startNM, maxXTK, maxOff float64) {
	t.Helper()
	wps := e.Plan().Waypoints
	iaf, next := wps[1], wps[2]
	out := geo.Bearing(iaf.Pos, next.Pos)
	in := geo.Norm360(out - turn)
	m := newSim(t, e, geo.Destination(iaf.Pos, in+180, 15), in, 140)
	m.step()
	goDirect(iaf)
	startNM = -1
	for i := 0; i < 600; i++ {
		sol := m.step()
		if math.Abs(sol.XTKNM) > maxXTK {
			maxXTK = math.Abs(sol.XTKNM)
		}
		if startNM < 0 && math.Abs(geo.Norm180(m.s.TrackTrue-in)) > 2 {
			startNM = geo.Distance(m.s.Pos, iaf.Pos)
		}
		if e.ActiveIndex() == 2 && math.Abs(geo.Norm180(m.s.TrackTrue-out)) < 1 {
			if x := math.Abs(geo.CrossTrack(iaf.Pos, next.Pos, m.s.Pos)); x > maxOff {
				maxOff = x
			}
		}
	}
	return startNM, maxXTK, maxOff
}

func approachEngine(t *testing.T, ap *navdb.AirportProcs) *Engine {
	t.Helper()
	e := New()
	e.DirectTo(ap.Airport)
	if err := e.LoadProcedure(ProcRef{Proc: findProc(t, ap.Approaches, "RNAV 36"), Trans: "WESTT"}); err != nil {
		t.Fatal(err)
	}
	if !e.ActivateApproach() {
		t.Fatal("ActivateApproach failed")
	}
	return e
}

// TestDirectToIAFTurn: a direct-to the IAF is a fly-by onto the next leg
// (PG turn anticipation): the turn starts before the fix, and after the
// waypoint sequences at the bisector the guidance stays on the same arc.
// The arc used to be rebuilt from the plan's previous waypoint (the
// airport), not the direct-to origin, and the cross-track jumped to
// 0.9 NM at the bisector.
func TestDirectToIAFTurn(t *testing.T) {
	ap := kxmp(t)
	for _, turn := range []float64{60, 90, 120} {
		e := approachEngine(t, ap)
		start, xtk, off := directIAFRun(t, e, turn, func(iaf *navdb.Waypoint) { e.DirectTo(iaf) })
		if start < 0.3 || xtk > 0.05 || off > 0.05 {
			t.Errorf("%v° turn: started %.2f NM before the IAF, cross-track up to %.2f NM, %.2f NM off the leg after",
				turn, start, xtk, off)
		}
	}
}

// TestSharedDirectToIAF: a direct-to the IAF crossfilled to a partner
// continues the partner's plan too, so it anticipates the turn. The
// partner resolves the direct-to before it builds the procedure, so it
// gets a different waypoint value for the IAF; going direct to it used to
// leave the plan, and the partner turned only at the fix.
func TestSharedDirectToIAF(t *testing.T) {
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

	a := approachEngine(t, ap)
	b := New()
	b.Load(Resolve(a.Share(), db, pdb))
	start, xtk, off := directIAFRun(t, b, 90, func(*navdb.Waypoint) {
		a.DirectTo(a.Plan().Waypoints[1])
		b.Load(Resolve(a.Share(), db, pdb))
		if b.ActiveIndex() != 1 || b.DirectTarget() == nil {
			t.Fatalf("partner: active index %d, direct %v", b.ActiveIndex(), b.DirectTarget())
		}
	})
	if start < 0.3 || xtk > 0.05 || off > 0.05 {
		t.Errorf("partner: started %.2f NM before the IAF, cross-track up to %.2f NM, %.2f NM off the leg after", start, xtk, off)
	}
}
