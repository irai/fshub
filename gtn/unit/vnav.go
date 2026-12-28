package unit

import (
	"fmt"
	"image"
	"math"
	"slices"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// ---- En route VNAV (pilot's guide 4.3.3) ----
//
// Altitude constraints come from arrival and approach procedures (up to and
// including the FAF: designated, cyan) or are entered on the Active Flight
// Plan page (cyan with a pencil). Departure altitudes and constraints past
// the FAF are shown for reference only (white). VNAV descends towards the
// next designated constraint ahead on a flight path angle (default 3°):
// time to top of descent, then vertical deviation from the path and time to
// the bottom of descent, and the vertical speed required. A constraint that
// needs a climb, more than 6° or more than 4000 fpm is invalid (guide).

// altCons is an altitude constraint.
type altCons struct {
	kind byte    // '@' at, '+' at or above, '-' at or below, 'B' between
	ft   float64 // the altitude (the lower one for between)
	ft2  float64 // the upper altitude for between
	user bool    // entered or changed by the pilot (pencil icon)
	off  bool    // VNAV designation removed: reference only
}

// pathFt is the altitude the descent path aims at.
func (a altCons) pathFt() float64 {
	if a.kind == 'B' {
		return a.ft2
	}
	return a.ft
}

func (a altCons) String() string {
	switch a.kind {
	case 'B':
		return fmt.Sprintf("%.0f-%.0f", a.ft, a.ft2)
	}
	return fmt.Sprintf("%.0f", a.ft)
}

type vnavSettings struct {
	on       bool    // VNAV Enabled (trainer: on)
	fpaDeg   float64 // flight path angle, degrees down
	messages bool
	todMsg   bool // "Approaching top of descent" given
}

func defaultVNAV() vnavSettings { return vnavSettings{on: true, fpaDeg: 3, messages: true} }

const (
	vnavMaxFPA = 6.0
	vnavMaxVS  = 4000.0
)

// dbCons is a waypoint's constraint from its procedure, and whether VNAV
// may use it (arrivals and approaches up to the FAF).
func dbCons(fp *nav.FlightPlan, i int) (altCons, bool, bool) {
	w := fp.Waypoints[i]
	l := fp.Leg(w)
	if l == nil || l.Src.Alt1 == 0 {
		return altCons{}, false, false
	}
	a := altCons{ft: l.Src.Alt1}
	switch l.Src.AltDesc {
	case '+':
		a.kind = '+'
	case '-':
		a.kind = '-'
	case 'B':
		a.kind = 'B'
		lo, hi := l.Src.Alt1, l.Src.Alt2
		if lo > hi {
			lo, hi = hi, lo
		}
		a.ft, a.ft2 = lo, hi
	default:
		a.kind = '@'
	}
	usable := l.Seg == nav.SegArrival || (l.Seg == nav.SegApproach && !pastFAF(fp, i))
	return a, usable, true
}

// pastFAF reports whether plan waypoint i comes after the approach's FAF.
func pastFAF(fp *nav.FlightPlan, i int) bool {
	for j := 0; j < i; j++ {
		if l := fp.Leg(fp.Waypoints[j]); l != nil && l.FAF {
			return true
		}
	}
	return false
}

// consAt is the constraint shown at plan waypoint i and whether VNAV uses
// it (designated).
func (u *Unit) consAt(fp *nav.FlightPlan, i int) (altCons, bool, bool) {
	w := fp.Waypoints[i]
	if a, ok := u.altCons[w]; ok {
		return *a, !a.off && !pastFAF(fp, i), true
	}
	return dbCons(fp, i)
}

// vnavState is the computed profile.
type vnavState struct {
	valid    bool
	wpt      *navdb.Waypoint
	cons     altCons
	distNM   float64       // along the route to the constraint
	vsrFpm   float64       // vertical speed required
	toTOD    time.Duration // before the descent: time to top of descent
	toBOD    time.Duration // in the descent: time to bottom of descent
	devFt    float64       // in the descent: above (+) or below the path
	descent  bool          // past the top of descent
	vsTarget float64       // fpm for the flight path angle at this ground speed
	invalid  string        // why the active constraint cannot be flown
}

// VertSolution is the VNAV profile for other displays (the bus label
// VERT_SOLUTION): ok once the descent has begun, with the deviation from
// the path (feet, positive above it), the constraint's path altitude and
// the vertical speed required. Safe for concurrent use.
func (u *Unit) VertSolution() (ok bool, devFt, targetFt, vsrFpm float64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	st := u.vnavCompute()
	if !st.valid || !st.descent {
		return false, 0, 0, 0
	}
	return true, st.devFt, st.cons.pathFt(), st.vsrFpm
}

// vnavCompute finds the active constraint and the profile to it.
func (u *Unit) vnavCompute() vnavState {
	var st vnavState
	s, sol := u.state, u.sol
	fp := u.Nav.Plan()
	if !u.vnav.on || !s.Valid || !sol.Active || fp == nil || sol.OBSAnnun == "SUSP" {
		return st
	}
	active := u.Nav.ActiveIndex()
	if active < 0 {
		return st
	}
	dist := sol.DISNM
	for i := active; i < len(fp.Waypoints); i++ {
		if i > active {
			dist += fp.LegDistance(i)
		}
		a, use, ok := u.consAt(fp, i)
		if !ok || !use {
			continue
		}
		st.wpt, st.cons, st.distNM = fp.Waypoints[i], a, dist
		break
	}
	if st.wpt == nil {
		return st
	}
	gs := s.GSKt
	st.vsTarget = -nav.PathVS(gs, u.vnav.fpaDeg)
	diff := s.AltimeterFt() - st.cons.pathFt() // feet to lose
	switch {
	case diff < -100:
		st.invalid = "Climb required"
		return st
	case st.distNM <= 0:
		return st
	}
	st.valid = true
	if gs > 35 {
		st.vsrFpm = nav.VSRequired(-diff, st.distNM, gs)
	}
	todNM := st.distNM - nav.PathNM(diff, u.vnav.fpaDeg)
	if todNM > 0 {
		if gs > 35 {
			st.toTOD = nav.FlyTime(todNM, gs)
		}
	} else {
		st.descent = true
		pathFt := st.cons.pathFt() + st.distNM*nav.FeetPerNM*math.Tan(geo.Rad(u.vnav.fpaDeg))
		st.devFt = s.AltimeterFt() - pathFt
		if gs > 35 {
			st.toBOD = nav.FlyTime(st.distNM, gs)
		}
	}
	if fpa := nav.PathAngle(diff, st.distNM); fpa > vnavMaxFPA {
		st.invalid = "Exceeds 6° descent"
	} else if st.vsrFpm < -vnavMaxVS {
		st.invalid = "Exceeds 4000 FPM"
	}
	if st.invalid != "" {
		st.valid = false
	}
	return st
}

// vnavMessages: "Approaching top of descent" a minute before.
func (u *Unit) vnavMessages() {
	st := u.vnavCompute()
	if !st.valid || st.descent || st.toTOD > time.Minute || st.toTOD == 0 {
		if !st.valid || st.descent {
			u.vnav.todMsg = false
		}
		return
	}
	if !u.vnav.todMsg && u.vnav.messages {
		u.vnav.todMsg = true
		u.msgs = append(u.msgs, "Approaching top of descent")
	}
}

// ---- VNAV Profile page (guide figure 4-46; trainer) ----

type vnavPage struct{}

func (p *vnavPage) title() string { return "VNAV Profile" }

func (p *vnavPage) keys(u *Unit) frameKeys {
	return frameKeys{menu: &softKey{label: "Menu", icon: iconMenu, fn: func() {
		u.push(&choicePage{heading: "VNAV Messages", choices: []string{"On", "Off"}, sel: map[bool]int{true: 0, false: 1}[u.vnav.messages],
			set: func(i int) { u.vnav.messages = i == 0 }})
	}}}
}

// geometry (trainer, scaled)
var (
	vnEnabled = image.Rect(81, 108, 204, 168)
	vnVS      = image.Rect(212, 108, 337, 168)
	vnFPA     = image.Rect(347, 108, 470, 168)
)

func (p *vnavPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconVNAV, "VNAV Profile")
	st := u.vnavCompute()
	cx := r.Min.X + r.Dx()/2
	c.TextC(cx, r.Min.Y+26, "Active VNAV Constraint", label, gfx.Body)
	ident, alt := "_____", "_____"
	if st.wpt != nil {
		ident, alt = st.wpt.Ident, st.cons.String()
	}
	c.TextR(cx-10, r.Min.Y+52, ident, white, gfx.Ident)
	drawValueUnit(c, cx+10, r.Min.Y+56, alt, "FT", cyan, gfx.Body, 0)
	if st.invalid != "" {
		c.TextC(cx, r.Min.Y+82, st.invalid, yellow, gfx.Label)
	}

	u.toggleKey(c, vnEnabled, "VNAV\nEnabled", u.vnav.on, true, func() { u.vnav.on = !u.vnav.on })
	vs := "_____"
	if u.vnav.on && u.state.Valid && u.state.GSKt > 35 {
		vs = fmt.Sprintf("%.0f", st.vsTarget)
		if st.wpt == nil {
			vs = fmt.Sprintf("%.0f", -nav.PathVS(u.state.GSKt, u.vnav.fpaDeg))
		}
	}
	u.valueKey(c, vnVS, "VS Target", vs, "FPM", u.vnav.on && u.state.GSKt > 35, func() {
		u.push(newNumPage("VS Target", "FPM", "", 4, "", func(d string, _ bool) {
			// the angle that gives this rate at the present ground speed
			v := float64(atoi(d))
			if gs := u.state.GSKt; gs > 35 && v > 0 {
				u.vnav.fpaDeg = math.Min(vnavMaxFPA, nav.PathAngle(v, gs/60)) // v feet in a minute's flight
			}
		}))
	})
	u.valueKey(c, vnFPA, "FPA", fmt.Sprintf("-%.2f", u.vnav.fpaDeg), "°", u.vnav.on, func() {
		u.push(newNumPage("Flight Path Angle", "°", "#.##", 0, fmt.Sprintf("%03.0f", u.vnav.fpaDeg*100), func(d string, _ bool) {
			if v := float64(atoi(d)) / 100; v > 0 && v <= vnavMaxFPA {
				u.vnav.fpaDeg = v
			}
		}))
	})

	c.HLine(r.Min.X+10, r.Max.X-10, r.Min.Y+176, keyRim)
	vsr, tod, dev := "____", "__:__", "_____"
	todLabel := "Time to TOD"
	if st.valid {
		vsr = fmt.Sprintf("%.0f", st.vsrFpm)
		if st.descent {
			todLabel = "Time to BOD"
			tod = geo.FormatDuration(st.toBOD)
			dev = fmt.Sprintf("%+.0f", st.devFt)
		} else {
			tod = geo.FormatDuration(st.toTOD)
		}
	}
	col := []int{r.Min.X + 70, cx, r.Max.X - 75}
	c.TextC(col[0], r.Min.Y+182, "VS Required", label, gfx.Body)
	c.TextC(col[1], r.Min.Y+182, todLabel, label, gfx.Body)
	c.TextC(col[2], r.Min.Y+182, "Vertical Deviation", label, gfx.Body)
	drawValueUnit(c, col[0], r.Min.Y+206, vsr, "FPM", white, gfx.Ident, 1)
	drawValueUnit(c, col[1], r.Min.Y+206, tod, "", white, gfx.Ident, 1)
	drawValueUnit(c, col[2], r.Min.Y+206, dev, "FT", white, gfx.Ident, 1)
}

