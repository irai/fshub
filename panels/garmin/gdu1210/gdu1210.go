// Package gdu1210 is a GDU 1210-style display unit (GDU#n) in the split
// MFD/PFD/EIS layout of the G500/G600 TXi: a primary flight display on the
// left, a multi-function display in the middle and the engine indication
// strip on the right, on one 1280 x 800 screen.
//
// The layout and behaviour follow the G500/G600 TXi Pilot's Guide
// (190-01717-10 Rev. T, "PG" below) and what the TXi trainer (v3.85) shows.
// It is a clean-room panel: everything is drawn with our own simple shapes
// and the Go fonts; nothing is copied from the trainer (gns/README.md).
//
// The panel only reads labels and sends SIM_* and NAV_SOURCE_SELECT
// commands, so it works the same with MSFS, X-Plane and the demo aircraft.
// Data that is missing, stale or flagged Failure Warning shows a red X, as
// on the real display. README.md lists the build phases and what each one
// adds.
package gdu1210

import (
	"context"
	"image"
	"log/slog"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/navbus"
)

// Type is the panel type name.
const Type = "garmin.gdu1210"

// Screen size in panel pixels: the GDU 1210's 1280 x 800 display.
const (
	W = 1280
	H = 800
)

// The three panes of the MFD/PFD/EIS layout (PG section 1), as the trainer
// divides the screen: 40% PFD, the MFD, and the EIS strip. The bottom row is
// the knob function bar.
var (
	pfdRect = image.Rect(0, 0, 514, 782)
	mfdRect = image.Rect(517, 0, 1027, 782)
	eisRect = image.Rect(1030, 0, W, 782)
	barRect = image.Rect(0, 782, W, H)
)

func init() {
	panels.Register(panels.Info{Type: Type, Title: "GDU 1210 (TXi PFD/MFD/EIS)", Screen: true, User: true,
		New: func(cfg panels.Config) (bus.Panel, error) {
			env, _ := cfg.Env.(*navbus.Env)
			return NewWithEnv(env), nil
		}})
}

// Panel is a GDU 1210. Its methods are safe for concurrent use.
type Panel struct {
	ctlOnce  sync.Once
	controls *avsys.Controls // ctl()

	mu    sync.Mutex
	port  bus.Port
	ctx   context.Context
	cmds  chan simCmd
	plans map[bus.Addr]nav.SharedPlan
	trend trends
	knob  string // the PFD knob's function (bottom bar): HDG, ALT, VS, CRS, BARO
	now   func() time.Time
	env   *navbus.Env // navigation data and terrain for the map, or nil
	set   settings
	// pend holds values the panel just sent, shown until the simulator
	// reports them, so a fast knob builds on its own steps (input.go)
	pend     map[string]pending
	prevBaro float64  // the pilot's setting before STD BARO, hPa
	alert    altAlert // selected altitude alerting (phase5.go)
	aural    auralState
	lean     leanState // peak EGT while lean assist is on
	// lastInput is when a control was last used; the knob goes back to
	// heading ctlIdle later (ctlmenu.go)
	lastInput time.Time
	// the G-meter's attained extremes since power-up or Reset Min/Max
	gMin, gMax float64
	gSeen      bool
	engc       engineComp // fuel computer, hours, advisories (engmenu.go)
	webState
}

