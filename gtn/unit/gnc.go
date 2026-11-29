package unit

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- GNC 355 model ----
//
// The GNC 355 is a GPS 175 navigator with a VHF COM radio in a 2 x 6.25 inch
// case (GPS 175/GNC 355/GNX 375 Pilot's Guide, "Overview"). It reuses this
// package's pages and navigation. What differs is here:
//
//   - the frame: a shorter screen, the COM window and a Direct-To key in the
//     right column, the page title and the page locator in the annunciator
//     bar, and a Message key that shows only while there are messages
//     (PG 6-2);
//   - one dual knob with three focus modes: page navigation, standby
//     frequency tuning and COM volume (PG 1-11 to 1-14);
//   - the COM Standby control panel and the COM Volume menu (PG 2-21 to 2-32);
//   - Home, Nearest, Waypoint Info, Utilities and System menus with the GNC's
//     own tiles.
//
// Layout and behaviour not in the guide come from the GNC 355 trainer
// (gtn/checks/2026-11-25-gnc355.md).

// gncGeom is the GNC 355 layout: the trainer's 921 x 299 screen image
// scaled to 600 x 195. The x columns match the GTN's so pages keep their
// horizontal layout.
var gncGeom = geometry{
	w: 600, h: 195,
	left:     image.Rect(0, 0, 66, 176),
	slotMenu: image.Rect(3, 3, 63, 57),
	slotMsg:  image.Rect(3, 61, 63, 114),
	slotBack: image.Rect(3, 118, 63, 173),
	main:     image.Rect(66, 0, 481, 176),
	right:    image.Rect(481, 0, 600, 176),
	wide:     image.Rect(66, 0, 600, 176),
	bar:      image.Rect(0, 176, 600, 195),
	// annunciator cells, flight phase in the second; the title cell; then the
	// page locator and the knob hint
	barCells:  []int{0, 87, 163, 212, 339, 600},
	comActive: image.Rect(483, 2, 597, 55),
	comStby:   image.Rect(483, 57, 597, 109),
	comKey:    image.Rect(483, 113, 597, 174),
	// trainer: the aircraft low on the map with a large range ring
	mapCentre: image.Pt(273, 158),
	mapRingR:  105,
}

// gncAlertRect is where a waypoint alert covers the title, locator and hint.
var gncAlertRect = image.Rect(212, 177, 600, 195)

// knob focus (PG 1-14: page navigation > STBY frequency tuning > COM volume)
const (
	focusPage = iota
	focusStby
	focusVol
)

// stbyTimeout ends standby tuning when the knob is left alone (PG 2-30).
const stbyTimeout = 10 * time.Second

// COM frequency range and channel spacing (PG 2-25).
const (
	comLoKHz = 118000
	comHiKHz = 136975
)

// COMControl sends COM radio changes to the simulator. Any field may be nil.
type COMControl struct {
	Swap    func()        // transfer standby to active (flip-flop)
	Standby func(khz int) // tune the standby frequency
	Volume  func(pct int) // receiver volume, 0-100
}

// gncState is the GNC 355's own state.
type gncState struct {
	focus   int
	focusAt time.Time // last knob action while tuning the standby frequency

	shortcuts [3]string // page locator: MAP and two pilot-chosen pages

	scroll   int  // titled GTN page scrolled up by this many pixels
	scrolled page // the page scroll belongs to

	fplCols [3]fplField // Active Flight Plan data columns

	airAlert  [gncAlertGroups]bool // Airspace Alerts per group (PG 2-57)
	airBuffer int                  // Alt Buffer, feet
}

// comState is the VHF COM radio of the models that have one (GNC 355,
// GTN 635).
type comState struct {
	active, stby int       // COM frequencies in kHz (0 unknown)
	stbySetAt    time.Time // when the pilot last changed the frequencies
	activeWant   int       // what the pilot set, shown until the simulator reports it
	stbyWant     int
	vol          int   // percent
	sq, mon      bool  // squelch open, monitor mode
	spacing833   bool  // 8.33 kHz channels (GNC 355A; GTN European configuration)
	recent       []int // recently tuned frequencies, newest first
	ctl          COMControl

	lookup     bool // reverse frequency look-up (PG 2-26; on by default, trainer)
	sideLink   bool // sidetone linked to the COM volume (PG 2-27)
	sideOffset int  // sidetone offset, percent
}

// hasCOM reports whether the unit's model has a COM radio.
func (u *Unit) hasCOM() bool { return u.model == GNC355 || u.model == GTN635 }

// initGNC switches a new unit to the GNC 355.
func (u *Unit) initGNC() {
	u.g = &gncGeom
	u.home = &gncMenu{name: "Home", ic: iconHome, tiles: gncHomeTiles, home: true}
	u.gnc = gncState{shortcuts: defaultShortcuts, fplCols: defaultFPLCols}
	u.com = comState{vol: 60, lookup: true}
	u.vcalc = defaultVCALC()
	for i := range u.gnc.airAlert {
		u.gnc.airAlert[i] = true // trainer: all on
	}
	u.gnc.airBuffer = 200 // trainer
	u.trfc.rng = 2        // 4 NM (trainer)
	u.trfc.overlay = true // trainer: the map shows the traffic overlay icon
	u.fisb = map[string]bool{"NEXRAD": true, "METAR": true}
}

// SetCOMControl connects the COM radio to the simulator.
func (u *Unit) SetCOMControl(c COMControl) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.com.ctl = c
}

// comHold is how long a frequency the pilot set is shown while the
// simulator reports something else.
const comHold = 5 * time.Second

// SetCOM shows the simulator's COM 1 frequencies in kHz (0 = unknown). A
// frequency the pilot set stays shown until the simulator reports it, or
// for comHold, so the windows do not flick while the simulator catches up.
func (u *Unit) SetCOM(active, standby int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	g := &u.com
	held := u.now().Sub(g.stbySetAt) < comHold
	take := func(sim int, shown, want *int) {
		if sim <= 0 {
			return
		}
		if *want != 0 && sim != *want && held {
			return // still on its way
		}
		*shown, *want = sim, 0
	}
	take(active, &g.active, &g.activeWant)
	take(standby, &g.stby, &g.stbyWant)
}

// COM returns the COM frequencies shown, in kHz.
func (u *Unit) COM() (active, standby int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.com.active, u.com.stby
}

