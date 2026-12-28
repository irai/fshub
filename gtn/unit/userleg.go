package unit

import (
	"errors"
	"fmt"
	"image"
	"math"
	"strconv"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// ---- Along Track waypoints and holds at a waypoint ----
//
// What the pilot adds to a flight plan's waypoints (GTN PG 4.2.1.4, 4.2.3 and
// 5.8; GNC 355 PG 3-43 and 3-54), laid out from the GTN trainer (6.72). The
// engine side is gns/nav/userleg.go. The GNC 355 has holds only.

// changeLegs applies an edit of a plan's ATK waypoints or holds: to the
// active plan through the engine, or to a catalog plan, which is stored.
func (p *fplPage) changeLegs(u *Unit, active func(*nav.Engine), stored func(*nav.FlightPlan)) {
	if p.cat != nil {
		stored(p.cat)
		u.keepCatalogPlan(p.cat)
		return
	}
	active(u.Nav)
	u.recompute()
}

// ---- notices ----

// noticePage is a window over the dimmed page it came from that only needs OK
// (trainer: INVALID ENTRY).
type noticePage struct{ heading, text string }

func (p *noticePage) title() string { return p.heading }
func (p *noticePage) keys(u *Unit) frameKeys {
	return frameKeys{back: &softKey{label: "Cancel", icon: iconCancel, fn: u.back}}
}

func (p *noticePage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	if n := len(u.stack); n >= 2 {
		below := u.stack[n-2]
		u.drawBehind(c, r, func() { below.draw(u, c, r) })
	}
	wr, ok := gtnConfirmWin, gtnConfirmOK
	if u.model == GNC355 {
		wr, ok = image.Rect(79, 9, 470, 173), gncConfirmOK
	}
	c.FillRound(wr, 8, black)
	c.RoundRect(wr, 8, 1, keyRim)
	u.block(r)
	cx := wr.Min.X + wr.Dx()/2
	c.TextC(cx, wr.Min.Y+8, p.heading, white, gfx.Ident)
	for i, l := range wrapText(p.text, gfx.Body, wr.Dx()-30) {
		c.TextC(cx, wr.Min.Y+50+i*gfx.LineH(gfx.Body), l, white, gfx.Body)
	}
	u.bigKey(c, ok, &softKey{label: "OK", fn: u.back})
}

// ---- Along Track Offset ----

// openATK shows the Along Track Offset keypad for plan waypoint i. Mode puts
// the waypoint before or after the reference; at the ends of the plan it is
// fixed, and the entry starts at 1 NM, as nothing else is possible (trainer).
// done is called once the waypoint is made.
func (p *fplPage) openATK(u *Unit, i int, done func()) {
	fp := p.plan(u)
	lo, hi := fp.ATKLimits(i)
	if lo == 0 && hi == 0 {
		// the waypoint is alone, or the legs beside it are not straight
		u.push(&noticePage{"Could not create ATK WPT", "Along Track Waypoint could not be created"})
		return
	}
	both := lo < 0 && hi > 0
	start := "1"
	if both {
		start = "0"
	}
	np := newNumPage("Along Track Offset", "NM", "", 3, start, func(string, bool) { done() })
	np.pad = true
	np.neg = lo < 0 && (hi == 0 || u.atkBefore)
	np.mode = &numMode{label: "Mode", value: func() string {
		if np.neg {
			return "Before"
		}
		return "After"
	}}
	if both {
		np.mode.fn = func() {
			np.neg = !np.neg
			u.atkBefore = np.neg
		}
	}
	np.check = func(d string, neg bool) bool {
		nm := atoi(d)
		if neg {
			nm = -nm
		}
		var err error
		p.changeLegs(u, func(e *nav.Engine) { err = e.AddATK(i, nm) },
			func(cat *nav.FlightPlan) { _, err = cat.InsertATK(i, nm) })
		switch {
		case err == nil:
			return true
		case errors.Is(err, nav.ErrATKRange):
			text := fmt.Sprintf("Value must be between %d and %d", lo, hi)
			if !both {
				text = fmt.Sprintf("Value must be between 1 and %d", max(-lo, hi))
			}
			u.push(&noticePage{"INVALID ENTRY", text})
		default:
			u.push(&noticePage{"Could not create ATK WPT", "Along Track Waypoint could not be created"})
		}
		return false // the entry stays (trainer)
	}
	u.push(np)
}

// ---- Hold At Waypoint ----

// holdPage defines a hold: course, direction and turn, straight legs by time
// or distance, and the expect further clearance time, with a preview. Load
// Hold hands it to load (trainer, PG 4.2.3).
type holdPage struct {
	fix      *navdb.Waypoint
	plan     *nav.FlightPlan // drawn on the preview, or nil
	course   float64         // true, as shown: towards the fix, or away from it
	outbound bool
	left     bool
	byDist   bool
	legTime  time.Duration
	legNM    float64
	efc      time.Time
	load     func(nav.UserHold)
}

// newHoldPage starts from a hold (Edit Hold), or with cur nil from the
// trainer's defaults: inbound on the course the waypoint is reached on, right
// turns, one minute, EFC in half an hour.
func newHoldPage(u *Unit, fix *navdb.Waypoint, plan *nav.FlightPlan, course float64, cur *nav.UserHold, load func(nav.UserHold)) *holdPage {
	p := &holdPage{fix: fix, plan: plan, course: course, legTime: time.Minute, legNM: nav.DefaultHoldNM, load: load}
	if cur != nil {
		p.course, p.left, p.byDist, p.efc = cur.Course, cur.Left, cur.DistNM > 0, cur.EFC
		if cur.DistNM > 0 {
			p.legNM = cur.DistNM
		} else if cur.Time > 0 {
			p.legTime = cur.Time
		}
	}
	if p.efc.IsZero() {
		p.efc = u.now().UTC().Add(30 * time.Minute).Truncate(time.Minute)
	}
	return p
}

func (p *holdPage) title() string { return "Hold At Waypoint" }

// hold is the hold as set on the page.
func (p *holdPage) hold() nav.UserHold {
	h := nav.UserHold{Course: geo.Norm360(p.course), Left: p.left, Time: p.legTime, EFC: p.efc}
	if p.outbound {
		h.Course = geo.Norm360(p.course + 180)
	}
	if p.byDist {
		h.DistNM, h.Time = p.legNM, 0
	}
	return h
}

// side is where the pattern lies: "Hold SW of YSCN" (trainer: the side the
// aircraft comes back from).
func (p *holdPage) side(u *Unit) string {
	brg := geo.Norm360(p.hold().Course + 180 - magVar(u, p.fix))
	pt := [8]string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"}[int(math.Round(brg/45))%8]
	return "Hold " + pt + " of " + p.fix.Ident
}

func (p *holdPage) keys(u *Unit) frameKeys {
	return frameKeys{
		back:  &softKey{label: "Cancel", icon: iconCancel, fn: u.back},
		right: []*softKey{{label: "Load Hold", fn: func() { p.accept(u) }}},
	}
}

func (p *holdPage) accept(u *Unit) {
	u.back()
	p.load(p.hold())
}

// holdGeometry is the page's layout (GTN: trainer, scaled).
type holdGeometry struct {
	keys    [6]image.Rectangle
	preview image.Rectangle
	side    image.Rectangle
}

var (
	holdGTN = holdGeometry{
		keys: [6]image.Rectangle{
			image.Rect(93, 27, 207, 93), image.Rect(217, 27, 331, 93), image.Rect(341, 27, 455, 93),
			image.Rect(93, 99, 207, 165), image.Rect(217, 99, 331, 165), image.Rect(341, 99, 455, 165),
		},
		preview: image.Rect(93, 170, 207, 234),
		side:    image.Rect(219, 179, 455, 219),
	}
	// GNC 355: the same keys in its shorter screen (not observed)
	holdGNC = holdGeometry{
		keys: [6]image.Rectangle{
			image.Rect(93, 3, 207, 57), image.Rect(217, 3, 331, 57), image.Rect(341, 3, 455, 57),
			image.Rect(93, 61, 207, 115), image.Rect(217, 61, 331, 115), image.Rect(341, 61, 455, 115),
		},
		preview: image.Rect(93, 119, 207, 173),
		side:    image.Rect(219, 128, 455, 164),
	}
)

func (u *Unit) holdGeom() *holdGeometry {
	if u.model == GNC355 {
		return &holdGNC
	}
	return &holdGTN
}

func (p *holdPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	if u.model != GNC355 {
		drawTitle(c, r, iconNone, p.title())
		drawHoldIcon(c, r.Min.X+r.Dx()/2-gfx.TextW(p.title(), gfx.Body)/2-15, r.Min.Y+13, 20, white)
	}
	g := u.holdGeom()
	for _, k := range [2]int{0, 3} { // Course belongs to Direction, Leg Type to its value
		c.HLine(g.keys[k].Max.X, g.keys[k+1].Min.X, g.keys[k].Min.Y+g.keys[k].Dy()/2, keyRim)
	}
	mv := magVar(u, p.fix)
	crs := u.fmtAngle(p.course, mv)
	u.valueKey(c, g.keys[0], "Course", crs, u.angleU(), true, func() {
		np := newNumPage("Course Angle", u.angleU(), "", 3, crs, func(d string, _ bool) { p.course = u.parseAngle(float64(atoi(d)), mv) })
		np.pad, np.hint = true, "Angle Entry / Psh Enter"
		np.check = func(d string, _ bool) bool { return u.inRange(atoi(d) <= 360, "0 and 360") }
		u.push(np)
	})
	dir := "Inbound"
	if p.outbound {
		dir = "Outbound"
	}
	u.valueKey(c, g.keys[1], "Direction", dir, "", true, func() { p.outbound = !p.outbound })
	turn := "Right Turn"
	if p.left {
		turn = "Left Turn"
	}
	u.valueKey(c, g.keys[2], "Turn", turn, "", true, func() { p.left = !p.left })
	if p.byDist {
		u.valueKey(c, g.keys[3], "Leg Type", "Distance", "", true, func() { p.byDist = false })
		u.valueKey(c, g.keys[4], "Leg Distance", u.fmtDist(p.legNM), u.distU(), true, func() { p.enterDist(u) })
	} else {
		u.valueKey(c, g.keys[3], "Leg Type", "Time", "", true, func() { p.byDist = true })
		u.valueKey(c, g.keys[4], "Leg Time", fmtMMSS(p.legTime), "", true, func() { p.enterTime(u) })
	}
	// EFC is in UTC whatever the clock shows (trainer)
	u.valueKey(c, g.keys[5], "EFC", p.efc.Format("15:04"), "UTC", true, func() { p.enterEFC(u) })
	u.bigKey(c, g.preview, &softKey{label: "Preview", icon: iconMap, fn: func() { u.push(&holdPreview{p}) }})
	c.FillRound(g.side, 5, black)
	c.RoundRect(g.side, 5, 1, white)
	drawCaption(c, g.side, truncate(p.side(u), gfx.Body, g.side.Dx()-8), white, gfx.Body)
}

func (p *holdPage) enterTime(u *Unit) {
	np := newNumPage("Leg Time (MM:SS)", "", "##:##", 0, fmtMMSS(p.legTime), func(d string, _ bool) {
		p.legTime = time.Duration(atoi(d[:2])*60+atoi(d[2:])) * time.Second
	})
	np.hint = "Timer Entry / Psh Enter"
	np.check = func(d string, _ bool) bool {
		return u.inRange(atoi(d) > 0 && atoi(d[2:]) < 60, "00:01 and 99:59")
	}
	u.push(np)
}

func (p *holdPage) enterDist(u *Unit) {
	np := newNumPage("Leg Distance", u.distU(), "", 4, "", func(d string, _ bool) {
		v, _ := strconv.ParseFloat(d, 64)
		p.legNM = v / u.distK()
	})
	np.digits, np.dot = []byte(u.fmtDist(p.legNM)), true
	np.check = func(d string, _ bool) bool {
		v, err := strconv.ParseFloat(d, 64)
		return u.inRange(err == nil && v >= 0.1 && v <= 99.9, "0.1 and 99.9")
	}
	u.push(np)
}

func (p *holdPage) enterEFC(u *Unit) {
	np := newNumPage("Expect Further Clearance", "UTC", "##:##", 0, p.efc.Format("1504"), func(d string, _ bool) {
		// the next time it is that hour
		now := u.now().UTC()
		t := time.Date(now.Year(), now.Month(), now.Day(), atoi(d[:2]), atoi(d[2:]), 0, 0, time.UTC)
		if t.Before(now) {
			t = t.AddDate(0, 0, 1)
		}
		p.efc = t
	})
	np.hint = "Time Entry / Psh Enter"
	np.check = func(d string, _ bool) bool {
		return u.inRange(atoi(d[:2]) < 24 && atoi(d[2:]) < 60, "00:00 and 23:59")
	}
	u.push(np)
}

// inRange shows INVALID ENTRY when an entry is not ok.
func (u *Unit) inRange(ok bool, limits string) bool {
	if !ok {
		u.push(&noticePage{"INVALID ENTRY", "Value must be between " + limits})
	}
	return ok
}

// parseAngle is the inverse of fmtAngle: a course as shown, to true.
func (u *Unit) parseAngle(deg, magVar float64) float64 {
	switch u.units.nav {
	case navTrue:
		magVar = 0
	case navUser:
		magVar = u.units.userVar
	}
	return geo.Norm360(deg + magVar)
}

func fmtMMSS(d time.Duration) string {
	s := int(d.Seconds())
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

// holdPreview shows the hold on a north-up map, with Load Hold (trainer).
type holdPreview struct{ p *holdPage }

func (v *holdPreview) title() string { return "Hold Preview" }

func (v *holdPreview) keys(u *Unit) frameKeys {
	return frameKeys{right: []*softKey{{label: "Load Hold", fn: func() {
		u.back() // the preview
		v.p.accept(u)
	}}}}
}

func (v *holdPreview) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	p := v.p
	c.Fill(r, black)
	mr := r
	if u.model != GNC355 {
		drawTitle(c, r, iconNone, p.side(u))
		mr.Min.Y += 26
	}
	sub := c.Sub(mr)
	lap := nav.HoldLap(previewLeg(p), u.holdKt(), u.state.AltFt)
	mid, span := fitBox(append([]geo.LatLon{p.fix.Pos}, lap...))
	px := math.Min(float64(mr.Dx())*0.8/math.Max(span[0], 0.5), float64(mr.Dy())*0.75/math.Max(span[1], 0.5))
	view := mapView{r: mr, centre: image.Pt(mr.Min.X+mr.Dx()/2, mr.Min.Y+mr.Dy()/2+4), pxPerNM: px, pos: mid}
	if u.terrainAvailable() {
		u.shadeTerrain(sub, view, mr, nil, "hold")
	}
	if p.plan != nil {
		for i := 1; i < len(p.plan.Waypoints); i++ {
			a, b := view.project(p.plan.Waypoints[i-1].Pos), view.project(p.plan.Waypoints[i].Pos)
			sub.ThickLine(a.X, a.Y, b.X, b.Y, 2, white)
		}
	}
	for i := 1; i < len(lap); i++ {
		a, b := view.project(lap[i-1]), view.project(lap[i])
		sub.ThickLine(a.X, a.Y, b.X, b.Y, 2, cyan)
	}
	pt := view.project(p.fix.Pos)
	drawWaypointSymbol(sub, pt, p.fix)
	w := gfx.TextW(p.fix.Ident, gfx.Label)
	lr := image.Rect(pt.X-w/2-3, pt.Y-26, pt.X+w/2+3, pt.Y-10)
	sub.Fill(lr, white)
	sub.TextC(pt.X, lr.Min.Y, p.fix.Ident, black, gfx.Label)
	if u.state.Valid {
		if a := view.project(u.state.Pos); a.In(mr) {
			drawAircraft(sub, a, u.state.TrackTrue)
		}
	}
	nx, ny := float64(mr.Min.X+18), float64(mr.Min.Y+10)
	sub.FillPoly([][2]float64{{nx, ny}, {nx + 9, ny + 24}, {nx - 9, ny + 24}}, white)
	sub.TextC(int(nx), int(ny)+10, "N", black, gfx.Label)
	// a scale bar about 30 pixels long
	nm := mapRanges[0]
	for _, m := range mapRanges {
		if m*px <= 45 {
			nm = m
		}
	}
	x1, y1 := mr.Max.X-8, mr.Max.Y-6
	x0 := x1 - int(nm*px)
	sub.HLine(x0, x1, y1, white)
	sub.VLine(x0, y1-4, y1, white)
	sub.VLine(x1, y1-4, y1, white)
	num, unit := u.mapRangeLabel(nm)
	drawValueUnit(sub, x1, y1-20, num, unit, white, gfx.Label, 2)
}

// previewLeg is the page's hold as a plan leg.
func previewLeg(p *holdPage) *nav.PlanLeg {
	fp := &nav.FlightPlan{Waypoints: []*navdb.Waypoint{p.fix}}
	return fp.Leg(fp.Waypoints[fp.SetHold(0, p.hold())])
}

// holdKt is the ground speed a hold is drawn and measured for: 120 kt when
// too slow to fly one (trainer: 8.0 NM once round a one-minute hold, parked).
func (u *Unit) holdKt() float64 {
	if u.state.GSKt < 35 {
		return 120
	}
	return u.state.GSKt
}

// openHold shows Hold At Waypoint for plan waypoint i: a new hold, or the one
// there (Edit Hold). done is called once it is loaded.
func (p *fplPage) openHold(u *Unit, i int, done func()) {
	fp := p.plan(u)
	var cur *nav.UserHold
	if j := fp.HoldAt(i); j >= 0 {
		h := fp.Leg(fp.Waypoints[j]).UserHold()
		cur = &h
	}
	course := fp.HoldCourse(i)
	if p.cat == nil && u.Nav.DirectTarget() == fp.Waypoints[i] {
		// going direct to it, the course flown (trainer)
		course = geo.Norm360(geo.Bearing(fp.Waypoints[i].Pos, u.Nav.DirectOrigin()) + 180)
	}
	u.push(newHoldPage(u, fp.Waypoints[i], fp, course, cur, func(h nav.UserHold) {
		p.changeLegs(u, func(e *nav.Engine) { e.SetHold(i, h) }, func(cat *nav.FlightPlan) { cat.SetHold(i, h) })
		done()
	}))
}

// ---- Hold Options ----

// holdOptions is the window a hold's row opens beside the dimmed flight plan:
// Activate Hold, Insert After, Edit Hold, Exit Hold while holding, and Remove
// (trainer).
type holdOptions struct {
	fpl *fplPage
	i   int // the hold's plan index
}

func (p *holdOptions) title() string        { return "Hold Options" }
func (p *holdOptions) keys(*Unit) frameKeys { return frameKeys{} }

// Hold Options geometry (trainer, scaled)
var (
	hoWin      = image.Rect(277, 0, 480, 242)
	hoActivate = image.Rect(285, 28, 473, 90)
	hoAfter    = image.Rect(285, 100, 375, 162)
	hoEdit     = image.Rect(383, 100, 473, 162)
	hoExit     = image.Rect(285, 170, 375, 233)
	hoRemove   = image.Rect(383, 170, 473, 233)
)

func (p *holdOptions) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	f := p.fpl
	fp := f.plan(u)
	if fp == nil || p.i >= len(fp.Waypoints) || !fp.Leg(fp.Waypoints[p.i]).IsUserHold() {
		u.back()
		return
	}
	i, w, cat := p.i, fp.Waypoints[p.i], f.cat != nil
	u.drawBehind(c, r, func() {
		f.sel = i
		f.draw(u, c, r)
		f.sel = -1
	})
	c.FillRound(hoWin, 8, slateDk)
	c.RoundRect(hoWin, 8, 1, keyRim)
	u.block(r)
	c.TextC(hoWin.Min.X+hoWin.Dx()/2, hoWin.Min.Y+5, p.title(), white, gfx.Body)
	u.bigKey(c, hoActivate, &softKey{label: "Activate Hold", disabled: cat, fn: func() {
		u.push(&gtnConfirm{text: "Activate Leg?", from: holdLength(fp.Leg(w)), to: w.Ident, hold: true, ok: func() {
			u.back() // the options
			u.Nav.ActivateLeg(i)
			u.recompute()
		}})
	}})
	u.bigKey(c, hoAfter, &softKey{label: "Insert\nAfter", fn: func() {
		u.back()
		u.push(newKeypad(nil, func(nw *navdb.Waypoint) { f.insert(u, i+1, nw) }))
	}})
	u.bigKey(c, hoEdit, &softKey{label: "Edit\nHold", fn: func() { f.openHold(u, i-1, u.back) }})
	u.bigKey(c, hoExit, &softKey{label: "Exit\nHold", disabled: cat || i != u.Nav.ActiveIndex() || !u.Nav.InHold(), fn: func() {
		u.push(&gtnConfirm{text: "Exit Hold at " + w.Ident + "?", ok: func() {
			u.back()
			u.Nav.ExitHold()
			u.recompute()
		}})
	}})
	u.bigKey(c, hoRemove, &softKey{label: "Remove", fn: func() {
		u.push(&gtnConfirm{text: "Remove Holding Pattern?", ok: func() {
			u.back()
			f.changeLegs(u, func(e *nav.Engine) { e.RemoveWaypoint(i) }, func(cat *nav.FlightPlan) { cat.Remove(i) })
		}})
	}})
}

