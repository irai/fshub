package fs

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

// The servos' data is stopped until polled, slow while polled, fast while
// the servos drive and for ControlsLinger after, and stops once the polls
// stop; the watch timer runs only while it is not stopped.
func TestControlsPacerRate(t *testing.T) {
	var p ControlsPacer
	t0 := time.Unix(1000, 0)
	var asked []ControlsRate
	apply := func(r ControlsRate) error { asked = append(asked, r); return nil }

	if ch, _ := p.Update(t0, false, apply); ch || p.Rate() != ControlsStopped {
		t.Fatal("started before a poll")
	}
	p.Polled(t0)
	if ch, w := p.Update(t0, false, apply); !ch || !w || p.Rate() != ControlsSlow {
		t.Fatalf("first poll: changed %v watch %v rate %v", ch, w, p.Rate())
	}
	p.Polled(t0)
	p.Used(t0)
	if ch, w := p.Update(t0, false, apply); !ch || w || p.Rate() != ControlsFast {
		t.Fatalf("drive: changed %v watch %v (already watching) rate %v", ch, w, p.Rate())
	}
	t1 := t0.Add(ControlsLinger + time.Second)
	if p.Update(t1, false, apply); p.Rate() != ControlsSlow || !p.Watched() {
		t.Fatalf("after the linger: %v", p.Rate())
	}
	t2 := t0.Add(ControlsIdle + time.Second)
	if p.Update(t2, false, apply); p.Rate() != ControlsStopped || p.Watched() {
		t.Fatalf("no polls: %v", p.Rate())
	}
	if want := []ControlsRate{ControlsSlow, ControlsFast, ControlsSlow, ControlsStopped}; !slices.Equal(asked, want) {
		t.Fatalf("asked %v, want %v", asked, want)
	}

	// a polled again: the timer starts again
	p.Polled(t2)
	if _, w := p.Update(t2, false, apply); !w {
		t.Fatal("watch timer not restarted")
	}
	// a failed request is asked again next time
	fail := func(ControlsRate) error { return errors.New("no") }
	p.Used(t2)
	if ch, _ := p.Update(t2, false, fail); ch || p.Rate() != ControlsSlow {
		t.Fatalf("failed request changed the rate to %v", p.Rate())
	}
	// closing stops it without asking the simulator
	n := len(asked)
	if ch, _ := p.Update(t2, true, apply); !ch || p.Rate() != ControlsStopped || len(asked) != n {
		t.Fatalf("close: rate %v, asked %v", p.Rate(), asked[n:])
	}
}

// Apply sends an axis on its first use, on a move past the deadband and on
// a refresh; it lets go of an axis no longer used, and Release of all.
func TestControlsPacerApply(t *testing.T) {
	var p ControlsPacer
	var log []string
	send := func(axis int, v float64, takeOver bool) error {
		log = append(log, fmt.Sprintf("send %d %.3f %v", axis, v, takeOver))
		return nil
	}
	letGo := func(axis int) error { log = append(log, fmt.Sprintf("let go %d", axis)); return nil }
	t0 := time.Unix(1000, 0)
	step := func(at time.Time, in ControlInput, want ...string) {
		t.Helper()
		log = nil
		if err := p.Apply(in, at, send, letGo); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(log, want) {
			t.Fatalf("got %q, want %q", log, want)
		}
	}
	step(t0, ControlInput{UseAileron: true, Aileron: 0.5, UseTrim: true, Trim: 2},
		"send 0 0.500 true", "send 3 1.000 true") // first use takes over; clamped
	step(t0.Add(10*time.Millisecond), ControlInput{UseAileron: true, Aileron: 0.501, UseTrim: true, Trim: 1}) // inside the deadband
	step(t0.Add(20*time.Millisecond), ControlInput{UseAileron: true, Aileron: 0.6, UseTrim: true, Trim: 1},
		"send 0 0.600 false") // moved
	step(t0.Add(ControlsRefresh+20*time.Millisecond), ControlInput{UseAileron: true, Aileron: 0.6, UseTrim: true, Trim: 1},
		"send 0 0.600 true", "send 3 1.000 true") // refresh
	step(t0.Add(ControlsRefresh+30*time.Millisecond), ControlInput{UseTrim: true, Trim: 1},
		"let go 0") // aileron no longer used
	log = nil
	if err := p.Release(letGo); err != nil || !slices.Equal(log, []string{"let go 3"}) {
		t.Fatalf("release: %q %v", log, err)
	}

	// a failed send is tried again on the next call
	bad := func(int, float64, bool) error { return errors.New("down") }
	if err := p.Apply(ControlInput{UseRudder: true, Rudder: 0.3}, t0, bad, letGo); err == nil {
		t.Fatal("error lost")
	}
	step(t0, ControlInput{UseRudder: true, Rudder: 0.3}, "send 2 0.300 true")
}
