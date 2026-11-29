// Package flightctl is the flight test panel (FLT#n): hand controls for
// steering the aircraft while testing a navigator, like the control panel
// of the Garmin GNS/GTN Windows trainer. It has a SPEED slider, an
// altitude readout with UP and DN, autopilot HDG, NAV and ALT buttons with
// a mode readout, and an HSI with a rotating compass card, heading bug,
// course pointer, deviation bar and GS flags. Knobs at the HSI's bottom
// corners set the course (CRS, the OBS) and the heading bug (HDG).
//
// The panel only reads labels and sends SIM_* commands to the sim panel,
// so it drives MSFS, X-Plane or the demo aircraft (panels/sim/demo) the
// same way. The HSI follows the nav source the gateway's coupler selected
// (CDI_SOURCE): that navigator's NAV_SOLUTION on GPS, the simulator's
// NAV_RECEIVER on VLOC.
//
// The layout follows the trainer's panel loosely and is drawn with our own
// simple shapes; nothing is copied from the trainer (gns/README.md).
package flightctl

import (
	"context"
	"image"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sensor"
)

// Type is the panel type name.
const Type = "fshub.flightctl"

// Screen size in panel pixels.
const (
	W = 640
	H = 300
)

// Speed slider range, knots. The bottom of the slider is 0, which stops
// the demo aircraft; flying speeds start at MinFlight. A speed between
// them goes to the nearer one.
const (
	MinSpeed  = 0
	MinFlight = 40
	MaxSpeed  = 250
)

func init() {
	panels.Register(panels.Info{Type: Type, Title: "Flight test panel", Screen: true, User: true,
		New: func(panels.Config) (bus.Panel, error) { return New(), nil }})
}

// pendingFor is how long a value the panel just sent (heading bug, course,
// speed) is shown instead of what the simulator reports, so a fast knob
// turn builds on its own steps instead of a value that lags behind.
const pendingFor = 1500 * time.Millisecond

// Panel is the flight test panel. Its methods are safe for concurrent use.
type Panel struct {
	ctlOnce  sync.Once
	controls *avsys.Controls // ctl()

	mu     sync.Mutex
	port   bus.Port
	cmds   chan simCmd
	now    func() time.Time
	bug    pending
	crs    pending
	speed  pending
	handle http.Handler
}

// pending is a value the panel sent and the time it sent it.
type pending struct {
	v  float64
	at time.Time
}

type simCmd struct {
	id  labels.Cmd
	rec []byte
}

// New returns a flight test panel.
func New() *Panel {
	p := &Panel{cmds: make(chan simCmd, 64), now: time.Now}
	p.handle = p.newHandler()
	return p
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSoftware)
	d.Impl = "fshub flight test panel"
	d.Roles = []string{"flight-controls"}
	d.Subscribes = []labels.Label{labels.Attitude, labels.AirData, labels.APState, labels.CDISource,
		labels.NavSolution, labels.NavReceiver}
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch, labels.CmdDrag}
	d.Caps = []string{"screen.640x300"}
	// its HDG, ALT and mode controls are the autopilot's controls: a unit
	// of them (panels/avsys)
	p.ctl().Describe(&d)
	return d
}

// Run implements bus.Panel. Commands go to the sim panel one at a time, in
// the order the controls were moved.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	p.mu.Lock()
	p.port = port
	p.mu.Unlock()
	port.Subscribe(p.Descriptor().Subscribes...)
	navbus.ServeInput(port, p)
	ctl := p.ctl()
	ctl.Start(ctx, port)
	var lastErr time.Time
	for {
		select {
		case <-ctx.Done():
			return nil
		case c := <-p.cmds:
			if ctl.Take(c.id, c.rec) {
				continue // a change to the autopilot controls' shared state
			}
			cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			_, err := port.Command(cctx, bus.ToRole("sim"), c.id, c.rec)
			cancel()
			if err != nil && time.Since(lastErr) > 10*time.Second {
				lastErr = time.Now()
				slog.Error("flightctl: simulator command", "cmd", labels.CmdName(c.id), "error", err)
			}
		}
	}
}

// Handler serves the panel's browser page.
func (p *Panel) Handler() http.Handler { return p.handle }

// ctl returns the panel's units of the systems it controls.
func (p *Panel) ctl() *avsys.Controls {
	p.ctlOnce.Do(func() { p.controls = avsys.NewControls("flightctl", avsys.APC) })
	return p.controls
}

// send queues a command for the sim panel. A full queue drops it: the
// controls are moved by hand, so that only happens with no sim panel.
func (p *Panel) send(id labels.Cmd, rec []byte) {
	select {
	case p.cmds <- simCmd{id, rec}:
	default:
	}
}

