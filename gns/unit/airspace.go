package unit

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// Airspace (pilot guide: Map Page airspace boundaries, Nearest Airspace
// Page, AUX Setup 1 CDI / Alarms). The data is a user-supplied OpenAir file.

// maxAirspaceAlerts is the number of airspaces on the Nearest Airspace page
// (guide: "as many as nine").
const maxAirspaceAlerts = 9

// SetAirspace installs the airspace data (nil removes it).
func (u *Unit) SetAirspace(s *airspace.Set) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.airspace = s
	u.airAlerts = nil
	u.airNotified = map[*airspace.Airspace]airspace.Status{}
}

// alarmOn reports whether alert messages are enabled for the airspace's
// class (Setup 1). Prohibited areas cannot be switched off (guide).
func (u *Unit) alarmOn(a *airspace.Airspace) bool {
	g := a.Class.AlarmGroup()
	if g == airspace.AlarmProhibited {
		return true
	}
	return u.setup.airAlarm[g]
}

// updateAirspace refreshes the alert list and queues alert messages; called
// from Update. A message is given when an airspace's condition becomes more
// urgent than the last one reported for it; an airspace that drops off the
// list can alert again later.
func (u *Unit) updateAirspace(s nav.State) {
	if u.airspace == nil || !s.Valid {
		u.airAlerts = nil
		return
	}
	ac := airspace.Aircraft{Pos: s.Pos, TrackTrue: s.TrackTrue, GSKt: s.GSKt, AltFt: s.AltFt}
	if u.terr.db != nil {
		// AGL floors and ceilings above the terrain below the aircraft
		ac.Ground.Ft, ac.Ground.OK = u.terr.db.Elevation(s.Pos)
	}
	u.airAlerts = u.airspace.Assess(ac, u.setup.airBufferFt)
	if u.airNotified == nil {
		u.airNotified = map[*airspace.Airspace]airspace.Status{}
	}
	quiet := u.nearApproachAirport(s)
	seen := map[*airspace.Airspace]bool{}
	for _, al := range u.airAlerts {
		seen[al.A] = true
		last, ok := u.airNotified[al.A]
		if ok && al.Status >= last {
			continue
		}
		u.airNotified[al.A] = al.Status
		if u.alarmOn(al.A) && !quiet {
			u.msgs = append(u.msgs, al.Status.Message())
		}
	}
	for a := range u.airNotified {
		if !seen[a] {
			delete(u.airNotified, a)
		}
	}
}

// approachQuietNM: the airspace messages "are automatically disabled within
// 30 nautical miles of an arrival airport, when an approach is loaded"
// (guide, message list). The Nearest Airspace page still lists them.
const approachQuietNM = 30

func (u *Unit) nearApproachAirport(s nav.State) bool {
	r := u.Nav.Plan().Procedure(navdb.Approach)
	return r != nil && r.Proc.Airport != nil && geo.Distance(s.Pos, r.Proc.Airport.Pos) <= approachQuietNM
}

// airspaceStyle returns the boundary colour and whether it is dashed. The
// guide does not give colours; these follow the usual chart convention
// (controlled solid, special use red / dashed).
func airspaceStyle(c airspace.Class) (color.Color, bool) {
	switch c.AlarmGroup() {
	case airspace.AlarmClassB:
		return gfx.Blue, false
	case airspace.AlarmClassC:
		return gfx.Cyan, false
	case airspace.AlarmClassD:
		return gfx.Blue, true
	case airspace.AlarmRestricted, airspace.AlarmProhibited:
		return gfx.Red, false
	}
	return gfx.Yellow, true
}

// declutterHidesAirspace: declutter level 1 removes MOA/other airspace,
// level 2 and above removes all airspace boundaries.
func declutterHidesAirspace(lvl int, c airspace.Class) bool {
	return lvl >= 2 || (lvl >= 1 && c.AlarmGroup() == airspace.AlarmMOAOther)
}

