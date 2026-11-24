package nav

import (
	"math"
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
