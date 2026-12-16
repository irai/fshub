package instructor

import (
	"fmt"
	"image"
	"math"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/display"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/ui"
	"github.com/irai/fshub/panels/webscreen"
)

// Screen size, in pixels.
const (
	W = 1024
	H = 768
)

// The frame around every page.
const (
	margin   = 20
	headH    = 60
	tabH     = 46
	footTop  = 715
	bodyTop  = 121
	bodyEnd  = 701
	left     = margin
	right    = W - margin
	gap      = 12
	dragSlop = 6 // a finger moves this far before it scrolls
)

// tab is a page.
type tab int

const (
	tabFly tab = iota
	tabPosition
	tabFailures
	tabLessons
	tabDebrief
	tabCount
)

var tabNames = [tabCount]string{"Fly", "Position", "Failures", "Lessons", "Debrief"}

// screen is what is drawn and what can be touched.
type screen struct {
	tab   tab
	gen   int // raised by every change
	shots map[int]shot

	hits    []hit
	areas   []area
	scroll  map[string]int
	press   string
	pressAt image.Point
	dragged bool
	repeat  *time.Timer
	legAt   string // the leg the list was last scrolled to
	reload  time.Time
}

// shot is the screen drawn at one render scale.
type shot struct {
	img image.Image
	gen int
}

// hit is something that can be touched. repeat: it acts when pressed and
// again while held; others act when let go.
type hit struct {
	id     string
	r      image.Rectangle
	repeat bool
	fn     func() // runs with mu held
}

// area is a part of a page that scrolls.
type area struct {
	key  string
	r    image.Rectangle
	most int
}

// What shows the panel looks for these at run time, so a method that does
// not fit would leave a screen that can't be touched.
var (
	_ bus.Screen           = (*Panel)(nil)
	_ bus.Input            = (*Panel)(nil)
	_ display.ScaledScreen = (*Panel)(nil)
	_ display.Releaser     = (*Panel)(nil)
	_ display.Wheeler      = (*Panel)(nil)
	_ display.KeyPresser   = (*Panel)(nil)
	_ webscreen.Speaker    = (*Panel)(nil)
)

// changed makes the next Draw draw. The caller holds mu.
func (p *Panel) changed() { p.screen.gen++ }

// Draw implements bus.Screen.
func (p *Panel) Draw() image.Image { return p.DrawScaled(1) }

// DrawScaled implements display.ScaledScreen. The picture is kept until
// something changes; the bus is read for it every refreshEvery.
func (p *Panel) DrawScaled(s int) image.Image {
	p.mu.Lock()
	defer p.mu.Unlock()
	s = max(1, min(gfx.MaxScale, s))
	if now := time.Now(); p.mAt.IsZero() || now.Sub(p.mAt) >= refreshEvery {
		if p.screen.tab == tabLessons && now.Sub(p.screen.reload) > 5*time.Second {
			p.screen.reload = now
			p.coach.Reload() // a file put in the folder appears by itself
		}
		p.refresh()
		p.place.start(p)
		p.mAt = now
		p.changed()
	}
	if sh, ok := p.screen.shots[s]; ok && sh.gen == p.screen.gen {
		return sh.img
	}
	c := gfx.NewScaled(W, H, s)
	p.draw(c)
	if p.screen.shots == nil {
		p.screen.shots = map[int]shot{}
	}
	p.screen.shots[s] = shot{c.Img, p.screen.gen}
	return c.Img
}

func (p *Panel) draw(c *gfx.Canvas) {
	p.screen.hits, p.screen.areas = p.screen.hits[:0], p.screen.areas[:0]
	c.Fill(c.Bounds(), ui.Ground)
	p.drawHead(c)
	p.drawTabs(c)
	p.drawFoot(c)
	switch p.screen.tab {
	case tabFly:
		p.drawFly(c)
	case tabPosition:
		p.drawPosition(c)
	case tabFailures:
		p.drawFailures(c)
	case tabLessons:
		p.drawLessons(c)
	case tabDebrief:
		p.drawDebrief(c)
	}
	if p.place.typing {
		p.screen.hits, p.screen.areas = p.screen.hits[:0], p.screen.areas[:0] // only the keys are touched
		p.drawKeypad(c)
	}
}

// ---- the frame ----

