package nav

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// crossfill sends a's plan to b the way navbus does (JSON shape aside).
func crossfill(a, b *Engine, db *navdb.DB) { b.Load(Resolve(a.Share(), db, nil)) }

// A second Direct-To to the same waypoint restarts the course from the
// present position. The partner must follow, or the two units show
// different DTKs (seen with the demo aircraft: GTN 257°, GNS 074°).
func TestSharedDirectToRestart(t *testing.T) {
	db := navdb.Demo()
	a, b := New(), New()
	s := State{Valid: true, Pos: wpt(db, "YSSY").Pos, GSKt: 120, TrackTrue: 270, MagVar: 12.8, Time: time.Unix(0, 0).UTC()}
	a.Update(s)
	b.Update(s)
	a.DirectTo(wpt(db, "YSCN"))
	before := a.Share()
	crossfill(a, b, db)

	// fly 20 NM south, away from the course, and go Direct-To again on a
	s.Pos = geo.Destination(s.Pos, 180, 20)
	a.Update(s)
	b.Update(s)
	a.DirectTo(wpt(db, "YSCN"))
	if a.Share().Equal(before) {
		t.Fatal("restarted direct-to shares as unchanged: partners would not get it")
	}
	crossfill(a, b, db)
	sa, sb := a.Update(s), b.Update(s)
	if math.Abs(geo.Norm180(sa.DTKMag-sb.DTKMag)) > 0.1 || math.Abs(sa.XTKNM-sb.XTKNM) > 0.01 {
		t.Fatalf("sender dtk %.1f xtk %.2f, partner dtk %.1f xtk %.2f", sa.DTKMag, sa.XTKNM, sb.DTKMag, sb.XTKNM)
	}
}

// A Direct-To a plan waypoint flies from the present position, not along
// the plan leg; the partner must fly the same course and keep the plan.
func TestSharedDirectToPlanWaypoint(t *testing.T) {
	db := navdb.Demo()
	a, b := New(), New()
	s := State{Valid: true, Pos: wpt(db, "YSSY").Pos, GSKt: 120, TrackTrue: 270, MagVar: 12.8, Time: time.Unix(0, 0).UTC()}
	a.Update(s)
	b.Update(s)
	a.ActivatePlan(&FlightPlan{Waypoints: []*navdb.Waypoint{wpt(db, "YSBK"), wpt(db, "YSCN"), wpt(db, "YWOL")}})
	s.Pos = geo.Destination(s.Pos, 180, 15)
	a.Update(s)
	a.DirectTo(a.Plan().Waypoints[1])
	b.Update(s)
	crossfill(a, b, db)
	sa, sb := a.Update(s), b.Update(s)
	if !sb.DirectTo || sb.ToIdent != "YSCN" || math.Abs(geo.Norm180(sa.DTKMag-sb.DTKMag)) > 0.1 {
		t.Fatalf("sender %s dtk %.1f direct %v, partner %s dtk %.1f direct %v",
			sa.ToIdent, sa.DTKMag, sa.DirectTo, sb.ToIdent, sb.DTKMag, sb.DirectTo)
	}
	if b.ActiveIndex() != 1 {
		t.Fatalf("partner active index %d, want the plan to continue after YSCN", b.ActiveIndex())
	}
}

// Share sends displays the plan's legs with the procedures expanded and
// the active leg's index, so a PFD map can draw the magenta line on an
// approach; WithoutLegs (what partners get) leaves them out.
func TestSharedLegs(t *testing.T) {
	ap := kxmp(t)
	e := New()
	e.DirectTo(ap.Airport)
	if err := e.LoadProcedure(ProcRef{Proc: findProc(t, ap.Approaches, "RNAV 36"), Trans: "WESTT"}); err != nil {
		t.Fatal(err)
	}
	if !e.ActivateApproach() {
		t.Fatal("ActivateApproach failed")
	}
	sp := e.Share()
	var idents []string
	for _, w := range sp.Legs {
		idents = append(idents, w.Ident)
	}
	if got := strings.Join(idents, " "); got != "KXMP WESTT INTMD FAFIX RW36 3000ft MISSD MISSD" {
		t.Fatalf("legs %q", got)
	}
	if sp.ActiveLeg != e.ActiveIndex() || sp.Legs[sp.ActiveLeg].Ident != sp.Active {
		t.Fatalf("active leg %d (%s), engine %d, active %q", sp.ActiveLeg, sp.Legs[sp.ActiveLeg].Ident, e.ActiveIndex(), sp.Active)
	}
	e.ActivateLeg(5) // the missed approach climb
	next := e.Share()
	if next.Equal(sp) || next.Legs[next.ActiveLeg].Ident != "3000ft" {
		t.Fatalf("after activating the climb: active leg %d, equal %v", next.ActiveLeg, next.Equal(sp))
	}
	if w := next.WithoutLegs(); w.Legs != nil || w.ActiveLeg != 0 || w.Active != "3000ft" || len(w.Procs) != 1 {
		t.Fatalf("WithoutLegs %+v", w)
	}
}