// setStby tunes the standby frequency.
func (u *Unit) setStby(khz int) {
	u.com.stby, u.com.stbyWant, u.com.stbySetAt = khz, khz, u.now()
	if f := u.com.ctl.Standby; f != nil {
		u.later(func() { f(khz) })
	}
}

// swapCOM transfers the standby frequency to active (PG 2-31).
func (u *Unit) swapCOM() {
	g := &u.com
	if g.stby == 0 {
		return
	}
	g.active, g.stby = g.stby, g.active
	g.activeWant, g.stbyWant, g.stbySetAt = g.active, g.stby, u.now()
	u.addRecent(g.active)
	if f := g.ctl.Swap; f != nil {
		u.later(f)
	}
}

func (u *Unit) addRecent(khz int) {
	if khz == 0 {
		return
	}
	r := []int{khz}
	for _, f := range u.com.recent {
		if f != khz && len(r) < 20 { // PG 2-33: up to 20
			r = append(r, f)
		}
	}
	u.com.recent = r
}

func (u *Unit) setVolume(pct int) {
	pct = clamp(pct, 0, 100)
	if pct == u.com.vol {
		return
	}
	u.com.vol = pct
	if f := u.com.ctl.Volume; f != nil {
		u.later(func() { f(pct) })
	}
}

// comChannels lists the tunable channels in order: 25 kHz steps, or with
// 8.33 kHz spacing the four channel names of each 25 kHz block (x.000
// x.005 x.010 x.015, as the GNC 355A and the simulators name them).
func comChannels(spacing833 bool) []int {
	var out []int
	for f := comLoKHz; f <= comHiKHz; f += 25 {
		out = append(out, f)
		if spacing833 {
			out = append(out, f+5, f+10, f+15)
		}
	}
	return out
}

// tuneCOM steps khz by n MHz (outer knob) or n channels (inner knob), wrapping
// within the band like the radio (MHz wrap keeps the kHz).
func tuneCOM(khz int, mhz bool, n int, spacing833 bool) int {
	if khz < comLoKHz || khz > comHiKHz+15 {
		khz = comLoKHz
	}
	if mhz {
		m, k := khz/1000, khz%1000
		span := comHiKHz/1000 - comLoKHz/1000 + 1
		m = comLoKHz/1000 + ((m-comLoKHz/1000+n)%span+span)%span
		return m*1000 + k
	}
	// channels within the MHz
	var chans []int
	for _, c := range comChannels(spacing833) {
		if c/1000 == khz/1000 {
			chans = append(chans, c)
		}
	}
	i := 0
	for j, c := range chans {
		if c <= khz {
			i = j
		}
	}
	i = ((i+n)%len(chans) + len(chans)) % len(chans)
	return chans[i]
}

// fmtCOM formats a COM frequency as the GNC shows it: two decimals when the
// last digit is 0 (122.75), else three (118.025).
func fmtCOM(khz int) string {
	if khz <= 0 {
		return "___.__"
	}
	if khz%10 == 0 {
		return fmt.Sprintf("%d.%02d", khz/1000, khz%1000/10)
	}
	return fmt.Sprintf("%d.%03d", khz/1000, khz%1000)
}

// comDigits is a channel as six digits ("122750").
func comDigits(khz int) string { return fmt.Sprintf("%06d", khz) }

// comComplete is the lowest channel whose digits start with prefix (PG 2-29
// "Frequency autofill"), or false if none does.
func comComplete(prefix string, spacing833 bool) (int, bool) {
	for _, c := range comChannels(spacing833) {
		d := comDigits(c)
		if len(prefix) <= len(d) && d[:len(prefix)] == prefix {
			return c, true
		}
	}
	return 0, false
}

// ---- knob and keys ----

// dataEntry reports whether the page takes the knob push itself (Direct-To,
// keypads, COM Standby); other pages give the push to the COM radio.
func dataEntry(p page) bool {
	_, ok := p.(pusher)
	return ok
}

// gncPress handles the GNC's keys; false lets Press handle the key as the
// GTN does (Direct-To).
func (u *Unit) gncPress(k Key) bool {
	switch k {
	case KeyHome:
		u.gnc.focus = focusPage
		u.stack = []page{u.home}
		return true
	case KeyPush:
		if u.gnc.focus == focusPage && dataEntry(u.top()) {
			u.top().(pusher).push(u)
			return true
		}
		// PG 1-14: push once for standby tuning and the COM volume menu,
		// twice for the volume slider, again to close
		switch u.gnc.focus {
		case focusPage:
			u.gnc.focus, u.gnc.focusAt = focusStby, u.now()
		case focusStby:
			u.gnc.focus = focusVol
		default:
			u.gnc.focus = focusPage
		}
		return true
	}
	return false
}

// gncHold: holding the knob for half a second flip-flops the COM (PG 2-31);
// holding Home (power on the real unit) goes Home.
func (u *Unit) gncHold(k Key) {
	switch k {
	case KeyPush:
		u.swapCOM()
	case KeyHome:
		u.gncPress(KeyHome)
	}
}

// gncTurn turns the knob: it tunes or sets the volume in those focus
// modes; otherwise the outer knob moves the page locator and the inner knob
// works the page, except on data entry pages where both work the page.
func (u *Unit) gncTurn(k Knob, n int) {
	switch u.gnc.focus {
	case focusStby:
		u.gnc.focusAt = u.now()
		u.setStby(tuneCOM(u.com.stby, k == Large, n, u.com.spacing833))
		return
	case focusVol:
		step := 1
		if k == Large {
			step = 10
		}
		u.setVolume(u.com.vol + n*step)
		return
	}
	p := u.top()
	if k == Large && !dataEntry(p) {
		u.locate(n)
		return
	}
	if kp, ok := p.(knobber); ok {
		kp.knob(u, k, n)
	} else if gncTitled(p) {
		u.scrollPage(n * 22)
	}
}

// ---- page locator (PG 1-12) ----

// shortcutPage opens a locator shortcut.
func (u *Unit) shortcutPage(name string) page {
	switch name {
	case "MAP":
		return &mapPage{}
	case "TERR":
		return &terrainPage{}
	case "NRST":
		return &nearestList{kind: navdb.Airport}
	case "FPL":
		return newFPLPage()
	case "PROC":
		return &procMainPage{}
	case "TRFC":
		return &trafficPage{sel: -1}
	case "WX":
		return &weatherPage{}
	}
	return nil
}

