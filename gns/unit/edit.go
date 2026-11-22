package unit

import (
	"strings"

	"github.com/irai/fshub/gns/navdb"
)

const identChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// identEdit is the waypoint identifier entry used on WPT, Direct-To and FPL
// pages: the small right knob selects the character under the cursor, the
// large right knob moves between characters, and Spell'N'Find completes the
// identifier from the database as it is spelled.
type identEdit struct {
	text    string // shown identifier (completed)
	pos     int
	editing bool
	kinds   []navdb.Kind
	match   *navdb.Waypoint
}

func (e *identEdit) begin(cur string) {
	e.text = cur
	e.pos = 0
	e.editing = true
	e.match = nil
}

func (e *identEdit) cancel() { e.editing = false }

// turnChar rotates the character at the cursor by n and completes the ident.
//
// Observed on the trainer: the first click on a completely blank identifier
// does not start at "A" but at a seeded letter ("Y" when parked at YSBK).
// We seed with the first letter of the nearest airport, which reproduces
// that observation; the exact rule is unconfirmed (see gns/checks).
func (e *identEdit) turnChar(u *Unit, n int) {
	db := u.DB
	if !e.editing {
		e.begin(e.text)
	}
	cur := byte('A' - 1)
	if e.pos < len(e.text) {
		cur = e.text[e.pos]
	}
	i := strings.IndexByte(identChars, cur)
	switch {
	case i >= 0:
		i += n
	case e.pos == 0 && e.text == "" && u.seedChar() != 0:
		// blank field: the first click lands on the seed letter, further
		// clicks in the same turn move on from it
		i = strings.IndexByte(identChars, u.seedChar()) + n - sign(n)
	case n > 0:
		i = n - 1 // blank character: first clockwise click is "A"
	default:
		i = len(identChars) + n
	}
	i = (i%len(identChars) + len(identChars)) % len(identChars)
	prefix := padTo(e.text, e.pos)[:e.pos] + string(identChars[i])
	e.match = db.SpellNFind(prefix, e.kinds...)
	if e.match != nil {
		e.text = e.match.Ident
	} else {
		e.text = prefix
	}
}

func sign(n int) int {
	if n < 0 {
		return -1
	}
	return 1
}

// seedChar is the letter a blank identifier starts from: the first letter of
// the nearest airport, or 0 when none is known.
func (u *Unit) seedChar() byte {
	if n := u.nearest[navdb.Airport]; len(n) > 0 && n[0].W.Ident != "" {
		return n[0].W.Ident[0]
	}
	return 0
}

// move moves the character cursor; returns false when it can't move.
func (e *identEdit) move(n int) bool {
	if !e.editing {
		return false
	}
	p := e.pos + n
	if p < 0 || p > 4 || p > len(e.text) {
		return false
	}
	e.pos = p
	return true
}

// resolve returns the waypoint for the entered ident (exact match), or nil.
func (e *identEdit) resolve(u *Unit) *navdb.Waypoint {
	if e.match != nil && e.match.Ident == e.text {
		return e.match
	}
	for _, w := range u.DB.Find(e.text, u.state.Pos) {
		if len(e.kinds) == 0 || kindIn(w.Kind, e.kinds) {
			return w
		}
	}
	return nil
}

func kindIn(k navdb.Kind, ks []navdb.Kind) bool {
	for _, x := range ks {
		if x == k {
			return true
		}
	}
	return false
}

func padTo(s string, n int) string {
	for len(s) < n {
		s += "_"
	}
	return s
}
