package avsys

import (
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/cockpit"
)

// Unit is one panel's membership of a system whose state travels in a
// command label: COM n, NAV n, XPDR n, the controls of AP n. It holds the
// panel's copy of the state and keeps the shared-state rules (Shared), so a
// panel cannot break them:
//
//   - Edit is a pilot's change. It raises the version.
//   - Tick adopts a newer copy from the other units of the system, follows
//     the simulator's read-back, and sends this unit's copy.
//
// The unit never knows whether it is the primary: it always sends, and the
// gateway takes the primary's (the first unit in).
type Unit[T State[T]] struct {
	fn       string
	encode   func(T, Version, bool) []byte
	decode   func([]byte) (T, Version)
	readback func(bus.Port, int) (T, bool)

	shared Shared[T]

	mu      sync.Mutex
	port    bus.Port
	primary bool // latched from the avsys object
	known   bool // the unit has its system's state (Known)
}

// NewComUnit, NewNavUnit, NewXpdrUnit and NewAPCUnit make a unit of each
// function.
func NewComUnit() *Unit[Radio] {
	return &Unit[Radio]{fn: COM, encode: encodeRadio, decode: DecodeRadio, readback: ComReadback}
}

func NewNavUnit() *Unit[Radio] {
	return &Unit[Radio]{fn: NAV, encode: encodeRadio, decode: DecodeRadio, readback: NavReadback}
}

func NewXpdrUnit() *Unit[Xpdr] {
	return &Unit[Xpdr]{fn: XPDR, encode: encodeXpdr, decode: DecodeXpdr, readback: XpdrReadback}
}

func NewAPCUnit() *Unit[APCtl] {
	return &Unit[APCtl]{fn: APC, encode: encodeAPCtl, decode: DecodeAPCtl, readback: APCReadback}
}

// Function returns the unit's function.
func (u *Unit[T]) Function() string { return u.fn }

// Describe adds the unit's role and labels to its panel's descriptor.
func (u *Unit[T]) Describe(d *bus.Descriptor) {
	if !d.HasRole(Role(u.fn)) {
		d.Roles = append(d.Roles, Role(u.fn))
	}
	l := Command(u.fn)
	d.Publishes = append(d.Publishes, bus.LabelRate{Label: l, MaxHz: labels.Info(l).MaxHz})
	d.Subscribes = append(d.Subscribes, l)
}

// Start connects the unit to the bus (call from the panel's Run).
func (u *Unit[T]) Start(port bus.Port) {
	u.mu.Lock()
	u.port = port
	u.mu.Unlock()
	port.Subscribe(Command(u.fn))
	Watch(port)
}

func (u *Unit[T]) getPort() bus.Port {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.port
}

// System returns the number of the system this unit is on (1 before
// Start).
func (u *Unit[T]) System() int {
	port := u.getPort()
	if port == nil {
		return 1
	}
	return NumberOf(cockpit.Current(port), port.Descriptor().Name(), u.fn)
}

// Direct reports whether the gateway knows nothing of this function's
// systems (a gateway from before them). The panel then writes to the
// simulator with SIM_* commands, as panels did before systems.
func (u *Unit[T]) Direct() bool {
	port := u.getPort()
	if port == nil {
		return false
	}
	sp, ok := simPanel(port.Directory())
	if !ok {
		return false
	}
	for _, c := range sp.Desc.Caps {
		if a, ok := ParseCap(c); ok && a.Fn == u.fn {
			return false
		}
	}
	return true
}

// Known reports whether the unit has its system's state yet: the
// simulator's read-back has arrived, or another unit's copy, or the system
// is one the aircraft does not have, whose state lives in its units only. A
// change relative to the state (a knob step, a swap, a mode key) made
// before that would start from nothing, so Controls drops it, as it drops
// everything before Start.
func (u *Unit[T]) Known() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.known
}

// State returns the unit's copy of its system's state.
func (u *Unit[T]) State() T {
	s, _ := u.shared.Get()
	return s
}

// Edit makes a pilot's change: f returns the new state from the current
// one. It reports whether the state changed. Before Start it does nothing.
func (u *Unit[T]) Edit(f func(T) T) bool {
	port := u.getPort()
	if port == nil {
		return false
	}
	if !u.shared.Local(port.Addr(), time.Now(), f) {
		return false
	}
	u.publish(port)
	return true
}

