package nav

import (
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// TestSteerRateAhead: the navigator gives the fly-by arc's turn rate a
// roll-in time ahead (2 s for a 15° arc). The rate starts before the
// steering course turns, so an autopilot is banked where the arc starts.
// It ends before the steering course stops turning, so the autopilot is
// level where the arc ends. In flight 5 at YSBK (X-Plane, 2026-12-06) the
// GFC 600 waited for the steering course to turn. It rolled in late, ran
// 0.03 NM wide of a 31° arc and overshot the final course by 14°.
func TestSteerRateAhead(t *testing.T) {
	const gs, dt = 120.0, 0.1
	want := geo.Deg(gs / 3600 / turnRadiusNM(gs, nominalBankDeg))
	ahead := 0.5 + nominalBankDeg/(2*rollRateDegS)
	for _, turn := range []float64{30, -60, 120} {
		a := &navdb.Waypoint{Ident: "AAA", Kind: navdb.Intersection, Pos: geo.LatLon{Lat: 40, Lon: -100}}
		b := &navdb.Waypoint{Ident: "BBB", Kind: navdb.Intersection, Pos: geo.Destination(a.Pos, 90, 10)}
		c := &navdb.Waypoint{Ident: "CCC", Kind: navdb.Intersection, Pos: geo.Destination(b.Pos, 90+turn, 10)}
		e := New()
		e.ActivatePlan(&FlightPlan{Waypoints: []*navdb.Waypoint{a, b, c}})
		s := State{Valid: true, Pos: geo.Destination(b.Pos, 270, 3), GSKt: gs, TrackTrue: 90, Time: time.Unix(0, 0)}
		rateOn, rateOff, turnOn, turnOff := -1.0, -1.0, -1.0, -1.0
		prev := 90.0
		for i := 0; i < 3000; i++ {
			tm := float64(i) * dt
			sol := e.Update(s)
			if !sol.SteerRateOK {
				t.Fatalf("%v° turn, %.1f s: no turn rate", turn, tm)
			}
			if r := sol.SteerRate; r != 0 {
				if math.Abs(math.Abs(r)-want) > 0.01 || (r < 0) != (turn < 0) {
					t.Fatalf("%v° turn, %.1f s: turn rate %.2f°/s, want %.2f", turn, tm, r, math.Copysign(want, turn))
				}
				if rateOn < 0 {
					rateOn = tm
				}
				rateOff = tm
			}
			if i > 0 && math.Abs(geo.Norm180(sol.SteerMag-prev)) > 0.5*dt { // turning, not the great circle's drift

				if turnOn < 0 {
					turnOn = tm
				}
				turnOff = tm
			}
			prev = sol.SteerMag
			// fly the steering course, and back to the path
			s.TrackTrue = geo.Norm360(sol.SteerMag - math.Max(-30, math.Min(30, sol.SteerXTKNM*600)))
			s.Pos = geo.Destination(s.Pos, s.TrackTrue, gs/3600*dt)
			s.Time = s.Time.Add(time.Duration(dt * float64(time.Second)))
		}
		if turnOn < 0 || rateOn < 0 {
			t.Fatalf("%v° turn: steering turned at %.1f s, turn rate at %.1f s", turn, turnOn, rateOn)
		}
		if d := turnOn - rateOn; math.Abs(d-ahead) > 0.25 {
			t.Errorf("%v° turn: the turn rate came %.1f s before the steering turned, want %.1f", turn, d, ahead)
		}
		if d := turnOff - rateOff; math.Abs(d-ahead) > 0.25 {
			t.Errorf("%v° turn: the turn rate ended %.1f s before the steering stopped turning, want %.1f", turn, d, ahead)
		}
	}
}
