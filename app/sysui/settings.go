package sysui

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/cockpit"
)

// The settings fill the window: the pages on the left (those of the whole
// cockpit, one for each host, and the status) and the page open on the right.
// A page is sections of settings, which say themselves how they are shown
// (cockpit.Setting), so a host's page needs no code here for what it sets.

// PageKind is a kind of settings page.
type PageKind int

// The pages.
const (
	PageHome      PageKind = iota // where the user flies from, and how the navigators work together
	PageHost                      // one host's settings
	PageSystems                   // which panel does what
	PageSimulator                 // the simulator and its aircraft
	PageData                      // the data the panels use, and its sources
	PageServices                  // what fshub sends to other programs
	PageStatus                    // what is on the bus, and how the hosts are doing
)

// Page is a settings page.
type Page struct {
	Kind PageKind
	Host uint64 // of PageHost
}

// Section is a part of a page: settings, and maybe a grid or a table; or a
// band.
type Section struct {
	cockpit.Section
	Band  *Band // in place of everything else
	Grid  *Grid
	Table *Table
}

// Grid moves things between columns: a row's filled circle is the column it
// is in, and a click on another moves it there.
type Grid struct {
	Cols []GridCol
	Rows []GridRow
}

// GridCol is a column: a system, or a sensor.
type GridCol struct {
	Value, Title, Note string
}

// GridRow is a row: a panel. Moving it sets ID to a column's Value.
type GridRow struct {
	ID, Name string
	At       string // the Value of its column
	Primary  bool   // the unit the aircraft follows
}

// Table is rows of text.
type Table struct {
	Head []string
	Rows [][]string
}

// Sizes of the settings.
const (
	setHeadH  = 56
	setSideW  = 204
	setMaxW   = 760 // the widest a page is
	setRowH   = 36
	setChipH  = 28
	setToastH = 40
	gridColW  = 122
	gridNameW = 150
	checkSize = 18 // a tick box
)

// settings is the state of the settings, part of Screen.
type settings struct {
	open    bool
	page    Page
	secs    []Section
	ok      bool // the page's host has said what its settings are
	scroll  int
	scrollM int
	nav     int // the page list's offset
	navM    int
	confirm string // the action being asked about
	picking string // the KindPick whose options show
	entry   string // the KindEntry that is open (entry.go)
	typed   string // and what is typed in it
	pending map[string]pendSet
	credits map[string]bool // the bands that show all their credits
	folds   map[string]bool // the KindFolds that are open
}

// pendSet is a setting changed here whose host has not said so yet.
type pendSet struct {
	value string
	until time.Time
}

// openSettings shows the settings at a page.
func (s *Screen) openSettings(p Page) {
	s.set = settings{open: true, page: p, pending: map[string]pendSet{}, folds: map[string]bool{}}
	s.dialog = 0
	s.drawn, s.dirty = time.Time{}, true // read the page now
}

// readSettings reads the page that is open.
func (s *Screen) readSettings(now time.Time) {
	if s.set.page.Kind == PageHost && s.host(s.set.page.Host) == nil {
		s.openSettings(Page{}) // the host has left
	}
	s.set.secs, s.set.ok = s.act.Settings(s.set.page)
	at := map[string]string{}
	items := func(list []cockpit.Setting) {
		for _, it := range list {
			at[it.ID] = it.Value
			if it.Kind == cockpit.KindSwitch {
				at[it.ID] = onOff(it.On)
			}
		}
	}
	for _, sec := range s.set.secs {
		items(sec.Items)
		if sec.Checks != nil {
			for _, r := range sec.Checks.Rows {
				for _, b := range r.Boxes {
					at[b.ID] = onOff(b.On)
				}
			}
		}
		if sec.Grid != nil {
			for _, r := range sec.Grid.Rows {
				at[r.ID] = r.At
			}
		}
		if sec.Band != nil {
			items(sec.Band.Items)
			at[sec.Band.ID] = onOff(sec.Band.On)
			for _, src := range sec.Band.Sources {
				at[src.ID] = onOff(src.On)
			}
		}
	}
	for id, p := range s.set.pending {
		if v, ok := at[id]; !ok || v == p.value || now.After(p.until) {
			delete(s.set.pending, id)
		}
	}
}

