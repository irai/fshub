package sysui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/gfx"
	xdraw "golang.org/x/image/draw"
)

// Colours.
var (
	colGround  = color.RGBA{0x10, 0x12, 0x14, 0xff}
	colFooter  = color.RGBA{0x16, 0x19, 0x1c, 0xff}
	colCard    = color.RGBA{0x1c, 0x20, 0x24, 0xff}
	colRaised  = color.RGBA{0x2a, 0x2f, 0x35, 0xff}
	colPressed = color.RGBA{0x3a, 0x41, 0x49, 0xff}
	colRow     = color.RGBA{0x14, 0x17, 0x1a, 0xff}
	colRowUsed = color.RGBA{0x26, 0x30, 0x3a, 0xff}
	colLine    = color.RGBA{0x2d, 0x33, 0x3a, 0xff}
	colEdge    = color.RGBA{0x4a, 0x51, 0x5a, 0xff}
	colText    = color.RGBA{0xf3, 0xf4, 0xf2, 0xff}
	colSoft    = color.RGBA{0xc9, 0xce, 0xd3, 0xff}
	colMuted   = color.RGBA{0xa9, 0xb0, 0xb7, 0xff}
	colDead    = color.RGBA{0x69, 0x72, 0x7c, 0xff}
	colOK      = color.RGBA{0x5f, 0xd3, 0x8d, 0xff}
	colBus     = color.RGBA{0x8a, 0xb4, 0xd8, 0xff}
	colFault   = color.RGBA{0xff, 0xb4, 0x54, 0xff}
	colDark    = color.RGBA{0x10, 0x12, 0x14, 0xff}
)

// Sizes, in pixels at 100%.
const (
	footerH  = 48
	tileW    = 112
	tileH    = 80
	hostW    = 188 // a default Windows name, DESKTOP-1A2B3C4, fits
	gap      = 8
	sensorW  = 138 // the least width of a sensor card
	sensorH  = 28  // a sensor's row
	typeRowH = 32  // a switch's row in a host's dialog
)

// Timing of the screen.
const (
	refreshEvery = 250 * time.Millisecond // the cockpit is read and drawn again
	pendingFor   = 5 * time.Second        // a flicked switch waits this long for the host to say so
	toastFor     = 6 * time.Second
	dragSlop     = 6 // pixels a click may wander
)

// Screen is the main screen. It implements bus.Panel, bus.Screen and
// bus.Input, and display's FlexScreen, Releaser, Wheeler and KeyPresser,
// so display.Run shows it like a panel; it is never put on the bus.
type Screen struct {
	get func() System
	act Actions

	mu      sync.Mutex
	sys     System
	img     image.Image
	w, h, s int
	drawn   time.Time
	dirty   bool

	hits     []hit
	press    string // the hit being pressed
	pressAt  image.Point
	dragged  bool
	onDialog bool

	sel     unitRef // the selected unit
	dialog  uint64  // the host whose panels are shown, 0 for none
	scroll  int     // the hosts' scroll offset
	scrollM int     // its largest value
	dscroll int     // the dialog's
	dscrolM int
	pending map[string]pend
	toast   string
	toastAt time.Time
	toastOK bool // the toast is not an error

	set settings
}

// unitRef names a unit across updates.
type unitRef struct {
	host uint64
	addr uint8
}

// pend is a switch flicked here whose host has not answered yet.
type pend struct {
	on    bool
	until time.Time
}

// hit is something that can be clicked.
type hit struct {
	id string
	r  image.Rectangle
	fn func() // runs with the screen locked
}

// New returns the main screen of the cockpit get reads.
func New(get func() System, act Actions) *Screen {
	return &Screen{get: get, act: act, pending: map[string]pend{}}
}

// Descriptor implements bus.Panel, for the display.
func (s *Screen) Descriptor() bus.Descriptor { return bus.Descriptor{Type: "fshub.system"} }

// Run implements bus.Panel; the screen is never on the bus.
func (s *Screen) Run(ctx context.Context, _ bus.Port) error { <-ctx.Done(); return nil }

// Draw implements bus.Screen at the default size.
func (s *Screen) Draw() image.Image { return s.DrawFlex(1024, 768, 1) }

// DrawFlex implements display.FlexScreen. The picture is kept until
// something changes or it is time to read the cockpit again.
func (s *Screen) DrawFlex(w, h, scale int) image.Image {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	stale := now.Sub(s.drawn) >= refreshEvery
	if s.img != nil && !s.dirty && !stale && w == s.w && h == s.h && scale == s.s {
		return s.img
	}
	if stale || s.img == nil {
		s.sys = s.get()
		s.drawn = now
		s.settle(now)
		if s.set.open {
			s.readSettings(now)
			s.drawn = now
		}
	}
	s.w, s.h, s.s, s.dirty = w, h, scale, false
	c := gfx.NewScaled(w, h, scale)
	s.draw(c)
	s.img = c.Img
	return s.img
}

