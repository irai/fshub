package g5

import (
	"image"
	"image/color"
	"strconv"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// Shared colours (panels/garmin/efis).
var (
	white, black, grey = efis.White, efis.Black, efis.Grey
	cyan, magenta      = efis.Cyan, efis.Magenta
	green, yellow, red = efis.Green, efis.Yellow, efis.Red
	tapeBg             = color.RGBA{0x00, 0x00, 0x00, 0x8c} // the tapes: translucent black over the attitude
	panelBg            = color.RGBA{0x10, 0x12, 0x16, 0xf0} // the menu and the backlight page
	selBg              = color.RGBA{0x10, 0x4a, 0x5a, 0xff} // the row under the cursor
	amber              = color.RGBA{0xff, 0xb0, 0x00, 0xff} // GPSS with no steering (PG 4.1.1)
)

// deg3 is a heading as three digits, 360 for north, without the degree
// sign: the tapes and readouts have no room for it.
func deg3(v float64) string {
	s := efis.Deg3(v)
	return s[:len(s)-len("°")]
}

// Type sizes for the 240 x 320 screen.
const (
	tiny = gfx.BoldTiny
	sm   = gfx.BoldSmall
	md   = gfx.BoldMedium
	lg   = gfx.BoldLarge
)

// render draws a whole screen from a snapshot: the page, the battery and
// message indicators, and the menu or the backlight page over it. Tests
// call it directly.
func render(c *gfx.Canvas, st state) {
	if !st.power.on {
		c.Fill(c.Bounds(), black)
		return
	}
	if st.page == pageHSI {
		drawHSIPage(c, st)
	} else {
		drawPFDPage(c, st)
	}
	drawMsgIndicator(c, st)
	syncAt := image.Pt(2, 28)
	if st.showBattery() {
		drawBattery(c, st, image.Pt(2, 28))
		syncAt.Y += 18
	}
	if st.syncing && st.page == pagePFD {
		// above and left of the attitude indicator (PG 3.3.5.2.1)
		b := image.Rectangle{Min: syncAt, Max: syncAt.Add(image.Pt(46, 16))}
		c.FillRound(b, 2, black)
		c.TextC(b.Min.X+b.Dx()/2, textMid(b, tiny), "HDG SYNC", cyan, tiny)
	}
	switch {
	case st.power.backlightOpen:
		drawBacklightPage(c, st)
	case st.menu.open:
		drawMenu(c, st)
	}
	if !st.blAuto && st.backlight < 100 {
		// a dimmer backlight: the browser and the Pi have none to turn down
		c.Shade(c.Bounds(), color.RGBA{0, 0, 0, uint8((100 - st.backlight) * 2)})
	}
}

// textMid is the y that centres a line of size in r.
func textMid(r image.Rectangle, size int) int { return r.Min.Y + (r.Dy()-gfx.LineH(size))/2 }

// field draws a data field: a label in small white type and the value
// beside it, left aligned in r.
func field(c *gfx.Canvas, r image.Rectangle, label, value, unit string, col color.Color) {
	c.ShadeRound(r, 3, tapeBg)
	x := r.Min.X + 3
	if label != "" {
		c.Text(x, textMid(r, tiny)+1, label, white, tiny)
		x += gfx.TextW(label, tiny) + 3
	}
	c.Text(x, textMid(r, md), value, col, md)
	if unit != "" {
		x += gfx.TextW(value, md) + 1
		c.Text(x, textMid(r, tiny)+2, unit, col, tiny)
	}
}

// drawMsgIndicator draws the message [!] indicator in the lower left
// corner (PG 1.6): it flashes while there is a message the pilot has not
// viewed.
func drawMsgIndicator(c *gfx.Canvas, st state) {
	if len(st.msgs) == 0 {
		return
	}
	r := image.Rect(2, 300, 22, 317)
	fg, bg := color.Color(white), color.Color(black)
	if st.msgNew && efis.FlashOn(st.now) {
		fg, bg = black, white
	}
	c.FillRound(r, 3, bg)
	c.RoundRect(r, 3, 1, white)
	c.TextC(r.Min.X+r.Dx()/2, textMid(r, md), "!", fg, md)
}

// battColour is the battery icon's colour by its charge (PG 2.1.7: 41 to
// 100 %, 21 to 40 % and 0 to 20 %).
func battColour(pct float64) color.Color {
	switch {
	case pct > 40:
		return green
	case pct > 20:
		return yellow
	}
	return red
}

// drawBattery draws the Battery Status Indicator at the top left (PG
// 2.1.7): a battery icon filled to its charge, a lightning bolt over it
// while charging, and the charge in percent, or after about a minute on
// battery power the time left until it is empty.
func drawBattery(c *gfx.Canvas, st state, at image.Point) {
	ps := st.power
	if st.in.battery == battNone {
		return
	}
	bg := image.Rect(at.X, at.Y, at.X+46, at.Y+16)
	c.ShadeRound(bg, 3, tapeBg)
	body := image.Rect(at.X+2, at.Y+3, at.X+18, at.Y+13)
	col := battColour(ps.battPct)
	c.Rect(body, white)
	c.Fill(image.Rect(body.Max.X, body.Min.Y+3, body.Max.X+2, body.Max.Y-3), white)
	w := int(float64(body.Dx()-4) * ps.battPct / 100)
	c.Fill(image.Rect(body.Min.X+2, body.Min.Y+2, body.Min.X+2+w, body.Max.Y-2), col)
	if ps.charging {
		x, y := float64(body.Min.X+8), float64(body.Min.Y)
		c.FillPoly([][2]float64{{x + 2, y - 1}, {x - 4, y + 6}, {x, y + 6}, {x - 2, y + 11}, {x + 4, y + 4}, {x, y + 4}}, yellow)
		efis.Outline(c, [][2]float64{{x + 2, y - 1}, {x - 4, y + 6}, {x, y + 6}, {x - 2, y + 11}, {x + 4, y + 4}, {x, y + 4}}, 1, black)
	}
	s := strconv.Itoa(int(ps.battPct+0.5)) + "%"
	if ps.onBatt && st.now.Sub(ps.onBattSince).Minutes() >= 1 {
		mins := int(ps.battPct / 100 * battHours * 60)
		m := strconv.Itoa(mins % 60)
		if len(m) < 2 {
			m = "0" + m
		}
		s = strconv.Itoa(mins/60) + ":" + m
	}
	c.Text(body.Max.X+4, textMid(bg, tiny), s, col, tiny)
}

// Menu geometry: a panel over the middle of the screen, a title and rows
// the knob moves the cursor down (PG 1.5.2).
const (
	menuX0    = 22
	menuX1    = W - 22
	menuRowH  = 22
	menuRows  = 10 // the most rows shown at once
	menuTitle = 22
)

// drawMenu draws the open menu list: its title, its rows with their
// values, the row under the cursor highlighted, and the value being set
// in a cyan box.
func drawMenu(c *gfx.Canvas, st state) {
	its := menuItems(st)
	n := min(len(its), menuRows)
	h := menuTitle + n*menuRowH + 6
	top := max(4, (H-h)/2)
	panel := image.Rect(menuX0, top, menuX1, top+h)
	c.FillRound(panel, 5, panelBg)
	c.RoundRect(panel, 5, 1, grey)
	c.TextC(W/2, top+3, listTitles[st.menu.list], white, md)
	c.HLine(menuX0+6, menuX1-6, top+menuTitle-2, grey)
	first := max(0, min(st.menu.sel-menuRows+1, len(its)-menuRows))
	for i := first; i < first+n; i++ {
		it := its[i]
		r := image.Rect(menuX0+4, top+menuTitle+(i-first)*menuRowH+1, menuX1-4, top+menuTitle+(i-first+1)*menuRowH-1)
		if it.line != "" {
			c.TextC(W/2, textMid(r, sm), it.line, white, sm)
			continue
		}
		sel := i == st.menu.sel
		if sel {
			c.FillRound(r, 3, selBg)
			c.RoundRect(r, 3, 1, cyan)
		}
		c.Text(r.Min.X+6, textMid(r, md), it.label(st), white, md)
		if it.value == nil {
			if it.open != "" {
				efis.Tri(c, float64(r.Max.X-10), float64(r.Min.Y+6), float64(r.Max.X-10), float64(r.Max.Y-6), float64(r.Max.X-5), float64(r.Min.Y+r.Dy()/2), white)
			}
			continue
		}
		v := it.value(st)
		if sel && st.menu.editing {
			w := gfx.TextW(v, md) + 8
			box := image.Rect(r.Max.X-4-w, r.Min.Y+2, r.Max.X-4, r.Max.Y-2)
			c.FillRound(box, 2, cyan)
			c.TextR(box.Max.X-4, textMid(box, md), v, black, md)
			continue
		}
		c.TextR(r.Max.X-6, textMid(r, md), v, cyan, md)
	}
	if len(its) > menuRows {
		// a scroll bar while the list is longer than the panel
		bar := image.Rect(menuX1-3, top+menuTitle, menuX1-1, top+h-4)
		c.Fill(bar, grey)
		th := bar.Dy() * menuRows / len(its)
		y := bar.Min.Y + (bar.Dy()-th)*first/max(1, len(its)-menuRows)
		c.Fill(image.Rect(bar.Min.X, y, bar.Max.X, y+th), white)
	}
}

// drawBacklightPage draws the page the power button opens (PG 1.4.2): the
// backlight level, or Auto, with a bar.
func drawBacklightPage(c *gfx.Canvas, st state) {
	r := image.Rect(30, 118, W-30, 200)
	c.FillRound(r, 5, panelBg)
	c.RoundRect(r, 5, 1, grey)
	c.TextC(W/2, r.Min.Y+4, "Backlight", white, md)
	v := "Auto"
	if !st.blAuto {
		v = strconv.Itoa(st.backlight) + "%"
	}
	c.TextC(W/2, r.Min.Y+24, v, cyan, lg)
	bar := image.Rect(r.Min.X+14, r.Min.Y+52, r.Max.X-14, r.Min.Y+62)
	c.Rect(bar, white)
	lvl := 100
	if !st.blAuto {
		lvl = st.backlight
	}
	c.Fill(image.Rect(bar.Min.X+2, bar.Min.Y+2, bar.Min.X+2+(bar.Dx()-4)*lvl/100, bar.Max.Y-2), cyan)
	c.TextC(W/2, r.Min.Y+66, "PWR: Auto   Push: Close", grey, tiny)
}
