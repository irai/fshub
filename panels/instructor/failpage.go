package instructor

import (
	"context"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/failures"
	"github.com/irai/fshub/panels/instructor/coach"
	"github.com/irai/fshub/panels/ui"
)

// rowFinger is a failure's row here: taller than the main window's, for a
// finger in flight.
const rowFinger = 36

// failAlt is the altitude chosen, at first 500 ft above the aircraft. The
// caller holds mu.
func (p *Panel) failAlt() float64 {
	if p.fail.alt == 0 {
		p.fail.alt = math.Round((p.now().altFt+500)/100) * 100
	}
	return p.fail.alt
}

// failFix is the fix chosen, at first the next one.
func (p *Panel) failFix() (coach.Fix, bool) {
	list := p.coach.FixesAhead()
	for _, f := range list {
		if f.Ident == p.fail.fix {
			return f, true
		}
	}
	if len(list) == 0 {
		return coach.Fix{}, false
	}
	return list[0], true
}

// stepWhen changes when it fails.
func (p *Panel) stepWhen(d int) {
	switch p.fail.when {
	case whenAlt:
		p.fail.alt = max(100, min(50000, p.failAlt()+float64(100*d)))
	case whenFix:
		list := p.coach.FixesAhead()
		cur, _ := p.failFix()
		i := slices.IndexFunc(list, func(f coach.Fix) bool { return f.Ident == cur.Ident })
		if i += d; i >= 0 && i < len(list) {
			p.fail.fix = list[i].Ident
		}
	case whenSurprise:
		steps := []int{1, 2, 5, 10, 15, 20, 30, 45, 60}
		i := slices.Index(steps, p.fail.mins)
		p.fail.mins = steps[max(0, min(len(steps)-1, i+d))]
	}
}

// drawFailures draws what can fail and when.
func (p *Panel) drawFailures(c *gfx.Canvas) {
	m := &p.m
	bar := image.Rect(left, bodyTop, right, bodyTop+44)
	x := ui.Mid(c, left, bar, "Fail it", ui.Muted, gfx.UIText) + 12
	var segs []segment
	for _, s := range []struct {
		name string
		w    when
	}{{"Now", whenNow}, {"At an altitude", whenAlt}, {"At a fix", whenFix}, {"By surprise", whenSurprise}} {
		segs = append(segs, segment{s.name, p.fail.when == s.w, func() { p.fail.when = s.w }})
	}
	x = p.segments(c, "when:", x, bar.Min.Y, bar.Dy(), gfx.UIText, segs) + gap
	if p.fail.when != whenNow {
		value, on := "", true
		switch p.fail.when {
		case whenAlt:
			value = fmt.Sprintf("%.0f ft", p.failAlt())
		case whenFix:
			f, ok := p.failFix()
			if value, on = f.Ident, ok; !ok {
				value = "No plan"
			}
		case whenSurprise:
			value = fmt.Sprintf("Within %d min", p.fail.mins)
		}
		p.stepper(c, "when", image.Rect(x, bar.Min.Y, x+212, bar.Max.Y), value, on, p.stepWhen)
		x += 212 + gap
	}
	if n := len(p.fail.waiting); n > 0 {
		ui.Right(c, right, bar, fmt.Sprintf("%d waiting, tap to cancel", n), ui.Bus, gfx.UISmall)
	}

	// the same cards as the main window's
	groups, most := map[string][]failures.Item{}, 0
	for _, it := range m.items {
		groups[it.Group] = append(groups[it.Group], it)
		most = max(most, len(groups[it.Group]))
	}
	box := image.Rect(left, bar.Max.Y+10, right, bar.Max.Y+10+60)
	if most > 0 {
		box.Max.Y = box.Min.Y + 12 + ui.FailCardH(most, rowFinger)
	}
	c.FillRound(box, 8, ui.Card)
	c.RoundRect(box, 8, 1, ui.Bus)
	if most == 0 {
		ui.Mid(c, box.Min.X+16, box, "Sensors and aircraft systems can fail when a simulator is connected.", ui.Muted, gfx.UIText)
	}
	sel, selHost := p.unitAt(p.fail.unit)
	var names []string
	for _, g := range failures.Groups {
		if len(groups[g]) > 0 {
			names = append(names, g)
		}
	}
	cw := 0
	if len(names) > 0 {
		cw = (box.Dx() - 24 - 8*(len(names)-1)) / len(names)
	}
	for i, g := range names {
		card := ui.FailCard{Name: g, RowH: rowFinger, Press: p.screen.press,
			Add:  func(id string, r image.Rectangle, fn func()) { p.add(c, id, r, fn) },
			Item: func(it ui.FailItem) { p.tap(it.ID, it.Name, it.Failed) },
			Group: func(fail bool) {
				for _, it := range groups[g] {
					switch {
					case it.Failed == fail:
					case fail:
						p.failWhen(it.ID, it.Name)
					default:
						p.send(failures.Target{}, it.ID, it.Name, false)
					}
				}
			}}
		for _, it := range groups[g] {
			fi := ui.FailItem{ID: it.ID, Name: it.Name, Failed: it.Failed, Used: sel != nil && slices.Contains(sel.Items, it.ID)}
			if a, ok := p.fail.waits(it.ID); ok {
				fi.Waiting = a.text()
			}
			card.Items = append(card.Items, fi)
		}
		x := box.Min.X + 12 + i*(cw+8)
		card.Draw(c, image.Rect(x, box.Min.Y+6, x+cw, box.Max.Y))
	}

	low := image.Rect(left, box.Max.Y+10, right, bodyEnd)
	p.drawUnits(c, image.Rect(low.Min.X, low.Min.Y, 636, low.Max.Y))
	p.drawUnit(c, image.Rect(648, low.Min.Y, right, low.Max.Y), sel, selHost)
}