// holdLength is a hold's straight leg, "01:00" or "4.0 NM".
func holdLength(l *nav.PlanLeg) string {
	h := l.UserHold()
	if h.DistNM > 0 {
		return fmt.Sprintf("%.1f NM", h.DistNM)
	}
	if h.Time <= 0 {
		h.Time = time.Minute // a procedure's hold without a length
	}
	return fmtMMSS(h.Time)
}

// holdLabel is what a hold's row shows over its waypoint: "Hold 01:00", and
// while holding the time on the present straight leg. At an Along Track
// waypoint its name stands for "Hold": "YSCN +3 01:00" (trainer).
func (u *Unit) holdLabel(fp *nav.FlightPlan, i int, active bool) string {
	name := "Hold "
	if i > 0 && fp.ATK(fp.Waypoints[i-1]) != nil {
		name = fp.Waypoints[i].Ident + " "
	}
	if active && u.sol.Holding {
		return name + fmtMMSS(u.sol.HoldTimer)
	}
	return name + holdLength(fp.Leg(fp.Waypoints[i]))
}

// ---- EFC ----

// updateEFC gives "HOLD EXPIRED" when the EFC time passes in a hold of the
// pilot's (GTN PG, messages; the GNC has the same).
func (u *Unit) updateEFC(now time.Time) {
	l := u.Nav.ActiveHold()
	if !l.IsUserHold() || l.EFC.IsZero() || now.Before(l.EFC) || u.efcGiven.Equal(l.EFC) {
		return
	}
	u.efcGiven = l.EFC
	u.msgs = append(u.msgs, "HOLD EXPIRED - Holding EFC time has expired.")
}

