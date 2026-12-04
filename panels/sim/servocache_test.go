package sim

import (
	"path/filepath"
	"testing"
	"time"
)

type titled struct{ title string }

// flushWait waits for the saves under way, without starting one.
func (k *servoKeeper) flushWait() { k.wg.Wait() }

func (t *titled) AircraftTitle() string { return t.title }

// The gateway keeps what the servos learn by aircraft: the next flight in
// that aircraft starts with its roll and trim figures, another aircraft
// starts from the defaults, and going back finds them again.
func TestServoKeepsLearnedByAircraft(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "servo")
	sim := &titled{title: "Dakota"}
	now := time.Now()
	fly := func(loop *servoLoop) *servoKeeper {
		k := newServoKeeper(newServoStore(dir), sim, loop)
		now = now.Add(time.Minute)
		k.check(now)
		return k
	}
	def := DefaultServoGains().RollPower

	// first flight: nothing known; the servos learn, and it is kept
	loop := newServoLoop(DefaultServoGains())
	k := fly(loop)
	if v := loop.learned(); v.RollPower != def || v.TrimPower != 1 {
		t.Fatalf("first flight starts from %+v, want the defaults", v)
	}
	loop.rollPower, loop.lrn.n, loop.trimPower = 126, 5, 2.25
	now = now.Add(time.Minute)
	k.check(now) // not engaged: saved at once
	k.flush()

	// next flight, a new gateway: it starts from what was learned
	loop = newServoLoop(DefaultServoGains())
	k = fly(loop)
	if v := loop.learned(); v.RollPower != 126 || v.Rolls != 5 || v.TrimPower != 2.25 {
		t.Fatalf("second flight starts from %+v, want what the first learned", v)
	}

	// another aircraft: the defaults, not the Dakota's figures
	sim.title = "Seminole"
	now = now.Add(time.Minute)
	k.check(now)
	if v := loop.learned(); v.RollPower != def || v.Rolls != 0 || v.TrimPower != 1 {
		t.Fatalf("a new aircraft starts from %+v, want the defaults", v)
	}
	loop.rollPower, loop.lrn.n = 60, 2
	// and back: each aircraft has its own
	sim.title = "Dakota"
	now = now.Add(time.Minute)
	k.check(now)
	k.flush()
	if v := loop.learned(); v.RollPower != 126 {
		t.Fatalf("back in the first aircraft it starts from %+v", v)
	}
	if v, ok, err := newServoStore(dir).load("Seminole"); err != nil || !ok || v.RollPower != 60 {
		t.Fatalf("the second aircraft's figures: %+v %v %v", v, ok, err)
	}

	// nothing is written while the servos fly; the disengagement saves
	loop.engaged = 1
	loop.rollPower = 140
	now = now.Add(10 * time.Minute)
	k.check(now)
	k.flushWait()
	if v, _, _ := newServoStore(dir).load("Dakota"); v.RollPower != 126 {
		t.Fatalf("saved while engaged: %+v", v)
	}
	loop.engaged = 0
	now = now.Add(time.Minute)
	k.check(now)
	k.flushWait()
	if v, _, _ := newServoStore(dir).load("Dakota"); v.RollPower != 140 {
		t.Fatalf("not saved on disengagement: %+v", v)
	}

	// figures no servo could have learned are not believed
	loop.setLearned(servoLearned{RollPower: 5000, TrimPower: -3}, true)
	if v := loop.learned(); v.RollPower != def || v.TrimPower != 1 {
		t.Fatalf("bad figures gave %+v, want the defaults", v)
	}

	// no folder, or a simulator that does not name its aircraft: nothing kept
	if newServoKeeper(newServoStore(""), sim, loop) != nil || newServoKeeper(newServoStore(dir), struct{}{}, loop) != nil {
		t.Fatal("a keeper with nothing to keep")
	}
}