// Tick adopts a newer state from the other units of the system, follows
// the simulator's read-back and sends this unit's copy. Call it several
// times a second.
func (u *Unit[T]) Tick(now time.Time) {
	port := u.getPort()
	if port == nil {
		return
	}
	prof, d := cockpit.Current(port), port.Directory()
	me, n := port.Addr(), u.System()
	known := false
	for _, p := range d.ByRole(Role(u.fn)) {
		if p.Addr == me || Number(prof, p, u.fn) != n {
			continue
		}
		s, ok := port.Latest(Command(u.fn), p.Addr)
		if !ok || s.Status != bus.Normal || now.Sub(s.At) > MaxAge(u.fn) {
			continue
		}
		st, v := u.decode(s.Rec)
		known = u.shared.Remote(st, v, now) || known
	}
	if rb, ok := u.readback(port, n); ok {
		u.shared.Follow(rb, now)
		known = true
	} else if _, gw := simPanel(d); gw {
		if _, ok := AircraftSystem(d, u.fn, n); !ok && !u.Direct() {
			// a system inside fshub only; before the gateway's sim panel is
			// known it may yet be the aircraft's, with a read-back coming
			known = true
		}
	}
	if known {
		u.mu.Lock()
		u.known = true
		u.mu.Unlock()
	}
	// remember being the primary while the gateway is away or has not
	// chosen yet, so the next gateway keeps this unit
	if a, ok := ActiveUnit(port, u.fn, n); ok {
		u.mu.Lock()
		u.primary = a == me
		u.mu.Unlock()
	}
	u.publish(port)
}

func (u *Unit[T]) publish(port bus.Port) {
	s, v := u.shared.Get()
	u.mu.Lock()
	primary := u.primary
	u.mu.Unlock()
	port.Publish(Command(u.fn), bus.Normal, u.encode(s, v, primary))
}

// Follower is the consumer's side of a system: an actuator on the gateway,
// or a flight control system taking its control heads' modes. It follows
// the system's primary and reports each change once (rule 3): when the
// primary's version moves past the last one acted on.
type Follower[T State[T]] struct {
	have bool
	last T
	ver  Version
}

// Seen reports whether the follower has seen a state from a primary yet.
func (f *Follower[T]) Seen() bool { return f.have }

// Next reports a change to act on: the system's primary sent a version
// newer than the last one acted on. old is the primary's state just before
// it: between changes the primary follows the simulator's read-back, and a
// change is a change to that. Compared with the state last acted on, AP
// pressed after the autopilot was switched off at the unit would be no
// change, and lost.
// For the first version seen, old is own, the consumer's own state: a
// gateway that has just started compares with the simulator itself, so a
// change made while there was no gateway still arrives and one already
// made is not made again. A unit nobody has changed (version zero) only
// follows, and is never acted on.
func (f *Follower[T]) Next(port bus.Port, fn string, n int, now time.Time, decode func([]byte) (T, Version), own T) (old, cur T, ok bool) {
	src, ok := ActiveUnit(port, fn, n)
	if !ok {
		return old, cur, false
	}
	sig, ok := port.Latest(Command(fn), src)
	if !ok || sig.Status != bus.Normal || now.Sub(sig.At) > MaxAge(fn) {
		return old, cur, false
	}
	st, v := decode(sig.Rec)
	if !f.have {
		f.have, f.last, f.ver = true, st, v
		return own, st, !v.IsZero()
	}
	if !v.Newer(f.ver) {
		if v == f.ver {
			f.last = st
		}
		return old, cur, false
	}
	old = f.last
	f.last, f.ver = st, v
	return old, st, true
}

// PrimaryLatch remembers whether a unit that sends its own command label
// (a navigator, a flight control system) is its system's primary, for the
// primary flag in that label. It keeps the last answer while the gateway is
// away or has not chosen yet.
type PrimaryLatch struct {
	mu      sync.Mutex
	primary bool
}

// Update reads the gateway's choice for the system the panel is on and
// returns whether the panel is the primary.
func (l *PrimaryLatch) Update(port bus.Port, fn string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := NumberOf(cockpit.Current(port), port.Descriptor().Name(), fn)
	if a, ok := ActiveUnit(port, fn, n); ok {
		l.primary = a == port.Addr()
	}
	return l.primary
}