// ---- OBS / SUSP / UNSUSP key ----

// obsLabel is what the OBS key does now: UNSUSP while sequencing is
// suspended, SUSP in a hold that is about to be left (trainer), else OBS.
func (u *Unit) obsLabel() string {
	switch {
	case u.sol.OBSAnnun == "SUSP":
		return "UNSUSP"
	case u.Nav.InHold():
		return "SUSP"
	}
	return "OBS"
}

// drawSuspKey is the key with the trainer's picture of each: the aircraft and
// the leg it goes on to (UNSUSP), or that leg crossed out (SUSP).
func (u *Unit) drawSuspKey(c *gfx.Canvas, r image.Rectangle, lbl string) {
	drawKeyFace(c, r, false)
	x0, y0 := r.Min.X+14, r.Min.Y+32
	x1, y1 := r.Max.X-16, r.Min.Y+11
	line := colorT(magenta)
	if lbl == "SUSP" {
		line = white
	}
	c.ThickLine(x0, y0, x1, y1, 1, line)
	if lbl == "SUSP" {
		mx, my := (x0+x1)/2, (y0+y1)/2
		c.ThickLine(mx-4, my-4, mx+4, my+4, 2, magenta)
		c.ThickLine(mx-4, my+4, mx+4, my-4, 2, magenta)
	}
	for x := x0 + 8; x < x1; x += 4 {
		c.Fill(image.Rect(x, y0, x+2, y0+1), line)
	}
	c.FillPoly([][2]float64{{float64(x0), float64(y0 - 6)}, {float64(x0 + 6), float64(y0)}, {float64(x0), float64(y0 + 6)}, {float64(x0 - 6), float64(y0)}}, magenta)
	c.Ring(x1, y1, 4, 2, cyan)
	drawPlane(c, x1-2, y0-2, 9, 0, white)
	c.TextC(r.Min.X+r.Dx()/2, r.Max.Y-gfx.LineH(gfx.Body)-2, lbl, white, gfx.Body)
	u.hit(r, func() {
		u.Nav.PressOBS()
		u.recompute()
	})
}

