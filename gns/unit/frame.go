package unit

import (
	"image"
	"time"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// Screen layout measured on the trainer's 320x234 display
// (gns/checks/2026-11-22-look-and-feel.md): a 64 px left column with blue
// COM / VLOC / station boxes and a black annunciator box, a 256 px GPS
// window, and a 13 px bottom bar under a cyan line at y=221.
const (
	leftW = 64
	barY  = 221
)

var (
	gpsRect  = image.Rect(leftW, 0, ScreenW, barY)
	comBox   = image.Rect(0, 0, leftW, 52)
	vlocBox  = image.Rect(0, 53, leftW, 108)
	identBox = image.Rect(0, 109, leftW, 170)
	annunBox = image.Rect(0, 171, leftW, barY)
)

// Draw renders the current screen at its native 320x234.
func (u *Unit) Draw() *image.RGBA { return u.DrawScaled(1) }

// DrawScaled renders the screen at scale s (1..gfx.MaxScale): the image is
// 320s x 234s, with text and lines drawn at that resolution so it stays
// sharp when shown larger than native.
func (u *Unit) DrawScaled(s int) *image.RGBA {
	u.mu.Lock()
	defer u.mu.Unlock()
	c := gfx.NewScaled(ScreenW, ScreenH, s)
	if u.startup != startupDone {
		u.drawStartup(c)
		return c.Img
	}
	u.drawLeft(c)
	sub := c.Sub(gpsRect)
	p := u.current()
	if !isMapPage(p) {
		framePage(sub, gpsRect)
	}
	p.draw(u, sub, gpsRect)
	if u.menu != nil {
		u.drawMenu(sub, gpsRect)
	}
	u.drawBar(c)
	return c.Img
}

// isMapPage reports pages drawn on black (moving maps); every other page
// sits on the trainer's blue background with a black, cyan-outlined box.
func isMapPage(p page) bool {
	switch p.(type) {
	case *defaultNavPage, *mapPage, *terrainPage:
		return true
	}
	return false
}

// framePage paints a data page: blue with a title band on top and a black,
// cyan-outlined content box below it.
func framePage(c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, gfx.Blue)
	box := image.Rect(r.Min.X+2, r.Min.Y+gfx.CharH+3, r.Max.X-2, r.Max.Y-2)
	c.Fill(box, gfx.Black)
	c.Rect(box, gfx.Cyan)
}

// panel draws one of the left column's blue boxes.
func panel(c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, gfx.Blue)
	c.Rect(r, gfx.Cyan)
}

func (u *Unit) drawLeft(c *gfx.Canvas) {
	lg := gfx.LineH(gfx.Large)
	// COM: label, active (white), standby (cyan; a cyan block under the tuning cursor)
	panel(c, comBox)
	c.Text(3, 1, "COM", gfx.Cyan, gfx.Small)
	c.Text(3, 11, FmtCom(u.Radio.ComActive), gfx.White, gfx.Large)
	freq(c, 3, 12+lg, FmtCom(u.Radio.ComStandby), u.Radio.ComSel)
	// VLOC
	panel(c, vlocBox)
	c.Text(3, vlocBox.Min.Y+1, "VLOC", gfx.Cyan, gfx.Small)
	c.Text(3, vlocBox.Min.Y+11, FmtNav(u.Radio.NavActive), gfx.White, gfx.Large)
	freq(c, 3, vlocBox.Min.Y+12+lg, FmtNav(u.Radio.NavStandby), !u.Radio.ComSel)
	// station window: the station tuned on the active VLOC frequency
	panel(c, identBox)
	u.drawStation(c)
	// annunciators: terrain / flight phase / integrity, black box
	c.Fill(annunBox, gfx.Black)
	c.Rect(annunBox, gfx.Cyan)
	row := (annunBox.Dy() - 2) / 3
	y := annunBox.Min.Y + 2
	u.drawTerrainAnnun(c, 4, y)
	c.HLine(1, leftW-2, y+row-1, gfx.Cyan)
	c.TextC(leftW/2, y+row, string(u.sol.Mode), gfx.Green, gfx.Normal)
	c.HLine(1, leftW-2, y+2*row-1, gfx.Cyan)
	// INTEG: no position, or its integrity is not assured for the phase of
	// flight (gns/nav integrity.go)
	if !u.state.Valid || u.sol.LOI {
		c.TextOn(leftW/2-gfx.TextW("INTEG", gfx.Normal)/2, y+2*row, "INTEG", gfx.Black, gfx.Yellow, gfx.Normal)
	}
}

