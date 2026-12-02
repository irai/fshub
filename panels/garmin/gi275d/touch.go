package gi275d

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// Touching a field on the flight instruments opens the page that sets
// it, and Back on that page goes straight back to the instruments. The
// guide says the unit is worked with the knobs only (PG 1-2); these
// touches are fshub's own, for a screen worked by touch.
//
//	BARO setting         the BARO page: a keypad, the Small knob, STD
//	misc field           the Misc. Field page
//	MSG                  the Messages page
//	CDI or VDI           the NAV page
//	altitude, overlay    the Units page
//	anywhere else        the menu

// pad grows a field's rectangle so a finger finds it.
func pad(r image.Rectangle) image.Rectangle { return r.Inset(-8) }

// fieldPage returns the page a touch at pt opens with the menu closed,
// and whether the touch is on a field ("" and false: the menu).
func fieldPage(st state, pt image.Point) (string, bool) {
	l := layoutFor(st.in)
	unusual := st.unusual()
	switch {
	case pt.In(pad(l.baro)):
		if !st.airOK || st.gsl() {
			return "", true // the setting is disabled (PG 2-19)
		}
		return "baro", true
	case pt.In(pad(l.misc)):
		return "misc", true
	case pt.In(pad(l.msg)):
		return "messages", true
	case st.crsDevs && !unusual && (pt.In(image.Rect(l.ladder.Min.X, l.cdiY-18, l.ladder.Max.X, l.cdiY+18)) ||
		pt.In(image.Rect(l.vdiX-14, l.cy-70, l.vdiX+14, l.cy+70))):
		return "nav", true
	case pt.In(pad(l.overlay)), pt.In(l.alt):
		return "units", true
	}
	return "", false
}

// openField opens a page from a touch on its field: Back on it closes
// the menu. The page's current choice is selected.
func (p *Panel) openField(page string, st state) {
	sel := 0
	if page == "misc" {
		sel = max(0, indexOf(miscChoices, st.misc))
	}
	p.mu.Lock()
	p.menu = menuState{page: page, sel: sel, root: page}
	p.mu.Unlock()
}

func indexOf(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return -1
}

// miscChoices are the misc field's settings (PG 2-15); "" is off.
var miscChoices = []string{"TAS", "GS", "OAT", ""}

// miscItems are the Misc. Field page: a touch or a push picks one and
// goes back.
func miscItems() []item {
	var items []item
	for _, m := range miscChoices {
		label := m
		if m == "" {
			label = "Off"
		}
		items = append(items, item{label: label,
			value: func(st state) string {
				if st.misc == m {
					return "On"
				}
				return ""
			},
			act: func(p *Panel, _ state) {
				p.edit(func(s *settings) { s.misc = m })
				p.back()
			}})
	}
	return items
}

// The BARO page: the setting as typed digits, the keypad, STD, Enter
// and Back. The Small knob still turns the setting, a push enters what
// is typed.
var (
	baroEntry = image.Rect(cx-110, 70, cx+110, 118)
	baroBack  = image.Rect(cx-124, 392, cx-6, 436)
	baroEnter = image.Rect(cx+6, 392, cx+124, 436)
)

// baroKey is a key of the BARO keypad.
type baroKey struct {
	label string
	r     image.Rectangle
}

// baroKeys are 1 to 9, then BKSP, 0 and STD.
var baroKeys = func() []baroKey {
	labels := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "BKSP", "0", "STD"}
	keys := make([]baroKey, len(labels))
	for i, s := range labels {
		x := cx - 132 + (i%3)*90
		y := 128 + (i/3)*64
		keys[i] = baroKey{s, image.Rect(x, y, x+84, y+56)}
	}
	return keys
}()

// baroDigits is how many digits make a setting: 29.92 in or 1013 hPa.
const baroDigits = 4

// entryMB is the typed setting in hPa, and whether it is a whole setting
// within the altimeter's range. In inches the digits are read as
// NN.NN; in hectopascals three or four digits are a setting.
func entryMB(entry string, hPa bool) (float64, bool) {
	n, err := strconv.Atoi(entry)
	if err != nil {
		return 0, false
	}
	var mb float64
	switch {
	case hPa && len(entry) >= 3:
		mb = float64(n)
	case !hPa && len(entry) == baroDigits:
		mb = float64(n) / 100 / 0.0295300
	default:
		return 0, false
	}
	return mb, mb >= 945.5 && mb <= 1084.5
}