// locatorIndex is the shortcut showing, or -1.
func (u *Unit) locatorIndex() int {
	name := ""
	switch p := u.top().(type) {
	case *mapPage:
		name = "MAP"
	case *terrainPage:
		name = "TERR"
	case *nearestList:
		if p.kind == navdb.Airport {
			name = "NRST"
		}
	case *fplPage:
		name = "FPL"
	case *procMainPage:
		name = "PROC"
	case *trafficPage:
		name = "TRFC"
	case *weatherPage:
		name = "WX"
	}
	for i, s := range u.gnc.shortcuts {
		if s != "" && s == name {
			return i
		}
	}
	return -1
}

// locate moves the locator n slots (no wrap) and shows that page, as on the
// trainer: from Home the first clockwise click opens the Map.
func (u *Unit) locate(n int) {
	i := u.locatorIndex()
	if i < 0 {
		// the first click lands on the Map; each further click moves on
		i = clamp(n-1, 0, len(u.gnc.shortcuts)-1)
	} else {
		i = clamp(i+n, 0, len(u.gnc.shortcuts)-1)
	}
	if p := u.shortcutPage(u.gnc.shortcuts[i]); p != nil {
		u.showFromHome(p)
	}
}

// ---- frame ----

// gncTitles are the titles shown in the annunciator bar, with their icons.
// Pages not listed show their own title; the map pages show none.
var gncTitles = map[string]struct {
	s  string
	ic icon
}{
	"Home":                {"Home", iconHome},
	"Active Flight Plan":  {"Active FPL", iconFPL},
	"Flight Plan Catalog": {"FPL Catalog", iconCatalog},
	"Procedures":          {"Procedures", iconProc},
	"Waypoint Info":       {"WPT Info", iconWptInfo},
	"Utilities":           {"Utilities", iconUtilities},
	"System":              {"System", iconSystem},
	"Nearest":             {"Nearest", iconNearest},
	"Direct To":           {"", iconDirect},
	"Map":                 {"", iconNone},
	"Terrain":             {"", iconNone},
	"Sys Setup":           {"Sys Setup", iconSystem},
	"Shortcuts":           {"Shortcuts", iconMenu},
	"Alerts":              {"Alerts", iconAirspace},
	"Units":               {"Units", iconDALT},
	"VCALC":               {"VCALC", iconVNAV},
	"RAIM PRED":           {"RAIM PRED", iconRAIM},
	"Logs":                {"Logs", iconLogs},
	"Sys Status":          {"Sys Status", iconSystem},
	"GPS Status":          {"GPS Status", iconRAIM},
	"NRST ARTCC":          {"NRST ARTCC", iconFreq},
	"NRST FSS":            {"NRST FSS", iconFreq},
	"NRST WX":             {"NRST WX", iconFreq},
	"Traffic":             {"", iconNone},
	"FIS-B Weather":       {"", iconNone},
}

// renderGNC draws the GNC 355 screen.
func (u *Unit) renderGNC(c *gfx.Canvas, p page) {
	g := u.g
	if u.gnc.focus == focusStby && u.now().Sub(u.gnc.focusAt) > stbyTimeout {
		u.gnc.focus = focusPage
	}
	u.pageScroll()
	fk := p.keys(u)
	u.gncLeft(c, fk)
	u.gncRight(c, p, fk)
	u.gncBar(c, p, fk)
	switch {
	case gncTitled(p):
		// the GTN page's own title goes above the screen: the bar shows it.
		// What is left below the screen is reached by scrolling.
		d := image.Pt(0, -gncTitleH-u.gnc.scroll)
		u.hitOff = d
		r := image.Rect(g.main.Min.X, g.main.Min.Y, g.main.Max.X, gtnGeom.main.Max.Y)
		p.draw(u, c.Sub(g.main).Translate(d), r)
		u.hitOff = image.Point{}
		// scroll bar
		tr := image.Rect(g.main.Max.X-4, g.main.Min.Y+4, g.main.Max.X-2, g.main.Max.Y-4)
		c.Fill(tr, colorRGBA(60, 70, 80))
		h := tr.Dy() * g.main.Dy() / (g.main.Dy() + gncScrollMax)
		y := tr.Min.Y + (tr.Dy()-h)*u.gnc.scroll/gncScrollMax
		c.Fill(image.Rect(tr.Min.X, y, tr.Max.X, y+h), label)
	case isWide(p):
		p.draw(u, c.Sub(g.wide), g.wide)
	default:
		p.draw(u, c.Sub(g.main), g.main)
	}
	switch {
	case u.gnc.focus != focusPage:
		u.drawVolume(c)
	case u.mapPopup:
		u.drawMAPPopup(c)
	default:
		u.drawEFBPopup(c)
	}
}

// gncTitleH is the height of the title a GTN page draws at its top.
const gncTitleH = 26

// gncScrollMax is how far a titled GTN page scrolls: the part of the GTN's
// taller main area that does not fit.
var gncScrollMax = gtnGeom.main.Dy() - gncTitleH - gncGeom.main.Dy()

// scrollPage scrolls a titled page by dy pixels (positive: content up).
func (u *Unit) scrollPage(dy int) {
	u.pageScroll()
	u.gnc.scroll = clamp(u.gnc.scroll+dy, 0, gncScrollMax)
}

// pageScroll is the shown page's scroll; a new page starts at the top.
func (u *Unit) pageScroll() int {
	if p := u.top(); u.gnc.scrolled != p {
		u.gnc.scroll, u.gnc.scrolled = 0, p
	}
	return u.gnc.scroll
}

// gncTitled reports whether p is a GTN page that draws its own title. On
// the GNC the title is in the annunciator bar, so the page is drawn shifted
// up by gncTitleH, which hides its title and gains the space.
func gncTitled(p page) bool {
	switch p.(type) {
	case *unavailablePage, *msgPage, *fieldPage, *mapSetupPage, *gncMapSetupPage, *datePage,
		*procMainPage, *procSelPage, *setupPage, *choicePage, *setupCDIPage,
		*setupTimePage, *setupNearestPage, *userFieldsPage, *simOutPage,
		*tripPage, *userWptPage, *timersPage, *schedPage, *schedEdit,
		*vnavPage, *altOptions, *daltPage, *dnavPage:
		return true
	}
	return false
}