func (p *Panel) drawHead(c *gfx.Canvas) {
	m := &p.m
	c.Fill(image.Rect(0, 0, W, headH), ui.Card)
	x := right
	if m.canPause {
		r := image.Rect(right-96, 8, right, 52)
		t, st := "Pause", ui.Plain
		if m.a.paused {
			t, st = "Resume", ui.Primary
		}
		p.btn(c, "pause", r, t, st, func() { p.setPause(!p.m.a.paused) })
		x = r.Min.X - 22
	}
	ac := m.v.Acft
	dash := func(ok bool, s string) string {
		if !ok {
			return "–"
		}
		return s
	}
	for _, f := range []struct{ label, value string }{
		{"Squawk", dash(ac.Squawk != "", ac.Squawk)},
		{"COM 1", dash(ac.Com1 != "", ac.Com1)},
		{"QNH", dash(ac.Baro > 0, fmt.Sprintf("%.0f", ac.Baro))},
		{"Heading", dash(ac.Valid, heading(ac.HdgMag))},
		{"Airspeed", dash(ac.Valid, fmt.Sprintf("%.0f kt", ac.IASKt))},
		{"Vertical speed", dash(ac.Valid, signed(math.Round(ac.VSFPM/10)*10))},
		{"Altitude", dash(ac.Valid, fmt.Sprintf("%.0f ft", ac.AltFt))},
	} {
		w := max(gfx.TextW(f.label, gfx.UISmall), gfx.TextW(f.value, gfx.UITitle))
		c.TextR(x, 10, f.label, ui.Muted, gfx.UISmall)
		c.TextR(x, 28, f.value, ui.Text, gfx.UITitle)
		x -= w + 22
	}
	name, state, col := "Instructor", "No simulator connected", color(ui.Muted)
	if !m.joined {
		state = "Joining the bus"
	}
	if m.sim {
		sim := navbus.SimTitle(m.a.sim)
		if sim == "" {
			sim = "Simulator"
		}
		name, state, col = sim, "Connected", ui.OK
		if m.a.aircraft != "" && m.a.aircraft != sim {
			name, state = m.a.aircraft, sim+", connected"
		}
		if m.a.paused {
			state, col = sim+", paused", ui.Fault
		}
	}
	c.Text(left, 10, ui.Clip(name, gfx.UITitle, x-left), ui.Text, gfx.UITitle)
	c.Text(left, 33, ui.Clip(state, gfx.UISmall, x-left), col, gfx.UISmall)
}

// signed is a number with its sign: "+300", "−600".
func signed(v float64) string {
	switch {
	case v > 0:
		return fmt.Sprintf("+%.0f", v)
	case v < 0:
		return fmt.Sprintf("−%.0f", -v)
	}
	return "0"
}

func (p *Panel) drawTabs(c *gfx.Canvas) {
	c.Fill(image.Rect(0, headH, W, headH+tabH), ui.Footer)
	c.Fill(image.Rect(0, headH+tabH, W, headH+tabH+1), ui.Line)
	x := 14
	for t := tabFly; t < tabCount; t++ {
		name, n := tabNames[t], ""
		if t == tabFailures && p.m.active > 0 {
			n = fmt.Sprintf(" %d", p.m.active)
		}
		w := gfx.TextW(name+n, gfx.UIBold) + 40
		r := image.Rect(x, headH, x+w, headH+tabH)
		id := "tab:" + name
		col := ui.Muted
		if t == p.screen.tab || p.screen.press == id {
			col = ui.Text
		}
		if t == p.screen.tab {
			c.Fill(image.Rect(r.Min.X, r.Max.Y-3, r.Max.X, r.Max.Y), ui.Bus)
		}
		nx := ui.Mid(c, x+20, r, name, col, gfx.UIBold)
		ui.Mid(c, nx, r, n, ui.Fault, gfx.UIBold)
		p.add(c, id, r, func() { p.open(t) })
		x += w
	}
}

// open shows a page.
func (p *Panel) open(t tab) {
	p.screen.tab = t
	p.screen.reload = time.Time{}
	p.mAt = time.Time{}
	p.changed()
}

func (p *Panel) drawFoot(c *gfx.Canvas) {
	r := image.Rect(0, footTop, W, H)
	c.Fill(r, ui.Footer)
	c.Fill(image.Rect(0, footTop, W, footTop+1), ui.Line)
	x := right
	t := "Voice on"
	if !p.voice {
		t = "Voice off"
	}
	p.btn(c, "voice", image.Rect(x-96, footTop+8, x, H-7), t, ui.Plain, p.toggleVoice)
	x -= 96 + gap
	if p.m.active > 0 {
		p.btn(c, "restore-all", image.Rect(x-148, footTop+8, x, H-7), "Restore everything", ui.Plain, p.restoreAll)
		x -= 148 + gap
		x = ui.Right(c, x, r, ui.Plural(p.m.active, "failure")+" active", ui.Fault, gfx.UIText) - gap
	}
	text, col := p.doing(), color(ui.Muted)
	switch {
	case p.busy != "":
		text, col = p.busy+"…", ui.Text
	case p.msg != "":
		text, col = p.msg, ui.Text
		if p.bad {
			col = ui.Fault
		}
	}
	ui.Mid(c, left, r, ui.Clip(text, gfx.UIText, x-left), col, gfx.UIText)
}

