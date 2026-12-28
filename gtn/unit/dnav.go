package unit

import (
	"image"
	"math"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- Default Navigation page ----

// dnavPage: six user fields, the from / to / next strip, a CDI and the OBS
// key (trainer layout). Menu opens the Default Navigation Menu window:
// Configure User Fields and Restore Defaults (PG 1.11.1, trainer).
// Configure User Fields turns the fields into keys; each opens Select User
// Field. Back leaves configuring. Touching a field otherwise does nothing,
// unless it is a function or page key (trainer).
type dnavPage struct {
	menu   bool // Default Navigation Menu window shown
	config bool // configuring the user fields
	timer  bool // Generic Timer Controls window shown
}

func (p *dnavPage) title() string { return "Default Navigation" }

func (p *dnavPage) keys(u *Unit) frameKeys {
	switch {
	case p.menu:
		return frameKeys{back: &softKey{label: "Back", icon: iconBack, fn: func() { p.menu = false }}}
	case p.config:
		return frameKeys{back: &softKey{label: "Back", icon: iconBack, fn: func() { p.config = false }}}
	case p.timer:
		return frameKeys{back: &softKey{label: "Back", icon: iconBack, fn: func() { p.timer = false }}}
	}
	return frameKeys{
		menu: &softKey{label: "Menu", icon: iconMenu, fn: func() { p.menu = true }},
		// trainer: Back from the map returns here
		right: []*softKey{{label: "Map", icon: iconMap, fn: func() { u.push(&mapPage{}) }}},
	}
}

// ufKind is what a Default Navigation user field shows.
type ufKind uint8

const (
	ufData ufKind = iota // a data field
	ufFunc               // a function key (top row only)
	ufPage               // a page shortcut key (top row only)
	ufOff                // nothing
)

// userField is a Default Navigation field: data, a function key, a page
// key, or off (PG 1.11.1).
type userField struct {
	kind ufKind
	f    field // ufData
	n    int   // ufFunc: dnavFuncs index; ufPage: dnavPages index
}

// defaultDNavFields are the factory fields (trainer Restore Defaults).
var defaultDNavFields = [6]userField{{f: fDIS}, {f: fDTK}, {f: fBRG}, {f: fGS}, {f: fTRK}, {f: fETE}}

// dnavData is the Data list of Select User Field, in the trainer's order.
var dnavData = []struct {
	short, long string
	f           field
	off         bool // greyed out on the trainer (no air data)
}{
	{"ACTV WPT", "Active Waypoint", fACTV, false},
	{"BRG", "Bearing to Waypoint", fBRG, false},
	{"D/B APT", "DIS/BRG from Dest APT", fDBAPT, false},
	{"DIS", "Distance to Waypoint", fDIS, false},
	{"DIS to Dest", "DIS to Destination", fDISD, false},
	{"DTK", "Desired Track", fDTK, false},
	{"ESA", "Enroute Safe Altitude", fESA, false},
	{"ETA", "Estimated Time of Arrival", fETA, false},
	{"ETA at Dest", "ETA at Destination", fETAD, false},
	{"ETE", "Estimated Time Enroute", fETE, false},
	{"ETE to Dest", "ETE to Destination", fETED, false},
	{"Fuel Flow", "Total Fuel Flow", fFuelFlow, false},
	{"GS", "GPS Ground Speed", fGS, false},
	{"GSL", "GPS Altitude", fGSL, false},
	{"Generic Timer", "Timer Display", fGenTimer, false},
	{"MSA", "Minimum Safe Altitude", fMSA, false},
	{"OAT (static)", "Static Air TEMP", fOATs, false},
	{"OAT (total)", "Total Air TEMP", fOATt, false},
	{"TKE", "Track Angle Error", fTKE, false},
	{"TRK", "Track", fTRK, false},
	{"Time", "Current Time", fTime, false},
	{"Time to TOD", "Time to Top of Descent", fTOD, false},
	{"Trip Timer", "Timer Display", fTripTimer, false},
	{"VSR", "Vertical Speed Required", fVSR, false},
	{"Wind", "Wind Speed and Direction", fWind, true},
	{"XTK", "Cross Track Error", fXTK, false},
}

// dnavFuncs is the Function list (trainer).
var dnavFuncs = []struct{ long, key string }{
	{"Generic Timer Controls", "GEN Timer"},
	{"OBS/Suspend/Unsuspend Button", "OBS"},
	{"TAWS Inhibit", "TAWS Inhibit"},
}

const (
	dfnTimer = iota
	dfnOBS
	dfnTAWS
)

// dnavPages is the Page list (trainer). open is nil where fshub has no such
// page; the key then says so.
var dnavPages = []struct {
	short, long, key string
	ic               icon
	open             func(u *Unit) page
}{
	{"DFLT NAV", "Default Navigation", "Default NAV", iconDNav, nil},
	{"Flight Plan", "Flight Plan Page", "Flight Plan", iconFPL, func(*Unit) page { return newFPLPage() }},
	{"Map", "Map Page", "Map", iconMap, func(*Unit) page { return &mapPage{} }},
	{"Nearest", "Nearest Page", "Nearest", iconNearest, func(*Unit) page { return &nearestMenu{} }},
	{"NEAR APT", "Nearest Airport Page", "Nearest Airport", iconAirport, func(*Unit) page { return &nearestList{kind: navdb.Airport} }},
	{"PROC", "Procedures Page", "PROC", iconProc, func(*Unit) page { return &procMainPage{} }},
	{"Approach", "Approach Page", "Approach", iconProc, func(u *Unit) page { return newProcSel(u, navdb.Approach) }},
	{"Arrival", "Arrival Page", "Arrival", iconProc, func(u *Unit) page { return newProcSel(u, navdb.Arrival) }},
	{"Departure", "Departure Page", "Departure", iconProc, func(u *Unit) page { return newProcSel(u, navdb.Departure) }},
	{"Services", "Services Page", "Services", iconServices, nil},
	{"Backlight", "Backlight Page", "Backlight", iconClean, nil},
	{"Traffic", "Traffic Page", "Traffic", iconTraffic, nil},
	{"Terrain", "Terrain Page", "Terrain", iconTerrain, func(*Unit) page { return &terrainPage{} }},
	{"Utilities", "Utilities Page", "Utilities", iconUtilities, func(*Unit) page { return &utilMenu{} }},
	{"Checklist", "Checklist Page", "Checklist", iconChecklist, nil},
	{"Fuel PLAN", "Fuel Planning Page", "Fuel Planning", iconFuel, func(u *Unit) page { return newTripPage(u, true) }},
	{"SCHED MSG", "Scheduled Messages", "Scheduled Messages", iconSched, func(*Unit) page { return &schedPage{} }},
	{"Trip PLAN", "Trip Planning Page", "Trip Planning", iconTrip, func(u *Unit) page { return newTripPage(u, false) }},
	{"VNAV", "VNAV Page", "VNAV", iconVNAV, func(*Unit) page { return &vnavPage{} }},
	{"WPT INFO", "Waypoint Information", "Waypoint Info", iconWptInfo, func(*Unit) page { return &wptMenu{} }},
	{"Weather", "Weather Page", "Weather", iconWeather, nil},
	{"CNXT WX", "Connext WX Page", "Connext WX", iconWeather, nil},
	{"FIS-B WX", "FIS-B Weather Page", "FIS-B WX", iconWeather, nil},
	{"Stormscope", "Stormscope Page", "Stormscope", iconWeather, nil},
	{"SiriusXM WX", "SiriusXM WX Page", "SiriusXM WX", iconWeather, nil},
}

// Default Navigation geometry (trainer, scaled)
var (
	dnavX       = [3]int{141, 273, 404}
	dnavY       = [2]int{29, 92}
	dnavStrip   = image.Rect(72, 144, 474, 175)
	dnavCDI     = image.Rect(156, 198, 396, 226)
	dnavOBS     = image.Rect(398, 181, 468, 244)
	dnavCfgWin  = image.Rect(75, 25, 472, 172) // the fields while configuring
	dnavMenuWin = image.Rect(70, 133, 479, 245)
	dnavCfgKey  = image.Rect(134, 168, 262, 236) // Configure User Fields
	dnavDefKey  = image.Rect(286, 168, 414, 236) // Restore Defaults
	dnavTimeWin = image.Rect(98, 72, 446, 188)
	dnavTimeKey = [3]image.Rectangle{image.Rect(118, 111, 206, 174), image.Rect(228, 111, 316, 174), image.Rect(339, 111, 427, 174)}
)

// dnavFieldKey is field i's key: while configuring, or (top row) a function
// or page key.
func dnavFieldKey(i int, config bool) image.Rectangle {
	x := dnavX[i%3]
	if config {
		y := [2]int{33, 104}[i/3]
		return image.Rect(x-60, y, x+63, y+62)
	}
	return image.Rect(x-60, 23, x+62, 86)
}

func (p *dnavPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	if p.menu {
		u.drawBehind(c, r, func() { p.drawPage(u, c, r) })
		p.drawMenu(u, c)
		return
	}
	if p.timer {
		u.drawBehind(c, r, func() { p.drawPage(u, c, r) })
		p.drawTimer(u, c)
		return
	}
	p.drawPage(u, c, r)
}

func (p *dnavPage) drawPage(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconDNav, "Default Navigation")
	if p.config {
		// trainer: the title dims and the fields sit in a dark window
		c.Shade(image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+24), shadeBehind)
		c.FillRound(dnavCfgWin, 6, colorRGBA(16, 20, 26))
		c.RoundRect(dnavCfgWin, 6, 1, keyRim)
	}
	for i := range u.dnavFields {
		p.drawField(u, c, i)
	}
	if !p.config {
		p.drawStrip(u, c)
	}
	drawCDI(u, c, dnavCDI)
	p.drawOBS(u, c)
	if p.config {
		c.Shade(image.Rect(dnavCDI.Min.X, dnavCDI.Min.Y, dnavOBS.Max.X, dnavOBS.Max.Y), shadeBehind)
	}
}