// settings are the pilot's display choices.
type settings struct {
	mfdPage     string
	rangeNM     float64 // MFD map
	trfcRangeNM float64 // traffic page
	hsiRangeNM  float64 // HSI map
	northUp     bool
	hsiMap      bool // the HSI shows the map, with the deviation strip (PG 4-2)

	// the PFD menus (pfdmenu.go) and the MFD page menus (mfdmenu.go)
	pm, mm menuNav

	// bearing pointers (HSI Setup > Bearing Pointers, PG 3-71): on, and
	// their sources "GPS1", "GPS2", "NAV1"
	brgOn              [2]bool
	bearing1, bearing2 string
	// reference speed bugs (Airspeeds, PG 3-32): Glide, Vr, Vx, Vy on, and
	// speeds set by the pilot (0: the profile's)
	vsOn    [4]bool
	vsKt    [4]float64
	minsOn  bool // minimums set and shown (PG 3-41)
	minsFt  float64
	minsSrc int  // minimums source: minsOff, minsBaro, minsTempComp
	full    bool // full-screen PFD with the EIS strip (PG section 1)
	svt     bool // synthetic vision terrain on the attitude display (PG 4-13)
	leanOn  bool // lean assist on the engine page (PG section 9)

	// HSI map overlays (HSI Setup > Overlays) and the datalink weather
	// source
	hsiTopo, hsiTerrain, hsiTraffic, hsiObst bool
	wxSrc                                    int
	// TAWS-B / SVT
	svtHorizon, svtSigns, tawsInh bool
	// PFD Setup (PG 3-6)
	clockOn     bool
	timeFmt     int     // timeUTC, time12, time24
	localOff    float64 // hours from UTC
	dalt        bool    // the temperature field shows density altitude
	tempRef     int     // tempSAT, tempTAT, tempISA
	tempF       bool    // °F
	menuTimeout int     // seconds
	baroSync    bool
	windOn      bool
	cdiPreview  bool
	aglOn       bool
	rollInd     bool
	baroAlert   bool
	transAlt    float64 // feet
	gmeterOn    bool
	gGauge      bool // G-meter style Gauge (else Digital)

	prevPage string // the MFD page Back returns to

	// MFD map: view, detail, airways and the Map Setup lists (mfdmenu.go)
	mapView, mapDetail, airways int
	trackUp                     bool
	setupTab, setupScroll       int
	setupList                   int // the item an open Select Range list sets
	setupOn                     [nSetup]bool
	setupVal                    [nSetup]int
	// terrain page (Terrain Menu)
	terrArc, terrPlan, terrLegend bool

	// engine page menus (engmenu.go)
	fcScroll, advScroll  int
	advOn                [nAdv]bool
	advVal               [nAdv]float64
	leanAlertOn          [2]bool
	leanAlertDeg         [2]float64 // degrees from peak; 0 unset
	leanAlertLOP         [2]bool    // lean of peak, else rich of peak
	ffPeak               bool
	fuelSync, acWeight   bool // Sync From Gauges offered; Aircraft Weight on
	fullCap, tabCap, zfw float64
	mkp, mkpText         string // the open MFD keypad and its text
	mkpFresh             bool
	mconfirm             string // an open confirmation: "lean"
	advList              bool   // the engine advisory list is open

	// control menus and the keypad (ctlmenu.go)
	ctl     string // the open control menu: HDG, ALT, IAS, VS, BARO, CRS
	kp      string // the function the keypad enters, or ""
	kpText  string // what the keypad shows
	kpFresh bool   // kpText is the old value: the first key replaces it
	// map overlays (map menu)
	mapTopo, mapTerrain, mapAirspace, mapRunways, mapTraffic bool
}

// defaultSettings match the trainer at power-up: the Home page, the HSI
// map with TOPO and traffic, SVT, the V-speed bugs off, BARO minimums
// with no altitude set, and the PFD Setup and Map Setup choices it showed.
var defaultSettings = func() settings {
	s := settings{mfdPage: pageHome, rangeNM: 20, trfcRangeNM: 6, hsiRangeNM: 10, hsiMap: true,
		minsFt: 500, minsSrc: minsBaro, svt: true,
		bearing1: "GPS1", bearing2: "GPS2",
		hsiTopo: true, hsiTraffic: true, hsiObst: true,
		svtSigns: true,
		clockOn:  true, timeFmt: timeUTC, menuTimeout: 30, windOn: true, cdiPreview: true, aglOn: true,
		baroAlert: true, transAlt: 18000, gmeterOn: true,
		mapTopo: true, mapAirspace: true, mapRunways: true, mapTraffic: true,
		terrPlan: false,
		ffPeak:   true, fuelSync: true, acWeight: true}
	for i, it := range advItems {
		s.advVal[i] = it.def
	}
	for i, it := range setupItems {
		s.setupOn[i], s.setupVal[i] = it.def, it.vdef()
	}
	return s
}()

type simCmd struct {
	id  labels.Cmd
	to  bus.Selector
	rec []byte
}

// New returns a display unit without navigation data: the map shows the
// flight plan and traffic only.
func New() *Panel { return NewWithEnv(nil) }