// doing is the lesson in a few words.
func (p *Panel) doing() string {
	v := &p.m.v
	switch {
	case v.Run != nil && v.Flight != nil:
		return "Fly your plan: " + v.Plan.Route
	case v.Run != nil:
		return v.Run.Lesson + ": " + v.Run.Part
	case v.Plan.Starting:
		return "Flight plan found. It starts in a few seconds."
	}
	return "No lesson is running"
}

// ---- things to touch ----

// add makes r touchable, as far as it shows.
func (p *Panel) add(c *gfx.Canvas, id string, r image.Rectangle, fn func()) {
	if r = r.Intersect(c.Bounds()); !r.Empty() {
		p.screen.hits = append(p.screen.hits, hit{id: id, r: r, fn: fn})
	}
}

// btn draws a button that fills r.
func (p *Panel) btn(c *gfx.Canvas, id string, r image.Rectangle, t string, st ui.Style, fn func()) {
	ui.Button(c, r, t, st, p.screen.press == id)
	if st != ui.Off {
		p.add(c, id, r, fn)
	}
}

// link draws text that is touched, ending at x, and returns its start.
func (p *Panel) link(c *gfx.Canvas, id string, x int, r image.Rectangle, t string, fn func()) int {
	col := ui.Bus
	if p.screen.press == id {
		col = ui.Text
	}
	x0 := ui.Right(c, x, r, t, col, gfx.UIText)
	p.add(c, id, image.Rect(x0-8, r.Min.Y, x+8, r.Max.Y), fn)
	return x0
}

// stepper draws − value + between x0 and x1. step is called with -1 or 1,
// again while a button is held.
func (p *Panel) stepper(c *gfx.Canvas, id string, r image.Rectangle, value string, on bool, step func(d int)) {
	const bw = 44
	st, col := ui.Plain, color(ui.Text)
	if !on {
		st, col = ui.Off, ui.Dead
	}
	for _, b := range []struct {
		id string
		r  image.Rectangle
		d  int
	}{{id + "-", image.Rect(r.Min.X, r.Min.Y, r.Min.X+bw, r.Max.Y), -1}, {id + "+", image.Rect(r.Max.X-bw, r.Min.Y, r.Max.X, r.Max.Y), 1}} {
		ui.Button(c, b.r, "", st, p.screen.press == b.id)
		cx, cy := (b.r.Min.X+b.r.Max.X)/2, (b.r.Min.Y+b.r.Max.Y)/2
		c.Fill(image.Rect(cx-5, cy-1, cx+6, cy+1), col)
		if b.d > 0 {
			c.Fill(image.Rect(cx-1, cy-6, cx+1, cy+5), col)
		}
		if vis := b.r.Intersect(c.Bounds()); on && !vis.Empty() {
			p.screen.hits = append(p.screen.hits, hit{id: b.id, r: vis, repeat: true, fn: func() { step(b.d); p.changed() }})
		}
	}
	mid := image.Rect(r.Min.X+bw, r.Min.Y, r.Max.X-bw, r.Max.Y)
	ui.Centre(c, mid, ui.Clip(value, gfx.UIBold, mid.Dx()-4), col, gfx.UIBold)
}

// segment is one choice of a row of choices.
type segment struct {
	name string
	on   bool
	fn   func()
}

// segments draws a row of choices from x, and returns where it ends.
func (p *Panel) segments(c *gfx.Canvas, id string, x, y, h, size int, segs []segment) int {
	w := 0
	for _, s := range segs {
		w += gfx.TextW(s.name, size) + 30
	}
	frame := image.Rect(x, y, x+w, y+h)
	c.FillRound(frame, 6, ui.Raised)
	for _, s := range segs {
		r := image.Rect(x, y, x+gfx.TextW(s.name, size)+30, y+h)
		col := ui.Text
		switch {
		case s.on:
			c.FillRound(r, 6, ui.Text)
			col = ui.Dark
		case p.screen.press == id+s.name:
			c.FillRound(r, 6, ui.Pressed)
		}
		ui.Centre(c, r, s.name, col, size)
		p.add(c, id+s.name, r, func() { s.fn(); p.changed() })
		x = r.Max.X
	}
	c.RoundRect(frame, 6, 1, ui.Edge)
	return x
}