// drawField draws user field i.
func (p *dnavPage) drawField(u *Unit, c *gfx.Canvas, i int) {
	uf := u.dnavFields[i]
	x, y := dnavX[i%3], dnavY[i/3]
	if p.config {
		kr := dnavFieldKey(i, true)
		drawKeyFace(c, kr, false)
		switch uf.kind {
		case ufData:
			c.TextC(x, kr.Min.Y+4, uf.f.label(), cyan, gfx.Label)
			num, unit := uf.f.value(u)
			drawValueUnit(c, x, kr.Min.Y+22, num, unit, white, gfx.Value, 1)
		case ufFunc, ufPage:
			p.drawFuncFace(u, c, kr, uf, true)
		}
		top := i < 3
		u.hit(kr, func() { u.push(newUserFieldPage(&u.dnavFields[i], top)) })
		return
	}
	switch uf.kind {
	case ufData:
		c.TextC(x, y, uf.f.label(), label, gfx.Label)
		num, unit := uf.f.value(u)
		drawValueUnit(c, x, y+17, num, unit, white, gfx.Value, 1)
	case ufFunc, ufPage:
		kr := dnavFieldKey(i, false)
		drawKeyFace(c, kr, false)
		if fn := p.drawFuncFace(u, c, kr, uf, false); fn != nil {
			u.hit(kr, fn)
		}
	}
}