// ---- drawing ----

// drawHoldIcon draws a racetrack with an arrowhead, w wide, centred on (x, y).
func drawHoldIcon(c *gfx.Canvas, x, y, w int, col colorT) {
	h := w / 2
	r := image.Rect(x-w/2, y-h/2, x+w/2, y+h/2+1)
	c.RoundRect(r, h/2, 2, col)
	fx, fy := float64(x-w/6), float64(r.Min.Y+1)
	c.FillPoly([][2]float64{{fx - 4, fy}, {fx + 2, fy - 4}, {fx + 2, fy + 4}}, col)
}

// drawATKIcon is the map symbol of an Along Track waypoint: an orange square
// with a dot (trainer, PG figure 4-17).
func drawATKIcon(c *gfx.Canvas, pt image.Point) {
	c.RoundRect(image.Rect(pt.X-6, pt.Y-6, pt.X+7, pt.Y+7), 1, 2, icOrange)
	c.Disc(pt.X, pt.Y, 2, icOrange)
}

// drawPlanSymbol draws plan waypoint w: a hold has its waypoint's symbol
// already.
func drawPlanSymbol(c *gfx.Canvas, pt image.Point, fp *nav.FlightPlan, w *navdb.Waypoint) {
	switch {
	case fp.ATK(w) != nil:
		drawATKIcon(c, pt)
	case fp.Leg(w).IsUserHold():
	default:
		drawWaypointSymbol(c, pt, w)
	}
}

