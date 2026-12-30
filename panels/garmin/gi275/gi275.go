// Package gi275 is a GI 275-style electronic flight instrument (GI#n): a
// round 3.125" touch screen with one dual concentric knob. It is two
// panel types, as the G1000 is: the PFD (garmin.gi275pfd), the primary
// ADI configuration with the ADI page only, and the MFD (garmin.gi275),
// the standby ADI / MFD. On the MFD the Large knob turns through its pages: ADI,
// HSI, CDI, HSI Map, Map, Traffic, Terrain, MFD Data and the engine pages
// (Main EIS, Fuel). Touch fields and buttons on each page pick what the
// Small knob sets; the menu opens with a push and hold of the knob or a
// swipe up from the foot of the screen.
//
// The behaviour follows the GI 275 Pilot's Guide (190-02246-01), cited as
// "PG p. N" by its printed page numbers, or by section. The ADI was first
// built from the GI 275D guide (190-03060-00), whose page numbers the "PG
// x-y" references left in draw.go cite. It is a clean-room
// panel: everything is drawn with our own simple shapes and the Go fonts;
// nothing is copied from the guides' figures or from Garmin's software
// (gns/README.md). The attitude display, the HSI, the map, the traffic
// and terrain alerting, the engine gauges, the air data maths, the
// aircraft profiles and the bus reading are shared with the GDU 1210
// (panels/garmin/efis).
//
// The panel reads labels, sends SIM_SET commands for the altimeter
// setting and the course, and sets the heading bug, the selected altitude
// and the airspeed bug through the autopilot controls (panels/avsys), so
// it works the same with MSFS, X-Plane and the demo aircraft, on the
// gateway or on any other fshub host. Its attitude, air data and GPS come
// from the sensors the cockpit profile binds (panels/sensor), so failing
// AHRS#1 fails only the attitude. README.md says what is built and what
// differs from the real unit.
package gi275

import (
	"context"
	"image"
	"maps"
	"math"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain/relief"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/garmin/efis"
	"github.com/irai/fshub/panels/navbus"
)

// Panel type names. People pick one when they turn a GI 275 on, as they
// pick the G1000's PFD or MFD: Type is the standby ADI / MFD (its unit
// option can still make it an HSI), TypePFD the primary ADI. Type keeps
// its old name so a cockpit that had a GI 275 on keeps it.
const (
	Type    = "garmin.gi275"
	TypePFD = "garmin.gi275pfd"
)

// Screen size in panel pixels. The unit's screen is round, 3.125" across
// (PG 1-2); fshub draws it on a 480 x 480 square, black outside the
// circle.
const (
	W = 480
	H = 480
	R = 240 // the screen's radius
)

func init() {
	panels.Register(panels.Info{Type: Type, Title: "GI 275 MFD", Group: panels.GroupDisplays, Screen: true, User: true,
		Data: []string{panels.DataAirports, panels.DataNavaids, panels.DataFixes, panels.DataVFR, panels.DataProcedures, panels.DataAirspace, panels.DataTerrain, panels.DataTraffic},
		New:  factory(Type)})
	panels.Register(panels.Info{Type: TypePFD, Title: "GI 275 PFD", Group: panels.GroupDisplays, Screen: true, User: true,
		Data: []string{panels.DataAirports, panels.DataNavaids, panels.DataFixes, panels.DataVFR, panels.DataProcedures, panels.DataAirspace, panels.DataTerrain, panels.DataTraffic},
		New:  factory(TypePFD)})
}

// factory makes panels of type typ. A PFD is always the primary ADI
// configuration, whatever its unit option says.
func factory(typ string) panels.Factory {
	return func(cfg panels.Config) (bus.Panel, error) {
		opts := cfg.Options
		if typ == TypePFD {
			opts = maps.Clone(opts)
			if opts == nil {
				opts = map[string]string{}
			}
			opts["unit"] = unitPrimaryADI
		}
		p := NewWith(installFrom(opts))
		p.typ = typ
		p.env, _ = cfg.Env.(*navbus.Env)
		p.loadProfile(cfg.Store, cfg.Options["key"])
		return p, nil
	}
}