// freq draws a standby frequency; under the tuning cursor it is white on a
// cyan block, as on the trainer.
func freq(c *gfx.Canvas, x, y int, s string, selected bool) {
	if selected {
		c.Fill(image.Rect(x-2, y-1, leftW-2, y+gfx.LineH(gfx.Large)), gfx.Cyan)
		c.Text(x, y, s, gfx.White, gfx.Large)
		return
	}
	c.Text(x, y, s, gfx.Cyan, gfx.Large)
}

// tunedStation finds a VOR with the active VLOC frequency within 200 NM.
func (u *Unit) tunedStation() *navdb.Waypoint {
	for _, n := range u.nearest.List(navdb.VOR) {
		if int(n.W.FreqKHz+0.5) == u.Radio.NavActive {
			return n.W
		}
	}
	return nil
}

// drawBar draws the bottom row: nav source, OBS/SUSP and MSG on black under
// the left side; page group and page boxes (or the alert) on blue at right.
func (u *Unit) drawBar(c *gfx.Canvas) {
	c.Fill(image.Rect(0, barY, ScreenW, ScreenH), gfx.Black)
	c.HLine(0, ScreenW-1, barY, gfx.Cyan)
	y := barY + 1
	src := u.Source.String()
	if u.Source == SourceGPS && u.Nav.ParallelTrack() != 0 {
		src = "GPS-PTK" // guide: annunciated in the lower left corner
	}
	c.TextC(28, y, src, gfx.Green, gfx.Normal)
	if u.sol.OBSAnnun != "" {
		c.TextC(80, y, u.sol.OBSAnnun, gfx.White, gfx.Normal)
	}
	if len(u.msgs) > 0 {
		if len(u.msgs) > u.msgSeen && time.Now().UnixMilli()/500%2 == 0 {
			c.TextOn(114, y, "MSG", gfx.Black, gfx.Yellow, gfx.Normal)
		} else {
			c.Text(114, y, "MSG", gfx.Yellow, gfx.Normal)
		}
	}
	right := image.Rect(166, barY+1, ScreenW, ScreenH)
	c.Fill(right, gfx.Blue)
	c.VLine(166, barY, ScreenH-1, gfx.Cyan)

	if u.sol.Alert != "" {
		c.Fill(right, gfx.White)
		c.TextC((right.Min.X+right.Max.X)/2, y, u.sol.Alert, gfx.Black, gfx.Normal)
		return
	}
	name, n, cur := u.grp.String(), len(u.groups[u.grp]), u.pageIdx[u.grp]
	if u.overlay != nil {
		d, ok := u.overlay.(interface{ pageDots() (int, int) })
		if !ok {
			c.Text(172, y, u.overlay.title(), gfx.White, gfx.Normal)
			return
		}
		name = u.overlay.title()
		n, cur = d.pageDots()
	}
	c.Text(172, y, name, gfx.White, gfx.Normal)
	bx := 172 + gfx.TextW(name, gfx.Normal) + 13
	for i := 0; i < n; i++ {
		r := image.Rect(bx+i*7, y+2, bx+i*7+5, y+10)
		if i == cur {
			c.Fill(r, gfx.White)
		} else {
			c.Rect(r, gfx.Cyan)
		}
	}
}

// drawMenu draws a page menu: blue window, cyan border, cyan title, white
// items, the selected item white-filled with blue text (trainer).
func (u *Unit) drawMenu(c *gfx.Canvas, r image.Rectangle) {
	m := u.menu
	if m.confirm {
		drawConfirm(c, r, m)
		return
	}
	w := gfx.TextW(m.title, gfx.Normal)
	for _, it := range m.items {
		if tw := gfx.TextW(it.label, gfx.Normal); tw > w {
			w = tw
		}
	}
	w += 20
	lh := gfx.CharH + 3
	// long menus scroll (trainer: the FPL PAGE MENU shows 11 of its 15
	// options with a scroll bar)
	vis := len(m.items)
	if max := (r.Dy()-14)/lh - 1; vis > max {
		vis = max
	}
	if m.sel < m.top {
		m.top = m.sel
	}
	if m.sel >= m.top+vis {
		m.top = m.sel - vis + 1
	}
	scroll := vis < len(m.items)
	if scroll {
		w += 8
	}
	h := (vis+1)*lh + 10
	if w > r.Dx()-4 {
		w = r.Dx() - 4
	}
	min := image.Pt(r.Min.X+(r.Dx()-w)/2, r.Min.Y+(r.Dy()-h)/2)
	box := image.Rectangle{Min: min, Max: min.Add(image.Pt(w, h))}
	c.Fill(box, gfx.Blue)
	c.Rect(box, gfx.Cyan)
	c.Rect(box.Inset(2), gfx.Cyan)
	c.TextC(box.Min.X+w/2, box.Min.Y+5, m.title, gfx.Cyan, gfx.Normal)
	c.HLine(box.Min.X+4, box.Max.X-5, box.Min.Y+5+gfx.CharH+1, gfx.Cyan)
	if scroll {
		top, bot := box.Min.Y+lh+8, box.Max.Y-6
		x := box.Max.X - 8
		c.VLine(x, top, bot, gfx.Cyan)
		span := bot - top
		y0 := top + span*m.top/len(m.items)
		y1 := top + span*(m.top+vis)/len(m.items)
		c.Fill(image.Rect(x-1, y0, x+2, y1), gfx.Cyan)
	}
	for i := m.top; i < m.top+vis; i++ {
		it := m.items[i]
		y := box.Min.Y + 7 + (i-m.top+1)*lh
		switch {
		case it.disabled:
			c.Text(box.Min.X+10, y, it.label, gfx.DimCyan, gfx.Normal)
		case i == m.sel:
			c.TextOn(box.Min.X+10, y, it.label, gfx.Blue, gfx.White, gfx.Normal)
		default:
			c.Text(box.Min.X+10, y, it.label, gfx.White, gfx.Normal)
		}
	}
}

