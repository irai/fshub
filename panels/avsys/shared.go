package avsys

import (
	"sync"
	"time"

	"github.com/irai/fshub/bus"
)

// Shared state. The units of one system show the same thing: a change made
// on any of them reaches the others, and reaches the simulator through the
// system's primary. Every function follows the same rules, which is what
// stops two units sending a change back and forth for ever
// (docs/network-architecture.md, "Systems for every function"):
//
//  1. Only a pilot action raises the version. Receiving a state never does.
//  2. A unit adopts only a strictly newer version.
//  3. The actuator on the gateway writes only what a new version changed.
//  4. A unit follows the simulator's read-back, except the fields it has
//     just changed, which it holds for a settle time.
//  5. A unit that joins adopts the system's state; its start-up values have
//     no version and are never adopted.
//
// Shared holds these rules for a state small enough to travel in a label
// (radios, transponder, autopilot controls). ObjectShare holds rules 1, 2
// and 5 for a state that travels as a bus object (flight plans, the GFC's
// settings).

// Version orders the changes to a system's state: a counter, then the
// address of the unit where the change was made, so two changes made at
// once settle the same way on every unit. The zero Version is "no change
// yet": a unit's start-up state.
type Version struct {
	N      uint32
	Origin bus.Addr
}

// Newer reports whether v is newer than o.
func (v Version) Newer(o Version) bool {
	if v.N != o.N {
		return v.N > o.N
	}
	return v.Origin > o.Origin
}

// IsZero reports whether v is the start-up version.
func (v Version) IsZero() bool { return v.N == 0 }

// State is a system's state that travels in a label. Fields are numbered by
// bits so that a unit can hold the ones it changed and follow the simulator
// for the rest.
type State[T any] interface {
	comparable
	// Diff returns the bits of the fields that differ from o.
	Diff(o T) uint32
	// Merge returns the state with the fields not in hold taken from the
	// read-back rb. Fields the simulator does not report (a count of
	// presses) are never taken.
	Merge(rb T, hold uint32) T
}

// SettleTime is how long a unit holds a field it changed against the
// simulator's read-back, while the change travels to the primary, the
// gateway and the simulator and comes back.
const SettleTime = 2 * time.Second

// Shared is one unit's copy of its system's state. Its methods are safe for
// concurrent use.
type Shared[T State[T]] struct {
	mu     sync.Mutex
	state  T
	ver    Version
	seen   uint32    // highest counter seen, for the next change (Lamport)
	hold   uint32    // fields held against the read-back
	holdTo time.Time // until when
}

// Get returns the state and its version.
func (s *Shared[T]) Get() (T, Version) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state, s.ver
}

// Local makes a pilot's change on this unit (rule 1): edit returns the new
// state from the current one. It raises the version when the state changed
// and reports whether it did.
func (s *Shared[T]) Local(self bus.Addr, now time.Time, edit func(T) T) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := edit(s.state)
	if next == s.state {
		return false
	}
	s.holdLocked(s.state.Diff(next), now)
	s.state = next
	s.seen++
	s.ver = Version{N: s.seen, Origin: self}
	return true
}

// Remote takes the state another unit of the system sent. It adopts it only
// when its version is strictly newer (rule 2), and never raises the
// version. It reports whether it adopted it.
func (s *Shared[T]) Remote(t T, v Version, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v.N > s.seen {
		s.seen = v.N
	}
	if v.IsZero() || !v.Newer(s.ver) {
		return false
	}
	s.holdLocked(s.state.Diff(t), now)
	s.state, s.ver = t, v
	return true
}

// Follow takes the simulator's read-back for every field this unit is not
// holding (rule 4). The version stays: following is not a change.
func (s *Shared[T]) Follow(rb T, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hold != 0 && !now.Before(s.holdTo) {
		s.hold = 0
	}
	s.state = s.state.Merge(rb, s.hold)
}

func (s *Shared[T]) holdLocked(fields uint32, now time.Time) {
	if s.hold != 0 && !now.Before(s.holdTo) {
		s.hold = 0
	}
	s.hold |= fields
	s.holdTo = now.Add(SettleTime)
}

// ObjectShare is the version bookkeeping of a state shared as a bus object
// each unit owns ("fpl", "afcs.settings"). The bus gives every Put a
// Lamport version; ObjectShare remembers the unit's own and the newest it
// adopted, so a unit takes a partner's object only when it is newer than
// both (rule 2) and does not send back what it adopted (rule 1).
type ObjectShare struct {
	mu      sync.Mutex
	mine    bus.Version // version of our last Put
	applied bus.Version // newest version adopted from a partner
}

// Put stores data as a new version of the object this unit owns: a pilot's
// change (rule 1).
func (s *ObjectShare) Put(port bus.Port, name string, schema uint16, data []byte) {
	port.Objects().Put(name, schema, data)
	if o, ok := port.Objects().Own(name); ok {
		s.mu.Lock()
		s.mine = o.Version
		s.mu.Unlock()
	}
}

// Newer reports whether v is newer than this unit's own version and
// anything it adopted.
func (s *ObjectShare) Newer(v bus.Version) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return v.Newer(s.mine) && v.Newer(s.applied)
}

// Adopt records v as adopted. It reports false when v is no longer newer
// (another version arrived while the caller worked on this one), and the
// caller then drops it.
func (s *ObjectShare) Adopt(v bus.Version) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !v.Newer(s.mine) || !v.Newer(s.applied) {
		return false
	}
	s.applied = v
	return true
}