func isWide(p page) bool {
	w, ok := p.(widePage)
	return ok && w.wide()
}

// pagePoint converts a screen point to the coordinates p is drawn in.
func (u *Unit) pagePoint(p page, x, y int) (int, int) {
	if u.model == GNC355 && gncTitled(p) {
		return x, y + gncTitleH + u.pageScroll()
	}
	return x, y
}

func (u *Unit) gncLeft(c *gfx.Canvas, fk frameKeys) {
	g := u.g
	c.FillGrad(g.left, color.RGBA{36, 44, 54, 255}, color.RGBA{14, 18, 24, 255})
	if fk.menu != nil {
		u.drawKey(c, g.slotMenu, fk.menu)
	}
	// PG 6-2: the Message key shows only while there are messages
	if len(u.msgs) > 0 {
		u.drawKey(c, g.slotMsg, &softKey{label: "MSG", icon: iconMsg, fn: func() {
			u.msgSeen = len(u.msgs)
			if _, ok := u.top().(*msgPage); !ok {
				u.push(&msgPage{})
			}
		}})
		if len(u.msgs) > u.msgSeen {
			c.RoundRect(g.slotMsg, 5, 2, yellow)
		}
	}
	switch {
	case fk.noBack:
	case fk.back != nil:
		u.drawKey(c, g.slotBack, fk.back)
	default:
		u.drawKey(c, g.slotBack, &softKey{label: "Back", icon: iconBack, fn: u.back})
	}
}

// gncRightKeys are a page's keys for the right column: the GTN's scroll and
// zoom keys are left out, as the GNC scrolls and zooms with the knob and
// gestures.
func gncRightKeys(fk frameKeys) []*softKey {
	var out []*softKey
	for _, k := range fk.right {
		switch k.label {
		case "Up", "Down", "In", "Out":
			continue
		}
		out = append(out, k)
	}
	return out
}

func (u *Unit) gncRight(c *gfx.Canvas, p page, fk frameKeys) {
	g := u.g
	c.FillGrad(g.right, panelTop, panelBot)
	if isWide(p) {
		return
	}
	u.drawCOMWindow(c)
	keys := gncRightKeys(fk)
	if _, ok := p.(*directPage); ok {
		keys = append([]*softKey{u.obsKey()}, keys...) // trainer: OBS over Activate
	}
	switch len(keys) {
	case 0:
		// the Direct-To key: a large symbol, no caption (trainer)
		k := g.comKey
		drawKeyFace(c, k, false)
		cx, cy := k.Min.X+k.Dx()/2, k.Min.Y+k.Dy()/2
		drawIcon(c, iconDirect, image.Rect(cx-28, cy-18, cx+28, cy+18), false)
		u.hit(k, u.direct)
	case 1:
		u.drawKey(c, g.comKey, keys[0])
	default:
		// two keys: the COM window gives way (trainer Direct-To: OBS, Activate)
		c.FillGrad(image.Rect(g.right.Min.X, g.comActive.Min.Y, g.right.Max.X, g.comStby.Max.Y), panelTop, panelBot)
		u.drawKey(c, image.Rect(g.comActive.Min.X, g.comActive.Min.Y, g.comActive.Max.X, g.comStby.Max.Y), keys[0])
		u.drawKey(c, g.comKey, keys[1])
	}
}

// drawCOMWindow is the COM active window (touch to flip-flop) and the STBY
// window (touch for the COM Standby control panel), PG 2-21 and 2-31.
func (u *Unit) drawCOMWindow(c *gfx.Canvas) {
	g := u.g
	a, s := g.comActive, g.comStby
	drawKeyFace(c, a, false)
	c.Text(a.Min.X+6, a.Min.Y+2, "COM", label, gfx.Label)
	// status (PG 2-28): MON, SQ; then the reverse look-up (PG 2-26)
	x := a.Min.X + 10 + gfx.TextW("COM", gfx.Label)
	for _, st := range []struct {
		on bool
		s  string
	}{{u.com.mon, "MON"}, {u.com.sq, "SQ"}} {
		if st.on {
			c.Text(x, a.Min.Y+2, st.s, white, gfx.Label)
			x += gfx.TextW(st.s, gfx.Label) + 4
		}
	}
	// the look-up goes under the frequency, which moves up (trainer)
	if l := u.comLookup(u.com.active); l != "" {
		c.TextC(a.Min.X+a.Dx()/2, a.Min.Y+11, fmtCOM(u.com.active), green, gfx.Value)
		c.Text(a.Min.X+6, a.Max.Y-gfx.LineH(gfx.Label)+1, truncate(l, gfx.Label, a.Dx()-10), white, gfx.Label)
	} else {
		c.TextC(a.Min.X+a.Dx()/2, a.Min.Y+17, fmtCOM(u.com.active), green, gfx.Value)
	}
	u.hit(a, u.swapCOM)
	// the transfer arrows between the windows
	mx, my := a.Min.X+a.Dx()/2, a.Max.Y+1
	c.FillPoly([][2]float64{{float64(mx - 4), float64(my - 1)}, {float64(mx + 4), float64(my - 1)}, {float64(mx), float64(my - 6)}}, white)
	c.FillPoly([][2]float64{{float64(mx - 4), float64(my + 1)}, {float64(mx + 4), float64(my + 1)}, {float64(mx), float64(my + 6)}}, white)

	tuning := u.gnc.focus == focusStby
	if tuning {
		c.FillRoundGrad(s, 5, color.RGBA{60, 230, 240, 255}, color.RGBA{20, 190, 210, 255})
	} else {
		drawKeyFace(c, s, false)
	}
	col, lcol := white, label
	if tuning {
		col, lcol = black, black
	}
	c.Text(s.Min.X+6, s.Min.Y+2, "STBY", lcol, gfx.Label)
	if l := u.comLookup(u.com.stby); l != "" {
		c.TextC(s.Min.X+s.Dx()/2, s.Min.Y+10, fmtCOM(u.com.stby), col, gfx.Value)
		c.Text(s.Min.X+6, s.Max.Y-gfx.LineH(gfx.Label)+1, truncate(l, gfx.Label, s.Dx()-10), col, gfx.Label)
	} else {
		c.TextC(s.Min.X+s.Dx()/2, s.Min.Y+16, fmtCOM(u.com.stby), col, gfx.Value)
	}
	if _, ok := u.top().(*comPage); !ok {
		u.hit(s, func() {
			u.gnc.focus = focusPage
			u.push(newCOMPage(u))
		})
	}
}