func onOff(on bool) string {
	if on {
		return "1"
	}
	return "0"
}

// shownAs is a setting's value, or the one just asked for.
func (s *Screen) shownAs(id, value string) string {
	if p, ok := s.set.pending[id]; ok {
		return p.value
	}
	return value
}

// change sets a setting. It shows as changed at once.
func (s *Screen) change(id, value string) {
	page := s.set.page
	s.set.pending[id] = pendSet{value, time.Now().Add(pendingFor)}
	s.set.confirm = ""
	said := ""
	s.do(func() (err error) {
		said, err = s.act.Set(page, id, value)
		if err != nil {
			return err
		}
		if said != "" {
			s.say(said)
		}
		return nil
	}, func() { delete(s.set.pending, id) })
}

// say shows a message that is not an error.
func (s *Screen) say(t string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.toast, s.toastAt, s.toastOK, s.dirty = t, time.Now(), true, true
}

// scrollSettings scrolls the page list or the page, whichever x is on.
func (s *Screen) scrollSettings(x, d int) {
	if x < setSideW {
		s.set.nav = max(0, min(s.set.navM, s.set.nav+d))
	} else {
		s.set.scroll = max(0, min(s.set.scrollM, s.set.scroll+d))
	}
}

// drawSettings draws the settings over the whole window.
func (s *Screen) drawSettings(c *gfx.Canvas) {
	w, h := c.W(), c.H()
	c.Fill(c.Bounds(), colGround)
	head := image.Rect(24, 0, w-24, setHeadH)
	mid(c, head.Min.X, head, "Settings", colText, gfx.UITitle)
	s.button(c, "done", head.Max.X, (setHeadH-30)/2, "Done", true, func() { s.set.open = false })
	c.Fill(image.Rect(0, setHeadH-1, w, setHeadH), colLine)

	bottom := h
	if s.toast != "" {
		bottom -= setToastH
		bar := image.Rect(0, bottom, w, h)
		c.Fill(bar, colFooter)
		col := colFault
		if s.toastOK {
			col = colText
		}
		mid(c, 24, bar, clip(s.toast, gfx.UIText, w-48), col, gfx.UIText)
	}
	s.drawPages(c.Sub(image.Rect(0, setHeadH, setSideW, bottom)))
	c.Fill(image.Rect(setSideW, setHeadH, setSideW+1, bottom), colLine)

	view := image.Rect(setSideW+1, setHeadH, w, bottom)
	vc := c.Sub(view)
	x0 := view.Min.X + 24
	x1 := min(x0+setMaxW, w-24)
	y := view.Min.Y + 20 - s.set.scroll
	if !s.set.ok {
		t := "This computer has not sent its settings yet. If nothing comes, it runs an older fshub: update it to change its settings from here."
		if s.set.page.Kind != PageHost {
			t = "fshub is starting."
		}
		y = para(vc, x0, y, x1, t)
	}
	group := ""
	for i, sec := range s.set.secs {
		if sec.Group != group {
			if group = sec.Group; i > 0 {
				vc.Fill(image.Rect(x0, y, x1, y+1), colLine)
				y += 18
			}
			if group != "" {
				vc.Text(x0, y, group, colText, gfx.UITitle)
				y += 36
			}
		}
		if sec.Band != nil {
			y = s.drawBand(vc, view.Min.X, view.Max.X, y, sec.Band)
			continue
		}
		y = s.drawSection(vc, x0, x1, y, sec) + 24
	}
	s.set.scrollM = max(0, y+s.set.scroll-view.Max.Y)
	if s.set.scroll > s.set.scrollM {
		s.set.scroll, s.dirty = s.set.scrollM, true
	}
	scrollBar(vc, image.Rect(w-8, view.Min.Y+4, w-4, view.Max.Y-4), s.set.scroll, s.set.scrollM)
}