// settle drops what the new state of the cockpit has overtaken.
func (s *Screen) settle(now time.Time) {
	for k, p := range s.pending {
		on, ok := s.typeOn(k)
		if !ok || on == p.on || now.After(p.until) {
			delete(s.pending, k)
		}
	}
	if _, _, ok := s.selected(); !ok {
		s.sel = unitRef{}
	}
	if s.dialog != 0 && s.host(s.dialog) == nil {
		s.dialog = 0 // the host has left
	}
	if s.toast != "" && now.Sub(s.toastAt) > toastFor {
		s.toast = ""
	}
}

func pendKey(host uint64, typ string) string { return fmt.Sprintf("%x|%s", host, typ) }

func (s *Screen) typeOn(key string) (on, ok bool) {
	for _, h := range s.sys.Hosts {
		for _, t := range h.Types {
			if pendKey(h.ID, t.Type) == key {
				return t.On, true
			}
		}
	}
	return false, false
}

func (s *Screen) host(id uint64) *Host {
	for i := range s.sys.Hosts {
		if s.sys.Hosts[i].ID == id {
			return &s.sys.Hosts[i]
		}
	}
	return nil
}

func (s *Screen) selected() (Host, Unit, bool) {
	if h := s.host(s.sel.host); h != nil {
		for _, u := range h.Units {
			if u.Addr == s.sel.addr {
				return *h, u, true
			}
		}
	}
	return Host{}, Unit{}, false
}

// do runs an action off the screen's goroutine and shows its error.
func (s *Screen) do(fn func() error, failed func()) {
	go func() {
		err := fn()
		s.mu.Lock()
		defer s.mu.Unlock()
		if err != nil {
			s.toast, s.toastAt, s.toastOK = strings.TrimPrefix(err.Error(), "fshub: "), time.Now(), false
			if failed != nil {
				failed()
			}
		}
		s.drawn, s.dirty = time.Time{}, true // read the cockpit again now
	}()
}

// power flicks a panel's switch. It shows as flicked at once.
func (s *Screen) power(host uint64, typ string, on bool) {
	k := pendKey(host, typ)
	s.pending[k] = pend{on, time.Now().Add(pendingFor)}
	s.do(func() error { return s.act.Power(host, typ, on) }, func() { delete(s.pending, k) })
}

// ---- input ----

// Touch implements bus.Input. What is pressed acts on release, so a drag
// that starts on it scrolls instead.
func (s *Screen) Touch(x, y int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.press, s.pressAt, s.dragged, s.dirty = "", image.Pt(x, y), false, true
	if h := s.hitAt(x, y); h != nil {
		s.press = h.id
	}
}

func (s *Screen) hitAt(x, y int) *hit {
	for i := len(s.hits) - 1; i >= 0; i-- {
		if image.Pt(x, y).In(s.hits[i].r) {
			return &s.hits[i]
		}
	}
	return nil
}

// Drag implements bus.Input: it scrolls.
func (s *Screen) Drag(x, y, dx, dy int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.dragged {
		if gfx.Abs(x-s.pressAt.X) <= dragSlop && gfx.Abs(y-s.pressAt.Y) <= dragSlop {
			return
		}
		s.dragged, s.press = true, ""
		dy = y - s.pressAt.Y
	}
	s.scrollBy(s.pressAt.X, -dy)
}

// Release implements display.Releaser: a click.
func (s *Screen) Release(x, y int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.press
	s.press, s.dirty = "", true
	if id == "" || s.dragged {
		return
	}
	if h := s.hitAt(x, y); h != nil && h.id == id && h.fn != nil {
		h.fn()
	}
}

// Wheel implements display.Wheeler.
func (s *Screen) Wheel(x, y, n int, shift bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scrollBy(x, -n*48)
}

// scrollBy scrolls what is at x.
func (s *Screen) scrollBy(x, d int) {
	if s.set.open {
		s.scrollSettings(x, d)
	} else if s.dialog != 0 {
		s.dscroll = max(0, min(s.dscrolM, s.dscroll+d))
	} else {
		s.scroll = max(0, min(s.scrollM, s.scroll+d))
	}
	s.dirty = true
}

// KeyPress implements display.KeyPresser: Escape or Enter closes a host's
// panels, Escape the settings, and the arrow and page keys scroll.
func (s *Screen) KeyPress(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch name {
	case "Escape", "Enter":
		if s.set.open && name == "Escape" {
			s.set.open, s.dirty = false, true
			return true
		}
		if s.dialog == 0 {
			return false
		}
		s.dialog, s.dirty = 0, true
	case "Up":
		s.scrollBy(s.w, -48)
	case "Down":
		s.scrollBy(s.w, 48)
	case "PageUp":
		s.scrollBy(s.w, -s.h/2)
	case "PageDown":
		s.scrollBy(s.w, s.h/2)
	default:
		return false
	}
	return true
}