// install is what the installer configures on the real unit (PG 1-1,
// 2-9 to 2-15, 2-18 to 2-20). The pilot cannot change it; panel options
// set it (installFrom).
type install struct {
	heading    bool     // 4-1: the heading card below the attitude display (else 3-1)
	skyPointer bool     // the roll pointer turns with the sky (else fixed)
	rollArc    bool     // the roll arc line between the ticks
	symbolCol  string   // "yellow" or "white"
	vsiRange   float64  // Â±fpm: 2000, 3000 or 4000; it sets the tapes' ranges
	alive      float64  // airspeed "come alive" speed: 20, 30 or 40 kt
	minorTicks bool     // the tapes' minor tick marks
	gsl        bool     // GSL altitude from GPS when the ADC fails
	stdPrev    bool     // a second push of the knob returns to the setting before STD (else 29.92)
	upPitch    float64  // extreme pitch chevrons from this far above the horizon
	downPitch  float64  // and this far below
	fov        float64  // the pitch scale's 2.5Â° lines out to this pitch
	unit       string   // the unit's configuration: unitStandby, unitPrimaryADI...
	pages      []string // the pages the Large knob turns through, in order
	start      string   // the page shown at start-up; the first of pages when not one of them
	trendSecs  float64  // the airspeed trend vector's look-ahead: 6 or 10 s (PG p. 41)
}

// defaultInstall is a 4-1 installation with the common choices.
var defaultInstall = install{heading: true, rollArc: true, symbolCol: "yellow", vsiRange: 2000, alive: 20,
	minorTicks: true, gsl: true, stdPrev: true, upPitch: 40, downPitch: 20, fov: 20, unit: unitStandby, pages: allPages, start: pageHSI, trendSecs: 6}

// installFrom reads the installation from panel options:
//
//	config=3-1           no heading card
//	pointer=sky          the sky pointer (default fixed)
//	rollarc=off          no roll arc line
//	symbol=white         a white aircraft symbol (default yellow)
//	vsi=3000             VSI range Â±3000 (or 4000) fpm
//	alive=30             airspeed alive at 30 (or 40) kt
//	ticks=off            no minor tick marks on the tapes
//	gsl=off              no GSL altitude when the ADC fails
//	baro=std             a push from STD sets 29.92, not the setting before
//	extreme=50           extreme pitch chevrons at 50Â° up and 30Â° down
//	unit=primary-adi     the configuration (GI 275 PG 1.4, Normal
//	                     Operation): primary-adi (or primary) has the ADI
//	                     page only; primary-hsi the HSI and HSI Map;
//	                     standby-hsi those and the ADI; standby (or
//	                     secondary, the default) is the standby ADI / MFD
//	                     with every page
//	pages=ADI,HSI,Map    only these of the configuration's pages, in this
//	                     order (names as in allPages, case ignored)
//	trend=10             a 10 second airspeed trend vector (default 6)
func installFrom(opts map[string]string) install {
	in := defaultInstall
	in.heading = opts["config"] != "3-1"
	in.skyPointer = opts["pointer"] == "sky"
	in.rollArc = opts["rollarc"] != "off"
	if opts["symbol"] == "white" {
		in.symbolCol = "white"
	}
	if v, err := strconv.Atoi(opts["vsi"]); err == nil && (v == 3000 || v == 4000) {
		in.vsiRange = float64(v)
	}
	if v, err := strconv.Atoi(opts["alive"]); err == nil && (v == 30 || v == 40) {
		in.alive = float64(v)
	}
	in.minorTicks = opts["ticks"] != "off"
	in.gsl = opts["gsl"] != "off"
	in.stdPrev = opts["baro"] != "std"
	if opts["extreme"] == "50" {
		in.upPitch, in.downPitch = 50, 30
	}
	if opts["trend"] == "10" {
		in.trendSecs = 10
	}
	in.unit = unitFrom(opts["unit"])
	in.pages = unitPages(in.unit)
	// the MFD starts on the HSI (user's choice); the other configurations
	// and a pages list start on their first page
	in.start = ""
	if in.unit == unitStandby {
		in.start = pageHSI
	}
	if s := opts["pages"]; s != "" {
		in.pages = pagesFrom(s, in.pages)
		in.start = ""
	}
	return in
}