func (p *Panel) setVar(name string, index uint8, v float64) {
	num, _ := labels.SimVarByName(name)
	p.send(labels.CmdSimSet, labels.SimSetCmd{Var: num, Index: index, Value: float32(v)}.Append(nil))
}

func (p *Panel) incVar(name string, index uint8, n float64) {
	num, _ := labels.SimVarByName(name)
	p.send(labels.CmdSimInc, labels.SimSetCmd{Var: num, Index: index, Value: float32(n)}.Append(nil))
}

// fresh returns a label's record when it is usable: present, recent and
// not flagged failed.
func (p *Panel) fresh(l labels.Label, src bus.Addr) ([]byte, bool) {
	p.mu.Lock()
	port := p.port
	p.mu.Unlock()
	if port == nil {
		return nil, false
	}
	if src == 0 {
		src = sensor.Source(port, l) // the sensor this panel reads
	}
	s, ok := port.Latest(l, src)
	if !ok || s.Status == bus.FailureWarning || s.Status == bus.NoComputedData || time.Since(s.At) > navbus.MaxAge {
		return nil, false
	}
	return s.Rec, true
}

func (p *Panel) apState() (labels.APStateRec, bool) {
	rec, ok := p.fresh(labels.APState, 0)
	if !ok {
		return labels.APStateRec{}, false
	}
	return labels.DecodeAPState(rec), true
}

func (p *Panel) airData() (labels.AirDataRec, bool) {
	rec, ok := p.fresh(labels.AirData, 0)
	if !ok {
		return labels.AirDataRec{}, false
	}
	return labels.DecodeAirData(rec), true
}

// value returns the pending value while it is recent, else the reported one.
func (p *Panel) value(pv *pending, reported float64) float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !pv.at.IsZero() && p.now().Sub(pv.at) < pendingFor {
		return pv.v
	}
	return reported
}

func (p *Panel) remember(pv *pending, v float64) {
	p.mu.Lock()
	pv.v, pv.at = v, p.now()
	p.mu.Unlock()
}

// HeadingBug is the heading bug shown, degrees magnetic.
func (p *Panel) HeadingBug() float64 {
	ap, _ := p.apState()
	return p.value(&p.bug, float64(ap.HeadingLock))
}

// Course is the course the HSI's pointer shows, degrees magnetic: the nav
// source's course when it has one, else NAV1's OBS. The CRS knob turns it
// from there, so in the navigator's OBS mode the first click moves the
// course one degree from where it is.
func (p *Panel) Course() float64 {
	var crs float64
	if d := p.CDI(); d.Valid {
		crs = d.CourseMag
	} else if rec, ok := p.fresh(labels.NavReceiver, 0); ok {
		crs = float64(labels.DecodeNavReceiver(rec).ObsCourseMag)
	}
	return p.value(&p.crs, crs)
}

// Speed is the speed the slider shows: what it last set, else the
// indicated airspeed.
func (p *Panel) Speed() float64 {
	ad, _ := p.airData()
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.speed.at.IsZero() {
		return p.speed.v
	}
	return float64(ad.IAS)
}

// SetSpeed moves the slider: the selected airspeed (AP_AIRSPEED), which
// the demo aircraft flies at and a real simulator's autopilot holds. 0
// stops the demo aircraft where it is; below MinFlight the speed goes to
// 0 or MinFlight, whichever is nearer.
func (p *Panel) SetSpeed(kt float64) {
	kt = math.Round(math.Max(MinSpeed, math.Min(MaxSpeed, kt)))
	if kt < MinFlight {
		if kt >= MinFlight/2 {
			kt = MinFlight
		} else {
			kt = MinSpeed
		}
	}
	p.mu.Lock()
	same := !p.speed.at.IsZero() && p.speed.v == kt
	p.mu.Unlock()
	if same {
		return
	}
	p.remember(&p.speed, kt)
	p.setVar("AP_AIRSPEED", 0, kt)
}

// TurnHeading turns the HDG knob n degrees.
func (p *Panel) TurnHeading(n int) {
	v := norm360(math.Round(p.HeadingBug()) + float64(n))
	p.remember(&p.bug, v)
	p.setVar("HEADING_BUG", 0, v)
}

// TurnCourse turns the CRS knob n degrees (NAV1 OBS, which also sets the
// navigator's course in OBS mode).
func (p *Panel) TurnCourse(n int) {
	v := norm360(math.Round(p.Course()) + float64(n))
	p.remember(&p.crs, v)
	p.setVar("NAV_OBS", 1, v)
}

// Altitude moves the selected altitude n detents of 100 ft (UP/DN).
func (p *Panel) Altitude(n int) {
	for ; n > 0; n-- {
		p.incVar("AP_ALTITUDE", 0, 1)
	}
	for ; n < 0; n++ {
		p.incVar("AP_ALTITUDE", 0, -1)
	}
}