// Key and Knob implement bus.Input; the screen has neither.
func (s *Screen) Key(string, bool) {}

// Knob implements bus.Input.
func (s *Screen) Knob(string, int) {}

// ---- drawing ----

// add makes r clickable, as far as it shows through clip.
func (s *Screen) add(c *gfx.Canvas, id string, r image.Rectangle, fn func()) {
	if r = r.Intersect(c.Bounds()); !r.Empty() {
		s.hits = append(s.hits, hit{id, r, fn})
	}
}

// clip shortens t to fit w pixels.
func clip(t string, size, w int) string {
	if gfx.TextW(t, size) <= w {
		return t
	}
	r := []rune(t)
	for len(r) > 0 {
		r = r[:len(r)-1]
		if c := strings.TrimRight(string(r), " ") + "…"; gfx.TextW(c, size) <= w {
			return c
		}
	}
	return ""
}

// mid draws one line of text centred on the height of r, from x.
func mid(c *gfx.Canvas, x int, r image.Rectangle, t string, col color.Color, size int) int {
	c.Text(x, r.Min.Y+(r.Dy()-gfx.LineH(size))/2, t, col, size)
	return x + gfx.TextW(t, size)
}

// button draws a button whose right edge is at x and returns its left edge.
func (s *Screen) button(c *gfx.Canvas, id string, x, y int, t string, primary bool, fn func()) int {
	w := gfx.TextW(t, gfx.UIText) + 28
	r := image.Rect(x-w, y, x, y+30)
	bg, fg := colRaised, colText
	switch {
	case primary && s.press == id:
		bg, fg = colSoft, colDark
	case primary:
		bg, fg = colText, colDark
	case s.press == id:
		bg = colPressed
	}
	c.FillRound(r, 6, bg)
	if !primary {
		c.RoundRect(r, 6, 1, colEdge)
	}
	mid(c, r.Min.X+14, r, t, fg, gfx.UIText)
	s.add(c, id, r, fn)
	return r.Min.X
}

// link draws text that is clicked, ending at x, and returns where it
// starts.
func (s *Screen) link(c *gfx.Canvas, id string, x int, r image.Rectangle, t string, fn func()) int {
	w := gfx.TextW(t, gfx.UISmall)
	col := colBus
	if s.press == id {
		col = colText
	}
	mid(c, x-w, r, t, col, gfx.UISmall)
	s.add(c, id, image.Rect(x-w-6, r.Min.Y, x+6, r.Max.Y), fn)
	return x - w
}

func (s *Screen) draw(c *gfx.Canvas) {
	s.hits = s.hits[:0]
	if s.set.open {
		s.drawSettings(c)
		return
	}
	w, h := c.W(), c.H()
	c.Fill(c.Bounds(), colGround)
	body := image.Rect(0, 0, w, h-footerH)
	m := 24
	y := 16
	// The simulator and the gateway stay put while the hosts scroll, unless
	// they would leave no room for the hosts: then everything scrolls.
	topH := s.topHeight(w - 2*m)
	fixed := topH <= body.Dy()*6/10
	bc := c.Sub(body)
	hostsTop := y + topH
	offset := 0
	if !fixed {
		offset = s.scroll
	}
	s.drawTop(bc, image.Rect(m, y-offset, w-m, hostsTop-offset))

	view := body
	if fixed {
		view.Min.Y = hostsTop - afterBus // the trunk starts at the bus
	}
	vc := c.Sub(view)
	end := s.drawHosts(vc, m, w-m, hostsTop-s.scroll)
	content := end + s.scroll + 16
	s.scrollM = max(0, content-body.Max.Y)
	if s.scroll > s.scrollM { // the cockpit shrank
		s.scroll = s.scrollM
		s.dirty = true
	}
	scrollBar(vc, image.Rect(w-8, view.Min.Y+4, w-4, view.Max.Y-4), s.scroll, s.scrollM)
	s.drawFooter(c, image.Rect(0, h-footerH, w, h), m)
	if hst := s.host(s.dialog); s.dialog != 0 && hst != nil {
		s.hits = s.hits[:0] // only the dialog is clicked
		s.drawDialog(c, *hst)
	}
}

// scrollBar shows where the view is when there is more than fits.
func scrollBar(c *gfx.Canvas, r image.Rectangle, at, most int) {
	if most <= 0 {
		return
	}
	hgt := max(24, r.Dy()*r.Dy()/(r.Dy()+most))
	y := r.Min.Y + (r.Dy()-hgt)*at/most
	c.FillRound(image.Rect(r.Min.X, y, r.Max.X, y+hgt), 2, colEdge)
}