// NewWithEnv returns a display unit whose map also shows airports, navaids
// and terrain from env.
func NewWithEnv(env *navbus.Env) *Panel {
	return &Panel{plans: map[bus.Addr]nav.SharedPlan{}, cmds: make(chan simCmd, 64), knob: "HDG", now: time.Now,
		env: env, set: defaultSettings, pend: map[string]pending{}, prevBaro: 1013.25}
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSoftware)
	d.Impl = "fshub gdu1210"
	d.Roles = []string{"display", "pfd", "mfd", "eis"}
	d.Subscribes = []labels.Label{labels.Attitude, labels.AirData, labels.GPSPosition, labels.SimInfo,
		labels.CDISource, labels.NavSolution, labels.NavReceiver, labels.APState, labels.Engines, labels.VertSolution, labels.Airframe, labels.Traffic,
		labels.AFCSState}
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch, labels.CmdDrag}
	d.Caps = []string{"screen.1280x800"}
	// the PFD's heading, altitude, vertical speed and airspeed selections
	// are the autopilot's controls: a unit of them (panels/avsys)
	p.ctl().Describe(&d)
	return d
}

// Run implements bus.Panel. Commands go out one at a time, in the order the
// controls were moved.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	p.mu.Lock()
	p.port, p.ctx = port, ctx
	p.mu.Unlock()
	p.env.SyncSim(ctx, port) // the gateway's airports and fixes, for the map
	port.Subscribe(p.Descriptor().Subscribes...)
	navbus.ServeInput(port, p)
	ctl := p.ctl()
	ctl.Start(ctx, port)
	navbus.WatchPlans(port, func(owner bus.Addr, sp nav.SharedPlan) {
		p.mu.Lock()
		p.plans[owner] = sp
		p.mu.Unlock()
	})
	var lastErr time.Time
	for {
		select {
		case <-ctx.Done():
			return nil
		case c := <-p.cmds:
			if c.to.Role == "sim" && ctl.Take(c.id, c.rec) {
				continue // a change to the autopilot controls' shared state
			}
			cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			_, err := port.Command(cctx, c.to, c.id, c.rec)
			cancel()
			if err != nil && time.Since(lastErr) > 10*time.Second {
				lastErr = time.Now()
				slog.Error("gdu1210: command", "cmd", labels.CmdName(c.id), "error", err)
			}
		}
	}
}

// ctl returns the display's units of the systems it controls.
func (p *Panel) ctl() *avsys.Controls {
	p.ctlOnce.Do(func() { p.controls = avsys.NewControls("gdu1210", avsys.APC) })
	return p.controls
}

// send queues a command. A full queue drops it: controls are moved by
// hand, so that only happens with no sim panel to take them.
func (p *Panel) send(to bus.Selector, id labels.Cmd, rec []byte) {
	select {
	case p.cmds <- simCmd{id, to, rec}:
	default:
	}
}

func (p *Panel) simSet(name string, index uint8, v float64) {
	num, _ := labels.SimVarByName(name)
	p.send(bus.ToRole("sim"), labels.CmdSimSet, labels.SimSetCmd{Var: num, Index: index, Value: float32(v)}.Append(nil))
}

func (p *Panel) simInc(name string, index uint8, n float64) {
	num, _ := labels.SimVarByName(name)
	p.send(bus.ToRole("sim"), labels.CmdSimInc, labels.SimSetCmd{Var: num, Index: index, Value: float32(n)}.Append(nil))
}

// Draw implements bus.Screen.
func (p *Panel) Draw() image.Image { return p.DrawScaled(1) }

// DrawScaled renders the display at s device pixels per panel pixel.
func (p *Panel) DrawScaled(s int) image.Image {
	if s < 1 {
		s = 1
	}
	c := gfx.NewScaled(W, H, s)
	p.expireCtl()
	st := p.snapshot()
	render(c, st)
	return c.Img
}

// fullShift moves the PFD right in the full layout, so it sits in the
// middle of the space the MFD leaves.
const fullShift = (1027 - 514) / 2

// render draws a whole screen from a snapshot. Tests call it directly.
// In the full layout the PFD takes the PFD and MFD panes, centred, with
// its attitude display across both (PG section 1: PFD/EIS).
func render(c *gfx.Canvas, st state) {
	c.Fill(c.Bounds(), paneSep) // shows in the gaps between the panes
	if st.full {
		drawPFD(c.Sub(image.Rect(0, 0, mfdRect.Max.X, pfdRect.Max.Y)).Translate(image.Pt(fullShift, 0)), st)
		if st.ctl == "" && st.kp == "" { // a control menu hides it (trainer)
			drawKey(c, mfdKey, "MFD", white) // back to the split layout
		}
	} else {
		drawPFD(c.Sub(pfdRect), st)
		drawMFD(c.Sub(mfdRect), st)
	}
	drawEIS(c.Sub(eisRect), st)
	drawBar(c.Sub(barRect), st)
}
