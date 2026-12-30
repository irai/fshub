package g1000

import (
	"context"
	"image"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/efbroute"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/link"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
	"github.com/irai/fshub/gns/terrain/relief"
	"github.com/irai/fshub/msfs/bridge"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/garmin/efis"
	"github.com/irai/fshub/panels/navbus"
)

// Unit is one G1000 display with its FMS: the navigation engine, the
// softkeys, the windows and pages, and the bus it reads for the flight
// instruments. It implements navpanel.Unit. Its exported methods are safe
// for concurrent use: one mutex guards everything, and commands to the
// simulator go out through the avsys controls without blocking.
type Unit struct {
	mu sync.Mutex

	role Role
	DB   *navdb.DB
	// Procs is the procedure database: the sim panel's when the simulator
	// has procedures, else the user's CIFP file (navpanel replaces it).
	Procs *navdb.ProcDB
	Nav   *nav.Engine

	env  *navbus.Env
	ctl  *avsys.Controls
	port bus.Port
	ctx  context.Context
	now  func() time.Time

	state   nav.State
	sol     nav.Solution
	nearest navdb.Nearby
	terr    *terrain.DB
	air     *airspace.Set

	// stored flight plans (the Flight Plan Catalog, PG 5.6)
	catalog     []*nav.FlightPlan
	catalogPath string

	efbOn      bool
	efbOffer   *efbroute.Import
	linkStatus string

	// alerts are the system messages shown in the Alerts window (PG 2.3);
	// alertNew flashes the ALERTS softkey until the window is opened
	alerts   []string
	alertNew bool

	sk      []string // softkey level: nil is the top level, then the keys pressed ("PFD", "WIND")
	win     *window  // PFD window or MFD overlay (Direct-To, PROC...)
	menu    *menu    // page menu or confirmation, over everything
	grp     int      // MFD page group
	prevGrp int      // the group before the FPL key
	pg      [nGroups]int
	pgw     [nGroups][maxPages]*window // each MFD page's cursor
	pickAt  time.Time                  // when the MFD page selection window was last shown
	comSel  int                        // tuning box: COM 1 or 2 (COM knob push)
	navSel  int                        // tuning box: NAV 1 or 2 (NAV knob push)
	set     settings
	pend    map[string]pending
	trend   efis.Trends
	alt     efis.AltAlert
	terrC   relief.Cache // the maps' terrain
	svtC    relief.Cache // synthetic vision's terrain
	frames  gfx.FramePool

	// the ADF and the NAV frequencies as the last frame read them, for the
	// ADF/DME window's keys (adf.go)
	adf    adfState
	navKHz [3]int

	lean leanAssist // the LEAN page's ASSIST (state.go)

	// transponder (PG 4.4)
	xbus     labels.XpdrRec // the transponder as the bus reports it
	xcode    string         // code being entered (XPDR CODE softkeys)
	xcodeAt  time.Time      // the last digit's time
	xmode    string         // mode just selected
	xmodeAt  time.Time
	xshown   string // code just sent
	xshownAt time.Time
	xgnd     bool   // GND selected
	xvfr     string // the code before VFR was pressed
	identAt  time.Time

	// from the bus, for the keys (sense)
	cdiVLOC, cdiBrgOK bool
	cdiCrs, cdiBrg    float64
	afcsOK            bool
	apMaster, apVS    bool
	apFLC             bool
	apIAS             float64
	hdg               float64
	hdgOK             bool
	baroMB            float64
}

// leanAssist is the lean assist state (PG 3.2): on, the hottest EGT, and
// whether the EGT has fallen past it.
type leanAssist struct {
	assist bool
	peak   float64
	peaked bool
}

// pending is a value the display just sent, shown until the simulator
// reports it, so a fast knob builds on its own steps.
type pending struct {
	v  float64
	at time.Time
}

// pendTime is how long a sent value is shown without the simulator's.
const pendTime = 2 * time.Second

// NewUnit returns a display unit with the environment's databases.
func NewUnit(env *navbus.Env, role Role, ctl *avsys.Controls) *Unit {
	u := &Unit{role: role, DB: env.DB, Nav: nav.New(), env: env, ctl: ctl, now: time.Now,
		comSel: 1, navSel: 1, set: defaultSettings(), pend: map[string]pending{}}
	if role == MFD {
		u.grp = grpMAP
	}
	return u
}

func (u *Unit) setPort(ctx context.Context, port bus.Port) {
	u.mu.Lock()
	u.port, u.ctx = port, ctx
	u.mu.Unlock()
}

// Update feeds the aircraft state to the FMS.
func (u *Unit) Update(s nav.State) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.state = s
	u.sol = u.Nav.Update(s)
	for _, m := range u.Nav.TakeMessages() {
		u.addAlert(m)
	}
	if s.Valid {
		u.nearest.Refresh(u.DB, s.Pos, u.now(), nil)
	}
}

// recompute brings the solution up to date after the pilot changed the
// plan between updates. Called with the lock held.
func (u *Unit) recompute() {
	if u.state.Valid {
		u.sol = u.Nav.Update(u.state)
	}
}

// addAlert adds a system message (PG 2.3). Called with the lock held.
func (u *Unit) addAlert(s string) {
	if s == "" {
		return
	}
	for _, a := range u.alerts {
		if a == s {
			return
		}
	}
	u.alerts = append(u.alerts, s)
	u.alertNew = true
}