// sensorGrid is the columns and rows of sensor cards in width w.
func (s *Screen) sensorGrid(w int) (cols, cardH int, rows int) {
	n := len(s.sys.Groups)
	if n == 0 {
		return 0, 0, 0
	}
	cols = max(1, min(n, (w+gap)/(sensorW+gap)))
	most := 0
	for _, g := range s.sys.Groups {
		most = max(most, len(g.Items))
	}
	return cols, 30 + most*(sensorH+2) + 4, (n + cols - 1) / cols
}

const (
	stripH     = 36
	stubH      = 12
	gwHeadH    = 40
	noGwH      = 76
	busH       = 4
	afterFrame = 12
	afterBus   = 16
)

// topHeight is the height of the simulator, the gateway and the bus.
func (s *Screen) topHeight(w int) int {
	frame := noGwH
	if s.sys.Link != LinkNone {
		_, cardH, rows := s.sensorGrid(w - 24)
		frame = gwHeadH + rows*(cardH+gap) + 4
	}
	return stripH + stubH + frame + afterFrame + busH + afterBus
}

// drawTop draws the simulator, the gateway with its sensors, and the bus.
func (s *Screen) drawTop(c *gfx.Canvas, r image.Rectangle) {
	sys := &s.sys
	state, col := "Looking for a simulator", colMuted
	switch sys.Link {
	case LinkUp:
		state, col = "Connected", colOK
	case LinkLost:
		state, col = "Connection lost, trying again", colFault
	}
	line := col
	if sys.Link == LinkNone {
		line = colDead
	}

	left := s.button(c, "settings", r.Max.X, r.Min.Y+3, "Settings", false, func() { s.openSettings(Page{}) })
	strip := image.Rect(r.Min.X, r.Min.Y, left-12, r.Min.Y+stripH)
	c.FillRound(strip, 8, colCard)
	name := sys.Sim
	if name == "" {
		name = "Simulator"
	}
	x := strip.Min.X + 14
	c.Disc(x+4, strip.Min.Y+stripH/2, 4, line)
	x = mid(c, x+18, strip, name, colText, gfx.UIBold)
	right := strip.Max.X - 14
	if sys.Demo {
		right = s.link(c, "demo", right, strip, "Stop the demo", func() { s.do(func() error { return s.act.Demo(false) }, nil) }) - 16
	}
	sw := gfx.TextW(state, gfx.UIText)
	mid(c, right-sw, strip, state, col, gfx.UIText)
	if sys.Aircraft != "" {
		mid(c, x+12, strip, clip(sys.Aircraft, gfx.UIText, right-sw-x-28), colMuted, gfx.UIText)
	}

	y := strip.Max.Y
	c.Fill(image.Rect(r.Min.X+30, y, r.Min.X+32, y+stubH), line)
	y += stubH
	frame := image.Rect(r.Min.X, y, r.Max.X, r.Max.Y-afterFrame-busH-afterBus)
	c.FillRound(frame, 8, colCard)
	if sys.Link == LinkNone {
		c.RoundRect(frame, 8, 1, colLine)
		c.Text(frame.Min.X+14, frame.Min.Y+16, "No gateway yet", colText, gfx.UITitle)
		bx := s.button(c, "demo", frame.Max.X-14, frame.Min.Y+(frame.Dy()-30)/2, "Fly the demo aircraft", true, func() {
			s.do(func() error { return s.act.Demo(true) }, nil)
		})
		c.Text(frame.Min.X+14, frame.Min.Y+42, clip("Start MSFS or X-Plane on any of these computers. That one becomes the gateway.", gfx.UIText, bx-frame.Min.X-30), colMuted, gfx.UIText)
	} else {
		edge := colBus
		if sys.Link == LinkLost {
			edge = colFault
		}
		c.RoundRect(frame, 8, 1, edge)
		s.drawGateway(c, frame)
	}

	busCol := colBus
	if sys.Link == LinkNone {
		busCol = colDead
	}
	by := frame.Max.Y + afterFrame
	c.Fill(image.Rect(r.Min.X+30, frame.Max.Y, r.Min.X+32, by), busCol)
	c.FillRound(image.Rect(r.Min.X, by, r.Max.X, by+busH), 2, busCol)
}

