package gdu1210

import (
	"image"
	"image/color"
	"strconv"

	"github.com/irai/fshub/gns/gfx"
)

// The PFD menu opens over the HSI from the Menu key (PG section 3, PFD
// Setup). Each item is a key showing its setting; touching it changes it.

// menuItem is one key of the PFD menu.
type menuItem struct {
	label string
	value func(s settings) string
	act   func(s *settings)
}

// bearingSources are the bearing pointer sources a key steps through
// (PG 3-73).
var bearingSources = []string{"", "NAV1", "GPS"}

func nextBearing(cur string) string {
	for i, s := range bearingSources {
		if s == cur {
			return bearingSources[(i+1)%len(bearingSources)]
		}
	}
	return ""
}

func onOff(b bool) string {
	if b {
		return "On"
	}
	return "Off"
}

func orOff(s string) string {
	if s == "" {
		return "Off"
	}
	return s
}

var menuItems = []menuItem{
	{"HSI Map", func(s settings) string { return onOff(s.hsiMap) }, func(s *settings) { s.hsiMap = !s.hsiMap }},
	{"Bearing 1", func(s settings) string { return orOff(s.bearing1) }, func(s *settings) { s.bearing1 = nextBearing(s.bearing1) }},
	{"Bearing 2", func(s settings) string { return orOff(s.bearing2) }, func(s *settings) { s.bearing2 = nextBearing(s.bearing2) }},
	{"V-Speeds", func(s settings) string { return onOff(s.vspeeds) }, func(s *settings) { s.vspeeds = !s.vspeeds }},
	{"SVT", func(s settings) string { return onOff(s.svt) }, func(s *settings) { s.svt = !s.svt }},
	{"Minimums", func(s settings) string {
		if !s.minsOn {
			return "Off"
		}
		return "BARO " + strconv.Itoa(int(s.minsFt))
	}, func(s *settings) { s.minsOn = !s.minsOn }},
	{"Map", func(s settings) string {
		if s.northUp {
			return "North Up"
		}
		return "Heading Up"
	}, func(s *settings) { s.northUp = !s.northUp }},
	{"Layout", func(s settings) string {
		if s.full {
			return "PFD/EIS"
		}
		return "MFD/PFD/EIS"
	}, func(s *settings) { s.full = !s.full }},
	{"Close", func(settings) string { return "" }, func(s *settings) { s.menu = false }},
}

// menuRect is where the PFD menu is drawn, over the HSI.
var menuRect = image.Rect(56, 440, 440, 768)

// menuKeyRect returns item i's key.
func menuKeyRect(i int) image.Rectangle {
	const cols, kw, kh, gap = 2, 184, 56, 8
	x := menuRect.Min.X + 6 + (i%cols)*(kw+gap)
	y := menuRect.Min.Y + 6 + (i/cols)*(kh+gap)
	return image.Rect(x, y, x+kw, y+kh)
}

// drawMenu draws the open PFD menu.
func drawMenu(c *gfx.Canvas, st state) {
	c.FillRound(menuRect, 8, color.RGBA{0x18, 0x1a, 0x1e, 0xf8})
	c.RoundRect(menuRect, 8, 2, fieldRim)
	for i, it := range menuItems {
		r := menuKeyRect(i)
		c.FillRoundGrad(r, 5, color.RGBA{0x3a, 0x3e, 0x46, 0xff}, color.RGBA{0x16, 0x18, 0x1c, 0xff})
		c.RoundRect(r, 5, 1, fieldRim)
		cx := r.Min.X + r.Dx()/2
		v := it.value(st.settings)
		if v == "" {
			c.TextC(cx, r.Min.Y+(r.Dy()-gfx.LineH(mid))/2, it.label, white, mid)
			continue
		}
		c.TextC(cx, r.Min.Y+5, it.label, white, body)
		c.TextC(cx, r.Max.Y-gfx.LineH(body)-6, v, cyan, body)
	}
}

// touchMenu handles a touch while the menu is open. It reports whether
// the touch was on the menu.
func (p *Panel) touchMenu(pt image.Point) bool {
	if !pt.In(menuRect) {
		if pt.In(menuKey) { // the Menu key closes it again
			p.toggle(func(s *settings) { s.menu = false })
			return true
		}
		return false
	}
	for i, it := range menuItems {
		if pt.In(menuKeyRect(i)) {
			p.toggle(it.act)
		}
	}
	return true
}