// ---- altitude constraint options (guide table 4-2) ----

// altOptions edits the constraint at a plan waypoint: Type, Altitude,
// Revert Constraint and Remove Constraint.
type altOptions struct {
	w *navdb.Waypoint
	i int
}

func (p *altOptions) title() string        { return "VNAV Options - " + p.w.Ident }
func (p *altOptions) keys(*Unit) frameKeys { return frameKeys{} }

var consKinds = []byte{'@', '+', '-'}
var consKindNames = []string{"At", "At or Above", "At or Below"}

func (p *altOptions) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconVNAV, "VNAV Options - "+p.w.Ident)
	fp := u.Nav.Plan()
	if fp == nil || p.i >= len(fp.Waypoints) || fp.Waypoints[p.i] != p.w {
		u.back()
		return
	}
	cur, _, has := u.consAt(fp, p.i)
	_, _, hasDB := dbCons(fp, p.i)
	edit := func(f func(a *altCons)) {
		a := cur
		if !has {
			a = altCons{kind: '@'}
		}
		a.user, a.off = true, false
		f(&a)
		u.altCons[p.w] = &a
	}
	kind := "At"
	for i, k := range consKinds {
		if has && cur.kind == k {
			kind = consKindNames[i]
		}
	}
	if has && cur.kind == 'B' {
		kind = "Between"
	}
	k := func(i int) image.Rectangle {
		x, y := r.Min.X+20+(i%2)*200, r.Min.Y+30+(i/2)*70
		return image.Rect(x, y, x+180, y+64)
	}
	u.valueKey(c, k(0), "Type", kind, "", true, func() {
		u.push(&choicePage{heading: "Constraint Type", choices: consKindNames, set: func(i int) {
			edit(func(a *altCons) { a.kind = consKinds[i] })
		}})
	})
	alt := "_____"
	if has {
		alt = cur.String()
	}
	u.valueKey(c, k(1), "Altitude", alt, "FT", true, func() {
		u.push(newNumPage("Altitude", "FT", "", 5, "", func(d string, _ bool) {
			edit(func(a *altCons) {
				a.ft = float64(atoi(d))
				if a.kind == 'B' {
					a.kind = '@'
				}
			})
		}))
	})
	u.drawKey(c, k(2), &softKey{label: "Revert\nConstraint", disabled: !hasDB || !has || !cur.user, fn: func() {
		delete(u.altCons, p.w)
	}})
	u.drawKey(c, k(3), &softKey{label: "Remove\nConstraint", disabled: !has || cur.off, fn: func() {
		a := cur
		a.off = true
		u.altCons[p.w] = &a
		u.back()
	}})
	if u.model != GNC355 {
		// PG 4.2.1.4: an ATK waypoint to put a constraint at
		u.drawKey(c, k(4), &softKey{label: "Along Track", disabled: !fp.CanATK(p.i), fn: func() {
			(&fplPage{}).openATK(u, p.i, func() { p.i = slices.Index(u.Nav.Plan().Waypoints, p.w) })
		}})
	}
}