// drawGateway draws the gateway's name and its sensors.
func (s *Screen) drawGateway(c *gfx.Canvas, frame image.Rectangle) {
	head := image.Rect(frame.Min.X+14, frame.Min.Y, frame.Max.X-12, frame.Min.Y+gwHeadH)
	x := mid(c, head.Min.X, head, s.sys.Gateway, colText, gfx.UITitle)
	x += 10
	tw := gfx.TextW("Gateway", gfx.UISmall)
	tag := image.Rect(x, head.Min.Y+11, x+tw+16, head.Min.Y+29)
	c.FillRound(tag, 9, colBus)
	mid(c, tag.Min.X+8, tag, "Gateway", colDark, gfx.UISmall)
	if n := s.sys.Failures; n > 0 {
		t := fmt.Sprintf("%d failures active", n)
		if n == 1 {
			t = "1 failure active"
		}
		bx := s.button(c, "restore", head.Max.X, head.Min.Y+5, "Restore everything", false, func() { s.do(s.act.RestoreAll, nil) })
		mid(c, bx-12-gfx.TextW(t, gfx.UIText), head, t, colFault, gfx.UIText)
	} else if len(s.sys.Groups) > 0 {
		t := "Click a sensor to fail it"
		mid(c, head.Max.X-gfx.TextW(t, gfx.UISmall), head, t, colMuted, gfx.UISmall)
	}

	used := map[string]bool{}
	if _, u, ok := s.selected(); ok {
		for _, id := range u.Items {
			used[id] = true
		}
	}
	in := frame.Inset(12)
	cols, cardH, _ := s.sensorGrid(frame.Dx() - 24)
	for i, g := range s.sys.Groups {
		cw := (in.Dx() - (cols-1)*gap) / cols
		cx := in.Min.X + i%cols*(cw+gap)
		cy := frame.Min.Y + gwHeadH + i/cols*(cardH+gap)
		s.drawGroup(c, image.Rect(cx, cy, cx+cw, cy+cardH), g, used)
	}
}

// drawGroup draws one card of sensors.
func (s *Screen) drawGroup(c *gfx.Canvas, r image.Rectangle, g Group, used map[string]bool) {
	head := image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+28)
	all := true
	for _, it := range g.Items {
		all = all && it.Failed
	}
	right := r.Max.X - 4
	if len(g.Items) > 1 {
		t := "Fail all"
		if all {
			t = "Restore"
		}
		items, fail := g.Items, !all
		right = s.link(c, "group:"+g.Name, right, head, t, func() {
			s.do(func() error {
				for _, it := range items {
					if it.Failed != fail {
						if err := s.act.FailItem(it.ID, fail); err != nil {
							return err
						}
					}
				}
				return nil
			}, nil)
		})
	}
	mid(c, r.Min.X+4, head, clip(g.Name, gfx.UISmall, right-r.Min.X-12), colMuted, gfx.UISmall)
	for i, it := range g.Items {
		id := "item:" + it.ID
		y := head.Max.Y + i*(sensorH+2)
		row := image.Rect(r.Min.X, y, r.Max.X, y+sensorH)
		bg := colRow
		if used[it.ID] {
			bg = colRowUsed
		}
		if s.press == id {
			bg = colPressed
		}
		c.FillRound(row, 5, bg)
		col, t := colOK, "OK"
		if it.Failed {
			col, t = colFault, "Failed"
			c.RoundRect(row, 5, 1, colFault)
		}
		c.Disc(row.Min.X+12, row.Min.Y+sensorH/2, 3, col)
		tw := gfx.TextW(t, gfx.UISmall)
		mid(c, row.Max.X-10-tw, row, t, col, gfx.UISmall)
		mid(c, row.Min.X+24, row, clip(it.Name, gfx.UISmall, row.Dx()-24-tw-18), colText, gfx.UISmall)
		s.add(c, id, row, func() { s.do(func() error { return s.act.FailItem(it.ID, !it.Failed) }, nil) })
	}
}

// drawHosts draws each host on a row of its own, its panels wrapping
// inside the row, and returns where they end.
func (s *Screen) drawHosts(c *gfx.Canvas, x0, x1, y int) int {
	busCol := colBus
	if s.sys.Link == LinkNone {
		busCol = colDead
	}
	const indent = 24
	trunk := x0 + 8
	hx := x0 + indent
	ux := hx + hostW + 12
	perRow := max(1, (x1-ux+gap)/(tileW+gap))
	last := y
	start := y
	for i, h := range s.sys.Hosts {
		if i > 0 {
			c.Fill(image.Rect(hx, y+gap, x1, y+gap+1), colLine)
			y += 2*gap + 1
		}
		last = y + tileH/2
		c.Fill(image.Rect(trunk, last-1, hx, last+1), busCol)
		s.drawHost(c, image.Rect(hx, y, hx+hostW, y+tileH), h)
		rows := 1
		if len(h.Units) == 0 {
			s.drawEmpty(c, image.Rect(ux, y, min(x1, ux+2*tileW+gap), y+tileH), h)
		} else {
			rows = (len(h.Units) + perRow - 1) / perRow
			for j, u := range h.Units {
				tx, ty := ux+j%perRow*(tileW+gap), y+j/perRow*(tileH+gap)
				s.drawUnit(c, image.Rect(tx, ty, tx+tileW, ty+tileH), h, u)
			}
		}
		y += rows*(tileH+gap) - gap
	}
	c.Fill(image.Rect(trunk, start-afterBus, trunk+2, last+1), busCol)
	if len(s.sys.Hosts) == 1 {
		y += 20
		c.Text(hx, y, clip("Run fshub on another computer on this network and it appears here by itself.", gfx.UIText, x1-hx), colMuted, gfx.UIText)
		y += gfx.LineH(gfx.UIText)
	}
	return y
}

