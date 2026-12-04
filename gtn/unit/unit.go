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

// GTN 625 screen size (pilot's guide 1.3: "600 x 266 pixel, 4.9 inch
// diagonal"). Unit.Size gives the size of a unit's model.
const (
	ScreenW = 600
	ScreenH = 266
)

// Model is the navigator a unit behaves as. The models share their pages
// and navigation; they differ in the screen frame, the bezel and the knob.
type Model int

const (
	// GTN625 is the GTN 625 GPS navigator (the default).
	GTN625 Model = iota
	// GNC355 is the GNC 355 GPS/COM: a 2-inch-tall unit with a COM radio
	// window in place of the GTN's data fields and transponder, a
	// Home key and one dual knob (GPS 175/GNC 355/GNX 375 Pilot's Guide).
	GNC355
	// GTN635 is the GTN 625 with a VHF COM radio: the COM window takes the
	// place of the right column's data fields, the right knobs tune the
	// standby frequency, and the volume knob sets the COM volume and
	// squelch (GTN 625/635/650 Pilot's Guide, section 3).
	GTN635
)

// Key is a bezel key or a knob push.
type Key int

const (
	KeyHome   Key = iota // HOME (hold: Default Navigation page)
	KeyDirect            // Direct-To
	KeyPush              // small right knob push (function shown in the hint)
	KeyVol               // GTN 635 volume knob push (hold: 121.50)
	keyCount
)

var keyNames = [...]string{"HOME", "DIRECT", "PUSH", "VOL"}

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

// Knob is one of the two concentric right knobs, or the GTN 635's volume
// knob.
type Knob int

const (
	Large  Knob = iota // outer
	Small              // inner
	Volume             // GTN 635 volume knob (upper left of the bezel)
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

	model Model
	g     *geometry       // the model's screen layout
	gnc   gncState        // GNC 355 knob focus and page shortcuts
	com   comState        // COM radio (GNC 355, GTN 635)
	gtn   gtnCOMState     // GTN 635 tuning cursor and volume display
	trfc  trafficState    // GNC 355 Traffic page
	fisb  map[string]bool // GNC 355 FIS-B products shown
	vcalc vcalcSettings   // GNC 355 VCALC
	units unitSettings    // display units (units.go)
	gsys  gtnSysSettings  // GTN System settings (gtn_system.go)

	DB  *navdb.DB
	Nav *nav.Engine
	// Procs holds instrument procedures (not used by this slice yet).
	Procs *navdb.ProcDB

	state nav.State
	sol   nav.Solution

	stack  []page // stack[0] is Home
	home   page
	hits   []hit
	hitOff image.Point // offset of the page being drawn (see hit)

	nearestAt  time.Time
	nearestPos geo.LatLon
	nearest    map[navdb.Kind][]navdb.Near

	mapRange   int          // Map page range index (mapRanges)
	mapOrient  int          // orientTrackUp (trainer default) or orientNorthUp
	mapFields  [4]field     // Map page corner fields
	dnavFields [6]userField // Default Navigation fields
	barFields  [2]field     // data fields in the right column
	xpdrCode   string       // simulator transponder code ("" unknown)
	xpdrMode   string       // STBY, ON, ALT, GND, OFF
	msgs       []string     // system messages
	msgSeen    int          // messages already viewed
	linkMode   link.Mode    // simulator output mode
	// noHSICourse: a GNS on the same GPS system turned the HSI course off
	// (the GTN has no such setting; it is on by default)
	noHSICourse bool
	linkStatus  string   // simulator output Auto result
	pending     []func() // calls made after the lock is released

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
	userWpts nav.UserWaypoints // user waypoints (saved with the catalog)

	vnav    vnavSettings
	altCons map[*navdb.Waypoint]*altCons // pilot-entered or changed altitude constraints

	fplCols [2]fplField // GTN Active Flight Plan data fields, top and bottom

	catalog     []*nav.FlightPlan // stored flight plans
	catalogPath string            // where they are saved ("" not saved)
}

// SetTerrain gives the unit terrain data (Terrain page, map layer, ESA).
func (u *Unit) SetTerrain(t *terrain.DB) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.terrain = t
}

// New creates a GTN 625 unit using db for its waypoint data, showing the
// Home page.
func New(db *navdb.DB) *Unit { return NewModel(db, GTN625) }

// NewModel creates a unit of model m.
func NewModel(db *navdb.DB, m Model) *Unit {
	u := &Unit{
		model:      m,
		g:          &gtnGeom,
		DB:         db,
		Nav:        nav.New(),
		nearest:    map[navdb.Kind][]navdb.Near{},
		mapRange:   defaultMapRange,
		mapFields:  defaultMapFields,
		dnavFields: defaultDNavFields,
		barFields:  defaultBarFields,
		linkMode:   link.Auto,
		wptSel:     map[navdb.Kind]*navdb.Waypoint{},
		userWpts:   nav.UserWaypoints{Name: nav.UserWaypointName}, // PG 7.7
		now:        time.Now,
		trip:       tripInputs{ppos: true},
		setup:      defaultSetup(),
		terr:       defaultTerrain(),
		mapSet:     defaultMapSettings(),
		vnav:       defaultVNAV(),
		altCons:    map[*navdb.Waypoint]*altCons{},
		fplCols:    defaultGTNFPLCols,
	}
	u.updateTimers(u.now()) // power on
	u.home = &homePage{}
	for i := range u.gnc.airAlert {
		u.gnc.airAlert[i] = true // trainer: all airspace alerts on
	}
	u.gnc.airBuffer = 200 // trainer
	if m != GNC355 {
		u.trfc.rng, u.trfc.vecDur = 3, 3 // GTN trainer: 24 NM, 5 minute vectors
	}
	switch m {
	case GNC355:
		u.initGNC()
	case GTN635:
		u.initGTN635()
	}
	u.stack = []page{u.home}
	return u
}

