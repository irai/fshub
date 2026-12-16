package instructor

import (
	"fmt"
	"image"
	stdcolor "image/color"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/failures"
	"github.com/irai/fshub/panels/instructor/coach"
	"github.com/irai/fshub/panels/ui"
)

// color lets a variable hold any of the palette's colours.
type color = stdcolor.Color

// The columns of the Fly page.
const (
	colA0, colA1 = left, 346
	colB0, colB1 = 358, 692
	colC0, colC1 = 704, right
)

// doneGreen is behind a phase that is flown.
var doneGreen = stdcolor.RGBA{0x1b, 0x33, 0x24, 0xff}

// drawFly draws the lesson as it is flown.
func (p *Panel) drawFly(c *gfx.Canvas) {
	v := &p.m.v
	r := v.Run
	if r == nil {
		p.drawIdle(c, image.Rect(colA0, bodyTop, colB1, bodyEnd))
		p.drawSide(c, bodyTop)
		return
	}
	p.drawPhases(c)
	p.drawBanner(c)
	p.drawGauges(c)
	const top = 281
	if v.Flight != nil {
		p.drawLegs(c, image.Rect(colA0, top, colA1, bodyEnd))
		p.drawNext(c, image.Rect(colB0, top, colB1, bodyEnd))
	} else {
		p.drawStep(c, image.Rect(colA0, top, colB1, bodyEnd))
	}
	p.drawSide(c, top)
}

// drawIdle says how to begin while nothing runs.
func (p *Panel) drawIdle(c *gfx.Canvas, r image.Rectangle) {
	v := &p.m.v
	card(c, r)
	x, w := r.Min.X+28, r.Dx()-56
	y := r.Min.Y + 150
	head := "Load a flight plan in a navigator"
	text := "Anything you want to fly: a departure, a few waypoints, an arrival or an approach, or just a direct-to. The lesson starts by itself and follows you leg by leg."
	switch {
	case v.Plan.Starting:
		head, text = "Flight plan found", v.Plan.Route+". The lesson starts by itself once the plan stops changing."
	case v.Plan.Stopped:
		head, text = "Stopped", "Your plan is "+v.Plan.Route+". It starts again when you change it, or now."
	}
	c.Text(x, y, head, ui.Text, gfx.UIHead)
	y += 44
	y = para(c, x, y, w, text, ui.Soft, gfx.UIText)
	y += 18
	st, t := ui.Off, "Fly the plan"
	if v.Plan.Ready {
		st = ui.Primary
	}
	if v.Plan.Stopped {
		t = "Fly it again"
	}
	p.btn(c, "fly-plan", image.Rect(x, y, x+190, y+46), t, st, p.flyPlan)
	p.btn(c, "to-lessons", image.Rect(x+202, y, x+392, y+46), "Choose a lesson", ui.Plain, func() { p.open(tabLessons) })
}

// flyPlan starts the flight plan now.
func (p *Panel) flyPlan() {
	if err := p.coach.StartPlan(p.m.v.Plan.Min); err != nil {
		p.say(true, sentence(err.Error()))
		return
	}
	p.open(tabFly)
}

// stop ends the lesson, and shows its debrief when there is something in it.
func (p *Panel) stop() {
	p.coach.Stop()
	p.mAt = time.Time{}
	if d, ok := p.coach.Debrief(); ok && d.Seconds > 0 {
		p.flown = max(0, len(d.Profiles)-1)
		p.open(tabDebrief)
	}
	p.changed()
}

// drawPhases draws the phases of the flight, or the parts of the lesson.
func (p *Panel) drawPhases(c *gfx.Canvas) {
	const y0, y1, stopW = bodyTop, 151, 59
	type ph struct{ name, state string }
	var list []ph
	if f := p.m.v.Flight; f != nil {
		for _, x := range f.Phases {
			list = append(list, ph{x.Name, x.State})
		}
	} else {
		r := p.m.v.Run
		for i, t := range r.Titles {
			s := "next"
			if i+1 < r.PartN || r.Done {
				s = "done"
			} else if i+1 == r.PartN {
				s = "now"
			}
			list = append(list, ph{t, s})
		}
	}
	p.btn(c, "stop", image.Rect(right-stopW, y0, right, y1), "Stop", ui.Plain, p.stop)
	if len(list) == 0 {
		return
	}
	w := right - stopW - gap - left + 4
	for i, x := range list {
		r := image.Rect(left+i*w/len(list), y0, left+(i+1)*w/len(list)-4, y1)
		bg, col := color(ui.Card), color(ui.Muted)
		switch x.state {
		case "done":
			bg, col = doneGreen, ui.OK
		case "now":
			bg, col = ui.Bus, ui.Dark
		}
		c.FillRound(r, 4, bg)
		ui.Centre(c, r, ui.Clip(x.name, gfx.UISmall, r.Dx()-8), col, gfx.UISmall)
	}
}