// drawFuncFace draws a function or page key's face and returns what
// touching it does (nil when unavailable). Captions are cyan while
// configuring (trainer).
func (p *dnavPage) drawFuncFace(u *Unit, c *gfx.Canvas, kr image.Rectangle, uf userField, config bool) func() {
	cx := kr.Min.X + kr.Dx()/2
	capCol := colorT(white)
	if config {
		capCol = cyan
	}
	if uf.kind == ufPage {
		pg := dnavPages[uf.n]
		col := capCol
		if pg.open == nil && !config {
			col = dim
		}
		drawIcon(c, pg.ic, image.Rect(cx-16, kr.Min.Y+6, cx+16, kr.Max.Y-24), pg.open == nil && !config)
		c.TextC(cx, kr.Max.Y-gfx.LineH(gfx.Body)-3, truncate(pg.key, gfx.Body, kr.Dx()-6), col, gfx.Body)
		if pg.open == nil {
			return func() { u.push(&unavailablePage{name: pg.key}) }
		}
		open := pg.open
		return func() { u.push(open(u)) }
	}
	switch uf.n {
	case dfnTimer:
		lc := colorT(label)
		if config {
			lc = cyan
		}
		c.TextC(cx, kr.Min.Y+4, "GEN Timer", lc, gfx.Body)
		drawValueUnit(c, cx, kr.Min.Y+24, fmtTimer(u.timers.generic(u.now())), "", white, gfx.Value, 1)
		return func() { p.timer = true }
	case dfnOBS:
		// trainer: the key is dim while OBS is not available
		off := !u.sol.Active && !config
		col := capCol
		if off {
			col = dim
		}
		obsOn, _ := u.Nav.OBS()
		if obsOn && !config {
			drawKeyFace(c, kr, true)
			col = black
		}
		cy := kr.Min.Y + 20
		c.Ring(cx, cy, 11, 1, col)
		c.HLine(cx-14, cx+14, cy, col)
		c.VLine(cx, cy-14, cy+14, col)
		c.TextC(cx, kr.Max.Y-gfx.LineH(gfx.Body)-3, "OBS", col, gfx.Body)
		if off {
			return nil
		}
		return func() {
			u.Nav.PressOBS()
			u.recompute()
		}
	case dfnTAWS:
		col := capCol
		if u.terr.inhibit && !config {
			drawKeyFace(c, kr, true)
			col = black
		}
		drawCaption(c, kr, "TAWS\nInhibit", col, gfx.Body)
		return func() { u.terr.inhibit = !u.terr.inhibit }
	}
	return nil
}