// DropLeading removes a mirrored leg once the pilot has taken the plan
// over, keeping what the pilot added, and waits while the leg is flown.
func TestDropLeading(t *testing.T) {
	db := navdb.Demo()
	const sim = "SIM GPS LEG"
	leg := func() *FlightPlan {
		return &FlightPlan{Comment: sim, Waypoints: []*navdb.Waypoint{wpt(db, "YSBK"), wpt(db, "YSCN")}}
	}
	shared := func(e *Engine) []SharedWaypoint { return e.Share().Waypoints }

	// a direct-to off the leg: the leg goes, the direct-to stays
	e := New()
	e.ActivatePlan(leg())
	ws := shared(e)
	e.DirectTo(wpt(db, "YSHW"))
	if removed, wait := e.DropLeading(ws, sim); !removed || wait {
		t.Fatalf("direct-to off the leg: removed %v wait %v", removed, wait)
	}
	if e.Plan() != nil || e.DirectTarget() == nil || e.DirectTarget().Ident != "YSHW" {
		t.Fatalf("plan %v direct %v, want no plan and direct YSHW", e.Plan(), e.DirectTarget())
	}

	// waypoints added after the leg: wait while the leg is flown, then
	// keep only the pilot's waypoints
	e = New()
	e.ActivatePlan(leg())
	ws = shared(e)
	e.InsertWaypoint(2, wpt(db, "YWOL"))
	e.InsertWaypoint(3, wpt(db, "YSHW"))
	if _, wait := e.DropLeading(ws, sim); !wait {
		t.Fatal("dropped the leg being flown")
	}
	e.ActivateLeg(2) // YSCN-YWOL: still starts at the leg
	if _, wait := e.DropLeading(ws, sim); !wait {
		t.Fatal("dropped the FROM waypoint of the active leg")
	}
	e.ActivateLeg(3) // YWOL-YSHW
	if removed, wait := e.DropLeading(ws, sim); !removed || wait {
		t.Fatalf("past the leg: removed %v wait %v", removed, wait)
	}
	fp := e.Plan()
	if len(fp.Waypoints) != 2 || fp.Waypoints[0].Ident != "YWOL" || e.ActiveIndex() != 1 || fp.Comment != "" {
		t.Fatalf("plan %v active %d comment %q, want YWOL YSHW active 1, no comment", fp.Waypoints, e.ActiveIndex(), fp.Comment)
	}

	// a plan that is not the mirrored leg is left alone
	e = New()
	e.ActivatePlan(&FlightPlan{Waypoints: []*navdb.Waypoint{wpt(db, "YSBK"), wpt(db, "YSCN")}})
	if removed, wait := e.DropLeading(ws, sim); removed || wait {
		t.Fatal("changed the pilot's own plan")
	}
}

// An approach whose first fix is also in the en route plan (ESGID in the
// RNAV 11C Z at YSBK: RAKSO ESGID PILAK YSBK, then the approach from ESGID).
// Activate Approach is a direct-to the approach's own ESGID. A partner that
// resolved it by ident took the en route ESGID, so the plan continued to
// PILAK, and the primary unit steered the autopilot toward PILAK until the
// aircraft reached the fix.
func TestSharedDirectToIAFAlsoEnRoute(t *testing.T) {
	ap, db, pdb := kxmpShared(t)
	probe := New()
	probe.DirectTo(ap.Airport)
	if err := probe.LoadProcedure(ProcRef{Proc: findProc(t, ap.Approaches, "RNAV 36"), Trans: "WESTT"}); err != nil {
		t.Fatal(err)
	}
	var iaf *navdb.Waypoint
	for _, w := range probe.Plan().Waypoints {
		if probe.Plan().Leg(w) != nil {
			iaf = w
			break
		}
	}
	if iaf == nil || iaf.Ident != "WESTT" {
		t.Fatalf("first approach waypoint %v", iaf)
	}

	a, b := New(), New()
	a.ActivatePlan(&FlightPlan{Waypoints: []*navdb.Waypoint{
		pw("OUTSD", iaf.Pos.Lat-0.2, iaf.Pos.Lon-0.2),
		pw(iaf.Ident, iaf.Pos.Lat, iaf.Pos.Lon),
		pw("AFTER", iaf.Pos.Lat+0.1, iaf.Pos.Lon+0.2),
		ap.Airport}})
	if err := a.LoadProcedure(ProcRef{Proc: findProc(t, ap.Approaches, "RNAV 36"), Trans: "WESTT"}); err != nil {
		t.Fatal(err)
	}
	if !a.ActivateApproach() {
		t.Fatal("ActivateApproach failed")
	}
	if l := a.Plan().Leg(a.Plan().Waypoints[a.ActiveIndex()]); l == nil {
		t.Fatalf("sender: active index %d is not an approach waypoint", a.ActiveIndex())
	}

	b.Load(Resolve(a.Share().WithoutLegs(), db, pdb))
	if b.ActiveIndex() != a.ActiveIndex() {
		t.Fatalf("partner active index %d, sender %d: the partner flies the en route %s", b.ActiveIndex(), a.ActiveIndex(), iaf.Ident)
	}
	if d := b.DirectTarget(); d == nil || b.Plan().Leg(d) == nil {
		t.Fatalf("partner direct-to %v is not the approach's waypoint", d)
	}

	// the same for an active leg that is not a direct-to
	a.ActivateLeg(a.ActiveIndex())
	b.Load(Resolve(a.Share().WithoutLegs(), db, pdb))
	if b.ActiveIndex() != a.ActiveIndex() {
		t.Fatalf("partner active leg %d, sender %d", b.ActiveIndex(), a.ActiveIndex())
	}
}
