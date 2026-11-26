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
	"encoding/json"
	"image"
	"log/slog"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/panels"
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
}

// settings are the pilot's display choices.
type settings struct {
	mfdPage     string
	rangeNM     float64 // MFD map
	trfcRangeNM float64 // traffic page
	hsiRangeNM  float64 // HSI map
	northUp     bool
	hsiMap      bool // the HSI shows the map, with the deviation strip (PG 4-2)
}

// defaultSettings match the trainer at power-up: the map page and the HSI
// map on.
var defaultSettings = settings{mfdPage: pageMap, rangeNM: 20, trfcRangeNM: 6, hsiRangeNM: 10, hsiMap: true}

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
		env: env, set: defaultSettings}
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSoftware)
	d.Impl = "fshub gdu1210"
	d.Roles = []string{"display", "pfd", "mfd", "eis"}
	d.Subscribes = []labels.Label{labels.Attitude, labels.AirData, labels.GPSPosition, labels.SimInfo,
		labels.CDISource, labels.NavSolution, labels.NavReceiver, labels.APState, labels.Engines, labels.VertSolution, labels.Airframe, labels.Traffic}
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch, labels.CmdDrag}
	d.Caps = []string{"screen.1280x800"}
	return d
}

// Run implements bus.Panel. Commands go out one at a time, in the order the
// controls were moved.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	p.mu.Lock()
	p.port, p.ctx = port, ctx
	p.mu.Unlock()
	port.Subscribe(p.Descriptor().Subscribes...)
	navbus.ServeInput(port, p)
	port.Objects().Watch(navbus.ObjFPL, navbus.FPLSchema2, func(o bus.Object) {
		var sp nav.SharedPlan
		if json.Unmarshal(o.Data, &sp) == nil {
			p.mu.Lock()
			p.plans[o.Owner] = sp
			p.mu.Unlock()
		}
	})
	var lastErr time.Time
	for {
		select {
		case <-ctx.Done():
			return nil
		case c := <-p.cmds:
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
	st := p.snapshot()
	render(c, st)
	return c.Img
}

// render draws a whole screen from a snapshot. Tests call it directly.
func render(c *gfx.Canvas, st state) {
	c.Fill(c.Bounds(), bezelBg)
	drawPFD(c.Sub(pfdRect), st)
	drawMFD(c.Sub(mfdRect), st)
	drawEIS(c.Sub(eisRect), st)
	drawBar(c.Sub(barRect), st)
}

// Knob functions of the PFD control knob, in the order the bottom bar
// lists them (PG section 1: HDG, ALT, VS, IAS, CRS, BARO). IAS needs a selected
// airspeed the simulators don't report, so it is left out for now.
var knobFuncs = []string{"HDG", "ALT", "VS", "CRS", "BARO"}

// Key implements bus.Input.
//
//   - "CDI" cycles the HSI's nav source: each navigator's GPS, then VLOC
//     (PG 3-56, CDI source selector).
//   - "PFD_PUSH" is a push of the PFD knob: with HDG selected it is HDG
//     SYNC, the bug to the current heading (PG 3-52).
//   - "PFD_FUNC" steps the knob to its next function, as tapping the next
//     control on the touchscreen does.
//   - "MFD" shows the next MFD page (MAP, TRFC, FPL, ENG).
//   - "MAP_ORIENT" switches the maps between heading up and north up.
//   - "HSI_MAP" switches the HSI between the map with a deviation strip
//     and the standard HSI with its course needle (PG 4-2).
func (p *Panel) Key(name string, hold bool) {
	switch name {
	case "CDI":
		p.cycleCDI()
	case "MFD":
		p.mu.Lock()
		for i, pg := range mfdPages {
			if pg == p.set.mfdPage {
				p.set.mfdPage = mfdPages[(i+1)%len(mfdPages)]
				break
			}
		}
		p.mu.Unlock()
	case "MAP_ORIENT":
		p.mu.Lock()
		p.set.northUp = !p.set.northUp
		p.mu.Unlock()
	case "HSI_MAP":
		p.mu.Lock()
		p.set.hsiMap = !p.set.hsiMap
		p.mu.Unlock()
	case "PFD_FUNC":
		p.mu.Lock()
		for i, f := range knobFuncs {
			if f == p.knob {
				p.knob = knobFuncs[(i+1)%len(knobFuncs)]
				break
			}
		}
		p.mu.Unlock()
	case "PFD_PUSH":
		// BARO to standard needs a SIM_SET of the baro setting, which
		// the MSFS binding does not have yet (phase 4).
		if p.knobFunc() == "HDG" {
			if st := p.snapshot(); st.attOK {
				p.simSet("HEADING_BUG", 0, math.Round(float64(st.att.HeadingMag)))
			}
		}
	}
}

func (p *Panel) knobFunc() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.knob
}

