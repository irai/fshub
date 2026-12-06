package nav

import (
	"math"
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
	return directIAFRunHook(t, e, turn, goDirect, nil)
}

// directIAFRunHook is directIAFRun with onSeq called once, as the IAF
// sequences (a partner's crossfill arriving at that moment, say).
func directIAFRunHook(t *testing.T, e *Engine, turn float64, goDirect func(iaf *navdb.Waypoint), onSeq func()) (startNM, maxXTK, maxOff float64) {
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
		if onSeq != nil && e.ActiveIndex() == 2 {
			onSeq()
			onSeq = nil
			sol = m.step()
		}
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
	ap, db, pdb := kxmpShared(t)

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

// TestDirectToIAFReloadAtBisector: a partner that sequenced a moment later
// crossfills the plan back as the IAF sequences. Loading it replaces the
// plan, and the arc the unit was flying must go on: it was rebuilt from the
// plan's previous waypoint (the end of the en route plan, not connected to
// the approach), and the cross-track jumped by a mile.
func TestDirectToIAFReloadAtBisector(t *testing.T) {
	ap, db, pdb := kxmpShared(t)

	for _, turn := range []float64{60, 90, 120} {
		e := approachEngine(t, ap)
		_, xtk, off := directIAFRunHook(t, e, turn, func(iaf *navdb.Waypoint) { e.DirectTo(iaf) }, func() {
			e.Load(Resolve(e.Share().WithoutLegs(), db, pdb))
		})
		if xtk > 0.05 || off > 0.05 {
			t.Errorf("%v° turn: cross-track up to %.2f NM, %.2f NM off the leg after the reload", turn, xtk, off)
		}
	}
}

// TestPartnerAfterIAFSequenced: a partner that loads the plan after the IAF
// sequenced has no arc to roll out of. Its guidance runs on the leg from the
// IAF; it must not build an arc from the end of the en route plan.
func TestPartnerAfterIAFSequenced(t *testing.T) {
	ap, db, pdb := kxmpShared(t)

	e := approachEngine(t, ap)
	wps := e.Plan().Waypoints
	iaf, next := wps[1], wps[2]
	out := geo.Bearing(iaf.Pos, next.Pos)
	in := geo.Norm360(out - 90)
	m := newSim(t, e, geo.Destination(iaf.Pos, in+180, 15), in, 140)
	m.step()
	e.DirectTo(iaf)
	for i := 0; i < 600 && e.ActiveIndex() != 2; i++ {
		m.step()
	}
	if e.ActiveIndex() != 2 {
		t.Fatal("the IAF did not sequence")
	}
	b := New()
	b.Load(Resolve(e.Share().WithoutLegs(), db, pdb))
	if b.ActiveIndex() != 2 {
		t.Fatalf("partner active index %d", b.ActiveIndex())
	}
	for i := 0; i < 40; i++ {
		m.step()
		sol := b.Update(m.s)
		if sol.ToIdent != next.Ident {
			t.Fatalf("partner flies to %s", sol.ToIdent)
		}
		// the leg from the IAF: the aircraft rolls out onto it, never a mile off
		if math.Abs(sol.XTKNM) > 0.35 {
			t.Fatalf("step %d: partner cross-track %.2f NM", i, sol.XTKNM)
		}
	}
}