// Mode presses an autopilot mode button: "HDG", "NAV" or "ALT". A mode
// that is on goes off. Turning a mode on with the autopilot off engages
// it as well.
func (p *Panel) Mode(name string) {
	ap, _ := p.apState()
	v, on := "", false
	switch strings.ToUpper(name) {
	case "HDG":
		v, on = "AP_HEADING_HOLD", ap.HeadingHold
	case "NAV":
		v, on = "AP_NAV_HOLD", ap.NavHold
	case "ALT":
		v, on = "AP_ALTITUDE_HOLD", ap.AltitudeHold
	default:
		return
	}
	if !on && !ap.Master {
		p.setVar("AP_MASTER", 0, 1)
	}
	val := 1.0
	if on {
		val = 0
	}
	p.setVar(v, 0, val)
}

// ModeText is the autopilot mode readout: the lateral then the vertical
// mode ("NAV ALT"), "AP" with no mode, or "AP OFF".
func (p *Panel) ModeText() string {
	ap, ok := p.apState()
	if !ok {
		return "----"
	}
	var m []string
	switch {
	case ap.NavHold:
		m = append(m, "NAV")
	case ap.HeadingHold:
		m = append(m, "HDG")
	}
	if ap.AltitudeHold {
		m = append(m, "ALT")
	}
	if len(m) == 0 {
		if ap.Master {
			return "AP"
		}
		return "AP OFF"
	}
	return strings.Join(m, "  ")
}

// Key implements bus.Input: "HDG", "NAV", "ALT", "UP", "DN".
func (p *Panel) Key(name string, hold bool) {
	switch strings.ToUpper(name) {
	case "UP":
		p.Altitude(1)
	case "DN", "DOWN":
		p.Altitude(-1)
	default:
		p.Mode(name)
	}
}

// Knob implements bus.Input: "CRS" and "HDG" in degrees, "SPD" in knots,
// "ALT" in 100 ft detents.
func (p *Panel) Knob(name string, n int) {
	switch strings.ToUpper(name) {
	case "CRS", "OBS":
		p.TurnCourse(n)
	case "HDG":
		p.TurnHeading(n)
	case "SPD":
		// below MinFlight a click down stops and a click up starts
		kt := math.Round(p.Speed()) + float64(n)
		if kt < MinFlight {
			kt = MinSpeed
			if n > 0 {
				kt = MinFlight
			}
		}
		p.SetSpeed(kt)
	case "ALT":
		p.Altitude(n)
	}
}

// Touch implements bus.Input.
func (p *Panel) Touch(x, y int) { p.touch(x, y) }

// Drag implements bus.Input: a finger on the speed slider moves it.
func (p *Panel) Drag(x, y, dx, dy int) {
	if image.Pt(x, y).In(sliderHit) {
		p.SetSpeed(speedAt(y))
	}
}

// touch acts on a tap and returns what it hit, so the browser page knows
// whether holding should repeat it or a drag should follow.
func (p *Panel) touch(x, y int) hit {
	pt := image.Pt(x, y)
	switch {
	case pt.In(sliderHit):
		p.SetSpeed(speedAt(y))
		return hitDrag
	case pt.In(upBtn):
		p.Altitude(1)
		return hitRepeat
	case pt.In(dnBtn):
		p.Altitude(-1)
		return hitRepeat
	case near(pt, crsKnob, knobR+6):
		p.TurnCourse(knobStep(pt, crsKnob))
		return hitRepeat
	case near(pt, hdgKnob, knobR+6):
		p.TurnHeading(knobStep(pt, hdgKnob))
		return hitRepeat
	}
	for i, r := range modeBtns {
		if pt.In(r) {
			p.Mode(modeNames[i])
			return hitOnce
		}
	}
	return hitNone
}

// wheel turns whatever is under the pointer n steps.
func (p *Panel) wheel(x, y, n int) {
	pt := image.Pt(x, y)
	switch {
	case near(pt, crsKnob, knobR+6):
		p.TurnCourse(n)
	case near(pt, hdgKnob, knobR+6):
		p.TurnHeading(n)
	case pt.In(speedBox):
		p.Knob("SPD", 5*n)
	case pt.In(altBox):
		p.Altitude(n)
	}
}

type hit int

const (
	hitNone hit = iota
	hitOnce
	hitRepeat
	hitDrag
)

func (h hit) String() string { return [...]string{"none", "once", "repeat", "drag"}[h] }

// knobStep: the left half of a knob turns it down, the right half up.
func knobStep(pt, c image.Point) int {
	if pt.X < c.X {
		return -1
	}
	return 1
}

func near(a, b image.Point, r int) bool {
	dx, dy := a.X-b.X, a.Y-b.Y
	return dx*dx+dy*dy <= r*r
}

func norm360(v float64) float64 {
	v = math.Mod(v, 360)
	if v < 0 {
		v += 360
	}
	return v
}