// AddMessage implements navbus.Planner: a message from crossfill or the
// bus.
func (u *Unit) AddMessage(s string) {
	u.mu.Lock()
	u.addAlert(s)
	u.mu.Unlock()
}

// SharedPlan implements navbus.Planner.
func (u *Unit) SharedPlan() nav.SharedPlan {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.Nav.Share()
}

// LoadSharedPlan implements navbus.Planner: the other display's plan
// (crossfill).
func (u *Unit) LoadSharedPlan(r nav.ResolvedPlan) {
	u.mu.Lock()
	u.Nav.Load(r)
	u.recompute()
	u.mu.Unlock()
}

// DropLeading removes a mirrored simulator leg once the pilot built a plan
// (navbus.SimLeg).
func (u *Unit) DropLeading(ws []nav.SharedWaypoint, comment string) (wait bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	removed, wait := u.Nav.DropLeading(ws, comment)
	if removed {
		u.recompute()
	}
	return wait
}

// SetEFBConnected implements navbus.EFBUnit.
func (u *Unit) SetEFBConnected(ok bool) {
	u.mu.Lock()
	u.efbOn = ok
	u.mu.Unlock()
}

// OfferEFBRoute implements navbus.EFBUnit: a route sent from the MSFS
// EFB is offered for activation (an fshub addition, as on the other
// navigators). A route equal to the active plan is ignored.
func (u *Unit) OfferEFBRoute(r bridge.Route, query bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.efbOn = true
	imp, msgs := efbroute.Received(r, query, u.Nav.Plan(), u.DB, u.Procs, u.Nav.LookupRef())
	for _, m := range msgs {
		u.addAlert(m)
	}
	if imp == nil {
		return
	}
	u.efbOffer = imp
	u.confirm("EFB FLIGHT PLAN", []string{imp.Plan.Name(), "Activate flight plan?"}, func() {
		if u.efbOffer == nil {
			return
		}
		u.Nav.ActivatePlan(u.efbOffer.Plan)
		for _, n := range u.efbOffer.Notes {
			u.addAlert(n)
		}
		u.efbOffer = nil
		u.recompute()
	})
}

// EFBRouteRequest implements navbus.EFBUnit: the EFB's "Sync Route From
// Avionics" gets the active flight plan.
func (u *Unit) EFBRouteRequest(respond func(bridge.Route)) {
	u.mu.Lock()
	u.efbOn = true
	route, ok := efbroute.Requested(u.Nav.Plan())
	if ok {
		u.efbOffer = nil
	}
	u.mu.Unlock()
	if ok {
		respond(route)
	}
}

// LinkInput implements navpanel.Unit: what the gateway's coupler needs.
// The sim GPS is driven when it takes it, and the CDI course always, as
// the other fshub navigators do by default.
func (u *Unit) LinkInput(headingMag float64) link.Input {
	u.mu.Lock()
	defer u.mu.Unlock()
	return link.Input{Sol: u.sol, Valid: u.state.Valid, HeadingMag: headingMag, Mode: link.Auto, HSICourse: true}
}

// SetLinkStatus implements navpanel.Unit.
func (u *Unit) SetLinkStatus(s string) {
	u.mu.Lock()
	u.linkStatus = s
	u.mu.Unlock()
}

// SetTerrain implements navpanel.Unit.
func (u *Unit) SetTerrain(db *terrain.DB) {
	u.mu.Lock()
	u.terr = db
	u.mu.Unlock()
}

// SetAirspace implements navpanel.Unit.
func (u *Unit) SetAirspace(s *airspace.Set) {
	u.mu.Lock()
	u.air = s
	u.mu.Unlock()
}

// UpdateAirspace replaces the airspace with a newer set, as the aircraft
// moves on: the pilot's settings and the alerts already given stay. Airspaces
// in both sets must be the same pointers (airspace.Decode).
func (u *Unit) UpdateAirspace(s *airspace.Set) {
	u.mu.Lock()
	u.air = s
	u.mu.Unlock()
}

// Draw renders the display.
func (u *Unit) Draw() *image.RGBA { return u.DrawScaled(1) }

// DrawScaled implements navpanel.Unit: the display at s device pixels per
// screen pixel.
func (u *Unit) DrawScaled(s int) *image.RGBA {
	if s < 1 {
		s = 1
	}
	st := u.snapshot()
	c := u.frames.Canvas(W, H, s)
	u.mu.Lock()
	defer u.mu.Unlock()
	u.render(c, &st)
	return c.Img
}

// Recycle implements gfx.Recycler.
func (u *Unit) Recycle(img image.Image) { u.frames.Put(img) }

// Role reports which display the unit is.
func (u *Unit) Role() Role { return u.role }

// Softkeys returns the twelve softkey labels shown, for tests and tools.
func (u *Unit) Softkeys() [12]string {
	u.mu.Lock()
	defer u.mu.Unlock()
	var out [12]string
	for i, k := range u.softkeys() {
		out[i] = k.label
	}
	return out
}

// Do runs f with the unit locked, for tests that drive the engine
// directly. f must not call the unit's exported methods.
func (u *Unit) Do(f func(e *nav.Engine)) {
	u.mu.Lock()
	f(u.Nav)
	u.recompute()
	u.mu.Unlock()
}

// Solution returns the FMS's latest navigation solution.
func (u *Unit) Solution() nav.Solution {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.sol
}