// para draws wrapped quiet text and returns where it ends.
func para(c *gfx.Canvas, x0, y, x1 int, t string) int {
	for _, l := range wrap(t, gfx.UISmall, x1-x0) {
		c.Text(x0, y, l, colMuted, gfx.UISmall)
		y += noteLineH
	}
	return y
}

const noteLineH = 18

// drawPages draws the list of pages.
func (s *Screen) drawPages(c *gfx.Canvas) {
	b := c.Bounds()
	y := b.Min.Y + 12 - s.set.nav
	item := func(id, name, note string, p Page) {
		hgt := setRowH
		if note != "" {
			hgt = 46
		}
		r := image.Rect(b.Min.X+12, y, b.Max.X-12, y+hgt)
		switch {
		case s.set.page == p:
			c.FillRound(r, 6, colRaised)
		case s.press == id:
			c.FillRound(r, 6, colPressed)
		}
		x, w := r.Min.X+12, r.Dx()-24
		if note == "" {
			mid(c, x, r, clip(name, gfx.UIText, w), colText, gfx.UIText)
		} else {
			c.Text(x, r.Min.Y+5, clip(name, gfx.UIText, w), colText, gfx.UIText)
			c.Text(x, r.Min.Y+25, clip(note, gfx.UISmall, w), colMuted, gfx.UISmall)
		}
		s.add(c, id, r, func() { s.openSettings(p) })
		y += hgt + 2
	}
	head := func(t string) {
		c.Text(b.Min.X+24, y, t, colMuted, gfx.UISmall)
		y += 24
	}
	head("Cockpit")
	item("page:home", "Home", "", Page{Kind: PageHome})
	item("page:systems", "Systems", "", Page{Kind: PageSystems})
	item("page:simulator", "Simulator", "", Page{Kind: PageSimulator})
	item("page:data", "Data", "", Page{Kind: PageData})
	item("page:services", "Services", "", Page{Kind: PageServices})
	y += 12
	head("Computers")
	for _, h := range s.sys.Hosts {
		note := ""
		switch {
		case h.Gateway && h.This:
			note = "Gateway, this computer"
		case h.Gateway:
			note = "Gateway"
		case h.This:
			note = "This computer"
		}
		item(fmt.Sprintf("page:%x", h.ID), h.Name, note, Page{PageHost, h.ID})
	}
	y += 12
	c.Fill(image.Rect(b.Min.X+24, y, b.Max.X-24, y+1), colLine)
	y += 12
	item("page:status", "Status", "", Page{Kind: PageStatus})
	s.set.navM = max(0, y+s.set.nav+12-b.Max.Y)
	if s.set.nav > s.set.navM {
		s.set.nav, s.dirty = s.set.navM, true
	}
	scrollBar(c, image.Rect(b.Max.X-6, b.Min.Y+4, b.Max.X-2, b.Max.Y-4), s.set.nav, s.set.navM)
}

// drawSection draws a section from y and returns where it ends.
func (s *Screen) drawSection(c *gfx.Canvas, x0, x1, y int, sec Section) int {
	c.Text(x0, y, sec.Title, colText, gfx.UIBold)
	y += 24
	if sec.Note != "" {
		y = para(c, x0, y, x1, sec.Note)
	}
	y += 4
	y = s.drawItems(c, x0, x1, y, sec.Items)
	if sec.Checks != nil {
		y = s.drawChecks(c, x0, x1, y, sec.Checks)
	}
	if sec.Grid != nil {
		y = s.drawGrid(c, x0, x1, y, sec.Grid)
	}
	if sec.Table != nil {
		y = drawTable(c, x0, x1, y, sec.Table)
	}
	return y
}

// unfolded is the settings that show: a KindFold that is closed hides its
// note and what follows it.
func (s *Screen) unfolded(items []cockpit.Setting) []cockpit.Setting {
	for i, it := range items {
		if it.Kind == cockpit.KindFold && !s.set.folds[it.ID] {
			it.Note = ""
			return append(items[:i:i], it)
		}
	}
	return items
}