// touchBaro is a touch on the BARO page.
func (p *Panel) touchBaro(st state, pt image.Point) {
	switch {
	case pt.In(baroBack):
		p.back()
		return
	case pt.In(baroEnter):
		p.enterBaro(st)
		return
	}
	for _, k := range baroKeys {
		if !pt.In(k.r) {
			continue
		}
		switch k.label {
		case "BKSP":
			p.mu.Lock()
			if e := p.menu.entry; e != "" {
				p.menu.entry = e[:len(e)-1]
			}
			p.mu.Unlock()
		case "STD":
			p.stdBaro(st)
			p.back()
		default:
			p.mu.Lock()
			if len(p.menu.entry) < baroDigits {
				p.menu.entry += k.label
			}
			p.mu.Unlock()
		}
		return
	}
}

// enterBaro sets the typed setting and goes back. Nothing typed goes
// back as it is; a setting out of range is not taken.
func (p *Panel) enterBaro(st state) {
	if st.menu.entry == "" {
		p.back()
		return
	}
	mb, ok := entryMB(st.menu.entry, st.hPa)
	if !ok {
		return
	}
	p.edit(func(s *settings) { s.std = false })
	p.setPending("BARO", mb)
	p.simSet("BARO_SETTING_MB", 0, mb)
	p.back()
}

// stdBaro sets STD BARO, remembering the setting to go back to (PG 2-13).
func (p *Panel) stdBaro(st state) {
	if st.std && isStd(st.baroMB) {
		return
	}
	p.mu.Lock()
	p.set.prevBaro, p.set.std = st.baroMB, true
	p.mu.Unlock()
	p.setPending("BARO", 1013.25)
	p.simSet("BARO_SETTING_MB", 0, 1013.25)
}

// entryText shows the typed digits in the setting's shape, the missing
// ones as underscores: "29.9_" or "101_".
func entryText(entry string, hPa bool) string {
	if hPa {
		return entry + strings.Repeat("_", max(0, baroDigits-len(entry)))
	}
	d := entry + strings.Repeat("_", baroDigits-len(entry))
	return d[:2] + "." + d[2:]
}

// drawBaroPage draws the BARO page over the display.
func drawBaroPage(c *gfx.Canvas, st state) {
	c.Shade(c.Bounds(), color.RGBA{0, 0, 0, 0xe0})
	c.TextC(cx, 34, "BARO", white, efis.Mid)
	key := func(r image.Rectangle, s string, col color.Color) {
		c.FillRoundGrad(r, 6, color.RGBA{0x34, 0x44, 0x56, 0xff}, color.RGBA{0x0d, 0x11, 0x15, 0xff})
		c.RoundRect(r, 6, 1, color.RGBA{0x62, 0x6f, 0x7b, 0xff})
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+(r.Dy()-gfx.LineH(efis.Body))/2, s, col, efis.Body)
	}
	c.ShadeRound(baroEntry, 6, efis.Black)
	c.RoundRect(baroEntry, 6, 2, cyan)
	unit := " IN"
	if st.hPa {
		unit = " HPA"
	}
	var s string
	col := color.Color(cyan)
	switch {
	case st.menu.entry != "":
		s, col = entryText(st.menu.entry, st.hPa)+unit, white
		if _, ok := entryMB(st.menu.entry, st.hPa); !ok && len(st.menu.entry) == baroDigits {
			col = yellow // a whole setting out of range
		}
	case st.std && isStd(st.baroMB):
		s = "STD BARO"
	case st.hPa:
		s = strconv.Itoa(int(math.Round(st.baroMB))) + unit
	default:
		s = fmt.Sprintf("%.2f", st.baroMB*0.0295300) + unit
	}
	c.TextC(cx, baroEntry.Min.Y+(baroEntry.Dy()-gfx.LineH(efis.Mid))/2, s, col, efis.Mid)
	for _, k := range baroKeys {
		key(k.r, k.label, white)
	}
	key(baroBack, "Back", white)
	key(baroEnter, "Enter", cyan)
}