// drawStrip is the from -> to -> next strip.
func (p *dnavPage) drawStrip(u *Unit, c *gfx.Canvas) {
	c.FillRound(dnavStrip, 5, black)
	c.RoundRect(dnavStrip, 5, 1, keyRim)
	if u.sol.Active && u.Nav.InHold() {
		u.drawHoldStrip(c)
		return
	}
	from, to, next := "______", "______", "______"
	hold := false // the next leg is a hold: its symbol and length
	if u.sol.Active {
		to = u.sol.ToIdent
		if u.sol.FromIdent != "" {
			from = u.sol.FromIdent
		}
		if fp := u.Nav.Plan(); fp != nil {
			if i := u.Nav.ActiveIndex(); i >= 0 && i+1 < len(fp.Waypoints) {
				next = fp.Waypoints[i+1].Ident
				if l := fp.Leg(fp.Waypoints[i+1]); l.IsUserHold() {
					hold, next = true, holdLength(l)
				}
			}
		}
	}
	if u.sol.Active && u.Nav.DirectHold() != nil {
		hold, next = true, u.sol.ToIdent // trainer: the waypoint again, not the length
	}
	cy := dnavStrip.Min.Y + (dnavStrip.Dy()-gfx.LineH(gfx.Body))/2
	w := dnavStrip.Dx() / 3
	direct := u.sol.Active && u.sol.DirectTo
	if !direct {
		c.TextC(dnavStrip.Min.X+w/2, cy, from, white, gfx.Body)
	}
	c.TextC(dnavStrip.Min.X+w+w/2, cy, to, magenta, gfx.Body)
	c.TextC(dnavStrip.Min.X+2*w+w/2, cy, next, white, gfx.Body)
	my := dnavStrip.Min.Y + dnavStrip.Dy()/2
	if direct {
		drawDirectSymbol(c, dnavStrip.Min.X+w, my, 10, magenta)
	} else {
		drawArrow(c, dnavStrip.Min.X+w, my, magenta)
	}
	if hold {
		drawHoldIcon(c, dnavStrip.Min.X+2*w, my, 22, white)
	} else {
		drawArrow(c, dnavStrip.Min.X+2*w, my, white)
	}
}

// drawHoldStrip is the strip while holding: the time on the present straight
// leg, the hold's symbol and waypoint, and the next waypoint (trainer; quick
// reference: "As you fly the holding pattern, a timer appears on the Default
// NAV Page").
func (u *Unit) drawHoldStrip(c *gfx.Canvas) {
	r := dnavStrip
	next := "______"
	if fp := u.Nav.Plan(); fp != nil {
		if i := u.Nav.ActiveIndex(); i >= 0 && i+1 < len(fp.Waypoints) {
			next = fp.Waypoints[i+1].Ident
		}
	}
	w, my := r.Dx()/3, r.Min.Y+r.Dy()/2
	cy := r.Min.Y + (r.Dy()-gfx.LineH(gfx.Body))/2
	c.TextC(r.Min.X+w/2, cy, fmtMMSS(u.sol.HoldTimer), white, gfx.Body)
	drawHoldIcon(c, r.Min.X+w, my, 22, magenta)
	c.TextC(r.Min.X+w+w/2, cy, u.sol.ToIdent, magenta, gfx.Body)
	drawArrow(c, r.Min.X+2*w, my, white)
	c.TextC(r.Min.X+2*w+w/2, cy, next, white, gfx.Body)
}

