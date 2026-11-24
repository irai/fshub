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
