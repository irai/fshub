package g1000

import (
	"image/color"
	"strings"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/efis"
)

// entry is a waypoint identifier being spelled with the FMS knobs (PG
// 5.5, 5.6): the small knob picks the character at the cursor, the large
// knob moves the cursor. As each character is entered the field completes
// the identifier from the database (spell'n'find).
type entry struct {
	text  []byte
	pos   int
	kinds []navdb.Kind
}

// entryChars are the characters the small knob steps through.
const entryChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// newEntry starts an entry with the first small knob turn n.
func newEntry(n int, kinds ...navdb.Kind) *entry {
	e := &entry{kinds: kinds}
	e.small(n)
	return e
}

// small steps the character at the cursor by n.
func (e *entry) small(n int) {
	if n == 0 {
		return
	}
	for len(e.text) <= e.pos {
		e.text = append(e.text, ' ')
	}
	c := e.text[e.pos]
	i := strings.IndexByte(entryChars, c)
	switch {
	case i < 0 && n > 0:
		i = n - 1
	case i < 0:
		i = len(entryChars) + n
	default:
		i += n
	}
	i = ((i % len(entryChars)) + len(entryChars)) % len(entryChars)
	e.text[e.pos] = entryChars[i]
	e.text = e.text[:e.pos+1] // characters after the cursor are completed, not typed
}

// large moves the cursor by n; it can stand one place after the last
// character typed, and no more than six places in.
func (e *entry) large(n int) {
	e.pos = max(0, min(e.pos+n, len(e.text), 5))
}

// prefix is what has been typed.
func (e *entry) prefix() string { return strings.TrimSpace(string(e.text)) }

// find completes the prefix from the database: the first identifier that
// starts with it, and of several with that identifier the nearest to ref.
func (e *entry) find(db *navdb.DB, ref geo.LatLon) *navdb.Waypoint {
	p := e.prefix()
	if p == "" || db == nil {
		return nil
	}
	w := db.SpellNFind(p, e.kinds...)
	if w == nil {
		return nil
	}
	if l := db.Find(w.Ident, ref); len(l) > 0 {
		for _, x := range l {
			if len(e.kinds) == 0 || kindIn(x.Kind, e.kinds) {
				return x
			}
		}
	}
	return w
}

func kindIn(k navdb.Kind, ks []navdb.Kind) bool {
	for _, x := range ks {
		if x == k {
			return true
		}
	}
	return false
}

// draw draws the field at x, y: the completed identifier, with the
// character at the cursor on cyan.
func (e *entry) draw(c *gfx.Canvas, x, y int, found *navdb.Waypoint, size int) int {
	s := string(e.text)
	if found != nil && strings.HasPrefix(found.Ident, e.prefix()) {
		s = found.Ident
	}
	for len(s) <= e.pos {
		s += "_"
	}
	x0 := x
	for i := 0; i < len(s); i++ {
		ch := s[i : i+1]
		col := color.Color(efis.Cyan)
		if i >= len(e.text) {
			col = efis.White // completed by the database
		}
		x += field(c, x, y, ch, col, size, i == e.pos) + 1
	}
	return x - x0
}

// kindName is a waypoint kind's name on the waypoint pages (PG 5.3).
func kindName(k navdb.Kind) string {
	switch k {
	case navdb.Airport:
		return "AIRPORT"
	case navdb.VOR:
		return "VOR"
	case navdb.NDB:
		return "NDB"
	case navdb.Intersection:
		return "INTERSECTION"
	}
	return "USER WPT"
}