// drawItems draws settings on a card from y and returns where it ends.
func (s *Screen) drawItems(c *gfx.Canvas, x0, x1, y int, items []cockpit.Setting) int {
	items = s.unfolded(items)
	// the card is drawn first, so its height is worked out first
	hgt := 0
	for _, it := range items {
		hgt += s.settingHeight(it, x1-x0)
	}
	if hgt == 0 {
		return y
	}
	c.FillRound(image.Rect(x0, y, x1, y+hgt), 8, colCard)
	for i, it := range items {
		r := image.Rect(x0, y, x1, y+s.settingHeight(it, x1-x0))
		if i > 0 {
			c.Fill(image.Rect(x0+14, y, x1-14, y+1), colLine)
		}
		s.drawSetting(c, r, it)
		y = r.Max.Y
	}
	return y
}

// drawArrow draws the arrow of something that opens, before x, and returns
// where it starts. It is drawn: the fonts have none.
func drawArrow(c *gfx.Canvas, x int, line image.Rectangle, open bool) int {
	cy, dy := line.Min.Y+line.Dy()/2, 2
	if open {
		dy = -2
	}
	for d := range 2 {
		c.Line(x-12, cy-dy+d, x-7, cy+dy+d, colMuted)
		c.Line(x-7, cy+dy+d, x-2, cy-dy+d, colMuted)
	}
	return x - 22
}

// noteWidth is the room for a setting's note, beside its switch or button.
func noteWidth(it cockpit.Setting, w int) int {
	switch it.Kind {
	case cockpit.KindSwitch:
		return w - 28 - 60
	case cockpit.KindAction, cockpit.KindEntry:
		return w - 28 - gfx.TextW(it.Button, gfx.UIText) - 44
	}
	return w - 28
}

func (s *Screen) settingHeight(it cockpit.Setting, w int) int {
	hgt := setRowH
	if it.Kind == cockpit.KindAction || it.Kind == cockpit.KindEntry {
		hgt = 46
	}
	if it.Note != "" {
		hgt = max(hgt, 32+len(wrap(it.Note, gfx.UISmall, noteWidth(it, w)))*noteLineH+6)
	}
	if it.Kind == cockpit.KindEntry && s.set.entry == it.ID {
		hgt += entryH
	}
	if s.showsOptions(it) {
		_, rows := chips(it.Options, w-28)
		hgt += rows*(setChipH+6) + 4
	}
	return hgt
}

// showsOptions reports whether a setting's options are drawn under it.
func (s *Screen) showsOptions(it cockpit.Setting) bool {
	return it.Kind == cockpit.KindChoice || it.Kind == cockpit.KindPick && s.set.picking == it.ID
}

// optionTitle is the title of the option with a value, or the value for one
// that is not in the list.
func optionTitle(opts []cockpit.Option, value string) string {
	for _, o := range opts {
		if o.Value == value {
			return o.Title
		}
	}
	return value
}

// chips places a choice's options in lines of at most w pixels.
func chips(opts []cockpit.Option, w int) (at []image.Rectangle, rows int) {
	x := 0
	for _, o := range opts {
		cw := min(w, gfx.TextW(o.Title, gfx.UISmall)+24)
		if x > 0 && x+cw > w {
			x = 0
			rows++
		}
		y := rows * (setChipH + 6)
		at = append(at, image.Rect(x, y, x+cw, y+setChipH))
		x += cw + 6
	}
	return at, rows + 1
}

