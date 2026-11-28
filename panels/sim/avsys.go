package sim

import (
	"context"
	"maps"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
)

// Avsys lists the aircraft's systems (GPS 1, AP 1) as capabilities and
// decides which unit drives each one (panels/avsys): the first unit on the
// system to send its commands, until it stops; then the next one sending.
// It publishes the answer as the object "avsys". The order is kept in
// memory only: a new gateway after a failover rebuilds it from the units
// still sending.
type Avsys struct{}

// activeMaxAge is how long a unit may go without sending its commands and
// stay active. Navigators send NAV_SOLUTION at 5 Hz, flight control systems
// SERVO_CMD at 25 Hz.
const activeMaxAge = time.Second

// aircraftSystems lists the systems a simulator handler has:
//   - GPS 1, replaced: the coupler drives the simulator's GPS and CDI
//     course (gns/link) on every simulator;
//   - AP 1, replaced when the servos can fly (fs.FlightControls), and
//     synced when the aircraft has an autopilot of its own (every
//     simulator but the demo aircraft, fs.AutopilotDisplay).
func aircraftSystems(h fs.FlightSimulatorInterface) []avsys.Aircraft {
	out := []avsys.Aircraft{{Fn: avsys.GPS, N: 1, Modes: []avsys.Mode{avsys.Replace}}}
	ap := avsys.Aircraft{Fn: avsys.AP, N: 1}
	if _, ok := h.(fs.FlightControls); ok {
		ap.Modes = append(ap.Modes, avsys.Replace)
	}
	if _, ok := h.(fs.AutopilotDisplay); !ok {
		ap.Modes = append(ap.Modes, avsys.Sync)
	}
	return append(out, ap)
}

// Describe implements Extension.
func (Avsys) Describe(d *bus.Descriptor) {
	d.Owns = append(d.Owns, bus.ObjectSchema{Name: avsys.ObjName, Min: avsys.Schema, Max: avsys.Schema})
}

// DescribeSim implements SimDescriber: the aircraft's systems as
// capabilities.
func (a Avsys) DescribeSim(p *Panel, d *bus.Descriptor) {
	a.Describe(d)
	for _, s := range aircraftSystems(p.Sim) {
		d.Caps = append(d.Caps, s.Cap())
	}
}

// Run implements Extension.
func (Avsys) Run(ctx context.Context, p *Panel, port bus.Port) {
	systems := aircraftSystems(p.Sim)
	for _, s := range systems {
		port.Subscribe(avsys.Command(s.Fn))
	}
	r := newArbiter()
	port.Objects().Put(avsys.ObjName, avsys.Schema, avsys.Active{}.Encode())
	tk := time.NewTicker(200 * time.Millisecond)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tk.C:
			if r.step(port, systems, now) {
				port.Objects().Put(avsys.ObjName, avsys.Schema, r.active.Encode())
			}
		}
	}
}

// arbiter keeps, for each system, when each sending unit started sending,
// and the active unit.
type arbiter struct {
	since  map[string]map[bus.Addr]time.Time
	active avsys.Active
}

func newArbiter() *arbiter {
	return &arbiter{since: map[string]map[bus.Addr]time.Time{}, active: avsys.Active{}}
}

// step works out the active units. It reports whether they changed.
func (r *arbiter) step(port bus.Port, systems []avsys.Aircraft, now time.Time) bool {
	d := port.Directory()
	prof := cockpit.Current(port)
	next := avsys.Active{}
	for _, s := range systems {
		key := avsys.Key(s.Fn, s.N)
		since := r.since[key]
		if since == nil {
			since = map[bus.Addr]time.Time{}
			r.since[key] = since
		}
		sending := map[bus.Addr]bool{}
		for _, u := range avsys.Units(d, prof, s.Fn, s.N) {
			if sig, ok := port.Latest(avsys.Command(s.Fn), u.Addr); ok && now.Sub(sig.At) < activeMaxAge {
				sending[u.Addr] = true
				if _, ok := since[u.Addr]; !ok {
					since[u.Addr] = now
				}
			}
		}
		// a unit that stopped goes to the back of the queue
		for a := range since {
			if !sending[a] {
				delete(since, a)
			}
		}
		if cur, ok := r.active[key]; ok && sending[cur] {
			next[key] = cur
			continue
		}
		var best bus.Addr
		for a, t := range since {
			if best == 0 || t.Before(since[best]) || t.Equal(since[best]) && a < best {
				best = a
			}
		}
		if best != 0 {
			next[key] = best
		}
	}
	if maps.Equal(next, r.active) {
		return false
	}
	r.active = next
	return true
}