// direct is the Direct-To key: a waypoint page offers its waypoint.
func (u *Unit) direct() {
	switch t := u.top().(type) {
	case *directPage:
		// pressing Direct-To again leaves the page as it is
	case interface{ directTarget() *navdb.Waypoint }:
		d := newDirectPage(u)
		if w := t.directTarget(); w != nil {
			d.wpt = w
		}
		u.push(d)
	default:
		u.push(newDirectPage(u))
	}
}

func (u *Unit) gncBar(c *gfx.Canvas, p page, fk frameKeys) {
	g := u.g
	b := g.bar
	c.Fill(b, barBg)
	c.HLine(0, g.w-1, b.Min.Y, barLine)
	cells := g.barCells
	for _, x := range cells[1:4] {
		c.VLine(x, b.Min.Y+2, b.Max.Y-2, barLine)
	}
	cell := func(i int, s string, col color.Color) {
		c.TextC((cells[i]+cells[i+1])/2, b.Min.Y+1, s, col, gfx.Body)
	}
	if u.state.Valid {
		mode := string(u.sol.Mode)
		if mode == "" {
			mode = "ENR"
		}
		// as the GTN's bar (frame.go): LOI, or a downgraded approach, in yellow
		switch {
		case u.sol.LOI:
			cell(1, "LOI", yellow)
		case u.sol.Downgraded:
			cell(1, mode, yellow)
		default:
			cell(1, mode, green)
		}
	}
	if a := u.terr.alert; a != terrNone {
		bg := colorT(yellow)
		if a == terrWarning {
			bg = colorRGBA(220, 0, 0)
		}
		c.Fill(image.Rect(cells[0]+2, b.Min.Y+2, cells[1]-2, b.Max.Y-1), bg)
		c.TextC((cells[0]+cells[1])/2, b.Min.Y+1, "TERRAIN", black, gfx.Body)
	} else if u.terr.inhibit && u.terrain != nil {
		cell(0, "TER INH", yellow)
	}
	if u.sol.OBSAnnun != "" {
		cell(2, u.sol.OBSAnnun, cyan)
	}
	if u.drawAlert(c) {
		return // a waypoint alert covers the title and hint
	}
	// title
	title, ic := p.title(), iconNone
	if bi, ok := p.(barIconer); ok {
		ic = bi.barIcon()
	} else if t, ok := gncTitles[title]; ok {
		title, ic = t.s, t.ic
	} else if _, ok := p.(*wptPage); ok {
		title, ic = "WPT Info", iconWptInfo // the page shows the waypoint
	} else if _, ok := p.(*nearestList); ok {
		title = "" // the list heads itself
	}
	if u.gnc.focus != focusPage {
		title, ic = "COM Volume", iconNone
	}
	tr := image.Rect(cells[3], b.Min.Y, cells[4], b.Max.Y)
	if d, ok := p.(pagerDots); ok && u.gnc.focus == focusPage {
		n, cur := d.dots()
		drawDots(c, (tr.Min.X+tr.Max.X)/2, (b.Min.Y+b.Max.Y)/2, n, cur)
		title, ic = "", iconNone
	}
	if title != "" || ic != iconNone {
		iw := 0
		if ic != iconNone {
			iw = 22
		}
		// a long GTN title drops to the smaller size, then is cut
		size, ty := gfx.Body, b.Min.Y+1
		if gfx.TextW(title, size) > tr.Dx()-iw-4 {
			size, ty = gfx.Label, b.Min.Y+3
		}
		title = truncate(title, size, tr.Dx()-iw-4)
		w := gfx.TextW(title, size)
		x := tr.Min.X + (tr.Dx()-w-iw)/2
		if ic != iconNone {
			drawIcon(c, ic, image.Rect(x, b.Min.Y+2, x+18, b.Max.Y-1), false)
		}
		tc := white
		if d, ok := p.(interface{ titleDim() bool }); ok && d.titleDim() {
			tc = dim // a question over the page it came from (trainer)
		}
		c.Text(x+iw, ty, title, tc, size)
	}
	// locator and knob hint
	hr := image.Rect(cells[4], b.Min.Y, cells[5], b.Max.Y)
	hint := fk.hint
	switch {
	case u.gnc.focus == focusStby:
		hint = "Tune Freq / Push VOL"
	case u.gnc.focus == focusVol:
		hint = "Adjust Volume / Push Exit"
	case dataEntry(p):
	default:
		hint = "Push COM"
		x := u.drawLocator(c, hr)
		hr.Min.X = x
	}
	if hint != "" {
		c.TextR(hr.Max.X-3, b.Min.Y+3, truncate(hint, gfx.Label, hr.Dx()-6), label, gfx.Label)
	}
}

// drawLocator draws the page locator (PG 1-12) at the left of r and returns
// where it ends: a cyan frame, the active shortcut filled cyan.
func (u *Unit) drawLocator(c *gfx.Canvas, r image.Rectangle) int {
	cur := u.locatorIndex()
	x := r.Min.X + 2
	y0, y1 := r.Min.Y+2, r.Max.Y-1
	start := x
	for i, s := range u.gnc.shortcuts {
		w := gfx.TextW(s, gfx.Label) + 8
		cr := image.Rect(x, y0, x+w, y1)
		if i == cur {
			c.Fill(cr, cyan)
			c.TextC(x+w/2, y0+1, s, black, gfx.Label)
		} else {
			c.TextC(x+w/2, y0+1, s, white, gfx.Label)
		}
		if p := u.shortcutPage(s); p != nil {
			name := s
			u.hit(cr, func() {
				u.gnc.focus = focusPage
				u.showFromHome(u.shortcutPage(name))
			})
		}
		x += w
	}
	c.Rect(image.Rect(start-1, y0-1, x+1, y1+1), cyan)
	return x + 3
}

// ---- COM Volume menu (PG 2-22) ----

var (
	volRect  = image.Rect(194, 1, 479, 172)
	volLeft  = image.Rect(206, 22, 252, 80)
	volBar   = image.Rect(258, 22, 418, 80)
	volRight = image.Rect(424, 22, 470, 80)
	volSQ    = image.Rect(266, 96, 410, 150)
)

