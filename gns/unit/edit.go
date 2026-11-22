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
func (e *identEdit) turnChar(db *navdb.DB, n int) {
	if !e.editing {
		e.begin(e.text)
	}
	cur := byte('A' - 1)
	if e.pos < len(e.text) {
		cur = e.text[e.pos]
	}
	i := strings.IndexByte(identChars, cur)
	if i < 0 {
		if n > 0 {
			i = n - 1
		} else {
			i = len(identChars) + n
		}
	} else {
		i += n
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