// Knob implements bus.Input. "PFD" turns the PFD knob, which adjusts the
// selected function; "HDG", "ALT", "VS", "CRS" and "BARO" select the
// function and adjust it in one go (hardware panels with one knob each).
// n is the number of detents, positive clockwise. "RANGE" zooms the MFD
// map or traffic page out (clockwise) or in, "HSI_RANGE" the HSI map.
func (p *Panel) Knob(name string, n int) {
	switch name {
	case "RANGE":
		p.mu.Lock()
		if p.set.mfdPage == pageTrfc {
			p.set.trfcRangeNM = stepRange(trafficRanges, p.set.trfcRangeNM, n)
		} else {
			p.set.rangeNM = stepRange(mapRanges, p.set.rangeNM, n)
		}
		p.mu.Unlock()
		return
	case "HSI_RANGE":
		p.mu.Lock()
		p.set.hsiRangeNM = stepRange(mapRanges, p.set.hsiRangeNM, n)
		p.mu.Unlock()
		return
	}
	if name == "PFD" {
		name = p.knobFunc()
	} else {
		p.mu.Lock()
		for _, f := range knobFuncs {
			if f == name {
				p.knob = f
			}
		}
		p.mu.Unlock()
	}
	switch name {
	case "HDG":
		p.simInc("HEADING_BUG", 0, float64(n))
	case "ALT":
		p.simInc("AP_ALTITUDE", 0, float64(n)) // 100 ft per detent (PG 3-40)
	case "VS":
		p.simInc("AP_VERTICAL_SPEED", 0, float64(n))
	case "BARO":
		p.simInc("BARO_SETTING_MB", 0, float64(n))
	case "CRS":
		st := p.snapshot()
		if st.nav.ok {
			p.simSet("NAV_OBS", 1, normDeg(st.nav.crs+float64(n)))
		}
	}
}

// Touch implements bus.Input: the CDI key under the HSI switches the nav
// source, the controls above the HSI and on the tapes pick the knob
// function, as on the touchscreen.
func (p *Panel) Touch(x, y int) {
	pt := image.Pt(x, y)
	switch {
	case pt.In(cdiKey):
		p.Key("CDI", false)
	case pt.In(hdgCtl):
		p.setKnob("HDG")
	case pt.In(crsCtl):
		p.setKnob("CRS")
	case pt.In(vsCtl):
		p.setKnob("VS")
	case pt.In(selAltBox):
		p.setKnob("ALT")
	case pt.In(baroBox):
		p.setKnob("BARO")
	case pt.In(menuKey):
		p.Key("HSI_MAP", false)
	case pt.In(barRect):
		pfd, mfd := barLayout()
		for _, k := range pfd {
			if pt.In(k.r) {
				p.setKnob(k.name)
			}
		}
		for _, k := range mfd {
			if pt.In(k.r) && slices.Contains(mfdPages, k.name) {
				p.mu.Lock()
				p.set.mfdPage = k.name
				p.mu.Unlock()
			}
		}
	}
}

// trafficRanges are the traffic page's outer ring radii (PG section 7).
var trafficRanges = []float64{2, 6, 12, 24}

func (p *Panel) setKnob(f string) {
	p.mu.Lock()
	p.knob = f
	p.mu.Unlock()
}

// Drag implements bus.Input.
func (p *Panel) Drag(x, y, dx, dy int) {}

// cycleCDI selects the next nav source for HSI 1: each navigator's GPS, then
// the first navigator's VLOC.
func (p *Panel) cycleCDI() {
	p.mu.Lock()
	port := p.port
	p.mu.Unlock()
	if port == nil {
		return
	}
	srcs := navbus.NavSources(port.Directory())
	type opt struct {
		addr bus.Addr
		vloc bool
	}
	var opts []opt
	for _, s := range srcs {
		opts = append(opts, opt{s.Addr, false})
	}
	if len(srcs) > 0 {
		opts = append(opts, opt{srcs[0].Addr, true})
	}
	if len(opts) == 0 {
		return
	}
	cur, _ := p.cdiSource()
	next := 0
	for i, o := range opts {
		if o.addr == bus.Addr(cur.Src) && o.vloc == cur.VLOC {
			next = (i + 1) % len(opts)
		}
	}
	o := opts[next]
	p.send(bus.ToRole("sim"), labels.CmdNavSourceSelect, labels.NavSourceSelectCmd{HSI: 1, Src: uint8(o.addr), VLOC: o.vloc}.Append(nil))
}