// drawATKs draws the Along Track waypoints of the route with their labels;
// they are not in the database the map's other waypoints come from.
func (u *Unit) drawATKs(c *gfx.Canvas, v mapView) {
	fp := u.Nav.Plan()
	if fp == nil {
		return
	}
	for i := max(0, u.Nav.DrawFrom()-1); i < len(fp.Waypoints); i++ {
		w := fp.Waypoints[i]
		if fp.ATK(w) == nil {
			continue
		}
		pt := v.project(w.Pos)
		if !pt.In(v.r) {
			continue
		}
		drawATKIcon(c, pt)
		u.mapDrawn = append(u.mapDrawn, drawnWpt{w: w, pt: pt})
		c.Text(pt.X+10, pt.Y-14, w.Ident, white, gfx.Label)
	}
}

// drawHolds draws the holds ahead (PG 8.8, trainer): dotted white, with the
// path of a teardrop or parallel entry as arrows; the entry being flown is
// magenta, and once it is over the racetrack is.
func (u *Unit) drawHolds(c *gfx.Canvas, v mapView) {
	for _, h := range u.Nav.MapHolds() {
		lap, entry := v.points(h.Lap), v.points(h.Entry)
		switch {
		case h.Active && len(entry) == 0:
			drawArrows(c, lap, v.r, magenta)
		case h.Active:
			drawDotted(c, lap, v.r, white)
			drawArrows(c, entry, v.r, magenta)
		default:
			drawDotted(c, lap, v.r, white)
			drawArrows(c, entry, v.r, white)
		}
	}
}