// drawSetting draws one setting in r.
func (s *Screen) drawSetting(c *gfx.Canvas, r image.Rectangle, it cockpit.Setting) {
	id, value := "set:"+it.ID, it.Value
	x0, x1 := r.Min.X+14, r.Max.X-14
	line := image.Rect(x0, r.Min.Y, x1, r.Min.Y+setRowH)
	if it.Kind == cockpit.KindSwitch && s.press == id {
		c.FillRound(r, 8, colRaised)
	}
	right := x1
	switch it.Kind {
	case cockpit.KindSwitch:
		on := s.shownAs(it.ID, onOff(it.On)) == "1"
		right = drawToggle(c, x1, line, on, false) - 12
		s.add(c, id, r, func() { s.change(it.ID, onOff(!on)) })
	case cockpit.KindPick:
		open := s.set.picking == it.ID
		right = drawArrow(c, x1, line, open)
		it.Value = optionTitle(it.Options, s.shownAs(it.ID, it.Value))
		s.add(c, id, line, func() {
			s.set.picking = it.ID
			if open {
				s.set.picking = ""
			}
		})
	case cockpit.KindFold:
		open := s.set.folds[it.ID]
		right = drawArrow(c, x1, line, open)
		s.add(c, id, line, func() { s.set.folds[it.ID] = !open })
	case cockpit.KindEntry:
		if s.set.entry == it.ID {
			s.drawEntry(c, image.Rect(x0, r.Max.Y-entryH, x1, r.Max.Y), it)
			break
		}
		right = s.button(c, id, x1, r.Min.Y+3, it.Button, false, func() { s.openEntry(it.ID) }) - 12
	case cockpit.KindAction:
		by := r.Min.Y + (r.Dy()-30)/2
		if it.Confirm != "" && s.set.confirm == it.ID {
			right = s.button(c, id+":yes", x1, by, it.Button, true, func() { s.change(it.ID, "") }) - 8
			right = s.button(c, id+":no", right, by, "Cancel", false, func() { s.set.confirm = "" }) - 12
			// the question takes the note's place
			c.Text(x0, line.Min.Y+9, clip(it.Title, gfx.UIText, right-x0), colText, gfx.UIText)
			c.Text(x0, line.Min.Y+30, clip(it.Confirm, gfx.UISmall, right-x0), colFault, gfx.UISmall)
			return
		}
		right = s.button(c, id, x1, by, it.Button, false, func() {
			if it.Confirm != "" {
				s.set.confirm = it.ID
				return
			}
			s.change(it.ID, "")
		}) - 12
	}
	if it.Note == "" && it.Kind == cockpit.KindAction {
		line.Max.Y = r.Max.Y
	}
	if it.Kind == cockpit.KindSwitch {
		drawNameState(c, x0, right, line, it.Title, colText, it.Value, it.Bad)
	} else if it.Value != "" && it.Kind != cockpit.KindChoice {
		col := colSoft
		if it.Bad {
			col = colFault
		}
		// the title comes first; the value has the rest of the line
		v := clip(it.Value, gfx.UISmall, max(80, right-x0-gfx.TextW(it.Title, gfx.UIText)-16))
		vw := gfx.TextW(v, gfx.UISmall)
		mid(c, right-vw, line, v, col, gfx.UISmall)
		right -= vw + 12
	}
	if it.Kind != cockpit.KindSwitch {
		mid(c, x0, line, clip(it.Title, gfx.UIText, right-x0), colText, gfx.UIText)
	}
	y := r.Min.Y + 31
	for _, l := range wrap(it.Note, gfx.UISmall, noteWidth(it, r.Dx())) {
		c.Text(x0, y, l, colMuted, gfx.UISmall)
		y += noteLineH
	}
	if !s.showsOptions(it) {
		return
	}
	cur := s.shownAs(it.ID, value)
	at, rows := chips(it.Options, r.Dx()-28)
	top := r.Max.Y - rows*(setChipH+6) - 4
	for i, o := range it.Options {
		cr := at[i].Add(image.Pt(x0, top))
		oid := id + "=" + o.Value
		bg, fg := colRow, colSoft
		switch {
		case o.Value == cur:
			bg, fg = colText, colDark
		case s.press == oid:
			bg = colPressed
		}
		c.FillRound(cr, 6, bg)
		if o.Value != cur {
			c.RoundRect(cr, 6, 1, colEdge)
		}
		mid(c, cr.Min.X+12, cr, clip(o.Title, gfx.UISmall, cr.Dx()-20), fg, gfx.UISmall)
		s.add(c, oid, cr, func() {
			s.set.picking = ""
			if o.Value != cur {
				s.change(it.ID, o.Value)
			}
		})
	}
}

