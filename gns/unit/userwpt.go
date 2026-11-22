package unit

import (
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// User waypoints (WPT group, pilot guide section 3): view a user waypoint,
// create one at the present position or from a reference waypoint, radial
// and distance, or delete one. They are stored with the flight plan catalog.

const nameChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// nameEdit enters a new waypoint name: small knob picks the character,
// large knob moves between characters (no Spell'N'Find completion).
type nameEdit struct {
	text []byte
	pos  int
}

func (e *nameEdit) turn(n int) {
	for len(e.text) <= e.pos {
		e.text = append(e.text, 'A'-1)
	}
	i := strings.IndexByte(nameChars, e.text[e.pos])
	if i < 0 {
		i = -1
		if n < 0 {
			i = len(nameChars)
		}
	}
	i = ((i+n)%len(nameChars) + len(nameChars)) % len(nameChars)
	e.text[e.pos] = nameChars[i]
}

func (e *nameEdit) move(n int) { e.pos = clamp(e.pos+n, 0, 5) }

func (e *nameEdit) String() string {
	s := strings.TrimRight(string(e.text), string(rune('A'-1)))
	return strings.Map(func(r rune) rune {
		if r == 'A'-1 {
			return '_'
		}
		return r
	}, s)
}

// nextUserName returns "USR001", "USR002", ... the first unused.
func (u *Unit) nextUserName() string {
	for i := 1; i < 1000; i++ {
		n := fmt.Sprintf("USR%03d", i)
		if len(u.DB.Find(n, geo.LatLon{})) == 0 {
			return n
		}
	}
	return "USR999"
}

// addUserWpt creates and stores a user waypoint. Called with the lock held.
func (u *Unit) addUserWpt(name string, p geo.LatLon) *navdb.Waypoint {
	w := &navdb.Waypoint{Ident: name, Kind: navdb.User, Pos: p, MagVar: math.NaN()}
	u.DB.Add(w)
	u.userWpts = append(u.userWpts, w)
	u.nearestAt = u.nearestAt.AddDate(-1, 0, 0) // refresh NRST lists
	u.saveCatalog()
	return w
}

func (u *Unit) deleteUserWpt(w *navdb.Waypoint) {
	u.DB.Remove(w)
	out := u.userWpts[:0]
	for _, x := range u.userWpts {
		if x != w {
			out = append(out, x)
		}
	}
	u.userWpts = out
	if u.wptSel[navdb.User] == w {
		delete(u.wptSel, navdb.User)
	}
	u.nearestAt = u.nearestAt.AddDate(-1, 0, 0)
	u.saveCatalog()
}

// refRadDis describes p from the nearest VOR: "SY 123° 4.5nm".
func (u *Unit) refRadDis(p geo.LatLon) (string, bool) {
	n := u.DB.Nearest(p, navdb.VOR, 1, 200, nil)
	if len(n) == 0 {
		return "", false
	}
	v := n[0].W
	mv := u.state.MagVar
	if v.HasMagVar() {
		mv = v.MagVar
	}
	return fmt.Sprintf("%s %s %s", v.Ident, fmtDeg(geo.Bearing(v.Pos, p)-mv), fmtNM(geo.Distance(v.Pos, p))), true
}

// ---- WPT user waypoint page ----

const (
	srcPPOS = iota
	srcRefRadDis
)

type userPage struct {
	h wptHeader

	creating bool
	name     nameEdit
	src      int
	ref      identEdit
	refW     *navdb.Waypoint
	radial   float64 // degrees magnetic
	dist     float64
	f        int // creation field: 0 name, 1 source, 2 ref, 3 radial, 4 distance, 5 Create?
}

func (p *userPage) title() string                    { return "USER WPT" }
func (p *userPage) selected(u *Unit) *navdb.Waypoint { return p.h.selected(u) }

func (p *userPage) cursorOn(u *Unit) bool {
	if p.creating {
		return true
	}
	p.h.kind = navdb.User
	return p.h.on(u)
}

func (p *userPage) startCreate(u *Unit) {
	p.creating = true
	p.name = nameEdit{text: []byte(u.nextUserName())}
	p.src, p.f = srcPPOS, 0
	p.ref = identEdit{}
	p.refW = nil
	p.radial, p.dist = 0, 0
	u.cursor = true
}

func (p *userPage) createPos(u *Unit) (geo.LatLon, bool) {
	if p.src == srcPPOS {
		return u.state.Pos, u.state.Valid
	}
	if p.refW == nil {
		return geo.LatLon{}, false
	}
	mv := u.state.MagVar
	if p.refW.HasMagVar() {
		mv = p.refW.MagVar
	}
	return geo.Destination(p.refW.Pos, p.radial+mv, p.dist), true
}

func (p *userPage) lastField() int {
	if p.src == srcPPOS {
		return 2 // name, source, Create?
	}
	return 5
}

func (p *userPage) turn(u *Unit, k Knob, n int) {
	if !p.creating {
		p.h.kind = navdb.User
		p.h.turn(u, k, n, 0)
		return
	}
	if p.f == 2 && p.src == srcRefRadDis && (p.ref.editing || k == RightInner) {
		if k == RightInner {
			p.ref.turnChar(u, n)
			p.refW = p.ref.match
		} else {
			p.ref.move(n)
		}
		return
	}
	if p.f == 0 && k == RightInner {
		p.name.turn(n)
		return
	}
	if k == RightOuter {
		if p.f == 0 && p.name.pos+n >= 0 && p.name.pos+n <= 5 && n != 0 && p.name.pos+n < len(p.name.text)+1 {
			p.name.move(n)
			return
		}
		p.f = clamp(p.f+n, 0, p.lastField())
		return
	}
	switch p.f {
	case 1:
		p.src = 1 - p.src
	case 3:
		p.radial = geo.Norm360(p.radial + float64(n))
	case 4:
		p.dist = math.Max(0, math.Round((p.dist+0.1*float64(n))*10)/10)
	}
}

func (p *userPage) key(u *Unit, k Key) bool {
	if !p.creating {
		if k == KeyMENU {
			items := []menuItem{{label: "Create New Wpt?", fn: func() { p.startCreate(u) }}}
			if w := p.h.wp(u); w != nil {
				items = append(items, menuItem{label: "Delete User Wpt?", fn: func() {
					u.openMenu("Delete "+w.Ident+"?", confirmItems(func() { u.deleteUserWpt(w) })...)
				}})
			}
			u.openMenu("USER WAYPOINT MENU", items...)
			return true
		}
		return p.h.key(u, k)
	}
	switch k {
	case KeyENT:
		if p.f == 2 && p.ref.editing {
			p.refW = p.ref.resolve(u)
			p.ref.cancel()
		}
		if p.f < p.lastField() {
			p.f++
			return true
		}
		name := p.name.String()
		pos, ok := p.createPos(u)
		switch {
		case name == "" || strings.Contains(name, "_"):
			u.msgs = append(u.msgs, "Invalid waypoint name")
		case len(u.DB.Find(name, geo.LatLon{})) > 0:
			u.msgs = append(u.msgs, "Waypoint "+name+" already exists")
		case !ok:
			u.msgs = append(u.msgs, "No position for new waypoint")
		default:
			w := u.addUserWpt(name, pos)
			u.wptSel[navdb.User] = w
			p.creating = false
			u.cursor = false
		}
		return true
	case KeyCLR, KeyRightPush:
		p.creating = false
		if k == KeyCLR {
			u.cursor = false
		}
		return true
	}
	return false
}

func (p *userPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 4
	if p.creating {
		p.drawCreate(u, c, r)
		return
	}
	p.h.kind = navdb.User
	y := p.h.draw(u, c, r)
	w := p.h.wp(u)
	if w == nil {
		c.Text(x, y, "No user waypoints", gfx.Cyan, gfx.Normal)
		y += gfx.CharH + 2
		c.Text(x, y, "MENU: Create New Wpt?", gfx.Cyan, gfx.Small)
		return
	}
	y = u.drawPosition(c, x, y, w)
	if s, ok := u.refRadDis(w.Pos); ok {
		c.Text(x, y, "REF/RAD/DIS", gfx.Cyan, gfx.Small)
		c.Text(x+90, y, s, gfx.Green, gfx.Normal)
	}
}

func (p *userPage) drawCreate(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 4
	y := r.Min.Y + 2
	sel := func(f int) bool { return u.cursor && p.f == f }
	c.TextC(r.Min.X+r.Dx()/2, y, "NEW USER WAYPOINT", gfx.White, gfx.Normal)
	y += gfx.CharH + 6
	c.Text(x, y, "NAME", gfx.Cyan, gfx.Small)
	// name with the character cursor
	nx := x + 90
	s := p.name.String()
	for len(s) < 6 {
		s += "_"
	}
	for i := 0; i < len(s); i++ {
		cx := nx + gfx.TextW(s[:i], gfx.Normal) + i
		if sel(0) && i == p.name.pos {
			c.TextInv(cx, y, s[i:i+1], gfx.Green, gfx.Normal)
		} else {
			c.Text(cx, y, s[i:i+1], gfx.Green, gfx.Normal)
		}
	}
	y += gfx.CharH + 4
	c.Text(x, y, "POSITION", gfx.Cyan, gfx.Small)
	field(c, x+90, y, []string{"Present position", "Ref / Radial / Dist"}[p.src], sel(1))
	y += gfx.CharH + 4
	create := 2
	if p.src == srcRefRadDis {
		c.Text(x, y, "REF WPT", gfx.Cyan, gfx.Small)
		if !p.ref.editing && p.refW != nil {
			p.ref.text = p.refW.Ident
		}
		drawIdent(c, x+90, y, &p.ref, sel(2))
		y += gfx.CharH + 2
		c.Text(x, y, "RADIAL", gfx.Cyan, gfx.Small)
		field(c, x+90, y, fmtDeg(p.radial), sel(3))
		y += gfx.CharH + 2
		c.Text(x, y, "DISTANCE", gfx.Cyan, gfx.Small)
		field(c, x+90, y, fmtNM(p.dist), sel(4))
		y += gfx.CharH + 4
		create = 5
	}
	if pos, ok := p.createPos(u); ok {
		c.Text(x+90, y, fmtLat(pos.Lat), gfx.Green, gfx.Normal)
		y += gfx.CharH + 1
		c.Text(x+90, y, fmtLon(pos.Lon), gfx.Green, gfx.Normal)
		y += gfx.CharH + 4
	}
	field(c, r.Min.X+r.Dx()/2-gfx.TextW("Create?", gfx.Normal)/2, y, "Create?", sel(create))
}
