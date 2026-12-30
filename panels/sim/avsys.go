package sim

import (
	"context"
	"maps"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
)

// Avsys lists the aircraft's systems (GPS 1, AP 1) as capabilities and
// decides which unit drives each one (panels/avsys): the first unit on the
// system to send its commands, until it stops; then the next one sending.
// For an autopilot it is the unit the pilot switches on (arbiter.engaged).
// It publishes the answer as the object "avsys". The order is kept in
// memory only: a new gateway after a failover rebuilds it from the units
// still sending.
type Avsys struct{}

// electGrace is how long a gateway that has just started waits before it
// takes a unit that does not say it was the primary. A unit that was the
// primary under the last gateway says so in its command label and is taken
// at once, so the primary survives a gateway failover; the wait gives that
// unit's label time to arrive before another unit is taken in its place.
var electGrace = 1500 * time.Millisecond

// aircraftSystems lists the systems a simulator handler has:
//   - GPS 1, replaced: the coupler drives the simulator's GPS and CDI
//     course (gns/link) on every simulator;
//   - AP 1, replaced when the servos can fly (fs.FlightControls), and
//     synced when the aircraft has an autopilot of its own (every
//     simulator but the demo aircraft, fs.AutopilotDisplay);
//   - the COM and NAV radios and the transponder the handler says the
//     aircraft has (fs.SystemsReporter), synced by the actuators;
//   - AUDIO 1 when the handler can set the audio panel (fs.AudioPanel).
func aircraftSystems(h fs.FlightSimulatorInterface) []avsys.Aircraft {
	out := []avsys.Aircraft{{Fn: avsys.GPS, N: 1, Modes: []avsys.Mode{avsys.Replace}}}
	ap := avsys.Aircraft{Fn: avsys.AP, N: 1}
	if _, ok := h.(fs.FlightControls); ok {
		ap.Modes = append(ap.Modes, avsys.Replace)
	}
	if _, ok := h.(fs.AutopilotDisplay); !ok {
		ap.Modes = append(ap.Modes, avsys.Sync)
	}
	out = append(out, ap)
	// AP 1's controls: the mode keys and references of whatever flies AP 1
	// (actuators.go). Every simulator takes them: the demo aircraft's
	// test pilot flies the modes the mode variables select.
	out = append(out, avsys.Aircraft{Fn: avsys.APC, N: 1, Modes: []avsys.Mode{avsys.Sync}})
	// the systems the actuators drive (actuators.go): fshub sends the
	// device its settings and reads its state back
	// the handler says how many of each the aircraft has; without that,
	// what the simulators' variables reach
	n := fs.AircraftSystems{COM: 2, NAV: 2, XPDR: 1}
	if r, ok := h.(fs.SystemsReporter); ok {
		n = r.AircraftSystems()
	}
	sync := []avsys.Mode{avsys.Sync}
	for _, f := range []struct {
		fn    string
		count int
	}{{avsys.COM, n.COM}, {avsys.NAV, n.NAV}, {avsys.XPDR, n.XPDR}} {
		for i := 1; i <= f.count; i++ {
			out = append(out, avsys.Aircraft{Fn: f.fn, N: i, Modes: sync})
		}
	}
	if _, ok := h.(fs.AudioPanel); ok {
		out = append(out, avsys.Aircraft{Fn: avsys.AUDIO, N: 1, Modes: sync})
	}
	return out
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
	port.Subscribe(labels.APShared)
	servo := port.Subscribe(labels.ServoCmd)
	r := newArbiter(time.Now())
	port.Objects().Put(avsys.ObjName, avsys.Schema, avsys.Active{}.Encode())
	tk := time.NewTicker(200 * time.Millisecond)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case sig := <-servo:
			r.watch(sig, time.Now())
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
	start  time.Time // when this gateway's arbiter started

	engagement map[string]avsys.Version // the last one seen, for each AP system
	flying     map[bus.Addr]time.Time   // since when a unit has driven the roll or pitch axis
}

// watch takes each SERVO_CMD as it comes, not one per step: an autopilot
// switched off and on again between two steps must count as having been off.
func (r *arbiter) watch(sig bus.Signal, now time.Time) {
	if labels.DecodeServoCmd(sig.Rec).Engage&(labels.AxisRoll|labels.AxisPitch) == 0 {
		delete(r.flying, sig.Src)
	} else if _, ok := r.flying[sig.Src]; !ok {
		r.flying[sig.Src] = now
	}
}

// apSettle is how long the primary may have been flying when another unit
// is made the primary: it takes an engagement made on another unit too, and
// flies it until the gateway has looked.
const apSettle = time.Second

// engaged returns the unit to make the primary of AP system n: the one the
// pilot has just switched the autopilot on at, or cur. The autopilot must
// have been off: an engagement that turns up while cur flies (two parts of
// a network joining) never takes the aircraft from it.
func (r *arbiter) engaged(port bus.Port, n int, key string, cur bus.Addr, sending map[bus.Addr]bool, now time.Time) bus.Addr {
	since, flies := r.flying[cur]
	last := r.engagement[key]
	e := avsys.Engagement(port, n, now)
	r.engagement[key] = e
	// a gateway that has just started does not know what is new
	if !e.Newer(last) || now.Sub(r.start) < electGrace || !sending[e.Origin] || flies && now.Sub(since) >= apSettle {
		return cur
	}
	return e.Origin
}

func newArbiter(now time.Time) *arbiter {
	return &arbiter{since: map[string]map[bus.Addr]time.Time{}, active: avsys.Active{}, start: now,
		engagement: map[string]avsys.Version{}, flying: map[bus.Addr]time.Time{}}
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
		was := map[bus.Addr]bool{} // says it was the primary under the last gateway
		for _, u := range avsys.Units(d, prof, s.Fn, s.N) {
			if sig, ok := port.Latest(avsys.Command(s.Fn), u.Addr); ok && now.Sub(sig.At) < avsys.MaxAge(s.Fn) {
				sending[u.Addr] = true
				was[u.Addr] = avsys.WasPrimary(s.Fn, sig.Rec)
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
			if s.Fn == avsys.AP {
				cur = r.engaged(port, s.N, key, cur, sending, now)
			}
			next[key] = cur
			continue
		}
		// the first unit in; a unit that was the primary under the last
		// gateway comes before any other, and until the grace has passed
		// only such a unit is taken
		var best bus.Addr
		for a, t := range since {
			switch {
			case best == 0, was[a] && !was[best]:
				best = a
			case was[a] != was[best]:
			case t.Before(since[best]), t.Equal(since[best]) && a < best:
				best = a
			}
		}
		if best != 0 && (was[best] || now.Sub(r.start) >= electGrace) {
			next[key] = best
		}
	}
	if maps.Equal(next, r.active) {
		return false
	}
	r.active = next
	return true
}