// drawNameState draws the name of something with a switch and, after it, how
// it is doing, between x and right. The state is never beside the switch:
// there it reads as what the switch does.
func drawNameState(c *gfx.Canvas, x, right int, line image.Rectangle, name string, col color.RGBA, state string, bad bool) {
	name = clip(name, gfx.UIText, right-x)
	mid(c, x, line, name, col, gfx.UIText)
	drawState(c, x+gfx.TextW(name, gfx.UIText), right, line, state, bad)
}

// drawState draws a state after the text that ends at x: a dot, then the
// words.
func drawState(c *gfx.Canvas, x, right int, line image.Rectangle, state string, bad bool) {
	if state == "" || right-x < 60 {
		return
	}
	col := colSoft
	if bad {
		col = colFault
	}
	c.Disc(x+12, line.Min.Y+line.Dy()/2, 2, col)
	mid(c, x+22, line, clip(state, gfx.UISmall, right-x-22), col, gfx.UISmall)
}

// drawToggle draws a switch that ends at x, centred on line, and returns
// where it starts. A dim one has no effect now, but keeps its place.
func drawToggle(c *gfx.Canvas, x int, line image.Rectangle, on, dim bool) int {
	const sw, sh = 34, 18
	top := line.Min.Y + (line.Dy()-sh)/2
	k := image.Rect(x-sw, top, x, top+sh)
	switch {
	case on && dim:
		c.FillRound(k, sh/2, colRow)
		c.RoundRect(k, sh/2, 1, colEdge)
		c.Disc(k.Max.X-sh/2, k.Min.Y+sh/2, sh/2-4, colMuted)
	case on:
		c.FillRound(k, sh/2, colOK)
		c.Disc(k.Max.X-sh/2, k.Min.Y+sh/2, sh/2-3, colText)
	default:
		c.FillRound(k, sh/2, colRow)
		c.RoundRect(k, sh/2, 1, colEdge)
		c.Disc(k.Min.X+sh/2, k.Min.Y+sh/2, sh/2-4, colMuted)
	}
	return k.Min.X
}

// drawChecks draws a table of tick boxes, its columns at the right.
func (s *Screen) drawChecks(c *gfx.Canvas, x0, x1, y int, t *cockpit.Checks) int {
	const headH = 30
	c.FillRound(image.Rect(x0, y, x1, y+headH+len(t.Rows)*setRowH), 8, colCard)
	left := x1 - 14 - len(t.Cols)*gridColW
	for i, col := range t.Cols {
		head := image.Rect(left+i*gridColW, y, left+(i+1)*gridColW, y+headH)
		col = clip(col, gfx.UISmall, gridColW-8)
		mid(c, head.Min.X+(gridColW-gfx.TextW(col, gfx.UISmall))/2, head, col, colMuted, gfx.UISmall)
	}
	y += headH
	for _, row := range t.Rows {
		line := image.Rect(x0, y, x1, y+setRowH)
		c.Fill(image.Rect(x0+14, y, x1-14, y+1), colLine)
		mid(c, x0+14, line, clip(row.Title, gfx.UIText, left-x0-26), colText, gfx.UIText)
		for i, b := range row.Boxes {
			if b.ID == "" || i >= len(t.Cols) {
				continue
			}
			id := "set:" + b.ID
			cell := image.Rect(left+i*gridColW, y, left+(i+1)*gridColW, y+setRowH)
			on := s.shownAs(b.ID, onOff(b.On)) == "1"
			drawCheck(c, cell.Min.X+(gridColW-checkSize)/2, y+(setRowH-checkSize)/2, on, s.press == id)
			s.add(c, id, cell, func() { s.change(b.ID, onOff(!on)) })
		}
		y += setRowH
	}
	return y
}

// drawCheck draws a tick box with its top left at (x, y).
func drawCheck(c *gfx.Canvas, x, y int, on, pressed bool) {
	r := image.Rect(x, y, x+checkSize, y+checkSize)
	if on {
		c.FillRound(r, 4, colOK)
		// drawn: the fonts have no check mark
		for d := range 2 {
			c.Line(x+4, y+8+d, x+7, y+11+d, colDark)
			c.Line(x+7, y+11+d, x+13, y+5+d, colDark)
		}
		return
	}
	edge := colEdge
	if pressed {
		edge = colText
	}
	c.FillRound(r, 4, colRow)
	c.RoundRect(r, 4, 1, edge)
}

