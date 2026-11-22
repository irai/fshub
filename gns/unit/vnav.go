package unit

import (
	"fmt"
	"image"
	"math"
	"time"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// Vertical navigation, per pilot guide section 10: a target altitude (MSL or
// above the reference waypoint) at an offset before/after a reference
// waypoint, a descent profile (default -400 fpm), the vertical speed required
// (VSR), and optional messages one minute before the descent and 500 ft
// above the target. Values are entered here with knob increments rather than
// digit by digit.
type vnavSettings struct {
	targetFt  int     // target altitude (0 = not set)
	aboveWpt  bool    // true: target is above the waypoint elevation (AGL)
	offsetNM  float64 // distance from the reference waypoint
	after     bool    // offset after (true) or before (false) the waypoint
	refIdx    int     // plan waypoint index; -1 = last plan waypoint / direct-to target
	profileFm int     // vertical speed profile, fpm (negative = descent)
	messages  bool

	approachMsg, targetMsg bool // messages already given
}

func defaultVNAV() vnavSettings { return vnavSettings{refIdx: -1, profileFm: -400} }

// vnavState is the computed profile.
type vnavState struct {
	valid      bool
	ref        *navdb.Waypoint
	distNM     float64 // along-track distance to the target point
	targetMSL  float64
	vsrFpm     float64       // vertical speed required now
	toDescent  time.Duration // time until the descent should begin (0 = descending)
	nearTarget bool          // within 500 ft of the target: VSR blanked
}

// refWaypoint returns the reference waypoint and its plan index (-1 if direct).
func (u *Unit) vnavRef() (*navdb.Waypoint, int) {
	if fp := u.Nav.Plan(); fp != nil && u.Nav.ActiveIndex() >= 0 && len(fp.Waypoints) > 0 {
		i := u.vnav.refIdx
		if i < 0 || i >= len(fp.Waypoints) {
			i = len(fp.Waypoints) - 1
		}
		return fp.Waypoints[i], i
	}
	if d := u.Nav.DirectTarget(); d != nil {
		return d, -1
	}
	return nil, -1
}

// vnavCompute evaluates the profile; valid only with a destination, a target
// altitude, ground speed above 35 kt and not in SUSP (guide).
func (u *Unit) vnavCompute() vnavState {
	var st vnavState
	v := u.vnav
	s := u.sol
	if v.targetFt <= 0 || !s.Active || !u.state.Valid || s.GSKt <= 35 || s.OBSAnnun == "SUSP" {
		return st
	}
	ref, idx := u.vnavRef()
	if ref == nil {
		return st
	}
	// distance along the route to the reference waypoint
	dist := s.DISNM
	if fp := u.Nav.Plan(); idx >= 0 && fp != nil {
		active := u.Nav.ActiveIndex()
		if idx < active {
			return st // reference already passed
		}
		for i := active + 1; i <= idx; i++ {
			dist += fp.LegDistance(i)
		}
	}
	if v.after {
		dist += v.offsetNM
	} else {
		dist -= v.offsetNM
	}
	if dist <= 0 {
		return st
	}
	st.valid, st.ref, st.distNM = true, ref, dist
	st.targetMSL = float64(v.targetFt)
	if v.aboveWpt {
		st.targetMSL += ref.ElevFt
	}
	diff := st.targetMSL - u.state.AltFt // negative = descent needed
	minutes := dist / s.GSKt * 60
	st.vsrFpm = diff / minutes
	st.nearTarget = math.Abs(diff) <= 500
	if v.profileFm != 0 && diff/float64(v.profileFm) > 0 {
		// distance needed to change altitude at the profile rate
		need := diff / float64(v.profileFm) / 60 * s.GSKt
		if d := dist - need; d > 0 {
			st.toDescent = time.Duration(d / s.GSKt * float64(time.Hour))
		}
	}
	return st
}

// vnavMessages raises the optional VNAV messages; called from Update.
func (u *Unit) vnavMessages() {
	if !u.vnav.messages {
		return
	}
	st := u.vnavCompute()
	if !st.valid {
		u.vnav.approachMsg, u.vnav.targetMsg = false, false
		return
	}
	if st.toDescent > 0 && st.toDescent <= time.Minute && !u.vnav.approachMsg {
		u.vnav.approachMsg = true
		u.msgs = append(u.msgs, "Approaching VNAV profile")
	}
	if st.toDescent == 0 && st.nearTarget && !u.vnav.targetMsg {
		u.vnav.targetMsg = true
		u.msgs = append(u.msgs, "Approaching target altitude")
	}
}

// ---- VNAV page ----

type vnavPage struct{ sel int }

const (
	vnFieldTarget = iota
	vnFieldRef
	vnFieldOffset
	vnFieldBefore
	vnFieldWpt
	vnFieldProfile
	vnFieldCount
)

func (p *vnavPage) title() string { return "VNAV" }

func (p *vnavPage) cursorOn(u *Unit) bool {
	p.sel = vnFieldTarget
	return true
}

func (p *vnavPage) turn(u *Unit, k Knob, n int) {
	if k == RightOuter {
		p.sel = clamp(p.sel+n, 0, vnFieldCount-1)
		return
	}
	v := &u.vnav
	switch p.sel {
	case vnFieldTarget:
		v.targetFt = clamp(v.targetFt+100*n, 0, 50000)
	case vnFieldRef:
		v.aboveWpt = !v.aboveWpt
	case vnFieldOffset:
		v.offsetNM = math.Max(0, math.Round((v.offsetNM+float64(n))*10)/10)
	case vnFieldBefore:
		_, idx := u.vnavRef()
		last := true
		if fp := u.Nav.Plan(); fp != nil && idx >= 0 && idx < len(fp.Waypoints)-1 {
			last = false
		}
		// "After" is not available for the last waypoint (guide)
		v.after = !v.after && !last
	case vnFieldWpt:
		if fp := u.Nav.Plan(); fp != nil && len(fp.Waypoints) > 0 {
			_, idx := u.vnavRef()
			if idx < 0 {
				idx = len(fp.Waypoints) - 1
			}
			idx = ((idx+n)%len(fp.Waypoints) + len(fp.Waypoints)) % len(fp.Waypoints)
			v.refIdx = idx
			if idx == len(fp.Waypoints)-1 {
				v.after = false
			}
		}
	case vnFieldProfile:
		v.profileFm = clamp(v.profileFm+50*n, -9950, 9950)
	}
	v.approachMsg, v.targetMsg = false, false
}

func (p *vnavPage) key(u *Unit, k Key) bool {
	switch k {
	case KeyMENU:
		label := "VNAV Messages On?"
		if u.vnav.messages {
			label = "VNAV Messages Off?"
		}
		u.openMenu("VNAV MENU",
			menuItem{label: label, fn: func() { u.vnav.messages = !u.vnav.messages }},
			menuItem{label: "Restore Defaults?", fn: func() { u.vnav = defaultVNAV() }},
		)
		return true
	case KeyENT:
		if u.cursor {
			p.sel = clamp(p.sel+1, 0, vnFieldCount-1)
		}
		return true
	}
	return false
}

func (p *vnavPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 4
	y := r.Min.Y + 2
	v := u.vnav
	sel := func(f int) bool { return u.cursor && p.sel == f }
	c.TextC(r.Min.X+r.Dx()/2, y, "VERTICAL NAVIGATION", gfx.White, 1)
	y += gfx.CharH + 6

	c.Text(x, y, "TARGET ALTITUDE", gfx.Cyan, 1)
	y += gfx.CharH + 1
	alt := "_____ft"
	if v.targetFt > 0 {
		alt = fmt.Sprintf("%5dft", v.targetFt)
	}
	field(c, x+8, y, alt, sel(vnFieldTarget))
	ref := "MSL"
	if v.aboveWpt {
		ref = "Above Wpt"
	}
	field(c, x+90, y, ref, sel(vnFieldRef))
	y += gfx.CharH + 4

	c.Text(x, y, "AT", gfx.Cyan, 1)
	field(c, x+24, y, fmt.Sprintf("%.1fnm", v.offsetNM), sel(vnFieldOffset))
	ba := "Before"
	if v.after {
		ba = "After"
	}
	field(c, x+90, y, ba, sel(vnFieldBefore))
	wpt := "_____"
	if w, _ := u.vnavRef(); w != nil {
		wpt = w.Ident
	}
	field(c, x+150, y, wpt, sel(vnFieldWpt))
	y += gfx.CharH + 8

	c.Text(x, y, "VS PROFILE", gfx.Cyan, 1)
	field(c, x+110, y, fmt.Sprintf("%dfpm", v.profileFm), sel(vnFieldProfile))
	y += gfx.CharH + 3
	st := u.vnavCompute()
	c.Text(x, y, "VS REQUIRED", gfx.Cyan, 1)
	vsr := "____fpm"
	if st.valid && !st.nearTarget {
		vsr = fmt.Sprintf("%.0ffpm", st.vsrFpm)
	}
	c.Text(x+110, y, vsr, gfx.Green, 1)
	y += gfx.CharH + 3
	c.Text(x, y, "TIME TO VNAV", gfx.Cyan, 1)
	ttv := "__:__"
	if st.valid {
		ttv = fmtDur(st.toDescent)
		if st.toDescent == 0 {
			ttv = "00:00"
		}
	}
	c.Text(x+110, y, ttv, gfx.Green, 1)
	y += gfx.CharH + 6
	msgs := "VNAV messages off"
	if v.messages {
		msgs = "VNAV messages on"
	}
	c.Text(x, y, msgs, gfx.Cyan, 1)
}