// drawHost draws a host's card, which opens its panels.
func (s *Screen) drawHost(c *gfx.Canvas, r image.Rectangle, h Host) {
	id := fmt.Sprintf("host:%x", h.ID)
	bg := colRaised
	if s.press == id {
		bg = colPressed
	}
	c.FillRound(r, 8, bg)
	if h.Gateway {
		c.RoundRect(r, 8, 1, colBus)
	}
	x, w := r.Min.X+12, r.Dx()-24
	c.Text(x, r.Min.Y+10, clip(h.Name, gfx.UIBold, w-14), colText, gfx.UIBold)
	// the chevron: there is more behind it
	cx, cy := r.Max.X-14, r.Min.Y+18
	c.Line(cx-3, cy-4, cx+1, cy, colMuted)
	c.Line(cx+1, cy, cx-3, cy+4, colMuted)

	tag, col := "", colMuted
	switch {
	case h.New:
		tag, col = "Just joined", colOK
	case h.Gateway && h.This:
		tag, col = "Gateway, this host", colBus
	case h.Gateway:
		tag, col = "Gateway", colBus
	case h.This:
		tag = "This host"
	}
	c.Text(x, r.Min.Y+30, clip(tag, gfx.UISmall, w), col, gfx.UISmall)
	bad := 0
	for _, u := range h.Units {
		if u.Failed || u.Reason != "" {
			bad++
		}
	}
	t, col := fmt.Sprintf("%d on", len(h.Units)), colSoft
	if len(h.Units) == 0 {
		t, col = "Nothing on", colMuted
	}
	if bad > 0 {
		t, col = fmt.Sprintf("%d of %d affected", bad, len(h.Units)), colFault
	}
	c.Text(x, r.Max.Y-24, clip(t, gfx.UISmall, w), col, gfx.UISmall)
	s.add(c, id, r, func() { s.dialog, s.dscroll = h.ID, 0 })
}

// drawEmpty fills the place of a host's panels while none is on.
func (s *Screen) drawEmpty(c *gfx.Canvas, r image.Rectangle, h Host) {
	if !h.Switch {
		mid(c, r.Min.X, r, "No panels on", colMuted, gfx.UIText)
		return
	}
	id := fmt.Sprintf("empty:%x", h.ID)
	if s.press == id {
		c.FillRound(r, 8, colCard)
	}
	dashed(c, r, colEdge)
	t := "Turn panels on"
	mid(c, r.Min.X+(r.Dx()-gfx.TextW(t, gfx.UIText))/2, r, t, colText, gfx.UIText)
	s.add(c, id, r, func() { s.dialog, s.dscroll = h.ID, 0 })
}

func dashed(c *gfx.Canvas, r image.Rectangle, col color.Color) {
	const on, step = 5, 9
	for x := r.Min.X; x < r.Max.X; x += step {
		e := min(x+on, r.Max.X)
		c.Fill(image.Rect(x, r.Min.Y, e, r.Min.Y+1), col)
		c.Fill(image.Rect(x, r.Max.Y-1, e, r.Max.Y), col)
	}
	for y := r.Min.Y; y < r.Max.Y; y += step {
		e := min(y+on, r.Max.Y)
		c.Fill(image.Rect(r.Min.X, y, r.Min.X+1, e), col)
		c.Fill(image.Rect(r.Max.X-1, y, r.Max.X, e), col)
	}
}

// drawUnit draws a panel that is on: its screen, its name and how it is.
func (s *Screen) drawUnit(c *gfx.Canvas, r image.Rectangle, h Host, u Unit) {
	id := fmt.Sprintf("unit:%x:%d", h.ID, u.Addr)
	sel := s.sel == unitRef{h.ID, u.Addr}
	bg := colCard
	if s.press == id {
		bg = colPressed
	}
	c.FillRound(r, 8, bg)
	state, col := "OK", colOK
	switch {
	case u.Failed:
		state, col = "Failed", colFault
	case u.Reason != "":
		state, col = u.Reason, colFault
	}
	switch {
	case sel:
		c.RoundRect(r, 8, 2, colBus)
	case col == colFault:
		c.RoundRect(r, 8, 1, colFault)
	default:
		c.RoundRect(r, 8, 1, colLine)
	}
	pic := image.Rect(r.Min.X+8, r.Min.Y+7, r.Max.X-8, r.Min.Y+41)
	var img image.Image
	if !u.Failed && !u.Page && !u.Hardware {
		img = s.act.Picture(h.ID, u.Addr)
	}
	switch {
	case img != nil:
		picture(c, pic, img)
	case u.Page && !u.Failed: // a sheet with lines on it
		sheet := image.Rect(pic.Min.X+35, pic.Min.Y, pic.Max.X-35, pic.Max.Y)
		c.FillRound(sheet, 2, colRaised)
		for y := sheet.Min.Y + 7; y < sheet.Max.Y-4; y += 6 {
			c.Fill(image.Rect(sheet.Min.X+5, y, sheet.Max.X-5, y+1), colMuted)
		}
	case u.Hardware: // knobs
		for _, dx := range []int{-22, 0, 22} {
			c.Ring((pic.Min.X+pic.Max.X)/2+dx, (pic.Min.Y+pic.Max.Y)/2, 7, 2, colMuted)
		}
	default:
		c.FillRound(image.Rect(pic.Min.X+18, pic.Min.Y, pic.Max.X-18, pic.Max.Y), 3, colDark)
	}
	w := r.Dx() - 16
	c.Text(r.Min.X+8, r.Min.Y+44, clip(u.Name, gfx.UISmall, w), colText, gfx.UISmall)
	c.Text(r.Min.X+8, r.Min.Y+60, clip(state, gfx.UISmall, w), col, gfx.UISmall)
	s.add(c, id, r, func() {
		s.sel = unitRef{h.ID, u.Addr}
		if !u.Hardware {
			s.do(func() error { return s.act.Raise(h.ID, u.Type) }, nil)
		}
	})
}

