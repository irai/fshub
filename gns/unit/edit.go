package unit

import (
	"strings"

	"github.com/irai/fshub/gns/navdb"
)

// identChars is the character wheel of identifier, name and search fields,
// in the order the small right knob steps through it (trainer): A to Z, 0 to
// 9, then a blank, then A again. Turning the other way runs backwards, so
// one click anticlockwise from a blank gives "9".
const identChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// wheelBlank is the blank slot's index on the wheel, after "9".
const wheelBlank = len(identChars)

// gapChar marks a blank position inside an identifier being spelled
// ("Y_9"). Trailing blanks are dropped.
const gapChar = '_'

// identMaxLen is the number of character positions of an identifier field.
const identMaxLen = 5

// wheelIndex returns c's slot on the character wheel; anything that is not a
// letter or digit (blank, gap, end of text) is the blank slot.
func wheelIndex(c byte) int {
	if i := strings.IndexByte(identChars, c); i >= 0 {
		return i
	}
	return wheelBlank
}

// wheelTurn steps a wheel slot by n clicks, wrapping round.
func wheelTurn(i, n int) int {
	m := len(identChars) + 1
	return ((i+n)%m + m) % m
}

// identEdit is the waypoint identifier entry used on WPT, Direct-To and FPL
// pages: the small right knob selects the character under the cursor, the
// large right knob moves between characters, and Spell'N'Find completes the
// identifier from the database as it is spelled.
type identEdit struct {
	text    string // shown identifier (completed); gapChar marks a blank inside it
	pos     int
	editing bool
	turned  bool // a character has been turned since begin
	kinds   []navdb.Kind
	match   *navdb.Waypoint
}

func (e *identEdit) begin(cur string) {
	e.text = cur
	e.pos = 0
	e.editing = true
	e.turned = false
	e.match = nil
}

func (e *identEdit) cancel() { e.editing = false }

// turnChar rotates the character at the cursor by n and completes the ident.
//
// Trainer (gns/checks/2026-11-24-data-entry.md):
//   - The first click, either way, on a blank identifier enters the ICAO
//     region of the present position ("YM" parked at YSBK) and completes it
//     like any spelling ("YM" VOR); the cursor stays on the first character.
//   - The wheel is A-Z, 0-9, blank. A blank at the cursor ends the
//     identifier there; one before other characters leaves a gap ("Y_9"),
//     which matches nothing.
//   - Characters after the cursor are replaced by Spell'N'Find's completion
//     of the characters up to the cursor, or dropped when nothing matches.
func (e *identEdit) turnChar(u *Unit, n int) {
	if !e.editing {
		e.begin(e.text)
	}
	if n == 0 {
		return
	}
	first := !e.turned
	e.turned = true
	if first && e.text == "" && e.pos == 0 {
		if seed := u.seedIdent(); seed != "" {
			e.complete(u, seed)
			return
		}
	}
	cur := byte(0)
	if e.pos < len(e.text) {
		cur = e.text[e.pos]
	}
	i := wheelTurn(wheelIndex(cur), n)
	prefix := padTo(e.text, e.pos)[:e.pos]
	if i != wheelBlank {
		prefix += string(identChars[i])
	}
	e.complete(u, strings.TrimRight(prefix, string(gapChar)))
}

// complete sets the field to Spell'N'Find's completion of prefix, or to the
// prefix itself when nothing matches.
func (e *identEdit) complete(u *Unit, prefix string) {
	e.match = nil
	if prefix != "" && !strings.ContainsRune(prefix, gapChar) {
		// a partial airport starts its fetch now, so its name can show
		e.match = u.DB.CompleteKnown(u.DB.SpellNearest(prefix, u.Nav.LookupRef(), e.kinds...), u.Procs)
	}
	if e.match != nil {
		e.text = e.match.Ident
	} else {
		e.text = prefix
	}
}

// seedIdent is what the first click on a blank identifier enters: the ICAO
// region of the nearest intersection (the trainer gives "YM" at YSBK, the
// region of the Sydney area fixes), else the first letter of the nearest
// airport, else nothing (the click then starts the wheel at "A").
func (u *Unit) seedIdent() string {
	if n := u.nearest.List(navdb.Intersection); len(n) > 0 && isICAORegion(n[0].W.Region) {
		return n[0].W.Region
	}
	if n := u.nearest.List(navdb.Airport); len(n) > 0 && n[0].W.Ident != "" {
		return n[0].W.Ident[:1]
	}
	return ""
}

// isICAORegion reports whether s looks like a two-character ICAO region code
// ("YM", "K2"), as earth_fix.dat gives, rather than an ISO region ("AU-NSW").
func isICAORegion(s string) bool {
	return len(s) == 2 && s[0] >= 'A' && s[0] <= 'Z' &&
		(s[1] >= 'A' && s[1] <= 'Z' || s[1] >= '0' && s[1] <= '9')
}

func sign(n int) int {
	if n < 0 {
		return -1
	}
	return 1
}

// move moves the character cursor over the five positions of the field,
// blank ones included (trainer); returns false when it can't move.
func (e *identEdit) move(n int) bool {
	if !e.editing {
		return false
	}
	p := e.pos + n
	if p < 0 || p >= identMaxLen {
		return false
	}
	e.pos = p
	return true
}

// resolve returns the waypoint for the entered ident (exact match), or nil.
// An airport the database lacks is fetched from the simulator's navigation
// database (navdb.FindOrFetch); resolve runs on ENT, not on each character.
func (e *identEdit) resolve(u *Unit) *navdb.Waypoint {
	var procs *navdb.ProcDB
	if len(e.kinds) == 0 || kindIn(navdb.Airport, e.kinds) {
		procs = u.Procs
	}
	if e.match != nil && e.match.Ident == e.text {
		// a partial airport from the simulator's list: its name and runways
		e.match = u.DB.Complete(e.match, procs)
		return e.match
	}
	for _, w := range u.DB.FindOrFetch(e.text, u.Nav.LookupRef(), procs) {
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