// drawGrid draws a grid. With more columns than fit, the columns wrap under
// the names in bands.
func (s *Screen) drawGrid(c *gfx.Canvas, x0, x1, y int, g *Grid) int {
	per := max(1, (x1-x0-28-gridNameW)/gridColW)
	for from := 0; from < len(g.Cols); from += per {
		cols := g.Cols[from:min(from+per, len(g.Cols))]
		headH := 30
		for _, col := range cols {
			if col.Note != "" {
				headH = 46
			}
		}
		if from > 0 {
			y += gap
		}
		r := image.Rect(x0, y, x1, y+headH+len(g.Rows)*setRowH)
		c.FillRound(r, 8, colCard)
		cx := func(i int) int { return x0 + 14 + gridNameW + i*gridColW }
		for i, col := range cols {
			c.Text(cx(i), y+8, clip(col.Title, gfx.UISmall, gridColW-8), colText, gfx.UISmall)
			c.Text(cx(i), y+25, clip(col.Note, gfx.UISmall, gridColW-8), colMuted, gfx.UISmall)
		}
		y += headH
		for _, row := range g.Rows {
			line := image.Rect(x0, y, x1, y+setRowH)
			c.Fill(image.Rect(x0+14, y, x1-14, y+1), colLine)
			mid(c, x0+14, line, clip(row.Name, gfx.UIText, gridNameW-12), colText, gfx.UIText)
			at := s.shownAs(row.ID, row.At)
			for i, col := range cols {
				id := "grid:" + row.ID + "=" + col.Value
				my := y + setRowH/2
				if col.Value == at {
					c.Disc(cx(i)+7, my, 7, colBus)
					if row.Primary && at == row.At {
						mid(c, cx(i)+22, line, "primary", colMuted, gfx.UISmall)
					}
					continue
				}
				edge := colEdge
				if s.press == id {
					edge = colText
				}
				c.Ring(cx(i)+7, my, 7, 1, edge)
				s.add(c, id, image.Rect(cx(i)-6, y, cx(i)+gridColW-12, y+setRowH), func() { s.change(row.ID, col.Value) })
			}
			y += setRowH
		}
	}
	return y
}

// drawTable draws a table, its columns as wide as their text needs, the
// last one taking what is left.
func drawTable(c *gfx.Canvas, x0, x1, y int, t *Table) int {
	const rowH = 28
	n := len(t.Head)
	wide := make([]int, n)
	for i, h := range t.Head {
		wide[i] = gfx.TextW(h, gfx.UISmall)
	}
	for _, r := range t.Rows {
		for i := range min(n, len(r)) {
			wide[i] = max(wide[i], gfx.TextW(r[i], gfx.UISmall))
		}
	}
	room := x1 - x0 - 28
	c.FillRound(image.Rect(x0, y, x1, y+rowH*(len(t.Rows)+1)), 8, colCard)
	draw := func(cells []string, head bool) {
		x, left := x0+14, room
		for i := range min(n, len(cells)) {
			w := min(wide[i], room*2/5)
			if i == n-1 {
				w = left
			}
			line := image.Rect(x, y, x+w, y+rowH)
			switch {
			case head:
				mid(c, x, line, clip(cells[i], gfx.UISmall, w), colMuted, gfx.UISmall)
			case i == 0:
				mid(c, x, line, clip(cells[i], gfx.UISmall, w), colText, gfx.UISmall)
			default:
				mid(c, x, line, clip(cells[i], gfx.UISmall, w), colSoft, gfx.UISmall)
			}
			x += w + 18
			left -= w + 18
		}
		y += rowH
	}
	draw(t.Head, true)
	for _, r := range t.Rows {
		c.Fill(image.Rect(x0+14, y, x1-14, y+1), colLine)
		draw(r, false)
	}
	return y
}