// drawBanner draws the correction to make now, or how the flight goes.
func (p *Panel) drawBanner(c *gfx.Canvas) {
	r := image.Rect(left, 161, right, 203)
	run := p.m.v.Run
	if len(run.Findings) == 0 {
		t := "Within the limits."
		if f := p.m.v.Flight; f != nil && f.Now != "" {
			t = sentence(f.Now)
		}
		if run.Done {
			t = "Lesson complete. The debrief says how it went."
		}
		card(c, r)
		ui.Mid(c, r.Min.X+14, r, ui.Clip(t, gfx.UIText, r.Dx()-28), ui.Soft, gfx.UIText)
		return
	}
	f := run.Findings[0]
	for _, x := range run.Findings {
		if x.Urgent {
			f = x
			break
		}
	}
	bg := ui.Fault
	if f.Urgent {
		bg = ui.Urgent
	}
	c.FillRound(r, 8, bg)
	x1 := r.Max.X - 14
	if n := len(run.Findings) - 1; n > 0 {
		x1 = ui.Right(c, x1, r, fmt.Sprintf("and %d more", n), ui.Dark, gfx.UIText) - gap
	}
	ui.Mid(c, r.Min.X+14, r, ui.Clip(f.Text, gfx.UITitle, x1-r.Min.X-14), ui.Dark, gfx.UITitle)
}

// drawGauges draws how far the aircraft is from what it is held to, and
// the approach's minimum.
func (p *Panel) drawGauges(c *gfx.Canvas) {
	const y0, y1 = 213, 271
	gs := p.m.v.Run.Gauges
	slots := []image.Rectangle{image.Rect(left, y0, 340, y1), image.Rect(352, y0, 672, y1), image.Rect(684, y0, right, y1)}
	n := len(slots)
	withMin := p.m.v.Flight != nil && p.m.v.Plan.Approach
	if withMin {
		n--
	}
	// the first ones stay where they are; one past its limit that has no
	// place takes the last
	show := append([]coach.Gauge{}, gs[:min(n, len(gs))]...)
	for _, g := range gs[len(show):] {
		if math.Abs(g.Value) > g.Limit {
			show[n-1] = g
		}
	}
	if len(show) == 0 {
		r := slots[0].Union(slots[n-1])
		card(c, r)
		ui.Mid(c, r.Min.X+12, r, "Nothing is checked on this leg", ui.Muted, gfx.UISmall)
		n = 0
	}
	for i := 0; i < n; i++ {
		card(c, slots[i])
		if i < len(show) {
			drawGauge(c, slots[i], show[i])
		}
	}
	if withMin {
		r := slots[2]
		card(c, r)
		c.Text(r.Min.X+12, r.Min.Y+11, "Minimum (DA)", ui.Muted, gfx.UIText)
		t := "Not set"
		if m := p.m.v.Plan.Min; m > 0 {
			t = fmt.Sprintf("%.0f ft", m)
		}
		c.Text(r.Min.X+12, r.Min.Y+30, t, ui.Text, gfx.UIBold)
		p.stepper(c, "min", image.Rect(r.Max.X-102, r.Min.Y+7, r.Max.X-8, r.Max.Y-7), "", true, p.stepMin)
	}
}

// stepMin changes the approach's minimum by 10 ft. The first step starts it
// 200 ft above the runway, the lowest an approach usually goes.
func (p *Panel) stepMin(d int) {
	v := p.coach.Snapshot().Plan.Min
	if v == 0 {
		if d < 0 {
			return
		}
		v = 190
		if pl := p.coach.ApproachPlate(); pl != nil {
			v = math.Ceil((pl.ElevFt+200)/10)*10 - 10
		}
	}
	if err := p.coach.SetMinimum(max(0, v+float64(10*d))); err != nil {
		p.say(true, sentence(err.Error()))
	}
	p.m.v = p.coach.Snapshot()
}

