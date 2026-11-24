package unit

import (
	"image"
	"strings"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// ---- WPT airport approach / arrival / departure pages ----
//
// Quick reference: airport information occupies the first six WPT pages:
// location, runway, frequency, approach, arrival and departure. These list
// the airport's procedures from the loaded CIFP data; the small knob picks
// the procedure and transition, MENU "Load into Active FPL?" loads it.

type aptProcPage struct {
	kind navdb.ProcKind
	h    wptHeader
	pi   int // procedure
	ti   int // transition
}

func (p *aptProcPage) title() string {
	return map[navdb.ProcKind]string{navdb.Approach: "APT APPROACH", navdb.Arrival: "APT ARRIVAL", navdb.Departure: "APT DEPARTURE"}[p.kind]
}
func (p *aptProcPage) selected(u *Unit) *navdb.Waypoint { return p.h.selected(u) }

func (p *aptProcPage) list(u *Unit) []*navdb.Procedure {
	w := p.h.wp(u)
	if w == nil || u.Procs == nil {
		return nil
	}
	ap := u.Procs.Airport(w.Ident)
	if ap == nil {
		return nil
	}
	return ap.List(p.kind)
}

func (p *aptProcPage) trans(u *Unit) []string {
	l := p.list(u)
	if p.pi >= len(l) {
		return nil
	}
	if p.kind == navdb.Departure {
		if r := l[p.pi].RunwayNames(); len(r) > 0 {
			return r
		}
	}
	return l[p.pi].TransitionNames()
}

func (p *aptProcPage) cursorOn(u *Unit) bool {
	p.h.kind = navdb.Airport
	return p.h.on(u)
}

func (p *aptProcPage) turn(u *Unit, k Knob, n int) {
	p.h.kind = navdb.Airport
	if p.h.sel > 0 && k == RightInner {
		switch p.h.sel {
		case 1:
			if l := p.list(u); len(l) > 0 {
				p.pi = ((p.pi+n)%len(l) + len(l)) % len(l)
				p.ti = 0
			}
		case 2:
			if t := p.trans(u); len(t) > 0 {
				p.ti = ((p.ti+n)%len(t) + len(t)) % len(t)
			}
		}
		return
	}
	p.h.turn(u, k, n, 2)
}

func (p *aptProcPage) ref(u *Unit) (nav.ProcRef, bool) {
	l := p.list(u)
	if p.pi >= len(l) {
		return nav.ProcRef{}, false
	}
	ref := nav.ProcRef{Proc: l[p.pi]}
	if t := p.trans(u); p.ti < len(t) {
		if p.kind == navdb.Departure && len(l[p.pi].RunwayNames()) > 0 {
			ref.Runway = t[p.ti]
		} else {
			ref.Trans = t[p.ti]
		}
	}
	return ref, true
}

func (p *aptProcPage) key(u *Unit, k Key) bool {
	if k == KeyMENU {
		if ref, ok := p.ref(u); ok {
			u.openMenu(p.title()+" MENU", menuItem{label: "Load into Active FPL?", fn: func() {
				if err := u.Nav.LoadProcedure(ref); err != nil {
					u.msgs = append(u.msgs, "Procedure not loaded")
					return
				}
				u.msgs = append(u.msgs, ref.Proc.Name+" loaded")
			}})
		}
		return true
	}
	if p.h.sel > 0 && k == KeyENT {
		p.h.sel = clamp(p.h.sel+1, 0, 2)
		return true
	}
	return p.h.key(u, k)
}

func (p *aptProcPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	p.h.kind = navdb.Airport
	y := p.h.draw(u, c, r)
	x := r.Min.X + 4
	l := p.list(u)
	if u.Procs == nil {
		c.Text(x, y, "No procedure data loaded", gfx.Cyan, gfx.Normal)
		return
	}
	if len(l) == 0 {
		c.Text(x, y, "None available", gfx.Cyan, gfx.Normal)
		return
	}
	if p.pi >= len(l) {
		p.pi, p.ti = 0, 0
	}
	label := map[navdb.ProcKind]string{navdb.Approach: "APPROACH", navdb.Arrival: "ARRIVAL", navdb.Departure: "DEPARTURE"}[p.kind]
	c.Text(x, y, label, gfx.Cyan, gfx.Small)
	name := l[p.pi].Name
	if p.kind == navdb.Approach && l[p.pi].GPS() {
		name += "  GPS"
	}
	field(c, x+80, y, name, u.cursor && p.h.sel == 1)
	y += gfx.CharH + 4
	t := p.trans(u)
	tl := "TRANSITION"
	if p.kind == navdb.Departure && len(l[p.pi].RunwayNames()) > 0 {
		tl = "RUNWAY"
	}
	c.Text(x, y, tl, gfx.Cyan, gfx.Small)
	tv := "____"
	if p.ti < len(t) {
		tv = t[p.ti]
	}
	field(c, x+80, y, tv, u.cursor && p.h.sel == 2)
	y += gfx.CharH + 6
	// the full list below
	for i, pr := range l {
		if y > r.Max.Y-gfx.CharH {
			break
		}
		col := gfx.Green
		if i == p.pi {
			col = gfx.White
		}
		c.Text(x+8, y, pr.Name, col, gfx.Normal)
		if len(t) > 0 && i == p.pi {
			c.TextR(r.Max.X-6, y, strings.Join(t[:min(len(t), 3)], " "), gfx.Cyan, gfx.Small)
		}
		y += gfx.CharH + 1
	}
}

// ---- Spell'N'Find by facility name or city (APT INFO page) ----

// searchMaxLen is the number of character positions of a facility name or
// city field.
const searchMaxLen = 20

// textSearch spells a facility name or city: small knob picks the character,
// large knob moves; the first database entry matching the letters so far is
// selected (quick reference: "As you spell the facility name or city, the
// Spell'N'Find feature will select the first entry in the database").
//
// Trainer (gns/checks/2026-11-24-data-entry.md): the wheel is the identifier
// wheel (A-Z, 0-9, blank; the blank is the space between words), the first
// click only opens the field with a blank under the cursor, and the large
// knob moves over blank positions too.
type textSearch struct {
	text    []byte
	pos     int
	editing bool
	turned  bool // the opening click has been taken
	city    bool
	any     bool // any waypoint kind (Direct-To page), else airports
	match   *navdb.Waypoint
}

func (s *textSearch) begin(city bool) {
	*s = textSearch{editing: true, city: city}
}

func (s *textSearch) turnChar(u *Unit, n int) {
	if !s.turned && n != 0 {
		// the first click opens the field: blank under the cursor
		s.turned = true
		n -= sign(n)
	}
	if n == 0 {
		return
	}
	for len(s.text) <= s.pos {
		s.text = append(s.text, ' ')
	}
	i := wheelTurn(wheelIndex(s.text[s.pos]), n)
	c := byte(' ')
	if i != wheelBlank {
		c = identChars[i]
	}
	s.text[s.pos] = c
	s.text = s.text[:s.pos+1]
	prefix := strings.TrimRight(string(s.text), " ")
	kinds := []navdb.Kind{navdb.Airport}
	if s.any {
		kinds = nil
	}
	var hits []*navdb.Waypoint
	switch {
	case strings.TrimSpace(prefix) == "":
	case s.city:
		hits = u.DB.FindByCity(prefix, 1, kinds...)
	default:
		hits = u.DB.FindByName(prefix, 1, kinds...)
	}
	s.match = nil
	if len(hits) > 0 {
		s.match = hits[0]
	}
}

func (s *textSearch) move(n int) {
	s.pos = clamp(s.pos+n, 0, searchMaxLen-1)
}
