package instructor

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/panels/failures"
)

// when is the choice "Fail it": at once or later.
type when int

const (
	whenNow when = iota
	whenAlt
	whenFix
	whenSurprise
)

// armed is a failure that waits for its moment. It lives in this panel only,
// so it is gone when the panel is turned off; a failure in effect is not.
type armed struct {
	id, name string // as failures.Fail takes it, and what to call it
	when     when

	alt   float64 // whenAlt
	above bool    // the aircraft was above alt when this was set

	fix     string // whenFix
	pos     geo.LatLon
	nearest float64 // the least distance so far, NM

	mins int           // whenSurprise: within this many minutes
	left time.Duration // what is left of it
}

// What counts as being at a fix: within fixAtNM of it, or past it, which is
// moving away after being within fixNearNM.
const (
	fixAtNM   = 0.3
	fixNearNM = 2.0
	fixAwayNM = 0.2
)

// text is when it fails, for its row.
func (a armed) text() string {
	switch a.when {
	case whenAlt:
		return fmt.Sprintf("At %.0f ft", a.alt)
	case whenFix:
		return "At " + a.fix
	}
	return fmt.Sprintf("Within %d min", a.mins)
}

// due reports whether its moment has come. dt is the time since the last
// call. A paused simulator stops the clock.
func (a *armed) due(now aircraftNow, dt time.Duration) bool {
	if now.paused || !now.ok {
		return false
	}
	switch a.when {
	case whenAlt:
		return a.above && now.altFt <= a.alt || !a.above && now.altFt >= a.alt
	case whenFix:
		d := geo.Distance(now.pos, a.pos)
		a.nearest = math.Min(a.nearest, d)
		return d <= fixAtNM || a.nearest <= fixNearNM && d > a.nearest+fixAwayNM
	}
	a.left -= dt
	return a.left <= 0
}

// pend is a failure just set or restored here that the bus does not show
// yet, so a tap shows at once.
type pend struct {
	st    bus.Status
	until time.Time
}

// pendFor is how long a tap is believed over the bus.
const pendFor = 3 * time.Second

// failState is the Failures page's choices and the failures waiting.
type failState struct {
	when    when
	alt     float64 // 0 until chosen
	fix     string  // "": the next fix
	mins    int
	waiting []armed
	pending map[string]pend // by failures ID
	unit    bus.Addr        // the selected panel
}

func (f *failState) init() { f.mins, f.pending = 5, map[string]pend{} }

// waits is the failure waiting under id.
func (f *failState) waits(id string) (armed, bool) {
	for _, a := range f.waiting {
		if a.id == id {
			return a, true
		}
	}
	return armed{}, false
}

// cancel takes id off the waiting failures.
func (f *failState) cancel(id string) {
	keep := f.waiting[:0]
	for _, a := range f.waiting {
		if a.id != id {
			keep = append(keep, a)
		}
	}
	f.waiting = keep
}

// due takes the failures whose moment has come off the list.
func (f *failState) due(now aircraftNow, dt time.Duration) []armed {
	var out []armed
	keep := f.waiting[:0]
	for _, a := range f.waiting {
		if a.due(now, dt) {
			out = append(out, a)
		} else {
			keep = append(keep, a)
		}
	}
	f.waiting = keep
	return out
}

// overlay puts what was just set here over what the hosts report.
func (f *failState) overlay(set failures.Set, now time.Time) {
	for id, pe := range f.pending {
		if now.After(pe.until) {
			delete(f.pending, id)
			continue
		}
		if t, ok := failures.ParseTarget(id); ok {
			if pe.st == bus.Normal {
				delete(set, t)
			} else {
				set[t] = pe.st
			}
		}
	}
}

func (f *failState) overlayItem(it *failures.Item, now time.Time) {
	if pe, ok := f.pending[it.ID]; ok && it.Sim() {
		it.Failed = pe.st != bus.Normal
	}
}

// send fails or restores id now. t is used when id is "". The caller holds
// mu.
func (p *Panel) send(t failures.Target, id, name string, failed bool) {
	st := bus.Normal
	if failed {
		st = bus.FailureWarning
	}
	if id == "" {
		id = t.ID()
	}
	p.fail.cancel(id)
	p.sendStatus(id, st, func(ctx context.Context, port bus.Port) error { return failures.Fail(ctx, port, id, failed) })
}

// sendStatus runs fn, which sets id to st, and shows it as done meanwhile.
func (p *Panel) sendStatus(id string, st bus.Status, fn func(context.Context, bus.Port) error) {
	p.fail.pending[id] = pend{st, time.Now().Add(pendFor)}
	p.mAt = time.Time{}
	p.do("", func(ctx context.Context, port bus.Port) (string, error) {
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		err := fn(cctx, port)
		if err != nil {
			p.mu.Lock()
			delete(p.fail.pending, id)
			p.mu.Unlock()
		}
		return "", err
	})
}

// tap is a click on something that can fail: a failed one is restored, a
// waiting one is called off, and any other fails when the page says.
func (p *Panel) tap(id, name string, failed bool) {
	if failed {
		p.send(failures.Target{}, id, name, false)
		return
	}
	if _, ok := p.fail.waits(id); ok {
		p.fail.cancel(id)
		p.changed()
		return
	}
	p.failWhen(id, name)
}

// failWhen fails id when the page says.
func (p *Panel) failWhen(id, name string) {
	a := armed{id: id, name: name, when: p.fail.when}
	now := p.now()
	switch a.when {
	case whenNow:
		p.send(failures.Target{}, id, name, true)
		return
	case whenAlt:
		a.alt = p.failAlt()
		a.above = now.altFt > a.alt
		if !now.ok {
			p.say(true, "No position yet, so no altitude to wait for.")
			return
		}
	case whenFix:
		fx, ok := p.failFix()
		if !ok {
			p.say(true, "There is no fix ahead. Load a flight plan in a navigator.")
			return
		}
		a.fix, a.pos, a.nearest = fx.Ident, fx.Pos, math.Inf(1)
	case whenSurprise:
		a.mins = p.fail.mins
		a.left = time.Duration(rand.Int64N(int64(time.Duration(a.mins) * time.Minute)))
	}
	p.fail.cancel(id)
	p.fail.waiting = append(p.fail.waiting, a)
	p.changed()
}

// restoreAll restores every failure in effect and calls off those waiting.
// The caller holds mu.
func (p *Panel) restoreAll() {
	p.fail.waiting, p.fail.pending = nil, map[string]pend{}
	p.do("", func(ctx context.Context, port bus.Port) (string, error) {
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		_, set := failures.Hosts(port, port.Directory().List(), nil)
		p.mu.Lock()
		for t := range p.m.set { // also one the hosts do not report yet
			set[t] = bus.FailureWarning
		}
		p.mu.Unlock()
		if err := failures.RestoreAll(cctx, port, set); err != nil {
			return "", err
		}
		p.mu.Lock()
		for t := range set {
			p.fail.pending[t.ID()] = pend{bus.Normal, time.Now().Add(pendFor)}
		}
		p.mu.Unlock()
		return "Everything is restored.", nil
	})
}
