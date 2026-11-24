// Package unit models a GTN 625-style touchscreen GPS navigator: the HOME
// and Direct-To keys, the dual concentric knob, touch keys and pages, and
// the 600 x 266 screen.
//
// Behaviour is taken from the published GTN 625/635/650 Pilot's Guide and
// Cockpit Reference Guide and from observing the trainer; see gtn/README.md
// for the clean-room rules (the same as gns/README.md). The navigation
// engine, databases and simulator output are shared with the GNS
// (gns/nav, gns/navdb, gns/link).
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
	"github.com/irai/fshub/gns/terrain"
)

// Screen size (pilot's guide 1.3: "600 x 266 pixel, 4.9 inch diagonal").
const (
	ScreenW = 600
	ScreenH = 266
)

// Key is a bezel key or a knob push.
type Key int

const (
	KeyHome   Key = iota // HOME (hold: Default Navigation page)
	KeyDirect            // Direct-To
	KeyPush              // small right knob push (function shown in the hint)
	keyCount
)

var keyNames = [...]string{"HOME", "DIRECT", "PUSH"}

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

// Knob is one of the two concentric right knobs.
type Knob int

const (
	Large Knob = iota // outer
	Small             // inner
)

// page is one screen of the main area.
type page interface {
	title() string
	// draw paints the main area and registers its touch targets (u.hit).
	draw(u *Unit, c *gfx.Canvas, r image.Rectangle)
	// keys are the page's frame keys and knob hint.
	keys(u *Unit) frameKeys
}

// Optional page behaviour.
type (
	knobber interface{ knob(u *Unit, k Knob, n int) }
	pusher  interface{ push(u *Unit) }
	// dragger pans maps and scrolls lists: (x,y) is the touch point, (dx,dy)
	// how far it moved since the last call.
	dragger interface {
		drag(u *Unit, x, y, dx, dy int)
	}
)

// softKey is a touch key in the left column or the lower right corner.
type softKey struct {
	label    string
	icon     icon
	fn       func()
	disabled bool
}

// frameKeys are the keys a page puts around the main area.
type frameKeys struct {
	menu   *softKey   // left column, top slot (Menu, Find, Remove...)
	back   *softKey   // left column, bottom slot; nil = Back
	noBack bool       // Home: the bottom slot is empty
	right  []*softKey // lower right corner: one wide key or two keys
	hint   string     // knob function, lower right of the screen
	xpdr   *softKey   // replaces the XPDR window (the XPDR page's IDENT)
}

// hit is a touch target registered while drawing.
type hit struct {
	r  image.Rectangle
	fn func()
}

// Unit is one navigator. All exported methods are safe for concurrent use.
type Unit struct {
	mu sync.Mutex

	DB  *navdb.DB
	Nav *nav.Engine
	// Procs holds instrument procedures (not used by this slice yet).
	Procs *navdb.ProcDB

	state nav.State
	sol   nav.Solution

	stack []page // stack[0] is Home
	home  *homePage
	hits  []hit

	nearestAt  time.Time
	nearestPos geo.LatLon
	nearest    map[navdb.Kind][]navdb.Near

	mapRange   int       // Map page range index (mapRanges)
	mapOrient  int       // orientTrackUp (trainer default) or orientNorthUp
	mapFields  [4]field  // Map page corner fields
	dnavFields [6]field  // Default Navigation fields
	barFields  [2]field  // data fields in the right column
	xpdrCode   string    // simulator transponder code ("" unknown)
	xpdrMode   string    // STBY, ON, ALT, GND, OFF
	msgs       []string  // system messages
	msgSeen    int       // messages already viewed
	linkMode   link.Mode // simulator output mode
	linkStatus string    // simulator output Auto result
	pending    []func()  // calls made after the lock is released

	wptSel map[navdb.Kind]*navdb.Waypoint // last waypoint viewed per Waypoint Info type

	// Utilities
	now     func() time.Time // clock (tests replace it)
	timers  flightTimers
	sched   []*schedMsg
	trip    tripInputs
	dalt    daltInputs
	terrain *terrain.DB // terrain tiles (Terrain page, map layer, ESA), or nil

	setup setupSettings // System - Setup

	xpdrCtl XPDRControl // sends XPDR changes to the simulator

	terr        terrainSettings
	airspace    *airspace.Set // user-supplied OpenAir data, or nil
	mapAirspace bool          // airspace on the Map page
	airAlerts   []airspace.Alert
	airNotified map[*airspace.Airspace]airspace.Status

	mapSet mapSettings // Map Setup and Map Detail

	mapPopup, mapPopupSeen bool // missed approach point pop-up

	efb efbState // MSFS 2024 EFB flight plan sync

	touchPt  image.Point       // the point being touched (for map taps)
	mapDrawn []drawnWpt        // waypoint symbols on the last map drawn
	userWpts []*navdb.Waypoint // user waypoints (saved with the catalog)

	vnav    vnavSettings
	altCons map[*navdb.Waypoint]*altCons // pilot-entered or changed altitude constraints

	catalog     []*nav.FlightPlan // stored flight plans
	catalogPath string            // where they are saved ("" not saved)
}

