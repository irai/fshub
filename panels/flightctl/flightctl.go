// Package flightctl is the flight test panel (FLT#n): hand controls for
// flying the aircraft while testing a navigator, like the control panel of
// the Garmin GNS/GTN Windows trainer. It has a SPEED slider, a stick (ROLL
// L and R, PITCH UP and DN, and LEVEL, which centres both), readouts of the
// altitude, vertical speed, pitch and bank, and an HSI with a rotating
// compass card, heading bug, course pointer, deviation bar and GS flags.
// Knobs at the HSI's bottom corners set the course (CRS, the OBS) and the
// heading bug (HDG); holding one keeps it turning.
//
// It has no autopilot controls: the aircraft is flown by hand. Each click
// of ROLL L or R banks the aircraft 5° further, and the bank is held; PITCH
// moves the elevator in steps that stay. The stick is the STICK label: the
// sim panel's servos hold the bank and set the elevator (panels/sim
// servo.go). LEVEL rolls the wings level, centres the elevator and gives
// the controls back. While an autopilot flies (AP_STATE or AFCS_STATE),
// the stick is off and the status box is AP DISENGAGE, which turns the
// autopilot off through the AP controls. The other controls send SIM_*
// commands to the sim panel, so the panel drives MSFS, X-Plane or the demo
// aircraft (panels/sim/demo) the same way. The HSI follows the nav source
// the gateway's coupler selected (CDI_SOURCE): that navigator's
// NAV_SOLUTION on GPS, the simulator's NAV_RECEIVER on VLOC.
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

// Stick steps. A click of ROLL banks the aircraft BankStep further, up to
// MaxBank; a press of PITCH moves the elevator PitchStep of its travel, up
// to MaxStick, about 200 fpm at 120 kt on the demo aircraft. Both stay
// until LEVEL.
const (
	BankStep  = 5.0  // degrees of bank per click
	MaxBank   = 30.0 // degrees
	PitchStep = 0.01 // elevator per press, of full travel
	MaxStick  = 0.5  // the most the elevator moves either way
)

// Hold to repeat: a control held down acts again after repeatDelay, then
// every repeatEvery, until it is let go (as the browser page does).
const (
	repeatDelay = 400 * time.Millisecond
	repeatEvery = 120 * time.Millisecond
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
	stick  labels.StickRec
	handle http.Handler

	rmu    sync.Mutex // the control held down on a local screen
	rgen   int
	rtimer *time.Timer
	rat    image.Point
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
		labels.NavSolution, labels.NavReceiver, labels.AFCSState}
	d.Publishes = []bus.LabelRate{{Label: labels.Stick, MaxHz: labels.Info(labels.Stick).MaxHz}}
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch, labels.CmdDrag}
	d.Caps = []string{"screen.640x300"}
	// its HDG knob is the heading bug, one of the autopilot's controls: a
	// unit of them (panels/avsys)
	p.ctl().Describe(&d)
	return d
}