func (u *Unit) drawVolume(c *gfx.Canvas) {
	u.blockMain()
	r := volRect
	c.FillRound(r, 6, black)
	c.RoundRect(r, 6, 1, keyRim)
	c.Text(r.Min.X+10, r.Min.Y+3, "COM Volume", white, gfx.Label)
	frame := image.Rect(volLeft.Min.X-5, volLeft.Min.Y-5, volRight.Max.X+5, volRight.Max.Y+5)
	if u.gnc.focus == focusVol {
		c.RoundRect(frame, 6, 2, cyan) // knob focus
	}
	u.drawKey(c, volLeft, &softKey{label: "<", fn: func() { u.setVolume(u.com.vol - 5) }})
	u.drawKey(c, volRight, &softKey{label: ">", fn: func() { u.setVolume(u.com.vol + 5) }})
	// relative volume: a ramp filled to the level
	b := volBar
	c.Fill(b, color.RGBA{60, 64, 70, 255})
	fill := b.Min.X + b.Dx()*u.com.vol/100
	for x := b.Min.X; x < b.Max.X; x++ {
		h := (b.Dy() - 8) * (x - b.Min.X) / b.Dx()
		col := color.RGBA{90, 90, 96, 255}
		if x < fill {
			col = color.RGBA{30, 180, 230, 255}
		}
		c.VLine(x, b.Max.Y-4-h, b.Max.Y-4, col)
	}
	c.Text(b.Min.X+4, b.Min.Y+3, fmt.Sprintf("%d%%", u.com.vol), cyan, gfx.Body)
	u.drawKey(c, volSQ, &softKey{label: "Open SQ", fn: func() { u.com.sq = !u.com.sq }})
	ind := image.Rect(volSQ.Min.X+40, volSQ.Max.Y-8, volSQ.Max.X-40, volSQ.Max.Y-5)
	if u.com.sq {
		c.Fill(ind, green)
	} else {
		c.Fill(ind, dim)
	}
}

// ---- COM Standby control panel (PG 2-21, 2-29) ----

type comPage struct {
	typed string // digits typed, including an autofilled leading 1

	// GTN 635 user frequency entry (PG figure 3-22): the frequency shown
	// before a key is touched, and where Enter puts the frequency
	base int
	user func(khz int)
}

func newCOMPage(u *Unit) *comPage { return &comPage{} }

func (p *comPage) title() string {
	if p.user != nil {
		return "User FREQ"
	}
	return "COM Standby"
}

func (p *comPage) keys(u *Unit) frameKeys {
	if u.model == GTN635 {
		return p.keysGTN(u)
	}
	return frameKeys{
		menu:  &softKey{label: "Find", icon: iconFind, fn: func() { u.push(&comFindPage{}) }},
		right: []*softKey{{label: "Enter", fn: func() { p.enter(u) }}},
		hint:  "Tune Freq / Push Enter",
	}
}

// value is the frequency the entry field shows: the autofilled entry, or
// the standby frequency before a key is touched.
func (p *comPage) value(u *Unit) int {
	if p.typed == "" {
		if p.user != nil {
			return p.base
		}
		return u.com.stby
	}
	f, _ := comComplete(p.typed, u.com.spacing833)
	return f
}

// backspace removes the last digit typed; the autofilled leading 1 goes
// with the digit after it.
func (p *comPage) backspace() {
	if n := len(p.typed); n > 0 {
		p.typed = p.typed[:n-1]
		if p.typed == "1" {
			p.typed = ""
		}
	}
}

// xfer makes the entry the active frequency (PG 2-32, GTN PG 3.3 step 4): a
// transfer autofills an unfinished entry first.
func (p *comPage) xfer(u *Unit) {
	if f := p.value(u); p.typed != "" && f > 0 {
		u.setStby(f)
	}
	p.typed = ""
	u.swapCOM()
}

// key adds a digit; one that no channel allows is ignored (PG 2-29). The
// leading 1 is autofilled, so 2-1-5 gives 121.50 (PG 2-30).
func (p *comPage) key(u *Unit, d byte) {
	t := p.typed
	if t == "" && d != '1' {
		t = "1"
	}
	t += string(d)
	if len(t) > 6 {
		return
	}
	if _, ok := comComplete(t, u.com.spacing833); ok {
		p.typed = t
	}
}

func (p *comPage) enter(u *Unit) {
	if p.user != nil {
		if f := p.value(u); f > 0 {
			u.back()
			p.user(f)
		}
		return
	}
	if f := p.value(u); f > 0 && p.typed != "" {
		u.setStby(f)
	}
	u.back()
}

func (p *comPage) push(u *Unit) { p.enter(u) }

// knob tunes the entry: outer MHz, inner channels.
func (p *comPage) knob(u *Unit, k Knob, n int) {
	f := tuneCOM(p.value(u), k == Large, n, u.com.spacing833)
	p.typed = comDigits(f)
}

// geometry (trainer, scaled)
var (
	comXfer  = image.Rect(78, 6, 137, 55)
	comMon   = image.Rect(145, 6, 204, 55)
	comEntry = image.Rect(214, 6, 404, 55)
	comBksp  = image.Rect(412, 6, 472, 55)
	comVol   = image.Rect(78, 118, 137, 171)
	comKeyX  = [5]int{176, 243, 311, 378, 445}
	comKeyY  = [2]int{89, 146}
)

const comKeyR = 27

