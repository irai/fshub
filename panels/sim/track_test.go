package sim

import (
	"testing"

	"github.com/irai/fshub/panels/sim/simtest"
)

// velSim is a simulator that reports ground speed and track itself.
type velSim struct {
	*simtest.FakeSim
	gs, trk float64
	ok      bool
}

func (v *velSim) GroundVelocity() (float64, float64, bool) { return v.gs, v.trk, v.ok }

// The sim panel publishes the simulator's own ground speed and track, not
// values worked out from successive positions.
func TestTrackPrefersSimValues(t *testing.T) {
	s := &velSim{FakeSim: simtest.New(), gs: 122, trk: 288, ok: true}
	p := &Panel{Sim: s, done: make(chan struct{})}
	p.gs, p.trk = 90, 10 // what position differencing would have given
	if gs, trk := p.Track(); gs != 122 || trk != 288 {
		t.Fatalf("Track = %v kt %v°, want 122 kt 288°", gs, trk)
	}
	s.ok = false // no value yet: fall back to the derived one
	if gs, trk := p.Track(); gs != 90 || trk != 10 {
		t.Fatalf("fallback Track = %v kt %v°, want 90 kt 10°", gs, trk)
	}
}

// A stopped aircraft's track is noise (X-Plane's hpath turns at random), so
// below 2 kt the sim panel publishes the true heading: the navigators'
// track-up maps and track fields stay still on the ground.
func TestTrackStoppedIsHeading(t *testing.T) {
	s := &velSim{FakeSim: simtest.New(), ok: true}
	s.CI.HeadingIndicatorTrue = 165
	p := &Panel{Sim: s, done: make(chan struct{})}
	for _, noise := range []float64{12, 250, 97, 331} {
		s.gs, s.trk = 0.3, noise
		if gs, trk := p.Track(); gs != 0.3 || trk != 165 {
			t.Fatalf("stopped, sim track %v°: Track = %v kt %v°, want 0.3 kt 165°", noise, gs, trk)
		}
	}
	s.gs, s.trk = 2.5, 170 // taxiing: the sim's track again
	if _, trk := p.Track(); trk != 170 {
		t.Fatalf("taxiing: track %v°, want 170°", trk)
	}
	s.ok = false // derived values stopped: also the heading
	p.gs, p.trk = 0.1, 300
	if _, trk := p.Track(); trk != 165 {
		t.Fatalf("derived, stopped: track %v°, want 165°", trk)
	}
}