// picture draws img in r, keeping its shape, at the canvas's resolution.
func picture(c *gfx.Canvas, r image.Rectangle, img image.Image) {
	b := img.Bounds()
	if b.Empty() || !r.In(c.Bounds()) && r.Intersect(c.Bounds()).Empty() {
		return
	}
	dw, dh := r.Dx(), b.Dy()*r.Dx()/b.Dx()
	if dh > r.Dy() {
		dw, dh = b.Dx()*r.Dy()/b.Dy(), r.Dy()
	}
	x, y := r.Min.X+(r.Dx()-dw)/2, r.Min.Y+(r.Dy()-dh)/2
	cb := c.Bounds()
	S := c.S
	// a view of the canvas's pixels that ends at its clip
	sub, ok := c.Img.SubImage(image.Rect(cb.Min.X*S, cb.Min.Y*S, cb.Max.X*S, cb.Max.Y*S)).(*image.RGBA)
	if !ok {
		return
	}
	xdraw.BiLinear.Scale(sub, image.Rect(x*S, y*S, (x+dw)*S, (y+dh)*S), img, b, xdraw.Src, nil)
}

// drawFooter draws the bottom bar: the selected unit and what can be done
// with it, else a count of the cockpit.
func (s *Screen) drawFooter(c *gfx.Canvas, r image.Rectangle, m int) {
	c.Fill(r, colFooter)
	c.Fill(image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), colLine)
	right := r.Max.X - m
	x := r.Min.X + m
	if h, u, ok := s.selected(); ok {
		by := r.Min.Y + (r.Dy()-30)/2
		if !u.Hardware && h.Switch {
			right = s.button(c, "unit-off", right, by, "Turn off", false, func() { s.power(h.ID, u.Type, false) }) - 8
		}
		t := "Fail this unit"
		if u.Failed {
			t = "Restore this unit"
		}
		right = s.button(c, "unit-fail", right, by, t, false, func() {
			s.do(func() error { return s.act.FailUnit(u.Addr, !u.Failed) }, nil)
		}) - 16
		if s.toast == "" {
			x = mid(c, x, r, u.Name, colText, gfx.UIBold) + 12
			t := "on " + h.Name
			if u.Uses != "" {
				t += ", uses " + u.Uses
			}
			mid(c, x, r, clip(t, gfx.UIText, right-x), colMuted, gfx.UIText)
			return
		}
	}
	if s.toast != "" {
		col := colFault
		if s.toastOK {
			col = colText
		}
		mid(c, x, r, clip(s.toast, gfx.UIText, right-x), col, gfx.UIText)
		return
	}
	on := 0
	for _, h := range s.sys.Hosts {
		on += len(h.Units)
	}
	mid(c, x, r, clip(plural(len(s.sys.Hosts), "host")+", "+plural(on, "panel")+" on", gfx.UIText, right-x), colMuted, gfx.UIText)
}

func plural(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return fmt.Sprintf("%d %s", n, what)
}

// typeGroup is the panel types of one group, in a host's dialog.
type typeGroup struct {
	name  string
	types []Type
}

func groupTypes(list []Type) []typeGroup {
	var out []typeGroup
	for _, t := range list {
		i := 0
		for i < len(out) && out[i].name != t.Group {
			i++
		}
		if i == len(out) {
			out = append(out, typeGroup{name: t.Group})
		}
		out[i].types = append(out[i].types, t)
	}
	return out
}

const groupHeadH = 30

func (g typeGroup) height() int { return groupHeadH + len(g.types)*typeRowH + 8 }