// Run implements bus.Panel. Commands go to the sim panel one at a time, in
// the order the controls were moved.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	p.mu.Lock()
	p.port = port
	st := p.stick
	p.mu.Unlock()
	port.Subscribe(p.Descriptor().Subscribes...)
	port.Publish(labels.Stick, bus.Normal, st.Append(nil))
	// commands from other panels and bezels carry no release, so a touch
	// from them never repeats
	navbus.ServeInput(port, remote{p})
	ctl := p.ctl()
	ctl.Start(ctx, port)
	defer p.stopRepeat()
	var lastErr time.Time
	tk := time.NewTicker(apCheckEvery)
	defer tk.Stop()
	for {
		select {
		case <-tk.C:
			// the stick is off while the autopilot flies: a bank held from
			// before must not come back when it disengages
			if _, _, held := p.Stick(); held && p.APEngaged() {
				p.Level()
			}
		case <-ctx.Done():
			// give the controls back at once rather than waiting for STICK
			// to go stale
			port.Publish(labels.Stick, bus.Normal, labels.StickRec{}.Append(nil))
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

func (p *Panel) attitude() (labels.AttitudeRec, bool) {
	rec, ok := p.fresh(labels.Attitude, 0)
	if !ok {
		return labels.AttitudeRec{}, false
	}
	return labels.DecodeAttitude(rec), true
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

// fullThrottleKt is the speed the demo aircraft flies level at full
// throttle (demo.FullThrottleKt): the slider's scale for THROTTLE.
const fullThrottleKt = 300.0

// SetSpeed moves the slider: the throttle, scaled so the demo aircraft
// flies level at kt (fullThrottleKt is full throttle). The
// selected airspeed is the autopilot's target and is not touched. 0 stops
// the demo aircraft where it is; below MinFlight the speed goes to 0 or
// MinFlight, whichever is nearer.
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
	p.setVar("THROTTLE", 1, throttlePct(kt))
}

// throttlePct is the throttle, %, for a level speed of kt.
func throttlePct(kt float64) float64 {
	return math.Min(100, math.Round(kt/fullThrottleKt*1000)/10)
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

// Roll banks the aircraft n steps of BankStep further right (negative:
// left), up to MaxBank. The servos hold that bank until LEVEL; the first
// click starts from wings level.
func (p *Panel) Roll(n int) {
	if p.APEngaged() {
		return // the stick is off while the autopilot flies
	}
	p.moveStick(func(s *labels.StickRec) {
		s.Axes |= labels.AxisRoll
		b := math.Round((float64(s.BankDeg)+float64(n)*BankStep)/BankStep) * BankStep
		s.BankDeg = float32(math.Max(-MaxBank, math.Min(MaxBank, b)))
	})
}

// Pitch moves the stick n steps back, nose up (negative: forward, nose
// down).
func (p *Panel) Pitch(n int) {
	if p.APEngaged() {
		return
	}
	p.moveStick(func(s *labels.StickRec) {
		s.Axes |= labels.AxisPitch
		s.Elevator = stickAt(float64(s.Elevator) + float64(n)*PitchStep)
	})
}

// Level lets go of the controls: no bank held, the elevator centred. The
// demo aircraft then rolls its wings level and holds the altitude it is
// at; a simulator gets the surfaces back centred.
func (p *Panel) Level() {
	p.moveStick(func(s *labels.StickRec) { *s = labels.StickRec{} })
}

// apCheckEvery is how often the panel lets go of the stick while the
// autopilot is engaged.
const apCheckEvery = 250 * time.Millisecond

// APEngaged reports whether an autopilot flies the aircraft: the
// simulator's (AP_STATE, which also shows fshub's GFC 600 on the demo
// aircraft) or a GFC 600's (AFCS_STATE). The stick is off while it does.
func (p *Panel) APEngaged() bool {
	if ap, ok := p.apState(); ok && ap.Master {
		return true
	}
	if rec, ok := p.fresh(labels.AFCSState, 0); ok && labels.DecodeAFCSState(rec).AP {
		return true
	}
	return false
}

// Disengage turns the autopilot off (AP DISENGAGE), through the AP
// controls as any autopilot head does (panels/avsys), so the stick works
// again.
func (p *Panel) Disengage() { p.setVar("AP_MASTER", 0, 0) }

// Stick is where the stick is: the bank it holds (degrees, right
// positive), the elevator (-1..1), and whether the panel holds the
// controls.
func (p *Panel) Stick() (bank, elevator float64, held bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return float64(p.stick.BankDeg), float64(p.stick.Elevator), p.stick.Axes != 0
}

// moveStick changes the stick and sends it (STICK). The bus resends it at
// the label's minimum rate, which keeps the sim panel holding it.
func (p *Panel) moveStick(f func(*labels.StickRec)) {
	p.mu.Lock()
	f(&p.stick)
	st, port := p.stick, p.port
	p.mu.Unlock()
	if port != nil {
		port.Publish(labels.Stick, bus.Normal, st.Append(nil))
	}
}

// stickAt limits the elevator's travel, in steps of 1%, so steps that add
// up come back to exactly the centre.
func stickAt(v float64) float32 {
	return float32(math.Round(math.Max(-MaxStick, math.Min(MaxStick, v))*100) / 100)
}

// Key implements bus.Input: "LEFT", "RIGHT", "UP" (pitch up), "DN" or
// "DOWN" (pitch down), "LEVEL", and "AP_DISC" (AP DISENGAGE).
func (p *Panel) Key(name string, hold bool) {
	switch strings.ToUpper(name) {
	case "AP_DISC", "DISENGAGE":
		p.Disengage()
	case "LEFT", "ROLL_L":
		p.Roll(-1)
	case "RIGHT", "ROLL_R":
		p.Roll(1)
	case "UP", "PITCH_UP":
		p.Pitch(1)
	case "DN", "DOWN", "PITCH_DN":
		p.Pitch(-1)
	case "LEVEL":
		p.Level()
	}
}

// Knob implements bus.Input: "CRS" and "HDG" in degrees, "SPD" in knots,
// "ROLL" in steps of BankStep and "PITCH" in elevator steps.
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
	case "ROLL":
		p.Roll(n)
	case "PITCH":
		p.Pitch(n)
	}
}

// Touch implements bus.Input for a local screen (a panel window or the
// Pi's screen), which says when the finger comes up (Release): a control
// held down repeats until then.
func (p *Panel) Touch(x, y int) {
	p.stopRepeat()
	if p.touch(x, y) == hitRepeat {
		p.startRepeat(image.Pt(x, y))
	}
}

// Release is told by a local screen when the finger or button comes up.
func (p *Panel) Release(x, y int) { p.stopRepeat() }

// Wheel turns whatever is under the mouse on a local screen n steps, ten
// times as far with Shift.
func (p *Panel) Wheel(x, y, n int, shift bool) {
	if shift {
		n *= 10
	}
	p.wheel(x, y, n)
}

// Drag implements bus.Input: a finger on the speed slider moves it. A
// finger that slides off a held control stops its repeat.
func (p *Panel) Drag(x, y, dx, dy int) {
	pt := image.Pt(x, y)
	p.rmu.Lock()
	held := p.rtimer != nil && !sameControl(p.rat, pt)
	p.rmu.Unlock()
	if held {
		p.stopRepeat()
	}
	if pt.In(sliderHit) {
		p.SetSpeed(speedAt(y))
	}
}

func (p *Panel) startRepeat(at image.Point) {
	p.rmu.Lock()
	defer p.rmu.Unlock()
	p.rgen++
	gen := p.rgen
	p.rat = at
	var tick func()
	tick = func() {
		p.rmu.Lock()
		if gen != p.rgen {
			p.rmu.Unlock()
			return
		}
		p.rtimer = time.AfterFunc(repeatEvery, tick)
		p.rmu.Unlock()
		p.touch(at.X, at.Y)
	}
	p.rtimer = time.AfterFunc(repeatDelay, tick)
}

func (p *Panel) stopRepeat() {
	p.rmu.Lock()
	defer p.rmu.Unlock()
	p.rgen++
	if p.rtimer != nil {
		p.rtimer.Stop()
		p.rtimer = nil
	}
}

// remote is the panel's input from bus commands (other panels, bezels,
// mirrors). They send no release, so a touch never starts a repeat.
type remote struct{ p *Panel }

func (r remote) Key(name string, hold bool) { r.p.Key(name, hold) }
func (r remote) Knob(name string, n int)    { r.p.Knob(name, n) }
func (r remote) Touch(x, y int)             { r.p.touch(x, y) }
func (r remote) Drag(x, y, dx, dy int)      { r.p.Drag(x, y, dx, dy) }

// touch acts on a tap and returns what it hit, so the front end knows
// whether holding should repeat it or a drag should follow.
func (p *Panel) touch(x, y int) hit {
	pt := image.Pt(x, y)
	switch {
	case pt.In(sliderHit):
		p.SetSpeed(speedAt(y))
		return hitDrag
	case pt.In(apBtn) && p.APEngaged():
		p.Disengage()
		return hitOnce
	case pt.In(stickBox) && p.APEngaged():
		return hitNone // the stick is off while the autopilot flies
	case pt.In(rollLBtn):
		p.Roll(-1)
		return hitOnce // 5° a click: holding does not repeat
	case pt.In(rollRBtn):
		p.Roll(1)
		return hitOnce
	case pt.In(pitchUpBtn):
		p.Pitch(1)
		return hitRepeat
	case pt.In(pitchDnBtn):
		p.Pitch(-1)
		return hitRepeat
	case pt.In(levelBtn):
		p.Level()
		return hitOnce
	case near(pt, crsKnob, knobR+6):
		p.TurnCourse(knobStep(pt, crsKnob))
		return hitRepeat
	case near(pt, hdgKnob, knobR+6):
		p.TurnHeading(knobStep(pt, hdgKnob))
		return hitRepeat
	}
	return hitNone
}

// sameControl reports whether two points are on the same half of the same
// control, so a finger that wobbles keeps its repeat.
func sameControl(a, b image.Point) bool {
	for _, k := range []image.Point{crsKnob, hdgKnob} {
		if near(a, k, knobR+6) {
			return near(b, k, knobR+6) && knobStep(a, k) == knobStep(b, k)
		}
	}
	for _, r := range []image.Rectangle{pitchUpBtn, pitchDnBtn} {
		if a.In(r) {
			return b.In(r)
		}
	}
	return false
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
