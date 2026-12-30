package avsys

import (
	"testing"
	"time"

	"github.com/irai/fshub/bus"
)

// pair is a two-field state: a and b are read back from the simulator.
type pair struct{ a, b int }

func (p pair) Diff(o pair) (m uint32) {
	if p.a != o.a {
		m |= 1
	}
	if p.b != o.b {
		m |= 2
	}
	return m
}

func (p pair) Merge(rb pair, hold uint32) pair {
	if hold&1 == 0 {
		p.a = rb.a
	}
	if hold&2 == 0 {
		p.b = rb.b
	}
	return p
}

func TestVersionOrder(t *testing.T) {
	for _, c := range []struct {
		v, o Version
		want bool
	}{
		{Version{2, 1}, Version{1, 9}, true},
		{Version{1, 9}, Version{2, 1}, false},
		{Version{3, 5}, Version{3, 4}, true}, // same counter: the higher address
		{Version{3, 4}, Version{3, 4}, false},
		{Version{}, Version{}, false},
	} {
		if got := c.v.Newer(c.o); got != c.want {
			t.Errorf("%v newer than %v: %v, want %v", c.v, c.o, got, c.want)
		}
	}
}

// A change made on one unit is adopted by the other once, and sending the
// adopted copy back starts nothing: the loop the rules exist to stop.
func TestSharedNoLoop(t *testing.T) {
	now := time.Unix(1000, 0)
	var a, b Shared[pair]
	const addrA, addrB bus.Addr = 10, 11

	if !a.Local(addrA, now, func(p pair) pair { p.a = 5; return p }) {
		t.Fatal("the change was not taken")
	}
	sa, va := a.Get()
	if va != (Version{1, addrA}) {
		t.Fatalf("version %v, want {1 %d}", va, addrA)
	}
	if !b.Remote(sa, va, now) {
		t.Fatal("B did not adopt A's change")
	}
	sb, vb := b.Get()
	if sb != sa || vb != va {
		t.Fatalf("B has %v %v, want %v %v", sb, vb, sa, va)
	}
	// B sends what it has: A already has that version
	if a.Remote(sb, vb, now) {
		t.Fatal("A adopted its own change back")
	}
	// and again the other way
	if b.Remote(sa, va, now) {
		t.Fatal("B adopted the same version twice")
	}
	// a change with no effect is not a change
	if a.Local(addrA, now, func(p pair) pair { return p }) {
		t.Fatal("an edit that changed nothing raised the version")
	}
	// B's next change is newer than anything it has seen
	b.Local(addrB, now, func(p pair) pair { p.b = 7; return p })
	if _, v := b.Get(); v != (Version{2, addrB}) {
		t.Fatalf("B's version %v, want {2 %d}", v, addrB)
	}
}

// A unit that joins has no version: its start-up state is never adopted,
// and it adopts the system's.
func TestSharedJoin(t *testing.T) {
	now := time.Unix(1000, 0)
	var old, joiner Shared[pair]
	old.Local(1, now, func(pair) pair { return pair{3, 4} })
	js, jv := joiner.Get()
	if old.Remote(js, jv, now) {
		t.Fatal("the system adopted a joining unit's start-up state")
	}
	os, ov := old.Get()
	if !joiner.Remote(os, ov, now) {
		t.Fatal("the joining unit did not adopt the system's state")
	}
}

// Two changes at once: both units end on the higher version.
func TestSharedSimultaneous(t *testing.T) {
	now := time.Unix(1000, 0)
	var a, b Shared[pair]
	a.Local(10, now, func(p pair) pair { p.a = 1; return p })
	b.Local(11, now, func(p pair) pair { p.a = 2; return p })
	sa, va := a.Get()
	sb, vb := b.Get()
	a.Remote(sb, vb, now)
	b.Remote(sa, va, now)
	ga, _ := a.Get()
	gb, _ := b.Get()
	if ga != gb || ga.a != 2 {
		t.Fatalf("A %v, B %v: want both at the higher address's change", ga, gb)
	}
}

// The read-back is followed, except for a field just changed, which is held
// for the settle time. Following never raises the version.
func TestSharedFollow(t *testing.T) {
	now := time.Unix(1000, 0)
	var s Shared[pair]
	s.Follow(pair{1, 2}, now)
	if got, v := s.Get(); got != (pair{1, 2}) || !v.IsZero() {
		t.Fatalf("after following: %v %v", got, v)
	}
	s.Local(5, now, func(p pair) pair { p.a = 9; return p })
	// the simulator has not caught up with a, and b changed in the simulator
	s.Follow(pair{1, 3}, now.Add(time.Second))
	if got, _ := s.Get(); got != (pair{9, 3}) {
		t.Fatalf("while settling: %v, want {9 3}", got)
	}
	// the simulator refused the change: its value wins after the settle time
	s.Follow(pair{1, 3}, now.Add(SettleTime+time.Millisecond))
	got, v := s.Get()
	if got != (pair{1, 3}) {
		t.Fatalf("after settling: %v, want {1 3}", got)
	}
	if v != (Version{1, 5}) {
		t.Fatalf("following changed the version to %v", v)
	}
}

func TestObjectShare(t *testing.T) {
	var s ObjectShare
	v1 := bus.Version{Lamport: 1, Instance: 7}
	v2 := bus.Version{Lamport: 2, Instance: 7}
	if !s.Newer(v1) || !s.Adopt(v1, 3) {
		t.Fatal("a first version was not adopted")
	}
	if s.Newer(v1) || s.Adopt(v1, 3) {
		t.Fatal("the same version was adopted twice")
	}
	if !s.Adopt(v2, 3) {
		t.Fatal("a newer version was not adopted")
	}
	if s.Adopt(v1, 3) {
		t.Fatal("an older version was adopted after a newer one")
	}
}
