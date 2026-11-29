package unit

import (
	"fmt"
	"image"
	"time"

	"github.com/irai/fshub/gns/gfx"
)

// ---- Utilities (pilot's guide section 14) ----

// Utilities tiles in the trainer's order, three per row.
var utilTiles = []tile{
	{"VNAV", iconVNAV, func(u *Unit) page { return &vnavPage{} }, false},
	{"Trip Planning", iconTrip, func(u *Unit) page { return newTripPage(u, false) }, false},
	{"Fuel Planning", iconFuel, func(u *Unit) page { return newTripPage(u, true) }, false},
	{"DALT / TAS /\nWinds", iconDALT, func(u *Unit) page { return &daltPage{} }, false},
	{"RAIM\nPrediction", iconRAIM, func(u *Unit) page { return gtnRAIMPage{newRAIMPage(u)} }, false},
	{"Flight Timers", iconTimer, func(u *Unit) page { return &timersPage{} }, false},
	{"Scheduled\nMessages", iconSched, func(u *Unit) page { return &schedPage{} }, false},
	{"Checklists", iconChecklist, func(u *Unit) page { return &checklistsPage{} }, false},
	{"Logs", iconLogs, func(u *Unit) page { return &gtnLogsPage{} }, false},
	{"Clean Screen", iconClean, func(u *Unit) page { return &cleanPage{} }, false},
}

// geometry (trainer, scaled): three wide tiles a row, two rows shown
var (
	utilX = [3]int{77, 214, 351}
	utilY = [2]int{38, 145}
)

const utilW, utilH = 116, 89

type utilMenu struct {
	row    int
	scroll dragScroll
}

func (p *utilMenu) rows() int { return (len(utilTiles) + 2) / 3 }

func (p *utilMenu) title() string { return "Utilities" }

func (p *utilMenu) keys(u *Unit) frameKeys {
	return frameKeys{right: []*softKey{
		{label: "Up", icon: iconUp, disabled: p.row == 0, fn: func() { p.row-- }},
		{label: "Down", icon: iconDown, disabled: p.row >= p.rows()-2, fn: func() { p.row++ }},
	}}
}

func (p *utilMenu) knob(u *Unit, k Knob, n int) { p.row = clamp(p.row+n, 0, p.rows()-2) }
func (p *utilMenu) drag(u *Unit, x, y, dx, dy int) {
	p.row = clamp(p.row-p.scroll.add(dy, utilH/2), 0, p.rows()-2)
}

func (p *utilMenu) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconUtilities, "Utilities")
	for vr := 0; vr < 2; vr++ {
		row := p.row + vr
		n := min(3, len(utilTiles)-row*3)
		for col := 0; col < n; col++ {
			t := utilTiles[row*3+col]
			x := utilX[col]
			if n == 1 {
				x = utilX[1] // a lone tile is centred (trainer: Clean Screen)
			}
			tr := image.Rect(x, utilY[vr], x+utilW, utilY[vr]+utilH)
			drawKeyFace(c, tr, false)
			lines := len(splitLines(t.label))
			lh := gfx.LineH(gfx.Body)
			iconBottom := tr.Max.Y - 5 - lh*lines
			drawIcon(c, t.icon, image.Rect(tr.Min.X+30, tr.Min.Y+6, tr.Max.X-30, iconBottom-2), false)
			drawCaption(c, image.Rect(tr.Min.X, iconBottom, tr.Max.X, tr.Max.Y-4), t.label, white, gfx.Body)
			open, label := t.open, t.label
			if open == nil {
				open = func(*Unit) page { return &unavailablePage{name: label} }
			}
			u.hit(tr, func() { u.push(open(u)) })
		}
	}
	track := image.Rect(r.Max.X-6, utilY[0], r.Max.X-4, utilY[1]+utilH)
	c.Fill(track, colorRGBA(60, 70, 80))
	h := track.Dy() * 2 / p.rows()
	y := track.Min.Y + (track.Dy()-h)*p.row/max(1, p.rows()-2)
	c.Fill(image.Rect(track.Min.X, y, track.Max.X, y+h), label)
}

// utilTitle draws "Utilities - <name>" with the tool's icon.
func utilTitle(c *gfx.Canvas, r image.Rectangle, ic icon, name string) {
	drawTitle(c, r, ic, "Utilities - "+name)
}

// ---- Clean Screen ----

// cleanPage ignores the touchscreen until HOME is pressed (guide 14.7).
type cleanPage struct{}

func (p *cleanPage) title() string        { return "Clean Screen" }
func (p *cleanPage) wide() bool           { return true }
func (p *cleanPage) keys(*Unit) frameKeys { return frameKeys{noBack: true} }

