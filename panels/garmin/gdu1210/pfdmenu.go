package gdu1210

import (
	"fmt"
	"image"
	"math"
	"strconv"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The PFD menu (Menu key) and its inner menus, as the TXi trainer shows
// them (PG 3-2 to 3-7: the GDU 1060/1210 PFD menu):
//
//	PFD Menu      Airspeeds, Minimums, HSI Setup, TAWS-B SVT, PFD Setup
//	Airspeeds     Glide, Vr, Vx, Vy: an on/off key and a speed key each;
//	              Restore All Defaults
//	Minimums      the MINS keypad with its source key (OFF, BARO, TEMP COMP)
//	HSI Setup     HSI Map, Bearing Pointers (standard HSI only), Overlays
//	              and Wx Datalink (HSI map only)
//	TAWS-B / SVT  Synthetic Terrain with its Settings, TAWS Inhibit
//	PFD Setup     page 1: Clock/Timer, TEMP/DALT, Menu Timeout, BARO SYNC,
//	              Wind Field, CDI/VDI Preview; page 2: AGL Field, GPS Roll
//	              Indicator, Altitude Setup, G-Meter
//
// Back goes up one menu, Close (the first menu's Back) shuts them, and the
// menus close by themselves after the Menu Timeout without input.

// Minimums sources (PG 3-41).
const (
	minsOff = iota
	minsBaro
	minsTempComp
)

// Time formats (PG 3-94: 12 hour, 24 hour, UTC), temperature references
// (PG 3-79).
const (
	time12 = iota
	time24
	timeUTC
)

const (
	tempSAT = iota
	tempTAT
	tempISA
)

var (
	timeFmtNames  = []string{"Local 12 hour", "Local 24 hour", "UTC"}
	tempRefNames  = []string{"SAT", "TAT", "ISA"}
	tempUnitNames = []string{"Celsius (°C)", "Fahrenheit (°F)"}
	gStyleNames   = []string{"Gauge", "Digital"}
	wxSrcNames    = []string{"SiriusXM", "FIS-B", "Connect"}
	minsSrcNames  = []string{"OFF", "BARO", "TEMP COMP"}
	// the bearing pointer sources fshub has: each navigator's GPS and the
	// simulator's NAV 1 receiver
	brgSources = []string{"GPS1", "GPS2", "NAV1"}
)

// vsNames are the reference speeds of the Airspeeds menu, in its order.
var vsNames = []string{"Glide", "VR", "VX", "VY"}

// vsSpeed returns reference speed i: the pilot's, else the profile's.
func vsSpeed(st state, i int) float64 {
	if st.vsKt[i] > 0 {
		return st.vsKt[i]
	}
	pr := st.profile
	return [4]float64{pr.Glide, pr.VR, pr.VX, pr.VY}[i]
}

// pfdMenuPanel is where every PFD menu is drawn: the lower left of the
// PFD, over the HSI (trainer).
var pfdMenuPanel = tr(2, 357, 292, 557)

// pickBox is a PFD pick list box for n choices, its foot at the menu's
// foot (trainer: the minimums Select Source list).
func pickBox(n int) image.Rectangle { return tr(92, 553-31-n*55, 272, 553) }

// setupBox is the pick list box of the PFD Setup menus (trainer: Select
// Time Format and Select Air TEMP REF, over the left keys).
var setupBox = tr(80, 362, 212, 551)

// minsSrcKey is the minimums source key on the MINS keypad (trainer).
var minsSrcKey = tr(19, 451, 97, 495)

// keypad opens a keypad from a menu key.
func keypad(f string) func(p *Panel, st state) {
	return func(p *Panel, st state) { p.openKeypad(f, st) }
}

func submenu(id string) func(p *Panel, st state) {
	return func(p *Panel, st state) { p.openMenu(false, id) }
}

func pickList(id string) func(p *Panel, st state) {
	return func(p *Panel, st state) { p.openList(false, id, st) }
}

func hsiMapOn(st state) bool  { return st.hsiMap }
func hsiMapOff(st state) bool { return !st.hsiMap }

// pfdMenus are the PFD's menus by name; "pfd" is the first.
var pfdMenus map[string]*menuDef

// pfdLists are the PFD's pick lists.
var pfdLists map[string]*listDef

func init() {
	pfdMenus = map[string]*menuDef{
		"pfd": {title: "PFD Menu", panel: pfdMenuPanel, pages: [][]mkey{{
			{label: "Airspeeds", r: tr(67, 381, 173, 431), tap: submenu("airspeeds")},
			{label: "Minimums", r: tr(182, 381, 287, 431), tap: func(p *Panel, st state) {
				p.setKnob("MINS")
				p.openKeypad("MINS", st)
			}},
			{label: "HSI Setup", r: tr(67, 442, 173, 492), tap: submenu("hsi")},
			{label: "TAWS-B\nSVT", r: tr(182, 442, 287, 492), tap: submenu("svt")},
			{label: "PFD Setup", r: tr(125, 503, 230, 553), tap: submenu("setup")},
		}}},
		"airspeeds": {title: "Airspeeds", panel: pfdMenuPanel, parent: "pfd", pages: [][]mkey{airspeedKeys()}},
		"hsi": {title: "HSI Setup", panel: pfdMenuPanel, parent: "pfd", pages: [][]mkey{{
			{label: "HSI Map", r: tr(68, 382, 174, 433), on: func(s *settings) *bool { return &s.hsiMap }},
			// bearing pointers show on the standard HSI only (PG 3-71)
			{label: "Bearing\nPointers", r: tr(183, 382, 289, 433), ok: hsiMapOff, tap: submenu("brg")},
			{label: "Overlays", r: tr(68, 443, 174, 494), ok: hsiMapOn, tap: submenu("overlays")},
			{label: "Wx Datalink", r: tr(68, 504, 174, 555), ok: hsiMapOn, tap: pickList("wxsrc"),
				val: func(st state) string { return wxSrcNames[st.wxSrc] }},
		}}},
		"brg": {title: "Bearing Pointers", panel: pfdMenuPanel, parent: "hsi",
			frames: []mframe{{r: tr(4, 376, 290, 435)}, {r: tr(4, 437, 290, 496)}},
			pages:  [][]mkey{bearingKeys()}, extra: drawBearingIcons},
		"overlays": {title: "HSI Map Overlays", panel: pfdMenuPanel, parent: "hsi", pages: [][]mkey{{
			{label: "TOPO", r: tr(5, 382, 95, 432), on: func(s *settings) *bool { return &s.hsiTopo }},
			{label: "Terrain", r: tr(101, 382, 191, 432), on: func(s *settings) *bool { return &s.hsiTerrain }},
			{label: "Traffic", r: tr(198, 382, 289, 432), on: func(s *settings) *bool { return &s.hsiTraffic }},
			// no datalink weather or lightning detector in fshub
			{label: "NEXRAD", r: tr(5, 442, 95, 492), ok: never, val: func(state) string { return "Off" }},
			{label: "Stormscope", r: tr(101, 442, 191, 492), ok: never, val: func(state) string { return "Off" }},
			{label: "Obstacles\n& Wires", r: tr(198, 442, 289, 492), ok: never},
		}}},
		"svt": {title: "TAWS-B / SVT", panel: pfdMenuPanel, parent: "pfd",
			frames: []mframe{{r: tr(68, 380, 290, 444)}}, pages: [][]mkey{{
				{label: "Synthetic\nTerrain", r: tr(74, 386, 174, 438), on: func(s *settings) *bool { return &s.svt }},
				{label: "Settings", r: tr(184, 386, 284, 438), tap: submenu("svtset")},
				{label: "TAWS Inhibit", r: tr(68, 455, 174, 505), on: func(s *settings) *bool { return &s.tawsInh }},
			}}},
		"svtset": {title: "Synthetic Terrain Settings", panel: tr(27, 387, 262, 471), parent: "svt", overlay: true,
			pages: [][]mkey{{
				{label: "Horizon\nHeadings", r: tr(36, 413, 142, 465), on: func(s *settings) *bool { return &s.svtHorizon }},
				{label: "Airport Signs", r: tr(150, 413, 256, 465), on: func(s *settings) *bool { return &s.svtSigns }},
			}}},
		"setup": {title: "PFD Setup", panel: pfdMenuPanel, parent: "pfd", pages: [][]mkey{{
			{label: "Clock/\nTimer", r: tr(3, 381, 95, 433), tap: submenu("clock")},
			{label: "TEMP/\nDALT", r: tr(101, 381, 192, 433), tap: submenu("temp")},
			{label: "Menu Timeout", r: tr(198, 381, 290, 433), tap: keypad("TIMEOUT"),
				val: func(st state) string { return strconv.Itoa(st.menuTimeout) + " SEC" }},
			{label: "BARO SYNC", r: tr(3, 441, 95, 494), on: func(s *settings) *bool { return &s.baroSync }},
			{label: "Wind Field", r: tr(101, 441, 192, 494), on: func(s *settings) *bool { return &s.windOn }},
			{label: "CDI/VDI\nPreview", r: tr(198, 441, 290, 494), on: func(s *settings) *bool { return &s.cdiPreview }},
		}, {
			{label: "AGL Field", r: tr(5, 381, 95, 431), on: func(s *settings) *bool { return &s.aglOn }},
			{label: "GPS Roll\nIndicator", r: tr(101, 381, 192, 431), on: func(s *settings) *bool { return &s.rollInd }},
			{label: "Altitude\nSetup", r: tr(198, 381, 290, 431), tap: submenu("alt")},
			{label: "G-Meter", r: tr(101, 441, 192, 492), tap: submenu("gmeter")},
		}}},
		"clock": {title: "Clock/Timer Setup", panel: pfdMenuPanel, parent: "setup", extra: drawCurrentTime, pages: [][]mkey{{
			{label: "Display\nClock/Timer", r: tr(37, 380, 142, 432), on: func(s *settings) *bool { return &s.clockOn }},
			{label: "Time Format", r: tr(37, 441, 142, 493), tap: pickList("timefmt"),
				val: func(st state) string { return timeFmtNames[st.timeFmt] }},
			// the offset applies to the local formats only (PG 3-94)
			{label: "Local Offset", r: tr(151, 441, 256, 493), tap: keypad("LOCAL"),
				ok: func(st state) bool { return st.timeFmt != timeUTC }, val: func(st state) string { return offsetText(st.localOff) }},
		}}},
		"temp": {title: "Temperature/Density Altitude", panel: pfdMenuPanel, parent: "setup",
			frames: []mframe{{r: tr(34, 377, 262, 436)}}, pages: [][]mkey{{
				// the two are mutually exclusive (PG 3-79)
				{label: "Outside Air\nTEMP", r: tr(38, 381, 142, 432), lit: func(st state) bool { return !st.dalt },
					tap: func(p *Panel, st state) { p.toggle(func(s *settings) { s.dalt = false }) }},
				{label: "Density\nAltitude", r: tr(152, 381, 258, 432), lit: func(st state) bool { return st.dalt },
					tap: func(p *Panel, st state) { p.toggle(func(s *settings) { s.dalt = true }) }},
				{label: "Air TEMP REF", r: tr(38, 442, 142, 493), tap: pickList("tempref"),
					val: func(st state) string { return tempRefNames[st.tempRef] }},
				{label: "TEMP Units", r: tr(152, 442, 258, 493), tap: func(p *Panel, st state) { p.toggle(func(s *settings) { s.tempF = !s.tempF }) }, // a toggle (trainer)
					val: func(st state) string { return tempUnitNames[b2i(st.tempF)] }},
			}}},
		"alt": {title: "Altitude Setup", panel: pfdMenuPanel, parent: "setup", pages: [][]mkey{{
			{label: "BARO Alert", r: tr(52, 379, 142, 432), on: func(s *settings) *bool { return &s.baroAlert }},
			{label: "Transition\nAltitude", r: tr(150, 379, 241, 432), tap: keypad("TRANS"),
				val: func(st state) string { return strconv.Itoa(int(st.transAlt)) + " FT" }},
		}}},
		"gmeter": {title: "G-Meter Setup", panel: pfdMenuPanel, parent: "setup", extra: drawGMinMax, pages: [][]mkey{{
			{label: "Display\nG-Meter", r: tr(50, 380, 139, 432), on: func(s *settings) *bool { return &s.gmeterOn }},
			{label: "Style", r: tr(154, 380, 243, 432), tap: func(p *Panel, st state) { p.toggle(func(s *settings) { s.gGauge = !s.gGauge }) }, // a toggle (trainer)
				val: func(st state) string { return gStyleNames[1-b2i(st.gGauge)] }},
			{label: "Reset\nMin/Max", r: tr(101, 501, 191, 553), tap: func(p *Panel, st state) {
				p.mu.Lock()
				p.gSeen = false
				p.mu.Unlock()
			}},
		}}},
	}
	fixed := func(names []string) func(state) []string { return func(state) []string { return names } }
	pfdLists = map[string]*listDef{
		"minsrc": {title: "Select Source", box: pickBox(3), opts: fixed(minsSrcNames),
			cur: func(st state) int { return st.minsSrc },
			pick: func(p *Panel, st state, i int) {
				p.toggle(func(s *settings) {
					s.minsSrc = i
					if i == minsOff {
						s.minsOn = false
					}
				})
			}},
		"wxsrc": {title: "Weather Datalink", box: tr(84, 360, 206, 551), opts: fixed(wxSrcNames),
			cur:  func(st state) int { return st.wxSrc },
			pick: func(p *Panel, st state, i int) { p.toggle(func(s *settings) { s.wxSrc = i }) }},
		"timefmt": {title: "Select Time Format", box: setupBox, opts: fixed(timeFmtNames),
			cur:  func(st state) int { return st.timeFmt },
			pick: func(p *Panel, st state, i int) { p.toggle(func(s *settings) { s.timeFmt = i }) }},
		"tempref": {title: "Select Air TEMP REF", box: setupBox, opts: fixed(tempRefNames),
			cur:  func(st state) int { return st.tempRef },
			pick: func(p *Panel, st state, i int) { p.toggle(func(s *settings) { s.tempRef = i }) }},
	}
}

func never(state) bool { return false }

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// airspeedKeys are the Airspeeds menu's keys: for each reference speed an
// on/off key and a speed key that opens the keypad (trainer), and Restore
// All Defaults, grey while every speed is the profile's.
func airspeedKeys() []mkey {
	var keys []mkey
	for i, name := range vsNames {
		col, row := i%2, i/2
		x := 15 + col*135
		y := 381 + row*60
		keys = append(keys,
			mkey{label: name, r: tr(x, y, x+59, y+52), on: func(s *settings) *bool { return &s.vsOn[i] }},
			mkey{r: tr(x+63, y, x+130, y+52), tap: keypad(vsKeypads[i]),
				val: func(st state) string { return strconv.Itoa(int(math.Round(vsSpeed(st, i)))) + " KT" }})
	}
	keys = append(keys, mkey{label: "Restore All\nDefaults", r: tr(95, 503, 200, 553),
		ok:  func(st state) bool { return st.vsKt != [4]float64{} },
		tap: func(p *Panel, st state) { p.toggle(func(s *settings) { s.vsKt = [4]float64{} }) }})
	return keys
}

// vsKeypads are the keypad functions of the reference speeds.
var vsKeypads = []string{"GLIDE", "VR", "VX", "VY"}

// bearingKeys are the Bearing Pointers menu's keys: each pointer's on/off
// key (with its symbol, drawBearingIcons) and its sources, the selected
// one with a green bar (trainer). GPS2 needs a second navigator.
func bearingKeys() []mkey {
	var keys []mkey
	for n := 0; n < 2; n++ {
		y := 381 + n*61
		keys = append(keys, mkey{r: tr(7, y, 67, y+50), on: func(s *settings) *bool { return &s.brgOn[n] }})
		for i, src := range brgSources {
			x := 75 + i*72
			keys = append(keys, mkey{label: src, r: tr(x, y, x+67, y+50),
				lit: func(st state) bool { return st.bearingSrc(n) == src },
				ok:  func(st state) bool { return src != "GPS2" || st.navSources > 1 },
				tap: func(p *Panel, st state) {
					p.toggle(func(s *settings) {
						if n == 0 {
							s.bearing1 = src
						} else {
							s.bearing2 = src
						}
					})
				}})
		}
	}
	return keys
}

// bearingSrc is pointer n's selected source.
func (s settings) bearingSrc(n int) string {
	if n == 0 {
		return s.bearing1
	}
	return s.bearing2
}

// activeBearing is pointer n's source while it is on, else "".
func (s settings) activeBearing(n int) string {
	if !s.brgOn[n] {
		return ""
	}
	return s.bearingSrc(n)
}

// drawBearingIcons draws the pointer symbols on the on/off keys: a single
// arrow for pointer 1, a double one for pointer 2 (PG 3-71).
func drawBearingIcons(c *gfx.Canvas, st state) {
	for n := 0; n < 2; n++ {
		r := tr(7, 381+n*61, 67, 431+n*61)
		cx, top, bot := r.Min.X+r.Dx()/2, r.Min.Y+8, r.Max.Y-16
		col := efis.Cyan
		if n == 0 {
			c.ThickLine(cx, top+6, cx, bot, 2, col)
		} else {
			c.ThickLine(cx-3, top+6, cx-3, bot, 2, col)
			c.ThickLine(cx+3, top+6, cx+3, bot, 2, col)
		}
		efis.Tri(c, float64(cx), float64(top), float64(cx-8), float64(top+9), float64(cx+8), float64(top+9), col)
	}
}

// drawCurrentTime draws the Clock/Timer Setup menu's Current Time.
func drawCurrentTime(c *gfx.Canvas, st state) {
	x := trv(204)
	y := trv(390)
	c.TextC(x, y, "Current Time", efis.White, efis.Body)
	t, suffix := clockText(st, true)
	w := gfx.TextW(t, efis.Body) + 3 + gfx.TextW(suffix, efis.Small)
	c.Text(x-w/2, y+gfx.LineH(efis.Body)+4, t, efis.White, efis.Body)
	c.Text(x-w/2+gfx.TextW(t, efis.Body)+3, y+gfx.LineH(efis.Body)+4+gfx.LineH(efis.Body)-gfx.LineH(efis.Small), suffix, efis.White, efis.Small)
}

// clockText formats the clock in the pilot's time format, with seconds
// or without, and its suffix (UTC, LCL, AM, PM).
func clockText(st state, secs bool) (string, string) {
	if !st.simOK {
		if secs {
			return "--:--:--", ""
		}
		return "--:--", ""
	}
	z := int(st.sim.ZuluSec)
	suffix := "UTC"
	if st.timeFmt != timeUTC {
		z += int(math.Round(st.localOff * 3600))
		suffix = "LCL"
	}
	z = ((z % 86400) + 86400) % 86400
	h, m, s := z/3600, (z/60)%60, z%60
	if st.timeFmt == time12 {
		suffix = "AM"
		if h >= 12 {
			suffix = "PM"
		}
		h %= 12
		if h == 0 {
			h = 12
		}
	}
	if secs {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s), suffix
	}
	return fmt.Sprintf("%02d:%02d", h, m), suffix
}