// settings are the pilot's choices, from the menu (menu.go).
type settings struct {
	misc      string  // Misc. Field: "TAS", "GS", "OAT" or "" (off) (PG 2-15)
	crsDevs   bool    // NAV > CRS DEVS: the CDI and VDI (PG 2-16)
	crsSelect bool    // NAV > CRS Select: the selected course shown (PG 2-16)
	backCrs   bool    // NAV > Mode: BC, the back course (PG 2-17)
	backlight int     // display brightness offset, -5..+5 (PG 1-6)
	hPa       bool    // System > Units > BARO in hPa (else inHg) (PG 1-5)
	metres    bool    // System > Units > ALT/VS in metres and m/s (PG 1-5)
	overlay   bool    // System > Overlay: the altitude in the other unit (PG 2-12)
	standard  bool    // System > Symbol: Standard (else Chevron) (PG 2-10)
	std       bool    // STD BARO selected with the knob (PG 2-13)
	prevBaro  float64 // the setting before STD BARO, hPa

	page   string    // the page shown (pages.go)
	pageAt time.Time // when the Large knob last changed it: the page bar shows
	knob   string    // what the Small knob sets, picked by a touch on a field or button
	// endAt is when the Large knob last turned past the first (endSide
	// -1) or last (+1) page: the end-of-pages mark flashes
	endAt   time.Time
	endSide int

	brgSrc     [2]string // HSI Options > Bearing 1 and 2: "", "NAV1", "GPS1"
	hsiRange   float64   // the HSI Map's range, NM
	hsiTraffic bool      // HSI Map Options
	hsiTerrain bool
	mapRange   float64 // the Map page
	mapOrient  string  // orientNorth, orientTrack, orientHeading
	mapTraffic bool
	mapAirspc  bool
	mapTopo    bool
	mapRunways bool
	panN, panE float64 // the map panned from the aircraft, NM north and east

	trfcRange   float64 // the Traffic page
	trfcFilter  string  // the altitude filter: filterNormal...
	terrRange   float64 // the Terrain page
	terrInhibit bool    // Terrain Options > Inhibit: no terrain alerts
	terrLegend  bool
	dataFields  [6]string // the MFD Data page's fields

	// ADI Options > Airspeeds and Minimums: crew settings that return to
	// the defaults at a restart (PG pp. 42, 61)
	vsOn  [nVspeeds]bool    // the Vspeed bugs shown
	vsKt  [nVspeeds]float64 // the crew's Vspeeds; 0 for the configured value
	minOn bool              // the minimum altitude bug
	minFt float64           // its altitude, feet

	// System > Setup > SYNC Control > Standby SYNC (PG p. 55). With BARO
	// off a standby unit keeps its own setting, ownBaro; with CDI Source
	// off its own source, ownCDI.
	sync    syncChoice
	ownBaro float64
	ownCDI  cdiChoice
}

// cdiChoice is a CDI source: a navigator, or NAV 1 when vloc.
type cdiChoice struct {
	ok   bool
	src  bus.Addr
	vloc bool
}

// defaultSettings are a new unit's: TAS in the misc field, course
// deviations and the selected course shown, inHg and feet, and the metres
// overlay on, as the guide's pictures show it.
var defaultSettings = settings{misc: "TAS", crsDevs: true, crsSelect: true, overlay: true, prevBaro: 1013.25,
	hsiRange: 10, hsiTraffic: true, mapRange: 10, mapOrient: orientNorth, mapTraffic: true, mapAirspc: true,
	mapTopo: true, mapRunways: true, trfcRange: 6, trfcFilter: filterNormal, terrRange: 10,
	dataFields: defaultDataFields, vsOn: [nVspeeds]bool{true, true, true, true}, minFt: 500,
	sync: syncChoice{Baro: true, CDI: true}}

// Panel is a GI 275. Its methods are safe for concurrent use.
type Panel struct {
	in  install
	typ string // the panel type: Type or TypePFD

	env   *navbus.Env   // navigation data and terrain for the maps, or nil
	procs *navdb.ProcDB // the airports' procedures and runways, or nil
	// terr keeps the maps' terrain between frames
	terr relief.Cache

	mu       sync.Mutex
	port     bus.Port
	plans    efis.Plans
	ctlOnce  sync.Once
	controls *avsys.Controls // ctl()
	fuel     fuelCounter
	primary  watchPrimary  // a standby unit's watch on the primary ADI
	trend    efis.Trends   // the airspeed trend
	alert    efis.AltAlert // selected altitude alerting
	now      func() time.Time
	set      settings
	menu     menuState
	// pend holds the altimeter setting and course the panel just sent,
	// shown until the simulator reports them, so a fast knob builds on its
	// own steps. They belong to no system; the autopilot's references come
	// from the unit of its system (efis.APBugs).
	pend map[string]pending
	// msgAck is the set of messages the pilot last saw on the Messages
	// page; a different set flashes the indicator again (PG 1-3)
	msgAck string
	// the crew profile (profile.go): the instance's store, the panel's key
	// in it, and the profile as last saved
	store bus.Store
	key   string
	saved string
}