func (p *cleanPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(u.screenRect(), black)
	drawCaption(c, image.Rect(0, 60, u.g.w, 120), "Screen Cleaning Mode", white, gfx.Ident)
	drawCaption(c, image.Rect(0, 130, u.g.w, 170), "Press HOME to exit", label, gfx.Body)
	u.block(u.screenRect())
}

// ---- Flight Timers ----

// flightTimers: the generic count up/down timer, the trip timer and the
// departure time (guide 14.2). Trip and departure follow "Power On" (from
// power up) or "In Air" (ground speed above 30 kt, the guide's example of
// the installer's threshold).
type flightTimers struct {
	genDown    bool
	genRunning bool
	genAcc     time.Duration // elapsed before genFrom
	genFrom    time.Time
	genPreset  time.Duration

	tripInAir bool
	tripAcc   time.Duration
	tripFrom  time.Time // zero while stopped

	depInAir bool
	depTime  time.Time // zero until departed
}

const inAirKt = 30

func (u *Unit) inAir() bool { return u.state.Valid && u.state.GSKt >= inAirKt }

// generic returns the generic timer's elapsed time (count up) or what is
// left (count down).
func (t *flightTimers) generic(now time.Time) time.Duration {
	e := t.genAcc
	if t.genRunning {
		e += now.Sub(t.genFrom)
	}
	if t.genDown {
		return max(0, t.genPreset-e)
	}
	return e
}

func (t *flightTimers) trip(now time.Time) time.Duration {
	if t.tripFrom.IsZero() {
		return t.tripAcc
	}
	return t.tripAcc + now.Sub(t.tripFrom)
}

// updateTimers runs the trip and departure criteria and the countdown.
func (u *Unit) updateTimers(now time.Time) {
	t := &u.timers
	air := u.inAir()
	run := !t.tripInAir || air
	switch {
	case run && t.tripFrom.IsZero():
		t.tripFrom = now
	case !run && !t.tripFrom.IsZero():
		t.tripAcc += now.Sub(t.tripFrom)
		t.tripFrom = time.Time{}
	}
	if t.depTime.IsZero() && (!t.depInAir || air) {
		t.depTime = now
	}
	if t.genDown && t.genRunning && t.generic(now) == 0 {
		t.genRunning, t.genAcc = false, t.genPreset
		u.msgs = append(u.msgs, "Generic timer expired")
	}
}

type timersPage struct{ trip bool } // trip: Trip / DEP timers shown

func (p *timersPage) title() string { return "Flight Timers" }

func (p *timersPage) keys(u *Unit) frameKeys {
	s := "Trip / DEP\nTimers"
	if p.trip {
		s = "Generic\nTimer"
	}
	return frameKeys{right: []*softKey{{label: s, fn: func() { p.trip = !p.trip }}}}
}

// geometry (trainer, scaled)
var (
	tmPanel   = image.Rect(78, 55, 467, 214)
	tmKeys    = [4]image.Rectangle{image.Rect(88, 64, 195, 128), image.Rect(88, 138, 195, 204), image.Rect(209, 64, 297, 128), image.Rect(209, 138, 297, 204)}
	tmPanels2 = [2]image.Rectangle{image.Rect(78, 42, 467, 124), image.Rect(78, 146, 467, 227)}
)

