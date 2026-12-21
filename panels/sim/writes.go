package sim

import (
	"errors"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/irai/fshub/fs"
)

// Write coalescing. Panels may be chatty (a fast knob spin, a throttle
// lever sending every few milliseconds), but the simulator should see as
// few writes as give the same result. The sim panel merges writes to one
// variable that arrive within coalesceWindow:
//
//   - steps (SIM_INC) add up, so +1 +1 -1 +1 is two steps up;
//   - sets (SIM_SET) of a level, such as a throttle or a heading bug, keep
//     only the latest value.
//
// The first write of a burst goes out at once, so a single click has no
// delay. Later writes in the window go out together when it closes. Sets
// that are actions (swap, toggle, ident) are never merged: two swaps must
// both happen.

// coalesceWindow is how long writes to one variable are merged.
var coalesceWindow = 30 * time.Millisecond

// maxSteps bounds one SIM_INC, so a bad value can't send thousands of
// events.
const maxSteps = 50

// levelVars are the variables whose SIM_SET value is a level: a newer value
// replaces an older one.
var levelVars = map[string]bool{
	"THROTTLE": true, "MIXTURE": true, "PROPELLER_PITCH": true, "FLAPS": true, "SPOILERS": true,
	"HEADING_BUG": true, "AP_ALTITUDE": true, "AP_VERTICAL_SPEED": true, "AP_AIRSPEED": true,
	"BARO_SETTING_MB": true, "NAV_OBS": true, "COM_RADIO_STANDBY_SET": true, "TRANSPONDER": true,
}

// steps turns a SIM_INC value into a whole number of steps.
func steps(v float32) int {
	n := int(math.Round(float64(v)))
	switch {
	case n == 0 && v > 0:
		n = 1
	case n == 0 && v < 0:
		n = -1
	}
	return max(-maxSteps, min(maxSteps, n))
}

type writeKey struct {
	id    int // fs.Variable ID
	index uint32
}

type pendingWrite struct {
	v     fs.Variable
	steps int     // inc: steps not sent yet
	value float32 // set: the latest value
	dirty bool    // set: value not sent yet
}

// writeQueue holds the open coalescing windows.
type writeQueue struct {
	sim fs.FlightSimulatorInterface

	mu      sync.Mutex
	incs    map[writeKey]*pendingWrite
	sets    map[writeKey]*pendingWrite
	lastErr time.Time
}

func (p *Panel) writes() *writeQueue {
	p.wqOnce.Do(func() {
		p.wq = &writeQueue{sim: p.Sim, incs: map[writeKey]*pendingWrite{}, sets: map[writeKey]*pendingWrite{}}
	})
	return p.wq
}

// set writes a level now, or merges it into an open window.
func (q *writeQueue) set(v fs.Variable, index uint32, value float32) error {
	if !levelVars[v.Name] {
		return q.sim.FSSet(v, index, value)
	}
	k := writeKey{v.ID, index}
	q.mu.Lock()
	if w := q.sets[k]; w != nil {
		w.value, w.dirty = value, true
		q.mu.Unlock()
		return nil
	}
	q.sets[k] = &pendingWrite{v: v}
	q.mu.Unlock()
	err := q.sim.FSSet(v, index, value)
	if errors.Is(err, fs.ErrUnsupported) {
		// no window: the next write must be refused too, not merged
		q.mu.Lock()
		delete(q.sets, k)
		q.mu.Unlock()
		return err
	}
	time.AfterFunc(coalesceWindow, func() { q.flushSet(k, index) })
	return err
}

func (q *writeQueue) flushSet(k writeKey, index uint32) {
	q.mu.Lock()
	w := q.sets[k]
	delete(q.sets, k)
	q.mu.Unlock()
	if w != nil && w.dirty {
		q.report(q.sim.FSSet(w.v, index, w.value))
	}
}

// inc sends the first step now and merges the rest into an open window.
func (q *writeQueue) inc(v fs.Variable, index uint32, n int) error {
	if n == 0 {
		return nil
	}
	k := writeKey{v.ID, index}
	q.mu.Lock()
	if w := q.incs[k]; w != nil {
		w.steps += n
		q.mu.Unlock()
		return nil
	}
	first := 1
	if n < 0 {
		first = -1
	}
	q.incs[k] = &pendingWrite{v: v, steps: n - first}
	q.mu.Unlock()
	err := q.sim.FSInc(v, index, float32(first))
	if errors.Is(err, fs.ErrUnsupported) {
		q.mu.Lock()
		delete(q.incs, k)
		q.mu.Unlock()
		return err
	}
	time.AfterFunc(coalesceWindow, func() { q.flushInc(k, index) })
	return err
}

func (q *writeQueue) flushInc(k writeKey, index uint32) {
	q.mu.Lock()
	w := q.incs[k]
	delete(q.incs, k)
	q.mu.Unlock()
	if w == nil {
		return
	}
	n, dir := w.steps, float32(1)
	if n < 0 {
		n, dir = -n, -1
	}
	n = min(n, maxSteps)
	for i := 0; i < n; i++ {
		if err := q.sim.FSInc(w.v, index, dir); err != nil {
			q.report(err)
			return
		}
	}
}

// report logs a failed delayed write, at most every 10 s.
func (q *writeQueue) report(err error) {
	if err == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if time.Since(q.lastErr) < 10*time.Second {
		return
	}
	q.lastErr = time.Now()
	slog.Error("sim: writing to the simulator", "error", err)
}