// pending is a value the panel sent and when.
type pending struct {
	v  float64
	at time.Time
}

// pendingFor is how long a value the panel sent is shown instead of what
// the simulator reports.
const pendingFor = 1500 * time.Millisecond

// New returns a GI 275 in the default 4-1 installation.
func New() *Panel { return NewWith(defaultInstall) }

// NewWith returns a GI 275 with the given installation.
func NewWith(in install) *Panel {
	p := &Panel{in: in, typ: Type, now: time.Now, set: defaultSettings,
		pend: map[string]pending{}}
	p.set.page = in.startPage()
	return p
}

// startPage is the page a unit starts on: its start page if it has it,
// else its first page.
func (in install) startPage() string {
	if slices.Contains(in.pages, in.start) {
		return in.start
	}
	if len(in.pages) > 0 {
		return in.pages[0]
	}
	return ""
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(p.typ, bus.KindSoftware)
	d.Impl = "fshub gi275"
	d.Roles = []string{"display", "adi"}
	if p.in.unit == unitPrimaryADI {
		d.Roles = append(d.Roles, rolePrimaryADI)
	}
	d.Subscribes = []labels.Label{labels.Attitude, labels.AirData, labels.GPSPosition, labels.SimInfo, labels.NavReceiver,
		labels.CDISource, labels.NavSolution, labels.VertSolution, labels.APState, labels.AFCSState, labels.Engines, labels.Airframe, labels.Traffic}
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch, labels.CmdDrag}
	d.Caps = []string{"screen.480x480"}
	p.ctl().Describe(&d)
	return d
}

// ctl returns the unit's controls of the autopilot system: the heading
// bug, the selected altitude and the airspeed bug (panels/avsys).
func (p *Panel) ctl() *avsys.Controls {
	p.ctlOnce.Do(func() { p.controls = avsys.NewControls("gi275", avsys.APC) })
	return p.controls
}

// Run implements bus.Panel. Commands go out through the autopilot
// controls (ctl), one at a time, in the order the controls were moved.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	p.mu.Lock()
	p.port = port
	if p.env != nil {
		p.procs = p.env.ProcDB(port) // the runways' thresholds, for the map
	}
	p.mu.Unlock()
	p.env.SyncSim(ctx, port) // the gateway's airports and fixes, for the maps
	port.Subscribe(p.Descriptor().Subscribes...)
	navbus.ServeInput(port, p)
	avsys.Watch(port) // AP 1's active unit: the autopilot whose modes are shown
	p.ctl().Start(ctx, port)
	p.plans.Watch(port)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			p.countFuel(port)
		}
	}
}

// pendingOr returns the value last sent for name if it is recent, else
// cur.
func (p *Panel) pendingOr(name string, cur float64) float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if pv, ok := p.pend[name]; ok && p.now().Sub(pv.at) < pendingFor {
		return pv.v
	}
	return cur
}

func (p *Panel) setPending(name string, v float64) {
	p.mu.Lock()
	p.pend[name] = pending{v, p.now()}
	p.mu.Unlock()
}

// countFuel adds up the fuel burned, every second whether the screen is
// drawn or not (Fuel page: Fuel Used).
func (p *Panel) countFuel(port bus.Port) {
	ff, ok := math.NaN(), false
	if s, found := efis.Latest(port, labels.Engines, 0); found {
		if items := s.Items(); len(items) > 0 {
			ff, ok = efis.EngineFrom(labels.DecodeEngine(items[0])).FFGPH, true
		}
	}
	p.mu.Lock()
	p.fuel.update(p.now(), ff, ok)
	p.mu.Unlock()
}

// Draw implements bus.Screen.
func (p *Panel) Draw() image.Image { return p.DrawScaled(1) }

// DrawScaled renders the display at s device pixels per panel pixel.
func (p *Panel) DrawScaled(s int) image.Image {
	c := gfx.NewScaled(W, H, s)
	render(c, p.snapshot())
	return c.Img
}