// drawOBS is the OBS key: toggles OBS / SUSP (guide figure 1-9).
func (p *dnavPage) drawOBS(u *Unit, c *gfx.Canvas) {
	if l := u.obsLabel(); l != "OBS" && u.sol.Active && !p.config {
		u.drawSuspKey(c, dnavOBS, l)
		return
	}
	obsOn, _ := u.Nav.OBS()
	k := &softKey{label: "OBS", disabled: !u.sol.Active || p.config, fn: func() {
		u.Nav.PressOBS()
		u.recompute()
	}}
	drawKeyFace(c, dnavOBS, obsOn)
	col := white
	if k.disabled {
		col = dim
	} else if obsOn {
		col = black
	}
	c.Ring(dnavOBS.Min.X+dnavOBS.Dx()/2, dnavOBS.Min.Y+20, 13, 1, col)
	c.HLine(dnavOBS.Min.X+16, dnavOBS.Max.X-16, dnavOBS.Min.Y+20, col)
	c.VLine(dnavOBS.Min.X+dnavOBS.Dx()/2, dnavOBS.Min.Y+6, dnavOBS.Min.Y+34, col)
	c.TextC(dnavOBS.Min.X+dnavOBS.Dx()/2, dnavOBS.Max.Y-gfx.LineH(gfx.Body)-3, "OBS", col, gfx.Body)
	if !k.disabled {
		u.hit(dnavOBS, k.fn)
	}
}

// drawMenu is the Default Navigation Menu window along the bottom of the
// page (trainer).
func (p *dnavPage) drawMenu(u *Unit, c *gfx.Canvas) {
	wr := dnavMenuWin
	c.FillRound(wr, 8, colorRGBA(16, 20, 26))
	c.RoundRect(wr, 8, 1, keyRim)
	u.block(mainRect)
	c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+8, "Default Navigation Menu", white, gfx.Body)
	u.bigKey(c, dnavCfgKey, &softKey{label: "Configure\nUser Fields", fn: func() { p.menu, p.config = false, true }})
	// trainer: the defaults return at once, without asking
	u.bigKey(c, dnavDefKey, &softKey{label: "Restore\nDefaults", fn: func() {
		u.dnavFields = defaultDNavFields
		p.menu = false
	}})
}

// drawTimer is the Generic Timer Controls window of the GEN Timer key:
// start or stop, reset, and the Flight Timers page (trainer).
func (p *dnavPage) drawTimer(u *Unit, c *gfx.Canvas) {
	wr := dnavTimeWin
	c.FillRound(wr, 8, colorRGBA(16, 20, 26))
	c.RoundRect(wr, 8, 1, keyRim)
	u.block(mainRect)
	c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+8, "Generic Timer Controls", white, gfx.Ident)
	t := &u.timers
	now := u.now()
	kr := dnavTimeKey[0]
	drawKeyFace(c, kr, false)
	lbl := "Start"
	if t.genRunning {
		lbl = "Stop"
	}
	c.Text(kr.Min.X+6, kr.Min.Y+3, lbl, label, gfx.Body)
	if !t.genRunning {
		x, y := float64(kr.Max.X-16), float64(kr.Min.Y+7)
		c.FillPoly([][2]float64{{x, y}, {x + 10, y + 6}, {x, y + 12}}, label)
	}
	drawValueUnit(c, kr.Min.X+kr.Dx()/2, kr.Min.Y+24, fmtTimer(t.generic(now)), "", white, gfx.Value, 1)
	u.hit(kr, func() {
		if t.genRunning {
			t.genAcc += now.Sub(t.genFrom)
			t.genRunning = false
		} else {
			t.genFrom, t.genRunning = now, true
		}
	})
	u.bigKey(c, dnavTimeKey[1], &softKey{label: "Reset\nTimer", fn: func() {
		t.genAcc, t.genFrom = 0, now
	}})
	u.bigKey(c, dnavTimeKey[2], &softKey{label: "Timers\nPage", fn: func() {
		p.timer = false
		u.push(&timersPage{})
	}})
}

// drawArrow draws a small right-pointing arrow centred on (x,y).
func drawArrow(c *gfx.Canvas, x, y int, col colorT) {
	c.ThickLine(x-7, y, x+3, y, 2, col)
	fx, fy := float64(x), float64(y)
	c.FillPoly([][2]float64{{fx + 1, fy - 5}, {fx + 8, fy}, {fx + 1, fy + 5}}, col)
}

