package nav

import (
	"math"
	"os"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// TestFlightLogYSBK flies YSBK -> YSCN -> YWOL at 317 kt (the trainer
// comparison flight, gns/checks) and logs the active leg, distance, alert and
// mode every second when GNS_FLIGHTLOG is set.
func TestFlightLogYSBK(t *testing.T) {
	verbose := os.Getenv("GNS_FLIGHTLOG") != ""
	db := navdb.Demo()
	e := New()
	plan := &FlightPlan{Waypoints: []*navdb.Waypoint{wpt(db, "YSBK"), wpt(db, "YSCN"), wpt(db, "YWOL")}}
	e.ActivatePlan(plan)
	s := State{Valid: true, Pos: plan.Waypoints[0].Pos, GSKt: 317, TrackTrue: 260 + 12.8, MagVar: 12.8, Time: time.Unix(0, 0).UTC()}
	lastTo, lastAlert, lastMode := "", "", Mode("")
	var seqDist, alertDist, nowDist float64
	nowSecs := 0
	for i := 0; i < 600; i++ {
		sol := e.Update(s)
		if sol.Mode != ModeTERM {
			t.Errorf("t=%ds mode %s; trainer stays TERM on this route", i, sol.Mode)
		}
		if sol.Alert == "Left to 158° in 10 sec" && alertDist == 0 {
			alertDist = sol.DISNM
		}
		if sol.Alert == "Left to 158° now" {
			if nowDist == 0 {
				nowDist = sol.DISNM
				if math.Round(sol.DTKMag) != 158 {
					t.Errorf("DTK at turn start %.0f, want next leg 158", sol.DTKMag)
				}
			}
			nowSecs++
		}
		if sol.ToIdent != lastTo || sol.Alert != lastAlert || sol.Mode != lastMode || (verbose && i%10 == 0) {
			if verbose {
				t.Logf("t=%3ds to=%-5s dis=%5.2f dtk=%03.0f trk=%03.0f xtk=%+.2f mode=%-4s %s alert=%q",
					i, sol.ToIdent, sol.DISNM, sol.DTKMag, sol.TRKMag, sol.XTKNM, sol.Mode, sol.ToFrom, sol.Alert)
			}
			if lastTo == "YSCN" && sol.ToIdent == "YWOL" {
				seqDist = geo.Distance(s.Pos, plan.Waypoints[1].Pos)
			}
			lastTo, lastAlert, lastMode = sol.ToIdent, sol.Alert, sol.Mode
		}
		// coupled autopilot: steer DTK with cross-track correction, standard rate
		corr := math.Max(-30, math.Min(30, -sol.XTKNM*30))
		want := geo.Norm360(sol.SteerMag + s.MagVar + corr)
		d := math.Max(-3, math.Min(3, geo.Norm180(want-s.TrackTrue)))
		s.TrackTrue = geo.Norm360(s.TrackTrue + d)
		s.Pos = geo.Destination(s.Pos, s.TrackTrue, s.GSKt/3600)
		s.Time = s.Time.Add(time.Second)
	}
	if seqDist == 0 {
		t.Fatal("never sequenced YSCN -> YWOL")
	}
	// Trainer at 317 kt: "in 10 sec" at 5.41 NM, "now" at ~4.5 NM for ~6 s,
	// sequenced mid-turn ~1.4 NM from YSCN. Ours is within 10%.
	within := func(name string, got, want, tol float64) {
		if math.Abs(got-want) > tol {
			t.Errorf("%s = %.2f NM, trainer %.2f NM (tolerance %.2f)", name, got, want, tol)
		}
	}
	within("10 s alert", alertDist, 5.41, 0.5)
	within("turn start", nowDist, 4.5, 0.45)
	within("sequencing", seqDist, 1.4, 0.2)
	if nowSecs < 5 || nowSecs > 7 {
		t.Errorf("\"now\" shown %d s, trainer ~6 s", nowSecs)
	}
	if verbose {
		t.Logf("sequenced YSCN->YWOL %.2f NM before YSCN", seqDist)
	}
}