func (p *comPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	if u.model == GTN635 {
		p.drawGTN(u, c, r)
		return
	}
	c.Fill(r, black)
	u.drawKey(c, comXfer, &softKey{label: "XFER", fn: func() { p.xfer(u) }})
	u.drawKey(c, comMon, &softKey{label: "MON", fn: func() { u.com.mon = !u.com.mon }})
	ind := image.Rect(comMon.Min.X+12, comMon.Max.Y-8, comMon.Max.X-12, comMon.Max.Y-5)
	if u.com.mon {
		c.Fill(ind, green)
	} else {
		c.Fill(ind, dim)
	}
	// entry field: typed digits white, autofill muted (PG 2-29)
	c.FillRound(comEntry, 3, entryBg)
	f := p.value(u)
	s := fmtCOM(f)
	tx := comEntry.Min.X + (comEntry.Dx()-gfx.TextW(s, gfx.Value))/2
	ty := comEntry.Min.Y + (comEntry.Dy()-gfx.LineH(gfx.Value))/2
	if p.typed == "" {
		c.Fill(image.Rect(tx-2, ty+3, tx+gfx.TextW(s, gfx.Value)+2, ty+gfx.LineH(gfx.Value)-2), cyan)
		c.Text(tx, ty, s, black, gfx.Value)
	} else {
		// split s where the typed digits end ('.' after the third)
		n := len(p.typed)
		cut := n
		if n > 3 {
			cut = n + 1
		}
		cut = min(cut, len(s))
		c.Text(tx, ty, s[:cut], white, gfx.Value)
		c.Text(tx+gfx.TextW(s[:cut], gfx.Value), ty, s[cut:], dim, gfx.Value)
	}
	u.drawKey(c, comBksp, &softKey{label: "BKSP", fn: p.backspace})
	for i, d := range "1234567890" {
		ctr := image.Pt(comKeyX[i%5], comKeyY[i/5])
		kr := image.Rect(ctr.X-comKeyR, ctr.Y-comKeyR, ctr.X+comKeyR, ctr.Y+comKeyR)
		c.FillRoundGrad(kr, comKeyR, keyTop, keyBot)
		c.RoundRect(kr, comKeyR, 1, keyRim)
		c.TextC(ctr.X, ctr.Y-gfx.LineH(gfx.Value)/2, string(d), white, gfx.Value)
		d := byte(d)
		u.hit(kr, func() { p.key(u, d) })
	}
	drawKeyFace(c, comVol, false)
	c.TextC(comVol.Min.X+comVol.Dx()/2, comVol.Min.Y+4, "VOL", white, gfx.Body)
	c.TextC(comVol.Min.X+comVol.Dx()/2, comVol.Min.Y+24, fmt.Sprintf("%d%%", u.com.vol), cyan, gfx.Body)
	u.hit(comVol, func() { u.gnc.focus = focusVol })
}

// ---- COM frequency search (PG 2-33) ----

// comFindPage lists frequencies to load into standby: the nearest
// airports' frequencies, the recent frequencies and those of the flight
// plan's airports (tabs on the left, as the trainer shows them).
type comFindPage struct {
	tab int // 0 nearest, 1 recent, 2 flight plan
	top int
}

func (p *comFindPage) title() string { return "Find" }

func (p *comFindPage) keys(u *Unit) frameKeys {
	return frameKeys{hint: ""}
}

type comFreqRow struct {
	ident, name string
	khz         int
}

func (p *comFindPage) rows(u *Unit) []comFreqRow {
	var out []comFreqRow
	addApt := func(w *navdb.Waypoint) {
		for _, f := range w.Freqs {
			k := int(f.MHz*1000 + 0.5)
			if k >= comLoKHz && k <= comHiKHz+15 {
				out = append(out, comFreqRow{ident: w.Ident, name: f.Type, khz: k})
			}
		}
	}
	switch p.tab {
	case 0:
		for _, n := range u.nearest[navdb.Airport] {
			addApt(n.W)
		}
	case 1:
		for _, k := range u.com.recent {
			out = append(out, comFreqRow{name: "Recent", khz: k})
		}
	case 2:
		if fp := u.Nav.Plan(); fp != nil {
			seen := map[*navdb.Waypoint]bool{}
			for _, w := range fp.Waypoints {
				if w.Kind == navdb.Airport && !seen[w] {
					seen[w] = true
					addApt(w)
				}
			}
		}
	}
	return out
}

const comFindRows = 4

func (p *comFindPage) knob(u *Unit, k Knob, n int) {
	p.top = clamp(p.top+n, 0, max(0, len(p.rows(u))-comFindRows))
}

func (p *comFindPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	tabs := []string{"Nearest\nAirports", "Recent", "Flight\nPlan"}
	for i, t := range tabs {
		tr := image.Rect(r.Min.X+4, r.Min.Y+4+i*57, r.Min.X+86, r.Min.Y+57+i*57)
		drawKeyFace(c, tr, i == p.tab)
		col := white
		if i == p.tab {
			col = black
		}
		drawCaption(c, tr, t, col, gfx.Label)
		i := i
		u.hit(tr, func() { p.tab, p.top = i, 0 })
	}
	rows := p.rows(u)
	p.top = clamp(p.top, 0, max(0, len(rows)-comFindRows))
	lr := image.Rect(r.Min.X+92, r.Min.Y+4, r.Max.X-4, r.Max.Y-4)
	if len(rows) == 0 {
		drawCaption(c, lr, "No frequencies", label, gfx.Body)
		return
	}
	h := lr.Dy() / comFindRows
	for i := 0; i < comFindRows && p.top+i < len(rows); i++ {
		row := rows[p.top+i]
		rr := image.Rect(lr.Min.X, lr.Min.Y+i*h, lr.Max.X, lr.Min.Y+(i+1)*h-3)
		drawKeyFace(c, rr, false)
		c.Text(rr.Min.X+8, rr.Min.Y+(rr.Dy()-gfx.LineH(gfx.Body))/2, row.ident, cyan, gfx.Body)
		c.Text(rr.Min.X+80, rr.Min.Y+(rr.Dy()-gfx.LineH(gfx.Body))/2, truncate(row.name, gfx.Body, 140), white, gfx.Body)
		c.TextR(rr.Max.X-8, rr.Min.Y+(rr.Dy()-gfx.LineH(gfx.Body))/2, fmtCOM(row.khz), green, gfx.Body)
		k := row.khz
		u.hit(rr, func() {
			u.setStby(k)
			u.back() // Find
			u.back() // COM Standby
		})
	}
}

func (p *comFindPage) drag(u *Unit, x, y, dx, dy int) {
	if dy <= -20 {
		p.knob(u, Small, 1)
	} else if dy >= 20 {
		p.knob(u, Small, -1)
	}
}

// ---- tile menus ----