// offsetText formats a local offset as the trainer does: +11:00.
func offsetText(h float64) string {
	sign := "+"
	if h < 0 {
		sign, h = "-", -h
	}
	mins := int(math.Round(h * 60))
	return fmt.Sprintf("%s%d:%02d", sign, mins/60, mins%60)
}

// drawGMinMax draws the attained G extremes in the G-Meter Setup menu
// (PG 3-93).
func drawGMinMax(c *gfx.Canvas, st state) {
	lx := trv(120)
	vx := trv(138)
	for i, row := range []struct {
		label string
		v     float64
	}{{"Minimum", st.gMin}, {"Maximum", st.gMax}} {
		y := trv(450 + i*20)
		c.TextR(lx, y, row.label, efis.White, efis.Body)
		v := "---"
		if st.gSeen {
			v = strconv.FormatFloat(row.v, 'f', 1, 64) + "G"
		}
		c.Text(vx, y, v, efis.White, efis.Body)
	}
}

// drawPFDMenus draws the open PFD menu and pick list, and the Back or
// Close key in the Menu key's place.
func drawPFDMenus(c *gfx.Canvas, st state) {
	if st.pm.menu == "" {
		return
	}
	drawMenuDef(c, pfdMenus, st.pm.menu, st.pm.page, st)
	label := "Back"
	if d := pfdMenus[st.pm.menu]; d != nil && d.parent == "" {
		label = "Close"
	}
	drawKey(c, menuKey, label, efis.White)
}

// touchPFDMenu handles a touch while a PFD menu is open. It reports
// whether the touch was used.
func (p *Panel) touchPFDMenu(pt image.Point, st state) bool {
	if pt.In(menuKey) {
		p.menuBack(false)
		return true
	}
	return p.touchMenuKeys(pfdMenus, st.pm, pt, st, false)
}

// closePFDMenus shuts the PFD menus and their keypad.
func (p *Panel) closePFDMenus() {
	p.toggle(func(s *settings) {
		s.pm = menuNav{}
		if s.ctl == "" {
			s.kp = ""
		}
	})
}