// drawDialog draws a host's panels, each with its switch. The rows never
// move when a switch is flicked.
func (s *Screen) drawDialog(c *gfx.Canvas, h Host) {
	c.Shade(c.Bounds(), color.RGBA{0, 0, 0, 0xa0})
	s.add(c, "behind", c.Bounds(), func() { s.dialog = 0 })

	groups := groupTypes(h.Types)
	// two columns, each group whole, filled to about the same height
	total := 0
	for _, g := range groups {
		total += g.height()
	}
	split, left := 0, 0
	for split < len(groups) && left+groups[split].height()/2 <= total/2 {
		left += groups[split].height()
		split++
	}
	listH := max(left, total-left)
	if !h.Switch {
		listH = 48
	}
	const headH, footH = 56, 54
	w := min(736, c.W()-32)
	hgt := min(headH+listH+footH, c.H()-32)
	x0, y0 := (c.W()-w)/2, (c.H()-hgt)/2
	r := image.Rect(x0, y0, x0+w, y0+hgt)
	c.FillRound(r, 10, colCard)
	c.RoundRect(r, 10, 1, colEdge)
	s.add(c, "dialog", r, nil) // a click on it does not close it

	head := image.Rect(r.Min.X+20, r.Min.Y, r.Max.X-20, r.Min.Y+headH)
	x := mid(c, head.Min.X, head, clip(h.Name, gfx.UITitle, w/2), colText, gfx.UITitle) + 12
	on := 0
	for _, t := range h.Types {
		if s.shownOn(h.ID, t) {
			on++
		}
	}
	note := plural(on, "panel") + " on"
	switch {
	case h.Gateway && h.This:
		note = "Gateway, this host. " + note
	case h.Gateway:
		note = "Gateway. " + note
	case h.This:
		note = "This host. " + note
	}
	mid(c, x, head, note, colMuted, gfx.UIText)

	view := image.Rect(r.Min.X+1, head.Max.Y, r.Max.X-1, r.Max.Y-footH)
	vc := c.Sub(view)
	s.dscrolM = max(0, listH-view.Dy())
	s.dscroll = min(s.dscroll, s.dscrolM)
	colW := (w - 40 - 24) / 2
	y := view.Min.Y - s.dscroll
	if !h.Switch {
		vc.Text(head.Min.X, y+8, clip("This host runs an older fshub. Update it to switch its panels from here.", gfx.UIText, w-40), colMuted, gfx.UIText)
	}
	for i, g := range groups {
		if i == split {
			y = view.Min.Y - s.dscroll
		}
		gx := head.Min.X
		if i >= split {
			gx += colW + 24
		}
		vc.Text(gx, y+8, g.name, colMuted, gfx.UISmall)
		for j, t := range g.types {
			ry := y + groupHeadH + j*typeRowH
			s.drawSwitch(vc, image.Rect(gx, ry, gx+colW, ry+typeRowH), h, t)
		}
		y += g.height()
	}
	scrollBar(vc, image.Rect(r.Max.X-8, view.Min.Y+2, r.Max.X-4, view.Max.Y-2), s.dscroll, s.dscrolM)

	c.Fill(image.Rect(r.Min.X+1, r.Max.Y-footH, r.Max.X-1, r.Max.Y-footH+1), colLine)
	by := r.Max.Y - footH + (footH-30)/2
	bx := s.button(c, "done", head.Max.X, by, "Done", true, func() { s.dialog = 0 })
	s.button(c, "host-settings", bx-8, by, "Settings", false, func() { s.openSettings(Page{PageHost, h.ID}) })
	if on > 0 && h.Switch {
		bw := gfx.TextW("Turn all off", gfx.UIText) + 28
		s.button(c, "all-off", head.Min.X+bw, by, "Turn all off", false, func() {
			for _, t := range h.Types {
				if s.shownOn(h.ID, t) {
					s.power(h.ID, t.Type, false)
				}
			}
		})
	}
}

// shownOn is a type's state, or the one just asked for.
func (s *Screen) shownOn(host uint64, t Type) bool {
	if p, ok := s.pending[pendKey(host, t.Type)]; ok {
		return p.on
	}
	return t.On
}

// drawSwitch draws one panel type with its switch. The whole row is
// clicked.
func (s *Screen) drawSwitch(c *gfx.Canvas, r image.Rectangle, h Host, t Type) {
	id := "type:" + t.Type
	on := s.shownOn(h.ID, t)
	if s.press == id {
		c.FillRound(r, 5, colRaised)
	}
	col := colSoft
	if on {
		col = colText
	}
	right := drawToggle(c, r.Max.X-6, r, on) - 12
	if on && t.Err != "" {
		e := "did not start"
		ew := gfx.TextW(e, gfx.UISmall)
		mid(c, right-ew, r, e, colFault, gfx.UISmall)
		right -= ew + 8
	}
	mid(c, r.Min.X+6, r, clip(t.Title, gfx.UIText, right-r.Min.X-6), col, gfx.UIText)
	s.add(c, id, r, func() { s.power(h.ID, t.Type, !on) })
}