// drawConfirm draws a trainer confirmation window: cyan title, a black
// cyan-outlined body (text, or "from -> to" for ACTIVATE LEG), then the
// choices on one line ("Yes? or No?") or "Activate?" at the right.
func drawConfirm(c *gfx.Canvas, r image.Rectangle, m *menu) {
	lh := gfx.CharH + 3
	w := gfx.TextW(m.title, gfx.Normal)
	for _, s := range m.body {
		if tw := gfx.TextW(s, gfx.Normal); tw > w {
			w = tw
		}
	}
	if m.leg[1] != "" {
		w = max(w, gfx.TextW(m.leg[0]+"     "+m.leg[1], gfx.Large))
	}
	w += 24
	if w > r.Dx()-8 {
		w = r.Dx() - 8
	}
	bodyH := len(m.body) * lh
	if m.leg[1] != "" {
		bodyH += gfx.LineH(gfx.Large) + 2
	}
	h := lh + bodyH + 8 + lh + 6
	min := image.Pt(r.Min.X+(r.Dx()-w)/2, r.Min.Y+(r.Dy()-h)/2)
	box := image.Rectangle{Min: min, Max: min.Add(image.Pt(w, h))}
	c.Fill(box, gfx.Blue)
	c.Rect(box, gfx.Cyan)
	cx := box.Min.X + w/2
	y := box.Min.Y + 2
	c.TextC(cx, y, m.title, gfx.White, gfx.Normal)
	y += lh
	inner := image.Rect(box.Min.X+4, y, box.Max.X-4, y+bodyH+4)
	c.Fill(inner, gfx.Black)
	c.Rect(inner, gfx.Cyan)
	y += 2
	for _, s := range m.body {
		c.TextC(cx, y, s, gfx.Green, gfx.Normal)
		y += lh
	}
	if m.leg[1] != "" {
		lg := gfx.LineH(gfx.Large)
		c.Text(inner.Min.X+4, y, m.leg[0], gfx.Green, gfx.Large)
		c.TextR(inner.Max.X-4, y, m.leg[1], gfx.Green, gfx.Large)
		ay := y + lg/2
		c.HLine(cx-12, cx+10, ay, gfx.Magenta)
		c.Line(cx+6, ay-4, cx+10, ay, gfx.Magenta)
		c.Line(cx+6, ay+4, cx+10, ay, gfx.Magenta)
		y += lg + 2
	}
	y = inner.Max.Y + 3
	item := func(x, i int) int {
		s := m.items[i].label
		if i == m.sel {
			c.TextOn(x, y, s, gfx.Blue, gfx.White, gfx.Normal)
		} else {
			c.Text(x, y, s, gfx.White, gfx.Normal)
		}
		return x + gfx.TextW(s, gfx.Normal)
	}
	if len(m.items) == 1 {
		item(box.Max.X-6-gfx.TextW(m.items[0].label, gfx.Normal), 0)
		return
	}
	or := "  or  "
	total := gfx.TextW(m.items[0].label+or+m.items[1].label, gfx.Normal)
	x := item(cx-total/2, 0)
	c.Text(x, y, or, gfx.White, gfx.Normal)
	item(x+gfx.TextW(or, gfx.Normal), 1)
}