// SetTerrain gives the unit terrain data (Terrain page, map layer, ESA).
func (u *Unit) SetTerrain(t *terrain.DB) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.terrain = t
}

// New creates a unit using db for its waypoint data, showing the Home page.
func New(db *navdb.DB) *Unit {
	u := &Unit{
		DB:         db,
		Nav:        nav.New(),
		nearest:    map[navdb.Kind][]navdb.Near{},
		mapRange:   defaultMapRange,
		mapFields:  defaultMapFields,
		dnavFields: defaultDNavFields,
		barFields:  defaultBarFields,
		linkMode:   link.Auto,
		wptSel:     map[navdb.Kind]*navdb.Waypoint{},
		now:        time.Now,
		trip:       tripInputs{ppos: true},
		setup:      defaultSetup(),
		terr:       defaultTerrain(),
		mapSet:     defaultMapSettings(),
		vnav:       defaultVNAV(),
		altCons:    map[*navdb.Waypoint]*altCons{},
	}
	u.updateTimers(u.now()) // power on
	u.home = &homePage{}
	u.stack = []page{u.home}
	return u
}

// Update feeds a new aircraft state (call about once per second or faster).
func (u *Unit) Update(s nav.State) {
	u.mu.Lock()
	u.state = s
	u.sol = u.Nav.Update(s)
	if s.Valid && (time.Since(u.nearestAt) > time.Second || geo.Distance(s.Pos, u.nearestPos) > 0.5) {
		u.nearestAt, u.nearestPos = time.Now(), s.Pos
		for _, k := range []navdb.Kind{navdb.Airport, navdb.VOR, navdb.NDB, navdb.Intersection, navdb.User} {
			var filter func(*navdb.Waypoint) bool
			if k == navdb.Airport {
				filter = u.nearestFilter // System - Setup Nearest Airport
			}
			u.nearest[k] = u.DB.Nearest(s.Pos, k, 25, 200, filter)
		}
		u.updateAirspace()
	}
	u.updateTerrainAlert()
	u.vnavMessages()
	u.updateMAPPopup()
	now := u.now()
	u.updateTimers(now)
	u.updateSched(now)
	u.mu.Unlock()
	u.after()
}

// Solution returns the latest navigation solution.
func (u *Unit) Solution() nav.Solution {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.sol
}

// LinkInput is what the simulator output (gns/link) needs from the unit.
func (u *Unit) LinkInput(headingMag float64) link.Input {
	u.mu.Lock()
	defer u.mu.Unlock()
	return link.Input{Sol: u.sol, Valid: u.state.Valid, HeadingMag: headingMag, Mode: u.linkMode, HSICourse: true}
}

// SetLinkStatus records the simulator output's Auto result.
func (u *Unit) SetLinkStatus(s string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.linkStatus = s
}