// points projects a path.
func (v mapView) points(ps []geo.LatLon) []image.Point { return gfx.Points(ps, v.project) }

// walk calls f every step pixels along a path, at the points inside r, with
// the direction there. Paths drawn at close ranges run far off the screen.
func walk(pts []image.Point, r image.Rectangle, step float64, f func(x, y, dx, dy float64)) {
	left := step / 2
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
		l := math.Hypot(dx, dy)
		if l == 0 {
			continue
		}
		if !image.Rect(a.X, a.Y, b.X, b.Y).Inset(-1).Overlaps(r) {
			left = step / 2
			continue
		}
		for ; left <= l; left += step {
			x, y := float64(a.X)+dx*left/l, float64(a.Y)+dy*left/l
			if image.Pt(int(x), int(y)).In(r) {
				f(x, y, dx/l, dy/l)
			}
		}
		left -= l
	}
}

// drawDotted is a dotted line.
func drawDotted(c *gfx.Canvas, pts []image.Point, r image.Rectangle, col colorT) {
	walk(pts, r, 6, func(x, y, _, _ float64) {
		c.Fill(image.Rect(int(x)-1, int(y)-1, int(x)+1, int(y)+1), col)
	})
}

// drawArrows is a line of dashes, each ending in an arrowhead.
func drawArrows(c *gfx.Canvas, pts []image.Point, r image.Rectangle, col colorT) {
	walk(pts, r, 14, func(x, y, dx, dy float64) {
		c.ThickLine(int(x-dx*5), int(y-dy*5), int(x), int(y), 2, col)
		c.FillPoly([][2]float64{{x + dx*5, y + dy*5}, {x - dy*4, y + dx*4}, {x + dy*4, y - dx*4}}, col)
	})
}

// ---- the flight plan's hold rows ----

// drawHoldLink joins a hold's row to the waypoint above it (trainer).
func drawHoldLink(c *gfx.Canvas, kr image.Rectangle) {
	x, y := kr.Min.X-10, kr.Min.Y+36
	c.ThickLine(x, kr.Min.Y-5, x, y, 1, white)
	c.ThickLine(x, y, kr.Min.X, y, 1, white)
}