// card draws a card.
func card(c *gfx.Canvas, r image.Rectangle) { c.FillRound(r, 8, ui.Card) }

// scrolled draws something taller than r may be. draw gets a canvas that
// ends at r and where to start, and returns where it ended.
func (p *Panel) scrolled(c *gfx.Canvas, key string, r image.Rectangle, draw func(c *gfx.Canvas, y int) int) {
	if p.screen.scroll == nil {
		p.screen.scroll = map[string]int{}
	}
	at := p.screen.scroll[key]
	end := draw(c.Sub(r), r.Min.Y-at)
	most := max(0, end+at-r.Max.Y)
	if at > most { // there is less of it now
		p.screen.scroll[key] = most
		p.changed()
	}
	ui.ScrollBar(c, image.Rect(r.Max.X-5, r.Min.Y+2, r.Max.X-1, r.Max.Y-2), min(at, most), most)
	if most > 0 {
		p.screen.areas = append(p.screen.areas, area{key, r, most})
	}
}

func (p *Panel) scrollBy(pt image.Point, d int) bool {
	for _, a := range p.screen.areas {
		if pt.In(a.r) {
			p.screen.scroll[a.key] = max(0, min(a.most, p.screen.scroll[a.key]+d))
			p.changed()
			return true
		}
	}
	return false
}

// ---- input ----

// Hold to repeat, as on the flight test panel.
const (
	repeatDelay = 400 * time.Millisecond
	repeatEvery = 110 * time.Millisecond
)

func (p *Panel) hitAt(pt image.Point) *hit {
	for i := len(p.screen.hits) - 1; i >= 0; i-- {
		if h := &p.screen.hits[i]; pt.In(h.r) {
			return h
		}
	}
	return nil
}

// Touch implements bus.Input.
func (p *Panel) Touch(x, y int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopRepeat()
	p.screen.press, p.screen.pressAt, p.screen.dragged = "", image.Pt(x, y), false
	h := p.hitAt(p.screen.pressAt)
	if h == nil {
		return
	}
	p.screen.press = h.id
	p.changed()
	if id := h.id; h.repeat {
		h.fn()
		p.screen.repeat = time.AfterFunc(repeatDelay, func() { p.held(id) })
	}
}

// held acts again on a button that is still held.
func (p *Panel) held(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.screen.press != id || p.screen.repeat == nil {
		return
	}
	for _, h := range p.screen.hits {
		if h.id == id {
			h.fn()
			p.screen.repeat = time.AfterFunc(repeatEvery, func() { p.held(id) })
			return
		}
	}
}

func (p *Panel) stopRepeat() {
	if p.screen.repeat != nil {
		p.screen.repeat.Stop()
		p.screen.repeat = nil
	}
}

// Drag implements bus.Input: a finger moves what scrolls.
func (p *Panel) Drag(x, y, dx, dy int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.screen.dragged {
		d := image.Pt(x, y).Sub(p.screen.pressAt)
		if d.X*d.X+d.Y*d.Y < dragSlop*dragSlop {
			return
		}
		if p.screen.repeat != nil { // a held button stays held
			return
		}
		p.screen.dragged = true
		dy = d.Y
	}
	if p.scrollBy(p.screen.pressAt, -dy) {
		p.screen.press = ""
	}
}

// Release is told when the finger or button comes up.
func (p *Panel) Release(x, y int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopRepeat()
	id := p.screen.press
	if id == "" {
		return
	}
	p.screen.press = ""
	p.changed()
	if h := p.hitAt(image.Pt(x, y)); h != nil && h.id == id && !h.repeat {
		h.fn()
		p.changed()
	}
}

// Wheel scrolls what is under the pointer.
func (p *Panel) Wheel(x, y, n int, _ bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.scrollBy(image.Pt(x, y), -n*48)
}

// Key and Knob implement bus.Input; the panel has neither.
func (p *Panel) Key(string, bool) {}
func (p *Panel) Knob(string, int) {}

// KeyPress takes a keyboard key: a waypoint being typed, else Left and
// Right for the next page.
func (p *Panel) KeyPress(name string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.place.typing {
		p.typeKey(name)
		p.changed()
		return true
	}
	switch name {
	case "Left":
		p.open((p.screen.tab + tabCount - 1) % tabCount)
	case "Right":
		p.open((p.screen.tab + 1) % tabCount)
	default:
		return false
	}
	return true
}
