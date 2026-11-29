// Package unit models the GNS 530W-style device: keys and knobs, page
// groups, cursor data entry, COM/VLOC tuning and the screen.
//
// Behaviour is taken from the published 500W pilot guide / quick reference
// and from observing the trainer; see gns/README.md for the clean-room rules.
package unit

import (
	"image"
	"sync"
	"time"

	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/link"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// Screen size of the 530W display (pilot guide: 320 x 234 pixel colour LCD).
const (
	ScreenW = 320
	ScreenH = 234
)

// Key is a bezel key or knob push.
type Key int

const (
	KeyCOMFlip   Key = iota // COM flip-flop (hold: 121.500)
	KeyVLOCFlip             // VLOC flip-flop
	KeyLeftPush             // small left knob push (PUSH C/V): toggle tuning cursor COM/VLOC
	KeyRightPush            // small right knob push (PUSH CRSR): toggle GPS window cursor
	KeyRNGUp                // zoom out
	KeyRNGDown              // zoom in
	KeyDirect               // direct-to
	KeyMENU
	KeyCLR // hold: Default NAV page
	KeyENT
	KeyCDI // toggle GPS / VLOC navigation source
	KeyOBS
	KeyMSG
	KeyFPL
	KeyVNAV
	KeyPROC
	keyCount
)

var keyNames = [...]string{"COMFLIP", "VLOCFLIP", "LEFTPUSH", "RIGHTPUSH", "RNGUP", "RNGDOWN", "DIRECT",
	"MENU", "CLR", "ENT", "CDI", "OBS", "MSG", "FPL", "VNAV", "PROC"}

func (k Key) String() string {
	if k >= 0 && k < keyCount {
		return keyNames[k]
	}
	return "?"
}

// ParseKey returns the key with the given name (as returned by String).
func ParseKey(s string) (Key, bool) {
	for i, n := range keyNames {
		if n == s {
			return Key(i), true
		}
	}
	return 0, false
}

// Knob is one of the four concentric knobs.
type Knob int

const (
	LeftOuter  Knob = iota // COM/VLOC MHz
	LeftInner              // COM/VLOC kHz
	RightOuter             // page group / cursor field
	RightInner             // page in group / character
)

// Group is a main page group selected with the large right knob.
type Group int

const (
	GroupNAV Group = iota
	GroupWPT
	GroupAUX
	GroupNRST
	groupCount
)

func (g Group) String() string { return [...]string{"NAV", "WPT", "AUX", "NRST"}[g] }

// NavSource is the CDI key selection.
type NavSource int

const (
	SourceGPS NavSource = iota
	SourceVLOC
)

func (s NavSource) String() string { return [...]string{"GPS", "VLOC"}[s] }

// page is one screen of the GPS window.
type page interface {
	title() string
	// key handles a key while this page is shown; returns true if consumed.
	key(u *Unit, k Key) bool
	// turn handles the right knobs while the cursor is active.
	turn(u *Unit, k Knob, n int)
	// cursorOn is called when the cursor is activated; returns false if the
	// page has nothing selectable.
	cursorOn(u *Unit) bool
	draw(u *Unit, c *gfx.Canvas, r image.Rectangle)
}

// Unit is one navigator. All exported methods are safe for concurrent use.
type Unit struct {
	mu sync.Mutex

	DB  *navdb.DB
	Nav *nav.Engine
	// Procs holds instrument procedures (from a user-supplied FAA CIFP
	// file); nil leaves the PROC windows empty ("NONE").
	Procs *navdb.ProcDB

	Radio  Radios
	Source NavSource

	// OnRadios, if set, is called (without the lock held) after the pilot
	// changes a frequency, so it can be sent to the simulator.
	OnRadios func(Radios)

	state nav.State
	sol   nav.Solution

	groups   [groupCount][]page
	grp      Group
	pageIdx  [groupCount]int
	overlay  page // FPL, Direct-To, MSG... shown instead of the group page
	cursor   bool
	menu     *menu
	msgs     []string
	msgSeen  int
	navRange int // Default NAV look-ahead range index
	mapRange int // Map page range index

	nearestAt   time.Time
	nearestPos  geo.LatLon
	nearest     map[navdb.Kind][]navdb.Near
	wptSel      map[navdb.Kind]*navdb.Waypoint // WPT pages' selected waypoints
	defaultNav  *defaultNavPage
	pendingCall func()

	catalog     [catalogSize]*nav.FlightPlan // stored flight plans 01..19
	catalogPath string
	userWpts    []*navdb.Waypoint // user waypoints (stored with the catalog)

	startup int // power-up page being shown (startupDone when running)

	declutter  int            // Map page declutter level 0..3
	mapSet     mapSettings    // Map Setup: orientation, auto zoom, symbol ranges (map.go)
	vloc       VLOC           // simulator NAV1 receiver (vloc.go)
	linkStatus string         // simulator output Auto result (AUX Setup 2)
	fplFields  [3]fplField    // Active Flight Plan columns (Change Fields?)
	menuMemo   map[any]string // last highlighted menu item per page (trainer)

	// OnSource, if set, is called (without the lock held) when the CDI key
	// changes the navigation source, so the simulator HSI can follow.
	OnSource func(NavSource)

	vnav  vnavSettings
	fuel  fuelSettings
	trip  tripStats
	setup setupSettings
	terr  terrainState

	airspace    *airspace.Set                          // user-supplied OpenAir data (may be nil)
	airAlerts   []airspace.Alert                       // current alert conditions, most urgent first
	airNotified map[*airspace.Airspace]airspace.Status // last condition a message was given for

	ils ilsState // ILS CDI capture (ilscdi.go)
	efb efbState // EFB flight plan sync (efb.go)
}

// New creates a unit using db for its waypoint data.
func New(db *navdb.DB) *Unit {
	u := &Unit{
		DB:       db,
		Nav:      nav.New(),
		Radio:    Radios{ComActive: 118000, ComStandby: 136975, NavActive: 108000, NavStandby: 117950, ComSel: true},
		nearest:  map[navdb.Kind][]navdb.Near{},
		wptSel:   map[navdb.Kind]*navdb.Waypoint{},
		navRange: 3,
		mapRange: 12,
		vnav:     defaultVNAV(),
		mapSet:   defaultMapSettings(),
		terr:     terrainState{rng: 3}, // 10 NM
		// guide: airspace alert messages are off by default; altitude buffer 200 ft
		// fshub: drive the sim GPS when it takes it, and the CDI course always
		setup:     setupSettings{airBufferFt: 200, simOut: link.Auto, hsiCourse: true},
		fplFields: defaultFPLFields,
		menuMemo:  map[any]string{},
	}
	u.defaultNav = newDefaultNavPage()
	u.groups[GroupNAV] = []page{u.defaultNav, newMapPage(), &navcomPage{}, &terrainPage{}, &satStatusPage{}}
	u.groups[GroupWPT] = []page{
		&aptInfoPage{}, &aptRunwayPage{}, &aptFreqPage{},
		&aptProcPage{kind: navdb.Approach}, &aptProcPage{kind: navdb.Arrival}, &aptProcPage{kind: navdb.Departure},
		&navaidPage{kind: navdb.Intersection}, &navaidPage{kind: navdb.NDB}, &navaidPage{kind: navdb.VOR}, &userPage{},
	}
	// After power-up the trainer shows the Map page (NAV page 2), as the
	// quick reference also states.
	u.pageIdx[GroupNAV] = 1
	u.groups[GroupAUX] = []page{newAuxPlanningPage(), &auxUtilityPage{}, &setupPage{}, &setup2Page{}}
	u.groups[GroupNRST] = []page{
		&nearestPage{kind: navdb.Airport}, &nearestPage{kind: navdb.Intersection},
		&nearestPage{kind: navdb.NDB}, &nearestPage{kind: navdb.VOR}, &nearestPage{kind: navdb.User},
		&nearestAirspacePage{}, // last NRST page (guide)
	}
	return u
}

// Update feeds a new aircraft state (call about once per second or faster).
func (u *Unit) Update(s nav.State) {
	u.mu.Lock()
	u.update(s)
	u.mu.Unlock()
	u.after() // e.g. the ILS CDI capture moving the simulator HSI to NAV1
}

func (u *Unit) update(s nav.State) {
	s.Integrity = u.receiver(s.Integrity) // SBAS Selection all off: no SBAS
	u.state = s
	u.sol = u.Nav.Update(s)
	u.msgs = append(u.msgs, u.Nav.TakeMessages()...) // approach downgraded, loss of integrity
	u.approachCDI()
	u.vnavMessages()
	u.updateTrip(s)
	if s.Valid && (time.Since(u.nearestAt) > time.Second || geo.Distance(s.Pos, u.nearestPos) > 0.5) {
		u.nearestAt = time.Now()
		u.nearestPos = s.Pos
		for _, k := range []navdb.Kind{navdb.Airport, navdb.VOR, navdb.NDB, navdb.Intersection, navdb.User} {
			var filter func(*navdb.Waypoint) bool
			if k == navdb.Airport {
				filter = u.nearestFilter // Setup 2 nearest airport criteria
			}
			u.nearest[k] = u.DB.Nearest(s.Pos, k, 25, 200, filter)
		}
		u.updateAirspace(s)
	}
	u.updateTerrain()
}

// Solution returns the latest navigation solution.
func (u *Unit) Solution() nav.Solution {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.sol
}

// Do runs f with the unit locked, for tests and tools that drive the
// navigation engine directly (load an approach, activate it). f must not
// call the unit's exported methods.
func (u *Unit) Do(f func(e *nav.Engine)) {
	u.mu.Lock()
	f(u.Nav)
	u.mu.Unlock()
	u.after()
}

// Page returns the current page title and group (for tests and the web UI).
func (u *Unit) Page() (group string, title string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	p := u.current()
	if u.overlay != nil {
		return "", p.title()
	}
	return u.grp.String(), p.title()
}

func (u *Unit) current() page {
	if u.overlay != nil {
		return u.overlay
	}
	return u.groups[u.grp][u.pageIdx[u.grp]]
}

func (u *Unit) after() {
	f := u.pendingCall
	u.pendingCall = nil
	if f != nil {
		f()
	}
}

// Press handles a momentary key press.
func (u *Unit) Press(k Key) {
	u.mu.Lock()
	u.press(k)
	u.mu.Unlock()
	u.after()
}

// Hold handles a press-and-hold (about two seconds).
func (u *Unit) Hold(k Key) {
	u.mu.Lock()
	switch {
	case u.startup != startupDone && k != KeyCOMFlip:
		// ignored during power-up
	case k == KeyCLR:
		u.showDefaultNav()
	case k == KeyCOMFlip:
		// emergency channel
		u.Radio.ComActive = 121500
		u.radiosChanged()
	default:
		u.press(k)
	}
	u.mu.Unlock()
	u.after()
}

// Turn rotates a knob n clicks (positive clockwise).
func (u *Unit) Turn(k Knob, n int) {
	if n == 0 {
		return
	}
	u.mu.Lock()
	if u.startup == startupDone || k == LeftOuter || k == LeftInner {
		u.turn(k, n)
	}
	u.mu.Unlock()
	u.after()
}

func (u *Unit) showDefaultNav() {
	u.overlay = nil
	u.menu = nil
	u.cursor = false
	u.grp = GroupNAV
	u.pageIdx[GroupNAV] = 0
}

func (u *Unit) setOverlay(p page) {
	u.menu = nil
	u.cursor = false
	u.overlay = p
	if p != nil && p.cursorOn(u) {
		switch p.(type) {
		case *directPage, *procPage, *obsPage, *mapSetupPage, *closestPage, *ptkPage, *reviewAirspacePage:
			u.cursor = true
		}
	}
}

func (u *Unit) closeOverlay() {
	u.overlay = nil
	u.menu = nil
	u.cursor = false
}

func (u *Unit) press(k Key) {
	if u.startup != startupDone && k != KeyCOMFlip && k != KeyVLOCFlip && k != KeyLeftPush {
		u.startupKey(k)
		return
	}
	// Radio keys work regardless of page.
	switch k {
	case KeyCOMFlip:
		u.Radio.ComActive, u.Radio.ComStandby = u.Radio.ComStandby, u.Radio.ComActive
		u.radiosChanged()
		return
	case KeyVLOCFlip:
		u.Radio.NavActive, u.Radio.NavStandby = u.Radio.NavStandby, u.Radio.NavActive
		u.radiosChanged()
		return
	case KeyLeftPush:
		u.Radio.ComSel = !u.Radio.ComSel
		return
	case KeyCDI:
		u.setSource((u.Source + 1) % 2)
		return
	case KeyOBS:
		u.Nav.PressOBS()
		u.sol = u.Nav.Update(u.state)
		return
	case KeyRNGUp, KeyRNGDown:
		d := 1
		if k == KeyRNGDown {
			d = -1
		}
		if rk, ok := u.current().(rangeKeyer); ok {
			rk.rangeKey(u, d)
		} else if u.overlay == nil && u.grp == GroupNAV && u.pageIdx[GroupNAV] == 1 {
			u.mapRange = clamp(u.mapRange+d, 0, len(mapRanges)-1)
		} else {
			u.navRange = clamp(u.navRange+d, 0, len(navRanges)-1)
		}
		return
	}

	if u.menu != nil {
		u.menuKey(k)
		return
	}

	switch k {
	case KeyDirect:
		if d, ok := u.overlay.(*directPage); ok {
			d.again(u)
			return
		}
		u.setOverlay(newDirectPage(u))
		return
	case KeyFPL:
		if _, ok := u.overlay.(*fplGroup); ok {
			u.closeOverlay()
		} else {
			u.setOverlay(newFPLGroup())
		}
		return
	case KeyMSG:
		if _, ok := u.overlay.(*msgPage); ok {
			u.closeOverlay()
		} else {
			u.msgSeen = len(u.msgs)
			u.setOverlay(&msgPage{})
		}
		return
	case KeyVNAV:
		if _, ok := u.overlay.(*vnavPage); ok {
			u.closeOverlay()
		} else {
			u.setOverlay(&vnavPage{})
		}
		return
	case KeyPROC:
		if _, ok := u.overlay.(*procPage); ok {
			u.closeOverlay()
		} else {
			u.setOverlay(newProcPage(u, navdb.Approach, false))
		}
		return
	}

	p := u.current()
	if k == KeyRightPush {
		if u.cursor {
			u.cursor = false
			p.key(u, KeyRightPush) // let the page cancel edits
		} else if p.cursorOn(u) {
			u.cursor = true
		}
		return
	}
	if p.key(u, k) {
		return
	}
	if k == KeyCLR && u.overlay != nil {
		u.closeOverlay()
	}
}

func (u *Unit) turn(k Knob, n int) {
	switch k {
	case LeftOuter, LeftInner:
		u.Radio.tune(k == LeftOuter, n)
		return
	}
	if u.menu != nil {
		u.menu.move(n)
		return
	}
	if u.cursor {
		u.current().turn(u, k, n)
		return
	}
	if u.overlay != nil {
		if pg, ok := u.overlay.(pager); ok && k == RightInner {
			pg.page(u, n)
		}
		return
	}
	// The large knob selects the group and the small knob the page in it.
	// Neither wraps: they stop at the first and last group or page, and the
	// pilot turns back the other way (observed on the real GNS 530).
	if k == RightOuter {
		u.grp = Group(clamp(int(u.grp)+n, 0, int(groupCount)-1))
		return
	}
	u.pageIdx[u.grp] = clamp(u.pageIdx[u.grp]+n, 0, len(u.groups[u.grp])-1)
}

// AddMessage queues a system message (MSG annunciator flashes until viewed).
func (u *Unit) AddMessage(s string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.msgs = append(u.msgs, s)
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ---- menus ----

// pageMenu is the title of every page options window on the trainer.
const pageMenu = "PAGE MENU"

type menuItem struct {
	label    string
	fn       func()
	disabled bool // shown greyed and skipped by the cursor (trainer)
}

type menu struct {
	title string
	items []menuItem
	sel   int
	top   int // first visible item of a scrolling menu

	// confirmation window (trainer: REMOVE WAYPOINT, DELETE FLIGHT PLAN,
	// ACTIVATE LEG): body text above the items, which sit on one line
	// ("Yes? or No?", or a lone "Activate?" at the right)
	confirm bool
	body    []string
	leg     [2]string // ACTIVATE LEG: from -> to, drawn with a magenta arrow

	owner page // the page a PAGE MENU belongs to (cursor memory)
}

// openMenu opens a menu with the cursor on the first available item. A
// PAGE MENU reopens on the item last highlighted on that page, as long as
// the page stays up (trainer: reopening the FPL page starts afresh).
func (u *Unit) openMenu(title string, items ...menuItem) {
	m := &menu{title: title, items: items}
	m.sel = -1
	m.move(1)
	if m.sel < 0 {
		m.sel = 0
	}
	if title == pageMenu {
		m.owner = u.current()
		if last, ok := u.menuMemo[m.owner]; ok {
			for i, it := range items {
				if it.label == last && !it.disabled {
					m.sel = i
				}
			}
		}
	}
	u.menu = m
}

// closeMenu remembers the highlighted item of a PAGE MENU.
func (u *Unit) closeMenu() {
	if m := u.menu; m != nil && m.owner != nil && m.sel < len(m.items) {
		u.menuMemo[m.owner] = m.items[m.sel].label
	}
	u.menu = nil
}

// move steps the cursor n items, skipping unavailable ones.
func (m *menu) move(n int) {
	step := 1
	if n < 0 {
		step, n = -1, -n
	}
	for ; n > 0; n-- {
		for i := m.sel + step; i >= 0 && i < len(m.items); i += step {
			if !m.items[i].disabled {
				m.sel = i
				break
			}
		}
	}
}

// openConfirm shows a trainer confirmation window: title, body lines and
// "Yes? or No?" with Yes highlighted.
func (u *Unit) openConfirm(title string, body []string, yes func()) {
	u.openMenu(title, menuItem{label: "Yes?", fn: yes}, menuItem{label: "No?"})
	u.menu.confirm, u.menu.body = true, body
}

// openActivateLeg shows the ACTIVATE LEG window ("Fly Leg", from -> to,
// "Activate?"), used by the FPL menu and by pressing direct-to twice.
func (u *Unit) openActivateLeg(from, to string, activate func()) {
	u.openMenu("ACTIVATE LEG", menuItem{label: "Activate?", fn: activate})
	u.menu.confirm, u.menu.body, u.menu.leg = true, []string{"Fly Leg"}, [2]string{from, to}
}

func (u *Unit) menuKey(k Key) {
	switch k {
	case KeyENT:
		m := u.menu
		if m.sel < len(m.items) && m.items[m.sel].disabled {
			return
		}
		u.closeMenu()
		if m.sel < len(m.items) && m.items[m.sel].fn != nil {
			m.items[m.sel].fn()
		}
	case KeyCLR, KeyMENU:
		u.closeMenu()
	}
}

func confirmItems(yes func()) []menuItem {
	return []menuItem{{label: "Yes?", fn: yes}, {label: "No?"}}
}