func (p *timersPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	utilTitle(c, r, iconTimer, "Flight Timers")
	now := u.now()
	t := &u.timers
	field := func(kr image.Rectangle, lbl, val string, enabled bool, fn func()) {
		drawKeyFace(c, kr, false)
		lc, vc := colorT(label), colorT(cyan)
		if !enabled {
			lc, vc = dim, dim
		}
		c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+5, lbl, lc, gfx.Body)
		c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+30, val, vc, gfx.Ident)
		if enabled {
			u.hit(kr, fn)
		}
	}
	action := func(kr image.Rectangle, s string, fn func()) {
		u.drawKey(c, kr, &softKey{label: s, fn: fn})
	}
	readout := func(pr image.Rectangle, lbl, val, unit string) {
		x := (tmKeys[2].Max.X + pr.Max.X) / 2
		c.TextC(x, pr.Min.Y+pr.Dy()/2-26, lbl, label, gfx.Body)
		drawValueUnit(c, x, pr.Min.Y+pr.Dy()/2-6, val, unit, white, gfx.Value, 1)
	}
	panel := func(pr image.Rectangle) {
		c.FillRound(pr, 8, black)
		c.RoundRect(pr, 8, 1, keyRim)
	}

	if !p.trip {
		panel(tmPanel)
		dir := "Up"
		if t.genDown {
			dir = "Down"
		}
		field(tmKeys[0], "Direction", dir, true, func() {
			t.genDown, t.genRunning, t.genAcc = !t.genDown, false, 0
		})
		field(tmKeys[1], "Preset", fmtHMS(t.genPreset), t.genDown, func() {
			u.push(newNumPage("Preset", "", "##:##:##", 0, fmtHMS(t.genPreset), func(d string, _ bool) {
				t.genPreset = parseHMS(d)
				t.genRunning, t.genAcc = false, 0
			}))
		})
		ss := "Start"
		if t.genRunning {
			ss = "Stop"
		}
		action(tmKeys[2], ss, func() {
			if t.genRunning {
				t.genAcc += now.Sub(t.genFrom)
				t.genRunning = false
			} else {
				t.genFrom, t.genRunning = now, true
			}
		})
		rs := "Reset\nTimer"
		if t.genDown {
			rs = "Preset\nTimer"
		}
		action(tmKeys[3], rs, func() {
			t.genAcc = 0
			if t.genRunning {
				t.genFrom = now
			}
		})
		readout(tmPanel, "Generic Timer", fmtHMS(t.generic(now)), "")
		return
	}

	crit := func(inAir bool) string {
		if inAir {
			return "In Air"
		}
		return "Power On"
	}
	// trip timer
	pr := tmPanels2[0]
	panel(pr)
	k1 := image.Rect(tmKeys[0].Min.X, pr.Min.Y+8, tmKeys[0].Max.X, pr.Max.Y-8)
	k2 := image.Rect(tmKeys[2].Min.X, pr.Min.Y+8, tmKeys[2].Max.X, pr.Max.Y-8)
	field(k1, "Criteria", crit(t.tripInAir), true, func() { t.tripInAir = !t.tripInAir; u.updateTimers(now) })
	action(k2, "Reset\nTimer", func() {
		t.tripAcc = 0
		if !t.tripFrom.IsZero() {
			t.tripFrom = now
		}
	})
	readout(pr, "Trip Timer", fmtHMS(t.trip(now)), "")

	// departure time
	pr = tmPanels2[1]
	panel(pr)
	k1 = image.Rect(tmKeys[0].Min.X, pr.Min.Y+8, tmKeys[0].Max.X, pr.Max.Y-8)
	k2 = image.Rect(tmKeys[2].Min.X, pr.Min.Y+8, tmKeys[2].Max.X, pr.Max.Y-8)
	field(k1, "Criteria", crit(t.depInAir), true, func() {
		t.depInAir, t.depTime = !t.depInAir, time.Time{}
		u.updateTimers(now)
	})
	action(k2, "Reset\nTime", func() {
		t.depTime = time.Time{}
		u.updateTimers(now)
	})
	dep, suffix := "__:__", ""
	if !t.depTime.IsZero() {
		dep, suffix = u.clock(t.depTime)
	}
	readout(pr, "Departure Time", dep, suffix)
}

// fmtHMS formats a duration as hh:mm:ss.
func fmtHMS(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second).Seconds())
	return fmt.Sprintf("%02d:%02d:%02d", s/3600, s/60%60, s%60)
}

// parseHMS reads "hhmmss" (or "hhmm") digits.
func parseHMS(d string) time.Duration {
	n := func(s string) time.Duration {
		v := 0
		for _, c := range s {
			v = v*10 + int(c-'0')
		}
		return time.Duration(v)
	}
	switch len(d) {
	case 6:
		return n(d[:2])*time.Hour + n(d[2:4])*time.Minute + n(d[4:])*time.Second
	case 4:
		return n(d[:2])*time.Hour + n(d[2:])*time.Minute
	}
	return 0
}

// ---- Scheduled Messages ----

// schedMsg is a reminder (guide 14.8): one-time messages show once when
// their timer runs out; periodic ones then start again.
type schedMsg struct {
	text     string
	periodic bool
	period   time.Duration
	due      time.Time // zero: done
}

// updateSched posts the reminders that are due.
func (u *Unit) updateSched(now time.Time) {
	for _, m := range u.sched {
		if m.due.IsZero() || now.Before(m.due) {
			continue
		}
		u.msgs = append(u.msgs, m.text)
		if m.periodic && m.period > 0 {
			for !now.Before(m.due) {
				m.due = m.due.Add(m.period)
			}
		} else {
			m.due = time.Time{}
		}
	}
}

type schedPage struct {
	top    int
	scroll dragScroll
}

func (p *schedPage) title() string { return "Scheduled Messages" }

func (p *schedPage) keys(u *Unit) frameKeys {
	n := len(u.sched) + 1
	return frameKeys{right: []*softKey{
		{label: "Up", icon: iconUp, disabled: p.top == 0, fn: func() { p.top-- }},
		{label: "Down", icon: iconDown, disabled: p.top+3 >= n, fn: func() { p.top++ }},
	}}
}