// SetXPDR shows the simulator transponder in the XPDR window: code is four
// octal digits, mode STBY, ON, ALT, GND or OFF.
func (u *Unit) SetXPDR(code, mode string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.xpdrCode, u.xpdrMode = code, mode
}

// AddMessage queues a system message (the MSG key lights until viewed).
func (u *Unit) AddMessage(s string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.msgs = append(u.msgs, s)
}

// Page returns the title of the page shown (for tests and the web UI).
func (u *Unit) Page() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.top().title()
}

func (u *Unit) top() page { return u.stack[len(u.stack)-1] }

// push shows p on top of the current page; Back returns.
func (u *Unit) push(p page) { u.stack = append(u.stack, p) }

// back returns to the previous page (not past Home).
func (u *Unit) back() {
	if len(u.stack) > 1 {
		u.stack = u.stack[:len(u.stack)-1]
	}
}

// showFromHome shows p as if opened from the Home page.
func (u *Unit) showFromHome(p page) {
	u.stack = []page{u.home, p}
}

func (u *Unit) after() {
	calls := u.pending
	u.pending = nil
	for _, f := range calls {
		f()
	}
}

// Press handles a momentary key press.
func (u *Unit) Press(k Key) {
	u.mu.Lock()
	switch k {
	case KeyHome:
		u.stack = []page{u.home}
	case KeyDirect:
		switch t := u.top().(type) {
		case *directPage:
			// pressing Direct-To again leaves the page as it is
		case interface{ directTarget() *navdb.Waypoint }:
			// a waypoint page offers its waypoint
			d := newDirectPage(u)
			if w := t.directTarget(); w != nil {
				d.wpt = w
			}
			u.push(d)
		default:
			u.push(newDirectPage(u))
		}
	case KeyPush:
		if p, ok := u.top().(pusher); ok {
			p.push(u)
		}
	}
	u.mu.Unlock()
	u.after()
}

// Hold handles a press-and-hold.
func (u *Unit) Hold(k Key) {
	if k != KeyHome {
		u.Press(k)
		return
	}
	u.mu.Lock()
	u.showFromHome(&dnavPage{}) // guide 1.3.2.3
	u.mu.Unlock()
	u.after()
}

// Turn rotates a knob n clicks (positive clockwise).
func (u *Unit) Turn(k Knob, n int) {
	if n == 0 {
		return
	}
	u.mu.Lock()
	if p, ok := u.top().(knobber); ok {
		p.knob(u, k, n)
	}
	u.mu.Unlock()
	u.after()
}

// Touch is a tap at screen pixel (x,y).
func (u *Unit) Touch(x, y int) {
	u.mu.Lock()
	u.layout()
	pt := image.Pt(x, y)
	u.touchPt = pt
	var fn func()
	for i := len(u.hits) - 1; i >= 0; i-- {
		if pt.In(u.hits[i].r) {
			fn = u.hits[i].fn
			break
		}
	}
	if fn != nil {
		fn()
	}
	u.mu.Unlock()
	u.after()
}

// Drag is a touch at (x,y) that moved (dx,dy) pixels since the last call.
func (u *Unit) Drag(x, y, dx, dy int) {
	u.mu.Lock()
	if p, ok := u.top().(dragger); ok && image.Pt(x, y).In(mainRect) {
		p.drag(u, x, y, dx, dy)
	}
	u.mu.Unlock()
	u.after()
}

// layout draws a frame at scale 1 to find the current touch targets.
func (u *Unit) layout() {
	u.render(gfx.New(ScreenW, ScreenH))
}

// hit registers a touch target for the frame being drawn.
func (u *Unit) hit(r image.Rectangle, fn func()) {
	u.hits = append(u.hits, hit{r: r, fn: fn})
}

// block makes r absorb touches, so keys under a pop-up window do not act.
func (u *Unit) block(r image.Rectangle) { u.hit(r, func() {}) }

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