// side is which side of what it should be a value is on.
func side(g coach.Gauge) string {
	lo, hi := "low", "high"
	switch g.Kind {
	case coach.KindTrack, coach.KindHeading:
		lo, hi = "left", "right"
	case coach.KindSpeed:
		lo, hi = "slow", "fast"
	}
	if g.Value < 0 {
		return lo
	}
	return hi
}

// amount is a value in its unit: "130 ft", "0.1 NM".
func amount(v float64, unit string) string {
	v = math.Abs(v)
	if strings.EqualFold(unit, "nm") {
		return fmt.Sprintf("%.1f NM", v)
	}
	return fmt.Sprintf("%.0f %s", v, unit)
}

// drawGauge draws a bar two tolerances wide each way: the green middle is
// within the limit.
func drawGauge(c *gfx.Canvas, r image.Rectangle, g coach.Gauge) {
	col := ui.OK
	if math.Abs(g.Value) > g.Limit {
		col = ui.Fault
	}
	limit := amount(g.Limit, g.Unit)
	v := amount(g.Value, g.Unit)
	if v == amount(0, g.Unit) {
		v = "On it"
	} else {
		v += " " + side(g)
	}
	x := r.Max.X - 12 - gfx.TextW(v, gfx.UIBold)
	c.Text(x, r.Min.Y+9, v, col, gfx.UIBold)
	c.Text(r.Min.X+12, r.Min.Y+9, ui.Clip(g.Label+" ±"+limit, gfx.UIText, x-r.Min.X-20), ui.Muted, gfx.UIText)
	b := image.Rect(r.Min.X+12, r.Min.Y+35, r.Max.X-12, r.Min.Y+45)
	c.FillRound(b, 4, ui.Dark)
	q := b.Dx() / 4
	c.Fill(image.Rect(b.Min.X+q, b.Min.Y, b.Max.X-q, b.Max.Y), ui.Band)
	mid := (b.Min.X + b.Max.X) / 2
	c.Fill(image.Rect(mid, b.Min.Y, mid+1, b.Max.Y), ui.Muted)
	if g.Limit > 0 {
		at := mid + int(math.Max(-1, math.Min(1, g.Value/(2*g.Limit)))*float64(b.Dx()/2-3))
		c.FillRound(image.Rect(at-3, b.Min.Y-2, at+3, b.Max.Y+2), 2, col)
	}
}

// para draws wrapped text and returns where it ends.
func para(c *gfx.Canvas, x, y, w int, t string, col color, size int) int {
	for _, l := range ui.Wrap(t, size, w) {
		c.Text(x, y, l, col, size)
		y += gfx.LineH(size) + 3
	}
	return y
}

// ---- the flight plan, leg by leg ----

func (p *Panel) drawLegs(c *gfx.Canvas, r image.Rectangle) {
	card(c, r)
	in := image.Rect(r.Min.X+8, r.Min.Y+8, r.Max.X-4, r.Max.Y-8)
	x0, x1 := in.Min.X+4, in.Max.X-8
	nowAt, nowID := -1, ""
	p.scrolled(c, "legs", in, func(c *gfx.Canvas, y int) int {
		top := y
		for _, g := range p.m.v.Flight.Groups {
			head := image.Rect(x0, y, x1, y+30)
			rx := x1
			if g.State == "done" && len(g.Legs) > 0 {
				bad := 0
				for _, l := range g.Legs {
					if !l.Good {
						bad++
					}
				}
				t, col := ui.Plural(len(g.Legs), "leg")+" within limits", ui.OK
				if bad > 0 {
					t, col = fmt.Sprintf("%d of %s with a correction", bad, ui.Plural(len(g.Legs), "leg")), ui.Fault
				}
				rx = ui.Right(c, x1, head, t, col, gfx.UISmall) - 8
			}
			ui.Mid(c, x0, head, ui.Clip(g.Title, gfx.UISmall, rx-x0), ui.Muted, gfx.UISmall)
			y += 30
			if g.State == "done" {
				continue
			}
			for _, l := range g.Legs {
				h := 34
				if l.State == "now" {
					h = 54
					nowAt, nowID = y-top, l.Ident
				}
				drawLeg(c, image.Rect(in.Min.X, y, x1+4, y+h), l)
				y += h
			}
		}
		return y
	})
	// bring the leg being flown into view when it changes
	if nowAt >= 0 && nowID != p.screen.legAt {
		p.screen.legAt = nowID
		if nowAt+110 > in.Dy() || p.screen.scroll["legs"] > nowAt {
			p.screen.scroll["legs"] = max(0, nowAt-60)
			p.changed()
		}
	}
}