// unitAt is the panel at an address, and its host.
func (p *Panel) unitAt(a bus.Addr) (*failures.Unit, string) {
	for i := range p.m.hosts {
		for j := range p.m.hosts[i].units {
			if u := &p.m.hosts[i].units[j]; u.Addr == a && a != 0 {
				return u, p.m.hosts[i].name
			}
		}
	}
	return nil, ""
}

// drawUnits draws the panels that are on, by host.
func (p *Panel) drawUnits(c *gfx.Canvas, r image.Rectangle) {
	p.scrolled(c, "units", r, func(c *gfx.Canvas, y int) int {
		per := (r.Dx() - 8 + 8) / (ui.TileW + 8)
		for _, h := range p.m.hosts {
			c.Text(r.Min.X, y+2, h.name, ui.Text, gfx.UIBold)
			c.Text(r.Min.X+gfx.TextW(h.name, gfx.UIBold)+8, y+4, h.note, ui.Muted, gfx.UISmall)
			y += 28
			for i, u := range h.units {
				x, ty := r.Min.X+i%per*(ui.TileW+8), y+i/per*(ui.TileH+8)
				tr := image.Rect(x, ty, x+ui.TileW, ty+ui.TileH)
				id := fmt.Sprintf("unit:%d", u.Addr)
				t := ui.UnitTile{Name: u.Name, Failed: u.Failed, Reason: u.Reason, Hardware: u.Hardware,
					Selected: u.Addr == p.fail.unit, Pressed: p.screen.press == id, Glyph: glyph(u.Type)}
				if a, ok := p.fail.waits(failures.Target{Addr: u.Addr}.ID()); ok && !u.Failed {
					t.Reason = a.text()
				}
				t.Draw(c, tr)
				p.add(c, id, tr, func() {
					if p.fail.unit == u.Addr {
						p.fail.unit = 0
					} else {
						p.fail.unit = u.Addr
					}
				})
			}
			y += (len(h.units)+per-1)/per*(ui.TileH+8) + 6
		}
		return y
	})
}

// glyph is a small sign of a panel type: a horizon for a display, a course
// line for a navigator, a lit bar for the others.
func glyph(typ string) func(c *gfx.Canvas, r image.Rectangle) {
	info, _ := panels.Lookup(typ)
	return func(c *gfx.Canvas, r image.Rectangle) {
		c.FillRound(r, 3, ui.Dark)
		mid := (r.Min.Y + r.Max.Y) / 2
		switch info.Group {
		case panels.GroupDisplays:
			if !strings.Contains(typ, "hsi") && !strings.Contains(typ, "mfd") {
				c.Fill(image.Rect(r.Min.X, r.Min.Y, r.Max.X, mid), skyCol)
				c.Fill(image.Rect(r.Min.X, mid, r.Max.X, r.Max.Y), groundCol)
				return
			}
			fallthrough
		case panels.GroupNavigators:
			x := (r.Min.X + r.Max.X) / 2
			c.Fill(image.Rect(x-1, r.Min.Y, x+1, r.Max.Y), courseCol)
		default:
			c.Fill(image.Rect(r.Min.X, mid-6, r.Max.X, mid+6), ui.Pressed)
		}
	}
}

