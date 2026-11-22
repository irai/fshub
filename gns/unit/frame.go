package unit

import (
	"fmt"
	"image"
	"time"

	"github.com/irai/fshub/gns/geo"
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
	// station window: the VOR tuned on the active VLOC frequency
	panel(c, identBox)
	if w := u.tunedStation(); w != nil {
		y := identBox.Min.Y + 2
		c.Text(3, y+2, "VOR", gfx.Cyan, gfx.Small)
		c.TextR(leftW-3, y, w.Ident, gfx.White, gfx.Large)
		y += lg + 2
		radial := geo.Norm360(geo.Bearing(w.Pos, u.state.Pos) - u.state.MagVar)
		c.TextC(leftW/2, y, fmt.Sprintf("R%03.0f°", radial), gfx.White, gfx.Large)
		y += lg + 2
		c.TextC(leftW/2, y, fmtNM(geo.Distance(w.Pos, u.state.Pos)), gfx.White, gfx.Normal)
	}
	// annunciators: terrain / flight phase / integrity, black box
	c.Fill(annunBox, gfx.Black)
	c.Rect(annunBox, gfx.Cyan)
	row := (annunBox.Dy() - 2) / 3
	y := annunBox.Min.Y + 2
	u.drawTerrainAnnun(c, 4, y)
	c.HLine(1, leftW-2, y+row-1, gfx.Cyan)
	c.TextC(leftW/2, y+row, string(u.sol.Mode), gfx.Green, gfx.Normal)
	c.HLine(1, leftW-2, y+2*row-1, gfx.Cyan)
	if !u.state.Valid {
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
	for _, n := range u.nearest[navdb.VOR] {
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
	c.TextC(28, y, u.Source.String(), gfx.Green, gfx.Normal)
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
	w := gfx.TextW(m.title, gfx.Normal)
	for _, it := range m.items {
		if tw := gfx.TextW(it.label, gfx.Normal); tw > w {
			w = tw
		}
	}
	w += 20
	h := (len(m.items)+1)*(gfx.CharH+3) + 10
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
	for i, it := range m.items {
		y := box.Min.Y + 7 + (i+1)*(gfx.CharH+3)
		if i == m.sel {
			c.TextOn(box.Min.X+10, y, it.label, gfx.Blue, gfx.White, gfx.Normal)
		} else {
			c.Text(box.Min.X+10, y, it.label, gfx.White, gfx.Normal)
		}
	}
}