// drawAirspace draws the boundaries of airspaces in view.
func (u *Unit) drawAirspace(c *gfx.Canvas, v mapView, rangeNM float64, lvl int) {
	if u.airspace == nil || rangeNM > 200 {
		return
	}
	b := v.r
	for _, a := range u.airspace.InBox(v.pos, rangeNM*1.5) {
		if declutterHidesAirspace(lvl, a.Class) {
			continue
		}
		col, dashed := airspaceStyle(a.Class)
		prev := v.project(a.Points[len(a.Points)-1])
		for _, p := range a.Points {
			cur := v.project(p)
			if segVisible(prev, cur, b) {
				if dashed {
					dashLine(c, prev, cur, col)
				} else {
					c.Line(prev.X, prev.Y, cur.X, cur.Y, col)
				}
			}
			prev = cur
		}
	}
}

// segVisible rejects segments that are entirely to one side of r, or so far
// away that rasterising them would be wasteful.
func segVisible(a, b image.Point, r image.Rectangle) bool {
	const far = 5000
	if abs(a.X) > far || abs(a.Y) > far || abs(b.X) > far || abs(b.Y) > far {
		return false
	}
	return !(a.X < r.Min.X && b.X < r.Min.X || a.X >= r.Max.X && b.X >= r.Max.X ||
		a.Y < r.Min.Y && b.Y < r.Min.Y || a.Y >= r.Max.Y && b.Y >= r.Max.Y)
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// dashLine draws a 4-on / 3-off dashed line.
func dashLine(c *gfx.Canvas, a, b image.Point, col color.Color) {
	n := int(math.Max(math.Abs(float64(b.X-a.X)), math.Abs(float64(b.Y-a.Y))))
	if n == 0 {
		c.Set(a.X, a.Y, col)
		return
	}
	for i := 0; i <= n; i++ {
		if i%7 < 4 {
			t := float64(i) / float64(n)
			c.Set(a.X+int(math.Round(t*float64(b.X-a.X))), a.Y+int(math.Round(t*float64(b.Y-a.Y))), col)
		}
	}
}

// ---- NRST: Nearest Airspace page ----

// nearestAirspacePage lists up to nine alerting airspaces with status and
// time to entry; ENT on one shows its Airspace Information (class,
// controlling agency, frequency, floor / ceiling).
type nearestAirspacePage struct {
	sel, top int
	detail   *airspace.Airspace
	f        int // detail field: 0 frequency (if any), last = Done?
}

func (p *nearestAirspacePage) title() string { return "NRST AIRSPACE" }

func (p *nearestAirspacePage) list(u *Unit) []airspace.Alert {
	l := u.airAlerts
	if len(l) > maxAirspaceAlerts {
		l = l[:maxAirspaceAlerts]
	}
	return l
}

func (p *nearestAirspacePage) cursorOn(u *Unit) bool {
	if p.detail != nil {
		p.f = 0
		return true
	}
	p.sel = 0
	return len(p.list(u)) > 0
}

func (p *nearestAirspacePage) detailFields() int {
	if p.detail != nil && p.detail.Freq != "" {
		return 2
	}
	return 1
}

func (p *nearestAirspacePage) turn(u *Unit, k Knob, n int) {
	if p.detail != nil {
		p.f = clamp(p.f+n, 0, p.detailFields()-1)
		return
	}
	p.sel = clamp(p.sel+n, 0, len(p.list(u))-1)
}

func (p *nearestAirspacePage) key(u *Unit, k Key) bool {
	if p.detail != nil {
		switch k {
		case KeyENT:
			if p.f == 0 && p.detailFields() == 2 {
				if mhz, err := strconv.ParseFloat(strings.Fields(p.detail.Freq)[0], 64); err == nil && u.Radio.SetStandby(mhz) {
					u.radiosChanged()
				}
				return true
			}
			p.detail = nil // Done?
			return true
		case KeyCLR:
			p.detail = nil
			return true
		case KeyRightPush:
			p.detail = nil
		}
		return false
	}
	if k != KeyENT || !u.cursor {
		return false
	}
	if l := p.list(u); p.sel < len(l) {
		p.detail, p.f = l[p.sel].A, 0
	}
	return true
}

// statusText is the status column, with time to entry when ahead.
func statusText(al airspace.Alert) string {
	s := al.Status.String()
	if al.Status == airspace.StatusAhead || al.Status == airspace.StatusAheadNear {
		s += " " + fmtDur(al.ToEntry)
	}
	return s
}

func (p *nearestAirspacePage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 4
	y := r.Min.Y + 2
	if p.detail != nil {
		p.drawDetail(u, c, r)
		return
	}
	if u.airspace == nil {
		c.Text(x, y, "No airspace data", gfx.Cyan, 1)
		return
	}
	l := p.list(u)
	if len(l) == 0 {
		c.Text(x, y, "No airspace alerts", gfx.Cyan, 1)
		return
	}
	rowH := 2*gfx.CharH + 4
	rows := (r.Max.Y - y) / rowH
	if p.sel < p.top {
		p.top = p.sel
	}
	if p.sel >= p.top+rows {
		p.top = p.sel - rows + 1
	}
	for i := p.top; i < len(l) && i < p.top+rows; i++ {
		al := l[i]
		field(c, x, y, trunc(al.A.Name, 32), u.cursor && i == p.sel)
		c.Text(x+8, y+gfx.CharH+1, statusText(al), gfx.Green, 1)
		c.HLine(r.Min.X+2, r.Max.X-2, y+rowH-2, gfx.Cyan)
		y += rowH
	}
}

func (p *nearestAirspacePage) drawDetail(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	a := p.detail
	x := r.Min.X + 4
	y := r.Min.Y + 2
	c.Text(x, y, trunc(a.Name, 32), gfx.Green, 1)
	y += gfx.CharH + 1
	c.Text(x, y, a.Class.String(), gfx.Green, 1)
	y += gfx.CharH + 1
	if a.Station != "" {
		c.Text(x, y, trunc(a.Station, 32), gfx.Green, 1)
		y += gfx.CharH + 1
	}
	c.HLine(r.Min.X, r.Max.X, y+1, gfx.Cyan)
	y += 5
	status := "Not alerting"
	for _, al := range u.airAlerts {
		if al.A == a {
			status = statusText(al)
		}
	}
	c.Text(x, y, status, gfx.Green, 1)
	y += gfx.CharH + 4
	sel := func(f int) bool { return u.cursor && p.f == f }
	if a.Freq != "" {
		c.Text(x, y, "FREQ", gfx.Cyan, 1)
		field(c, x+70, y, a.Freq, sel(0))
		y += gfx.CharH + 4
	}
	c.Text(x, y, "CEILING", gfx.Cyan, 1)
	c.Text(x+70, y, a.Ceiling.String(), gfx.Green, 1)
	y += gfx.CharH + 1
	c.Text(x, y, "FLOOR", gfx.Cyan, 1)
	c.Text(x+70, y, a.Floor.String(), gfx.Green, 1)
	y += gfx.CharH + 6
	field(c, x, y, "Done?", sel(p.detailFields()-1))
}

// reviewAirspacePage is "Review Airspace?" from the map pointer: the
// Airspace Information page for one airspace (ENT on the frequency loads it
// into COM standby; Done?, CLR or ENT returns to the map).
type reviewAirspacePage struct{ n *nearestAirspacePage }

func newReviewAirspacePage(a *airspace.Airspace) *reviewAirspacePage {
	return &reviewAirspacePage{n: &nearestAirspacePage{detail: a}}
}

func (p *reviewAirspacePage) title() string { return "AIRSPACE INFO" }
func (p *reviewAirspacePage) cursorOn(u *Unit) bool {
	p.n.f = 0
	return true
}
func (p *reviewAirspacePage) turn(u *Unit, k Knob, n int) { p.n.turn(u, k, n) }
func (p *reviewAirspacePage) key(u *Unit, k Key) bool {
	ok := p.n.key(u, k)
	if p.n.detail == nil {
		u.closeOverlay()
	}
	return ok
}
func (p *reviewAirspacePage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	if p.n.detail != nil {
		p.n.drawDetail(u, c, r)
	}
}

// fmtBuffer formats the Setup 1 altitude buffer.
func fmtBuffer(ft float64) string { return fmt.Sprintf("%.0fft", ft) }