// drawUnit draws the selected panel and its signals.
func (p *Panel) drawUnit(c *gfx.Canvas, r image.Rectangle, u *failures.Unit, host string) {
	card(c, r)
	x0, x1 := r.Min.X+14, r.Max.X-14
	if u == nil {
		p.fail.unit = 0
		para(c, x0, r.Min.Y+16, x1-x0, "Select a panel to fail it, or only one of its signals. What it reads lights up above.", ui.Muted, gfx.UIText)
		return
	}
	id := failures.Target{Addr: u.Addr}.ID()
	t, st := "Fail this unit", ui.Plain
	if u.Failed {
		t, st = "Restore it", ui.Primary
	} else if _, ok := p.fail.waits(id); ok {
		t, st = "Cancel", ui.Chosen
	}
	br := image.Rect(x1-110, r.Min.Y+12, x1, r.Min.Y+56)
	p.btn(c, "unit-fail", br, t, st, func() {
		if u, _ := p.unitAt(p.fail.unit); u != nil {
			p.tap(failures.Target{Addr: u.Addr}.ID(), u.Name, u.Failed)
		}
	})
	w := br.Min.X - x0 - 10
	c.Text(x0, r.Min.Y+14, ui.Clip(u.Name, gfx.UITitle, w), ui.Text, gfx.UITitle)
	sub := "On " + host
	if u.Uses != "" {
		sub = u.Uses
	}
	c.Text(x0, r.Min.Y+37, ui.Clip(sub, gfx.UISmall, w), ui.Muted, gfx.UISmall)

	var sigs []labels.Label
	if pi, ok := p.port.Directory().Get(u.Addr); ok && pi.Desc != nil {
		for _, l := range pi.Desc.Publishes {
			sigs = append(sigs, l.Label)
		}
	}
	y := r.Min.Y + 66
	if len(sigs) == 0 {
		c.Text(x0, y, "It sends no signals of its own.", ui.Muted, gfx.UISmall)
		return
	}
	c.Text(x0, y, "Or only one of its signals, at once", ui.Muted, gfx.UISmall)
	p.scrolled(c, fmt.Sprintf("sig%d", u.Addr), image.Rect(x0, y+22, r.Max.X-4, r.Max.Y-8), func(c *gfx.Canvas, y int) int {
		for _, l := range sigs {
			row := image.Rect(x0, y, x1, y+44)
			c.Fill(image.Rect(x0, y, x1, y+1), ui.Line)
			now := p.m.set[failures.Target{Addr: u.Addr, Label: l}]
			x := x1
			for _, o := range []struct {
				name string
				st   bus.Status
				w    int
			}{{"Failed", bus.FailureWarning, 54}, {"No data", bus.NoComputedData, 62}, {"OK", bus.Normal, 36}} {
				br := image.Rect(x-o.w, row.Min.Y+7, x, row.Max.Y-6)
				bid := fmt.Sprintf("sig:%d:%d", l, o.st)
				on := now == o.st
				col, edge := color(ui.Muted), color(ui.Edge)
				if on {
					col, edge = ui.Fault, ui.Fault
					if o.st == bus.Normal {
						col, edge = ui.OK, ui.OK
					}
				}
				if p.screen.press == bid {
					c.FillRound(br, 5, ui.Pressed)
				}
				c.RoundRect(br, 5, 1, edge)
				ui.Centre(c, br, o.name, col, gfx.UISmall)
				p.add(c, bid, br, func() { p.force(failures.Target{Addr: u.Addr, Label: l}, o.st) })
				x = br.Min.X - 8
			}
			ui.Mid(c, x0, row, ui.Clip(signalName(l), gfx.UIText, x-x0), ui.Text, gfx.UIText)
			y += 44
		}
		return y
	})
}

// force sets one signal's status.
func (p *Panel) force(t failures.Target, st bus.Status) {
	p.sendStatus(t.ID(), st, func(ctx context.Context, port bus.Port) error { return failures.Force(ctx, port, t, st) })
}

// acronyms stay in capitals in a signal's name.
var acronyms = []string{"GPS", "COM", "NAV", "CDI", "HSI", "AP", "OBS", "ADF", "FMS", "DME", "AHRS", "ADC", "TCAS", "ILS", "AFCS", "PFD", "MFD", "ID"}

// signalName is a label in words: "AIR_DATA" is "Air data".
func signalName(l labels.Label) string {
	switch l {
	case labels.Xpdr:
		return "Transponder"
	}
	w := strings.Split(labels.Info(l).Name, "_")
	for i := range w {
		if !slices.Contains(acronyms, w[i]) {
			w[i] = strings.ToLower(w[i])
		}
	}
	s := strings.Join(w, " ")
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
