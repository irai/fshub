package unit

import (
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// TestIdentWheel follows the trainer's Direct-To ident entry parked at YSBK
// (gns/checks/2026-11-24-data-entry.md), one knob turn at a time.
func TestIdentWheel(t *testing.T) {
	u := New(navdb.Demo())
	ysbk := u.DB.Find("YSBK", geo.LatLon{})[0]
	u.Update(nav.State{Valid: true, Pos: ysbk.Pos, MagVar: 12.8})
	u.Press(KeyDirect)
	d := u.overlay.(*directPage)

	// spelled: what the field holds, before Spell'N'Find completes it
	steps := []struct {
		knob    Knob
		n       int
		spelled string
		pos     int
	}{
		{RightInner, -1, "YM", 0}, // first click either way: the region seed
		{RightInner, 1, "Z", 0},   // then one character per click
		{RightInner, 1, "0", 0},   // Z -> 0
		{RightInner, 9, "9", 0},   // 0 .. 9
		{RightInner, 1, "", 0},    // 9 -> blank (drawn "+")
		{RightInner, 1, "A", 0},   // blank -> A
		{RightInner, -2, "9", 0},  // A -> blank -> 9
		{RightInner, 2, "A", 0},   // 9 -> blank -> A
		{RightOuter, 1, "A", 1},   // the large knob moves over blanks
		{RightOuter, 1, "A", 2},
		{RightInner, -1, "A_9", 2}, // a gap is kept and matches nothing
		{RightInner, 1, "A", 2},    // blank again: back to "A"
		{RightOuter, 2, "A", 4},    // last position
		{RightOuter, 1, "A", 4},    // stops there
		{RightOuter, -4, "A", 0},
		{RightInner, 24, "Y", 0}, // A .. Y, completed by Spell'N'Find
	}
	for i, s := range steps {
		u.Turn(s.knob, s.n)
		want := s.spelled
		if w := u.DB.SpellNFind(want); want != "" && w != nil {
			want = w.Ident
		}
		if d.ed.text != want || d.ed.pos != s.pos {
			t.Fatalf("step %d: turn %+d: got %q at %d, want %q at %d", i, s.n, d.ed.text, d.ed.pos, want, s.pos)
		}
	}
}

// TestSearchWheel: the facility name field opens blank on the first click
// and uses the identifier wheel with a blank between 9 and A (trainer).
func TestSearchWheel(t *testing.T) {
	u := newTestUnit(t)
	var s textSearch
	s.begin(false)
	s.turnChar(u, 1)
	if string(s.text) != "" || s.match != nil {
		t.Fatalf("first click: %q", s.text)
	}
	s.turnChar(u, -1)
	if string(s.text) != "9" {
		t.Fatalf("blank -1 = %q, want 9", s.text)
	}
	s.turnChar(u, 2)
	if string(s.text) != "A" {
		t.Fatalf("9 +2 = %q, want A", s.text)
	}
	s.move(3)
	if s.pos != 3 {
		t.Fatalf("large knob over blanks: pos %d", s.pos)
	}
}