// Model returns the unit's model.
func (u *Unit) Model() Model { return u.model }

// Update feeds a new aircraft state (call about once per second or faster).
func (u *Unit) Update(s nav.State) {
	u.mu.Lock()
	s.Integrity = u.receiver(s.Integrity) // SBAS providers all off: no SBAS
	u.state = s
	u.sol = u.Nav.Update(s)
	u.msgs = append(u.msgs, u.Nav.TakeMessages()...) // approach downgraded, loss of integrity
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
	u.updateArrival()
	u.vnavMessages()
	if u.model == GNC355 {
		u.vcalcMessages()
	}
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

// Do runs f with the unit locked, for tests and tools that drive the
// navigation engine directly (load an approach, activate it). f must not
// call the unit's exported methods.
func (u *Unit) Do(f func(e *nav.Engine)) {
	u.mu.Lock()
	f(u.Nav)
	u.mu.Unlock()
	u.after()
}

// LinkInput is what the simulator output (gns/link) needs from the unit.
func (u *Unit) LinkInput(headingMag float64) link.Input {
	u.mu.Lock()
	defer u.mu.Unlock()
	return link.Input{Sol: u.sol, Valid: u.state.Valid, HeadingMag: headingMag, Mode: u.linkMode, HSICourse: !u.noHSICourse}
}

// LinkSettings returns the simulator output settings, which the navigators
// of a GPS system share.
func (u *Unit) LinkSettings() link.Settings {
	u.mu.Lock()
	defer u.mu.Unlock()
	return link.Settings{Mode: u.linkMode, HSICourse: !u.noHSICourse}
}

// LoadLinkSettings takes another navigator's simulator output settings. The
// GTN has no HSI course setting of its own; it keeps a GNS's.
func (u *Unit) LoadLinkSettings(s link.Settings) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.linkMode, u.noHSICourse = s.Mode, !s.HSICourse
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
	if u.model == GNC355 && u.gncPress(k) || u.model == GTN635 && u.gtnPress(k) {
		u.mu.Unlock()
		u.after()
		return
	}
	switch {
	case (k == KeyHome || k == KeyDirect) && u.onStartup():
		// PG 1.4.1: functions wait for the databases to be verified
	case k == KeyHome:
		u.stack = []page{u.home}
		if hp, ok := u.home.(*homePage); ok {
			hp.row = 0 // trainer: HOME shows the top of the Home page, even from Home
		}
	case k == KeyDirect:
		u.direct()
	case k == KeyPush:
		if p, ok := u.top().(pusher); ok {
			p.push(u)
		}
	}
	u.mu.Unlock()
	u.after()
}

// Hold handles a press-and-hold.
func (u *Unit) Hold(k Key) {
	if u.model == GNC355 {
		u.mu.Lock()
		u.gncHold(k)
		u.mu.Unlock()
		u.after()
		return
	}
	if u.model == GTN635 {
		u.mu.Lock()
		done := u.gtnHold(k)
		u.mu.Unlock()
		u.after()
		if done {
			return
		}
	}
	if k != KeyHome {
		u.Press(k)
		return
	}
	u.mu.Lock()
	if !u.onStartup() {
		u.showFromHome(&dnavPage{}) // guide 1.3.2.3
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
	switch {
	case u.model == GTN635:
		u.gtnTurn(k, n)
	case k == Volume:
		// only the GTN 635 has a volume knob (the 625's is power only)
	case u.model == GNC355:
		u.gncTurn(k, n)
	default:
		p, ok := u.top().(knobber)
		if !ok {
			break
		}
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
	u.touchPt = image.Pt(u.pagePoint(u.top(), x, y))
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
	if p, ok := u.top().(dragger); ok && image.Pt(x, y).In(u.g.main) {
		x, y = u.pagePoint(u.top(), x, y)
		p.drag(u, x, y, dx, dy)
	} else if u.model == GNC355 && gncTitled(u.top()) {
		u.scrollPage(-dy) // the GNC scrolls a page too tall for its screen
	}
	u.mu.Unlock()
	u.after()
}

// layout draws a frame at scale 1 to find the current touch targets.
func (u *Unit) layout() {
	u.render(gfx.New(u.g.w, u.g.h))
}

// hit registers a touch target for the frame being drawn. While a page is
// drawn shifted (GNC titled pages), hitOff moves its targets the same way.
func (u *Unit) hit(r image.Rectangle, fn func()) {
	u.hits = append(u.hits, hit{r: r.Add(u.hitOff), fn: fn})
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