func drawLeg(c *gfx.Canvas, r image.Rectangle, l coach.LegView) {
	const identW = 66
	x0, x1 := r.Min.X+8, r.Max.X-8
	tx := x0 + identW
	what := l.Constraint
	if l.Course > 0 {
		what = heading(l.Course)
		if l.Constraint != "" {
			what += ", " + l.Constraint
		}
	}
	if what == "" {
		what = l.Role
	}
	switch l.State {
	case "now":
		c.FillRound(r, 6, ui.RowUsed)
		ui.Mid(c, x0, r, ui.Clip(l.Ident, gfx.UIBold, identW-4), ui.Text, gfx.UIBold)
		d := ui.Right(c, x1, r, fmt.Sprintf("%.1f NM", l.ToGoNM), ui.Text, gfx.UIText)
		c.Text(tx, r.Min.Y+12, ui.Clip(what, gfx.UISmall, d-tx-8), ui.Text, gfx.UISmall)
		b := image.Rect(tx, r.Min.Y+35, d-10, r.Min.Y+41)
		c.FillRound(b, 3, ui.Dark)
		if w := int(l.Progress * float64(b.Dx())); w > 5 {
			c.FillRound(image.Rect(b.Min.X, b.Min.Y, b.Min.X+min(w, b.Dx()), b.Max.Y), 3, ui.Bus)
		}
	case "done":
		ui.Mid(c, x0, r, ui.Clip(l.Ident, gfx.UIBold, identW-4), ui.Muted, gfx.UIBold)
		col := ui.Muted
		if l.Result != "" {
			col = ui.Fault
			if l.Good {
				col = ui.OK
			}
		}
		ui.Mid(c, tx, r, ui.Clip(l.Result, gfx.UISmall, x1-tx), col, gfx.UISmall)
	default:
		ui.Mid(c, x0, r, ui.Clip(l.Ident, gfx.UIBold, identW-4), ui.Text, gfx.UIBold)
		d := x1
		if l.DistNM > 0 {
			d = ui.Right(c, x1, r, fmt.Sprintf("%.1f NM", l.DistNM), ui.Text, gfx.UIText)
		}
		ui.Mid(c, tx, r, ui.Clip(what, gfx.UISmall, d-tx-8), ui.Muted, gfx.UISmall)
	}
}

// drawNext draws the next fix and what to do there.
func (p *Panel) drawNext(c *gfx.Canvas, r image.Rectangle) {
	card(c, r)
	x0, x1 := r.Min.X+14, r.Max.X-14
	n := p.m.v.Flight.Next
	c.Text(x0, r.Min.Y+12, "Next fix", ui.Muted, gfx.UISmall)
	if n == nil {
		para(c, x0, r.Min.Y+34, x1-x0, "Nothing ahead in the flight plan.", ui.Soft, gfx.UIText)
		return
	}
	tx := x1
	if n.ToGoSec > 0 {
		t := clock(n.ToGoSec)
		tx = x1 - gfx.TextW(t, gfx.UIHuge)
		c.Text(tx, r.Min.Y+8, t, ui.Text, gfx.UIHuge)
	}
	c.TextR(x1, r.Min.Y+57, fmt.Sprintf("%.1f NM", n.ToGoNM), ui.Muted, gfx.UIText)
	c.Text(x0, r.Min.Y+30, ui.Clip(n.Ident, gfx.UIHead, tx-x0-8), ui.Text, gfx.UIHead)
	c.Text(x0, r.Min.Y+62, ui.Clip(n.Title, gfx.UISmall, 220), ui.Muted, gfx.UISmall)
	p.scrolled(c, "ts", image.Rect(x0, r.Min.Y+86, r.Max.X-4, r.Max.Y-8), func(c *gfx.Canvas, y int) int {
		for _, t := range n.Ts {
			c.Fill(image.Rect(x0, y, x1, y+1), ui.Line)
			name, col := color(ui.Bus), color(ui.Text)
			text := t.Text
			if !t.On {
				name, col = ui.Dead, ui.Dead
				if text == "" {
					text = "Nothing to do"
				}
			}
			c.Text(x0, y+10, t.Name, name, gfx.UIBold)
			y = para(c, x0+76, y+10, x1-x0-76, text, col, gfx.UIText) + 6
		}
		return y
	})
}