// drawCDI draws the horizontal deviation bar: two dots each side of the
// centre, a magenta needle (GPS) and a TO/FROM triangle.
func drawCDI(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.FillRound(r, 6, black)
	c.RoundRect(r, 6, 1, keyRim)
	cx, cy := r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2
	step := r.Dx() / 6
	for i := -2; i <= 2; i++ {
		if i != 0 {
			c.Ring(cx+i*step, cy, 3, 1, white)
		}
	}
	if !u.sol.Active || !u.state.Valid {
		c.FillPoly([][2]float64{{float64(cx), float64(cy - 6)}, {float64(cx + 6), float64(cy)}, {float64(cx), float64(cy + 6)}, {float64(cx - 6), float64(cy)}}, white)
		return
	}
	// needle: +1 full scale right (fly right) = two dots
	d := math.Max(-1.2, math.Min(1.2, u.sol.CDI))
	nx := cx + int(d*float64(2*step))
	c.Fill(image.Rect(nx-2, r.Min.Y+4, nx+2, r.Max.Y-4), magenta)
	// TO / FROM triangle at the centre
	fx, fy := float64(cx), float64(cy)
	switch u.sol.ToFrom {
	case "TO":
		c.FillPoly([][2]float64{{fx - 7, fy + 5}, {fx, fy - 7}, {fx + 7, fy + 5}}, white)
	case "FROM":
		c.FillPoly([][2]float64{{fx - 7, fy - 5}, {fx, fy + 7}, {fx + 7, fy - 5}}, white)
	}
}

// ---- Select User Field ----

// userFieldPage is Select User Field: Data, Function and Page tabs down the
// left, the tab's list beside them, the current choice highlighted and
// centred (trainer, PG 1.11.1). Only the top row of fields takes a function
// or a page (trainer: the tabs are grey for the bottom row). Touching a
// choice sets the field and returns to configuring.
type userFieldPage struct {
	cur      userField       // the field's current choice
	set      func(userField) // stores a choice
	allowFP  bool            // the Function and Page tabs are available
	allowOff bool            // the lists end with OFF
	tab      ufKind          // ufData, ufFunc or ufPage
	top      int
	scroll   dragScroll
}

func newUserFieldPage(target *userField, allowFP bool) *userFieldPage {
	return newUserFieldChooser(*target, allowFP, true, func(uf userField) { *target = uf })
}

// newUserFieldChooser is Select User Field for any field: the Map page's
// corner fields use it with data only (trainer).
func newUserFieldChooser(cur userField, allowFP, allowOff bool, set func(userField)) *userFieldPage {
	p := &userFieldPage{cur: cur, set: set, allowFP: allowFP, allowOff: allowOff, tab: cur.kind}
	if p.tab == ufOff || !allowFP {
		p.tab = ufData
	}
	p.top = max(0, p.selIndex()-1)
	return p
}

func (p *userFieldPage) title() string { return "Select User Field" }

// item is one row of the list.
type ufItem struct {
	text string
	off  bool
	set  userField
}

func (p *userFieldPage) items() []ufItem {
	var out []ufItem
	switch p.tab {
	case ufData:
		for _, d := range dnavData {
			out = append(out, ufItem{d.short + " – " + d.long, d.off, userField{kind: ufData, f: d.f}})
		}
		if p.allowOff {
			out = append(out, ufItem{"OFF – Do Not Display Data Field", false, userField{kind: ufOff}})
		}
	case ufFunc:
		for i, f := range dnavFuncs {
			out = append(out, ufItem{f.long, false, userField{kind: ufFunc, n: i}})
		}
		if p.allowOff {
			out = append(out, ufItem{"OFF – Do Not Display Function Field", false, userField{kind: ufOff}})
		}
	case ufPage:
		for i, pg := range dnavPages {
			// trainer: the page cannot point at itself
			out = append(out, ufItem{pg.short + " – " + pg.long, i == 0, userField{kind: ufPage, n: i}})
		}
		if p.allowOff {
			out = append(out, ufItem{"OFF – Do Not Display Page Field", false, userField{kind: ufOff}})
		}
	}
	return out
}

// selIndex is the current choice's row in the shown tab, or -1.
func (p *userFieldPage) selIndex() int {
	for i, it := range p.items() {
		if it.set == p.cur && it.set.kind != ufOff {
			return i
		}
	}
	return -1
}