// GNC menus, in the trainer's order. Tiles the GNC has but fshub does not
// yet implement open the "not available" page.
var (
	gncHomeTiles = []tile{
		{"Map", iconMap, func(*Unit) page { return &mapPage{} }, false},
		{"Traffic", iconTraffic, func(*Unit) page { return &trafficPage{sel: -1} }, false},
		{"Terrain", iconTerrain, func(*Unit) page { return &terrainPage{} }, false},
		{"FIS-B\nWeather", iconWeather, func(*Unit) page { return &weatherPage{} }, false},
		{"Nearest", iconNearest, func(*Unit) page { return gncNearestMenu() }, false},
		{"Flight\nPlan", iconFPL, func(*Unit) page { return newFPLPage() }, false},
		{"PROC", iconProc, func(*Unit) page { return &procMainPage{} }, false},
		{"Waypoint\nInfo", iconWptInfo, func(*Unit) page { return gncWptMenu() }, false},
		{"Utilities", iconUtilities, func(*Unit) page { return gncUtilMenu() }, false},
		{"System", iconSystem, func(*Unit) page { return gncSysMenu() }, false},
	}
	gncNearestTiles = []tile{
		nearestTiles[0], nearestTiles[1], nearestTiles[2], nearestTiles[3], nearestTiles[4],
		nearestTiles[5], nearestTiles[6],
		{"ARTCC", iconFreq, func(*Unit) page { return newNearestFreq(freqARTCC) }, false},
		{"FSS", iconFreq, func(*Unit) page { return newNearestFreq(freqFSS) }, false},
		{"WX FREQ", iconFreq, func(*Unit) page { return newNearestFreq(freqWX) }, false},
	}
	gncWptTiles = []tile{
		{"Airport", iconAirport, func(u *Unit) page { return newGNCWpt(u, navdb.Airport, u.wptDefault(navdb.Airport)) }, false},
		{"INT", iconInt, func(u *Unit) page { return newGNCWpt(u, navdb.Intersection, u.wptDefault(navdb.Intersection)) }, false},
		{"VOR", iconVOR, func(u *Unit) page { return newGNCWpt(u, navdb.VOR, u.wptDefault(navdb.VOR)) }, false},
		wptTiles[3], // VRP: not in fshub's data
		{"NDB", iconNDB, func(u *Unit) page { return newGNCWpt(u, navdb.NDB, u.wptDefault(navdb.NDB)) }, false},
		{"User WPT", iconUser, gncUserWptOpen, false},
		{"Create WPT", iconUser, func(u *Unit) page { return newUserWptPage(u, u.state.Pos) }, false},
	}
	gncUtilTiles = []tile{
		{"VCALC", iconVNAV, func(*Unit) page { return &vcalcPage{} }, false},
		{"Fuel\nPlanning", iconFuel, func(u *Unit) page { return newTripPage(u, true) }, false},
		{"DALT / TAS /\nWinds", iconDALT, func(*Unit) page { return &daltPage{} }, false},
		{"RAIM\nPrediction", iconRAIM, func(u *Unit) page { return newRAIMPage(u) }, false},
		{"Clock /\nTimers", iconTimer, func(*Unit) page { return &timersPage{} }, false},
		{"Scheduled\nMessages", iconSched, func(*Unit) page { return &schedPage{} }, false},
		{"Logs", iconLogs, func(*Unit) page { return &logsPage{} }, false},
	}
	gncSysTiles = []tile{
		{"System\nStatus", iconSystem, func(*Unit) page { return &sysStatusPage{} }, false},
		{"GPS\nStatus", iconRAIM, func(*Unit) page { return &gpsStatusPage{} }, false},
		{"GDL 88\nStatus", iconLogs, func(*Unit) page { return &gdlStatusPage{} }, false},
		{"Setup", iconSystem, func(*Unit) page { return &gncSetupPage{} }, false},
		{"Page\nShortcuts", iconMenu, func(*Unit) page { return &shortcutsPage{} }, false},
		{"Airspace\nAlerts", iconAirspace, func(*Unit) page { return &airAlertsPage{} }, false},
		{"Units", iconDALT, func(*Unit) page { return &unitsPage{} }, false},
		{"Backlight", iconClean, nil, false},
		{"Connext\nSetup", iconFreq, nil, false},
		// fshub addition: the simulator output settings (the GTN's External LRUs)
		{"Sim\nOutput", iconLogs, func(*Unit) page { return &simOutPage{} }, false},
	}
)

func gncNearestMenu() page {
	return &gncMenu{name: "Nearest", ic: iconNearest, tiles: gncNearestTiles}
}
func gncWptMenu() page { return &gncMenu{name: "Waypoint Info", ic: iconWptInfo, tiles: gncWptTiles} }
func gncUtilMenu() page {
	return &gncMenu{name: "Utilities", ic: iconUtilities, tiles: gncUtilTiles}
}
func gncSysMenu() page { return &gncMenu{name: "System", ic: iconSystem, tiles: gncSysTiles} }

// gncMenu is a page of tiles in two rows: the first row holds half the
// tiles (rounded up), the second the rest, centred (trainer).
type gncMenu struct {
	name  string
	ic    icon
	tiles []tile
	home  bool
}

func (p *gncMenu) title() string { return p.name }

func (p *gncMenu) keys(u *Unit) frameKeys { return frameKeys{noBack: p.home} }

// gncTileRect is tile i of n in the main area r.
func gncTileRect(r image.Rectangle, i, n int) image.Rectangle {
	const gap, top, rowH, rowGap = 6, 5, 80, 6
	perRow := (n + 1) / 2
	if n > 10 {
		perRow = 5
	}
	w := (r.Dx() - 12 - gap*(perRow-1)) / perRow
	row, col := i/perRow, i%perRow
	inRow := min(perRow, n-row*perRow)
	x0 := r.Min.X + 6 + (perRow-inRow)*(w+gap)/2
	x := x0 + col*(w+gap)
	y := r.Min.Y + top + row*(rowH+rowGap)
	return image.Rect(x, y, x+w, y+rowH)
}

func (p *gncMenu) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	n := len(p.tiles)
	for i, t := range p.tiles {
		tr := gncTileRect(r, i, n)
		drawKeyFace(c, tr, false)
		lines := len(splitLines(t.label))
		lh := gfx.LineH(gfx.Body)
		iconBottom := tr.Max.Y - 4 - lh*lines
		drawIcon(c, t.icon, image.Rect(tr.Min.X+10, tr.Min.Y+5, tr.Max.X-10, iconBottom-1), false)
		drawCaption(c, image.Rect(tr.Min.X, iconBottom, tr.Max.X, tr.Max.Y-3), t.label, white, gfx.Body)
		open, lbl := t.open, t.label
		if open == nil {
			open = func(*Unit) page { return &unavailablePage{name: lbl} }
		}
		u.hit(tr, func() { u.push(open(u)) })
	}
}