// clock is a time to go: "1:33", "1:02:05".
func clock(sec float64) string {
	s := int(math.Round(sec))
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// ---- a scripted lesson, step by step ----

func (p *Panel) drawStep(c *gfx.Canvas, r image.Rectangle) {
	run := p.m.v.Run
	card(c, r)
	x0, x1 := r.Min.X+16, r.Max.X-16
	by := r.Max.Y - 58
	if run.Done {
		c.Text(x0, r.Min.Y+20, "Lesson complete", ui.Text, gfx.UIHead)
		y := r.Min.Y + 62
		if d := p.m.v.Debrief; d != nil {
			para(c, x0, y, x1-x0, d.Summary, ui.Soft, gfx.UIText)
		}
		p.btn(c, "to-debrief", image.Rect(x1-180, by, x1, by+44), "See the debrief", ui.Primary, p.stop)
		p.btn(c, "back", image.Rect(x0, by, x0+110, by+44), "Back", ui.Plain, p.coachBack)
		return
	}
	c.Text(x0, r.Min.Y+14, fmt.Sprintf("Step %d of %d", run.StepN, run.Steps), ui.Muted, gfx.UISmall)
	c.Text(x0, r.Min.Y+32, ui.Clip(run.Step, gfx.UIHead, x1-x0), ui.Text, gfx.UIHead)
	p.scrolled(c, fmt.Sprintf("step%d.%d", run.PartN, run.StepN), image.Rect(x0, r.Min.Y+70, r.Max.X-4, by-40), func(c *gfx.Canvas, y int) int {
		if run.Do != "" {
			y = para(c, x0, y, x1-x0, run.Do, ui.Text, gfx.UIText) + 8
		}
		for _, call := range run.Calls {
			who, col := "You say", ui.Bus
			if call.Who == coach.WhoATC {
				who, col = "ATC", ui.OK
			} else if call.Who == coach.WhoInstructor {
				who, col = "Instructor", ui.Muted
			}
			c.Text(x0, y, who, col, gfx.UIBold)
			y = para(c, x0+84, y, x1-x0-84, "“"+call.Text+"”", ui.Text, gfx.UIText) + 6
		}
		if len(run.Targets) > 0 {
			c.Text(x0, y+4, "Held to", ui.Muted, gfx.UISmall)
			y += 24
			for _, t := range run.Targets {
				c.Disc(x0+4, y+8, 2, ui.Bus)
				y = para(c, x0+16, y, x1-x0-16, t, ui.Text, gfx.UIText)
			}
			y += 6
		}
		if pl := run.Plate; pl != nil {
			y = drawPlate(c, x0, x1, y+4, pl)
		}
		if len(run.Missing) > 0 {
			y = para(c, x0, y+4, x1-x0, "Not found, so not checked: "+strings.Join(run.Missing, ", "), ui.Fault, gfx.UISmall)
		}
		return y
	})
	c.Text(x0, by-26, ui.Clip("Ends when "+run.Ends+".", gfx.UISmall, x1-x0), ui.Muted, gfx.UISmall)
	p.btn(c, "back", image.Rect(x0, by, x0+110, by+44), "Back", ui.Plain, p.coachBack)
	st := ui.Plain
	if run.Ends == "you press Next" {
		st = ui.Primary
	}
	p.btn(c, "next", image.Rect(x1-180, by, x1, by+44), "Next", st, func() { p.coach.Next(); p.m.v = p.coach.Snapshot() })
}

func (p *Panel) coachBack() { p.coach.Back(); p.m.v = p.coach.Snapshot() }

// drawPlate draws a plate's fixes and altitudes.
func drawPlate(c *gfx.Canvas, x0, x1, y int, pl *coach.PlateView) int {
	c.Text(x0, y, ui.Clip(pl.Title, gfx.UIBold, x1-x0), ui.Text, gfx.UIBold)
	y += 22
	if pl.Note != "" {
		y = para(c, x0, y, x1-x0, sentence(pl.Note), ui.Fault, gfx.UISmall) + 4
	}
	for _, f := range pl.Fixes {
		r := image.Rect(x0, y, x1, y+26)
		col := color(ui.Text)
		if f.Passed {
			col = ui.Dead
		}
		if f.Active {
			c.FillRound(r, 5, ui.RowUsed)
		}
		ui.Mid(c, x0+8, r, f.Ident, col, gfx.UIBold)
		ui.Mid(c, x0+90, r, f.Role, ui.Muted, gfx.UISmall)
		t := f.Alt
		if f.Angle > 0 {
			t = strings.TrimSpace(fmt.Sprintf("%s  %.1f° descent", t, f.Angle))
		}
		ui.Right(c, x1-8, r, t, col, gfx.UIText)
		y += 27
	}
	return y
}

// ---- quick failures and the feed ----

// quick are the failures kept at hand on the Fly page: the ones a lesson
// uses most. They are the same ones as on the Failures page, and always
// fail at once.
var quick = []string{"ENGINE", "VACUUM", "PITOT", failures.KindAHRS, "GPS_INTEGRITY"}

func (p *Panel) drawSide(c *gfx.Canvas, top int) {
	var items []ui.FailItem
	for _, k := range quick {
		it, ok := p.m.item(k)
		if !ok {
			continue
		}
		name := it.Name
		if k == "GPS_INTEGRITY" {
			name = "GPS integrity" // its card's name is not here to say so
		}
		items = append(items, ui.FailItem{ID: it.ID, Name: name, Failed: it.Failed})
	}
	const rowH = 30
	h := ui.FailCardH(max(1, len(items)), rowH) + 8
	r := image.Rect(colC0, top, colC1, top+h)
	card(c, r)
	in := image.Rect(r.Min.X+8, r.Min.Y+4, r.Max.X-8, r.Max.Y)
	ui.FailCard{Name: "Quick failures", Items: items, RowH: rowH, Press: p.screen.press,
		Add:  func(id string, r image.Rectangle, fn func()) { p.add(c, id, r, fn) },
		Item: func(it ui.FailItem) { p.send(failures.Target{}, it.ID, it.Name, !it.Failed) },
		Link: "All failures", OnLink: func() { p.open(tabFailures) }}.Draw(c, in)
	if len(items) == 0 {
		ui.Mid(c, in.Min.X+4, image.Rect(in.Min.X, in.Min.Y+28, in.Max.X, in.Min.Y+58), "Needs a simulator", ui.Muted, gfx.UISmall)
	}

	f := image.Rect(colC0, r.Max.Y+10, colC1, bodyEnd)
	card(c, f)
	x, w := f.Min.X+12, f.Dx()-28
	c.Text(x, f.Min.Y+10, "Instructor", ui.Muted, gfx.UISmall)
	p.scrolled(c, "feed", image.Rect(x, f.Min.Y+32, f.Max.X-4, f.Max.Y-8), func(c *gfx.Canvas, y int) int {
		feed := slices.Clone(p.m.v.Feed)
		slices.Reverse(feed)
		for i, e := range feed {
			at := e.At.Local().Format("15:04:05") + " "
			text := e.Text
			switch e.Who {
			case coach.WhoYou:
				text = "You say: " + text
			case coach.WhoATC:
				text = "ATC: " + text
			}
			col := color(ui.Soft)
			if i == 0 {
				col = ui.Text
			}
			for j, l := range ui.Wrap(at+text, gfx.UISmall, w) {
				if j == 0 && strings.HasPrefix(l, at) {
					c.Text(x, y, at, ui.Muted, gfx.UISmall)
					c.Text(x+gfx.TextW(at, gfx.UISmall), y, l[len(at):], col, gfx.UISmall)
				} else {
					c.Text(x, y, l, col, gfx.UISmall)
				}
				y += 18
			}
			y += 8
		}
		return y
	})
}