func (p *userFieldPage) keys(u *Unit) frameKeys {
	n := len(p.items())
	return frameKeys{right: []*softKey{
		{label: "Up", icon: iconUp, disabled: p.top == 0, fn: func() { p.top = max(0, p.top-2) }},
		{label: "Down", icon: iconDown, disabled: p.top+listRows >= n, fn: func() { p.top = min(n-listRows, p.top+2) }},
	}}
}

func (p *userFieldPage) knob(u *Unit, k Knob, n int) {
	p.top = clamp(p.top+n, 0, max(0, len(p.items())-listRows))
}

func (p *userFieldPage) drag(u *Unit, x, y, dx, dy int) {
	p.top = clamp(p.top-p.scroll.add(dy, listPitch), 0, max(0, len(p.items())-listRows))
}

// Select User Field geometry (trainer, scaled)
var (
	ufFrame = image.Rect(72, 25, 478, 242)
	ufTabs  = [3]image.Rectangle{image.Rect(75, 28, 156, 91), image.Rect(75, 99, 156, 165), image.Rect(75, 174, 156, 239)}
	ufRow   = image.Rect(166, 33, 467, 96)
)

func (p *userFieldPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+4, "Select User Field", white, gfx.Body)
	pale := colorRGBA(214, 236, 250)
	c.FillRound(ufFrame, 8, pale)
	c.FillRound(image.Rect(160, ufFrame.Min.Y+3, ufFrame.Max.X-3, ufFrame.Max.Y-3), 8, black)
	for t, name := range [3]string{"Data", "Function", "Page"} {
		tr, kind := ufTabs[t], ufKind(t)
		switch {
		case kind == p.tab:
			// the open tab joins the list's frame
			c.FillRound(image.Rect(tr.Min.X, tr.Min.Y, 160, tr.Max.Y), 6, pale)
			c.TextC(tr.Min.X+tr.Dx()/2, tr.Min.Y+(tr.Dy()-gfx.LineH(gfx.Body))/2, name, black, gfx.Body)
		case kind != ufData && !p.allowFP:
			c.FillRoundGrad(tr, 6, colorRGBA(100, 112, 124), colorRGBA(62, 72, 84))
			c.TextC(tr.Min.X+tr.Dx()/2, tr.Min.Y+(tr.Dy()-gfx.LineH(gfx.Body))/2, name, colorRGBA(40, 48, 56), gfx.Body)
		default:
			c.FillRoundGrad(tr, 6, colorRGBA(170, 196, 220), colorRGBA(84, 110, 140))
			c.TextC(tr.Min.X+tr.Dx()/2, tr.Min.Y+(tr.Dy()-gfx.LineH(gfx.Body))/2, name, colorRGBA(16, 24, 32), gfx.Body)
			u.hit(tr, func() {
				p.tab = kind
				p.top = max(0, p.selIndex()-1)
			})
		}
	}
	items := p.items()
	p.top = clamp(p.top, 0, max(0, len(items)-listRows))
	sel := p.selIndex()
	for row := 0; row < listRows && p.top+row < len(items); row++ {
		i := p.top + row
		it := items[i]
		kr := ufRow.Add(image.Pt(0, row*listPitch))
		if i == sel {
			c.FillRoundGrad(kr, 5, colorRGBA(30, 140, 160), selTeal)
			c.RoundRect(kr, 5, 1, keyRim)
		} else {
			drawKeyFace(c, kr, false)
		}
		col := colorT(white)
		if it.off {
			col = dim
		}
		c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+(kr.Dy()-gfx.LineH(gfx.Body))/2, truncate(it.text, gfx.Body, kr.Dx()-8), col, gfx.Body)
		if !it.off {
			set := it.set
			u.hit(kr, func() {
				p.set(set)
				u.back()
			})
		}
	}
	if len(items) > listRows {
		track := image.Rect(ufRow.Max.X+2, ufRow.Min.Y, ufRow.Max.X+5, ufRow.Min.Y+listRows*listPitch-6)
		c.Fill(track, colorRGBA(60, 70, 80))
		h := max(8, track.Dy()*listRows/len(items))
		y := track.Min.Y + (track.Dy()-h)*p.top/max(1, len(items)-listRows)
		c.Fill(image.Rect(track.Min.X, y, track.Max.X, y+h), label)
	}
}
