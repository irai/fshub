package demo

import (
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/link"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// TestNAVFliesAHold: NAV mode flies a navigator's hold, round after round,
// in the demo's wind: direct, teardrop and parallel entries, both turns.
func TestNAVFliesAHold(t *testing.T) {
	for _, tc := range []struct {
		name    string
		inbound float64 // the aircraft arrives on 100
		left    bool
	}{
		{"direct right", 100, false},
		{"direct left", 100, true},
		{"teardrop", 250, false},
		{"parallel", 310, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSim()
			start := geo.LatLon{Lat: -33.92, Lon: 150.99}
			fix := &navdb.Waypoint{Ident: "FIX", Kind: navdb.Intersection, Pos: geo.Destination(start, 100, 4)}
			e := nav.New()
			e.HoldCues = true
			e.ActivatePlan(&nav.FlightPlan{Waypoints: []*navdb.Waypoint{
				{Ident: "FROM", Kind: navdb.Intersection, Pos: start}, fix}})
			if !e.SetHold(1, nav.UserHold{Course: tc.inbound, Left: tc.left, Time: time.Minute}) {
				t.Fatal("no hold")
			}
			s.FSSet(fs.AutopilotNavHold, 0, 1)
			now := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
			in, passes, worst, last := -1, 0, 0.0, 99.0
			for i := 0; i < 4*20*60; i++ { // 20 minutes at the coupler's 4 Hz
				now = now.Add(250 * time.Millisecond)
				s.Step(250 * time.Millisecond)
				ci := s.GetCoreInstruments()
				gs, trk, _ := s.GroundVelocity()
				pos := geo.LatLon{Lat: ci.Latitude, Lon: ci.Longitude}
				sol := e.Update(nav.State{Valid: true, Pos: pos, GSKt: gs, TrackTrue: trk, AltFt: 3500, Time: now})
				s.SetGPSOutput(link.Output(sol))
				if in < 0 {
					if e.InHold() {
						in = i
					}
					continue
				}
				if i < in+4*240 {
					continue // the entry and the first turn onto the course
				}
				worst = math.Max(worst, math.Abs(sol.SteerXTKNM))
				d := geo.Distance(pos, fix.Pos)
				if d < 0.3 && last >= 0.3 {
					passes++
				}
				last = d
			}
			t.Logf("in the hold at %d s, %d passes of the fix, worst %.2f NM off the racetrack", in/4, passes, worst)
			if in < 0 || passes < 2 || worst > 0.6 {
				t.Errorf("hold not flown: in %d, passes %d, worst %.2f NM", in/4, passes, worst)
			}
		})
	}
}