func (p *schedPage) drag(u *Unit, x, y, dx, dy int) {
	p.top = clamp(p.top-p.scroll.add(dy, 66), 0, max(0, len(u.sched)+1-3))
}

func (p *schedPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	utilTitle(c, r, iconSched, "Scheduled Messages")
	now := u.now()
	p.top = clamp(p.top, 0, max(0, len(u.sched)+1-3))
	for row := 0; row < 3; row++ {
		i := p.top + row
		kr := image.Rect(r.Min.X+12, r.Min.Y+30+row*70, r.Max.X-12, r.Min.Y+30+row*70+62)
		if i > len(u.sched) {
			break
		}
		if i == len(u.sched) {
			drawKeyFace(c, kr, false)
			drawCaption(c, kr, "Create New Message", label, gfx.Body)
			u.hit(kr, func() { u.push(&schedEdit{m: &schedMsg{}, isNew: true}) })
			break
		}
		m := u.sched[i]
		drawKeyFace(c, kr, false)
		c.Text(kr.Min.X+8, kr.Min.Y+6, truncate(m.text, gfx.Ident, kr.Dx()-16), white, gfx.Ident)
		kind := "One Time"
		if m.periodic {
			kind = "Periodic"
		}
		left := "Expired"
		if !m.due.IsZero() {
			left = fmtHMS(m.due.Sub(now))
		}
		c.Text(kr.Min.X+8, kr.Min.Y+36, kind, label, gfx.Body)
		c.TextR(kr.Max.X-8, kr.Min.Y+36, left, cyan, gfx.Body)
		u.hit(kr, func() { u.push(&schedEdit{m: m, text: m.text, periodic: m.periodic, timer: p.timerOf(m, now)}) })
	}
}

// timerOf is what an existing message's Timer key shows: the time left,
// or its period once expired.
func (p *schedPage) timerOf(m *schedMsg, now time.Time) time.Duration {
	if !m.due.IsZero() {
		return m.due.Sub(now).Round(time.Second)
	}
	return m.period
}

// schedEdit creates or changes a message: Message, Type and Timer keys,
// Enter to save; Delete for an existing one.
type schedEdit struct {
	m        *schedMsg
	isNew    bool
	text     string
	periodic bool
	timer    time.Duration
}

func (p *schedEdit) title() string { return "Scheduled Message" }

func (p *schedEdit) keys(u *Unit) frameKeys {
	fk := frameKeys{
		back: &softKey{label: "Cancel", icon: iconCancel, fn: u.back},
		right: []*softKey{{label: "Enter", disabled: p.text == "" || p.timer <= 0, fn: func() {
			p.m.text, p.m.periodic, p.m.period = p.text, p.periodic, p.timer
			p.m.due = u.now().Add(p.timer)
			if p.isNew {
				u.sched = append(u.sched, p.m)
			}
			u.back()
		}}},
	}
	if !p.isNew {
		fk.menu = &softKey{label: "Delete", icon: iconRemove, fn: func() {
			for i, m := range u.sched {
				if m == p.m {
					u.sched = append(u.sched[:i], u.sched[i+1:]...)
					break
				}
			}
			u.back()
		}}
	}
	return fk
}

func (p *schedEdit) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	utilTitle(c, r, iconSched, "Scheduled Messages")
	box := func(kr image.Rectangle, lbl, val string, fn func()) {
		drawKeyFace(c, kr, false)
		c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+5, lbl, label, gfx.Body)
		c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+30, truncate(val, gfx.Ident, kr.Dx()-10), cyan, gfx.Ident)
		u.hit(kr, fn)
	}
	msg := p.text
	if msg == "" {
		msg = "______________"
	}
	box(image.Rect(r.Min.X+12, r.Min.Y+34, r.Max.X-12, r.Min.Y+100), "Message", msg, func() {
		u.push(newTextKeypad(p.text, 24, func(s string) { p.text = s }))
	})
	kind := "One Time"
	if p.periodic {
		kind = "Periodic"
	}
	box(image.Rect(r.Min.X+12, r.Min.Y+112, r.Min.X+200, r.Min.Y+178), "Type", kind, func() { p.periodic = !p.periodic })
	box(image.Rect(r.Min.X+214, r.Min.Y+112, r.Max.X-12, r.Min.Y+178), "Timer", fmtHMS(p.timer), func() {
		u.push(newNumPage("Timer", "", "##:##:##", 0, fmtHMS(p.timer), func(d string, _ bool) { p.timer = parseHMS(d) }))
	})
}
