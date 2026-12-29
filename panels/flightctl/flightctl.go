// Package flightctl is the Demo Aircraft window (FLT#n): it shows the demo
// aircraft (panels/sim/demo) from outside, flying over the real ground, and
// has the controls to fly it. It is the demo's own window, as MSFS and
// X-Plane have theirs, so it works with the demo aircraft only: with a real
// simulator, or with none, it says so and its controls do nothing.
//
// It has no instruments: those are the panels'. Under the view (view.go)
// are the heading, the course and the speed, each with − and +; FLY HDG,
// PAUSE and LEVEL; a stick; and who flies the aircraft now.
//
//   - HEADING is the heading bug and FLY HDG has the demo's own pilot fly
//     it (its HDG mode, through the AP controls). With fshub's autopilot
//     on, that flies it.
//   - COURSE is NAV 1's OBS.
//   - SPEED is the throttle, on the demo aircraft's scale.
//   - The stick selects a bank and a pitch angle, and the aircraft holds
//     them (STICK, which the sim panel's servos fly, panels/sim servo.go).
//     Dragging its knob moves it, and a tap beside the knob moves it one
//     step that way. With no pitch selected the aircraft keeps its
//     altitude, in a turn too. Moving the stick takes the
//     aircraft from the demo's pilot. fshub's autopilot keeps it until AP
//     DISENGAGE.
//
// The button at the top right of the view opens a slider that sets the
// cloud base, for practising instrument approaches (cloud.go).
//
// Where the aircraft is, is set on the instructor panel.
//
// The panel type keeps its first name, fshub.flightctl: it was the flight
// test panel.
package flightctl

import (
	"context"
	"image"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/failures"
	"github.com/irai/fshub/panels/navbus"
)

// Type is the panel type name.
const Type = "fshub.flightctl"

// Screen size in panel pixels.
const (
	W = 640
	H = 480
)

// Speeds, knots. 0 stops the demo aircraft where it is; flying speeds start
// at MinFlight. A speed between them goes to the nearer one. − and + step
// it by SpeedStep.
const (
	MinSpeed  = 0
	MinFlight = 40
	MaxSpeed  = 250
	SpeedStep = 5
)

// The stick. It moves in steps, so an angle is easy to find again, and stays
// where it is put until LEVEL.
const (
	BankStep  = 5  // degrees of bank
	MaxBank   = 30 // degrees
	PitchStep = 1  // degrees of pitch
	MaxPitch  = 10 // degrees
)

// Hold to repeat: a control held down acts again after repeatDelay, then
// every repeatEvery, until it is let go (Release). After fastAfter repeats
// it goes fastBy times as fast, so a heading half way round is not a long
// wait.
const (
	repeatDelay = 400 * time.Millisecond
	repeatEvery = 120 * time.Millisecond
	fastAfter   = 10
	fastBy      = 5
)

func init() {
	panels.Register(panels.Info{Type: Type, Title: "Demo Aircraft", Group: panels.GroupTools, Screen: true, User: true, Fixed: true,
		Data: []string{panels.DataAirports, panels.DataTerrain},
		New: func(cfg panels.Config) (bus.Panel, error) {
			env, _ := cfg.Env.(*navbus.Env)
			return NewWithEnv(env), nil
		}})
}

// pendingFor is how long a course the panel just sent is shown instead of
// what the simulator reports, so a fast knob turn builds on its own steps
// instead of a value that lags behind. The course belongs to no system;
// the heading bug comes from the unit of the autopilot system, which holds
// it the same way (HeadingBug).
const pendingFor = 1500 * time.Millisecond

// Panel is the Demo Aircraft window. Its methods are safe for concurrent
// use.
type Panel struct {
	ctlOnce  sync.Once
	controls *avsys.Controls // ctl()
	env      *navbus.Env     // terrain and runways for the view, or nil
	now      func() time.Time

	mu      sync.Mutex
	port    bus.Port
	crs     pending
	speed   pending
	stick   stick
	cloud   cloud         // cloud.go
	procs   *navdb.ProcDB // the runways' thresholds, from the gateway; or nil
	grabbed time.Time     // when the stick took the aircraft from the demo's pilot

	mmu    sync.Mutex // the motion (motion.go)
	places history[place]
	points history[angles]
	moves  int

	dmu    sync.Mutex // one drawing at a time
	scene  scene
	frames gfx.FramePool

	rmu    sync.Mutex // the control held down on a local screen
	rgen   int
	rtimer *time.Timer
	rat    image.Point
	holds  hit         // what the finger drags: hitDrag the stick, hitCloud the slider
	grip   image.Point // where on the stick's knob it holds it
}

// stick is where the stick is, degrees: the bank to hold, right positive,
// and the pitch to hold, nose up from level flight. 0 and 0 is let go.
type stick struct {
	bank, pitch int
	// level is the pitch attitude of level flight when the pitch was
	// selected: the angle of attack. At low speed the nose is well above the
	// horizon in level flight, and "5° up" from the horizon would descend.
	level float64
}

func (s stick) held() bool { return s.bank != 0 || s.pitch != 0 }

// rec is the stick as STICK. While the stick has the aircraft the servos
// also hold wings level, so a bank taken off by hand rolls out smoothly.
func (s stick) rec() (r labels.StickRec) {
	if s.held() {
		r.Axes, r.BankDeg = labels.AxisRoll, float32(s.bank)
	}
	if s.pitch != 0 {
		r.PitchHold, r.PitchDeg = true, float32(s.level+float64(s.pitch))
	}
	return r
}

// pending is a value the panel sent and the time it sent it.
type pending struct {
	v  float64
	at time.Time
}

// New returns a Demo Aircraft window without terrain or runways.
func New() *Panel { return NewWithEnv(nil) }

// NewWithEnv returns a Demo Aircraft window that shows env's terrain and
// runways.
func NewWithEnv(env *navbus.Env) *Panel { return &Panel{env: env, now: time.Now} }

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSoftware)
	d.Impl = "fshub demo aircraft window"
	d.Roles = []string{"flight-controls"}
	d.Subscribes = []labels.Label{labels.Attitude, labels.AirData, labels.GPSPosition, labels.SimInfo, labels.APState,
		labels.NavReceiver, labels.AFCSState, labels.Airframe}
	d.Publishes = []bus.LabelRate{{Label: labels.Stick, MaxHz: labels.Info(labels.Stick).MaxHz}}
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch, labels.CmdDrag}
	d.Caps = []string{"screen.640x480"}
	// the heading and FLY HDG are the autopilot's controls: a unit of them
	// (panels/avsys)
	p.ctl().Describe(&d)
	return d
}

// Run implements bus.Panel. Commands go out through the autopilot
// controls (ctl), one at a time, in the order the controls were moved.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	p.mu.Lock()
	p.port = port
	st := p.stick
	p.mu.Unlock()
	p.env.SyncSim(ctx, port) // the gateway's airports, for the runways
	if p.env != nil && p.env.DB != nil {
		procs := p.env.ProcDB(port)
		p.mu.Lock()
		p.procs = procs
		p.mu.Unlock()
	}
	navbus.WatchPlans(port, func(_ bus.Addr, sp nav.SharedPlan) { p.setPlan(sp) }) // the approach's airport, for the cloud
	port.Subscribe(p.Descriptor().Subscribes...)
	port.Publish(labels.Stick, bus.Normal, st.rec().Append(nil))
	// commands from other panels and bezels carry no release, so a touch
	// from them never repeats
	navbus.ServeInput(port, remote{p})
	p.ctl().Start(ctx, port)
	defer p.stopRepeat()
	tk := time.NewTicker(checkEvery)
	defer tk.Stop()
	for {
		select {
		case <-tk.C:
			p.sample()
			// the stick lets go when someone else takes the aircraft: a bank
			// held from before must not come back later
			if _, _, held := p.Stick(); held && (p.taken() || !p.simState().demo) {
				p.Level()
			}
		case <-ctx.Done():
			// give the controls back at once rather than waiting for STICK
			// to go stale
			port.Publish(labels.Stick, bus.Normal, labels.StickRec{}.Append(nil))
			return nil
		}
	}
}

// checkEvery is how often the panel looks who flies the aircraft.
const checkEvery = 250 * time.Millisecond

// grabFor is how long after the stick took the aircraft the demo's pilot
// may still be reported as flying it.
const grabFor = 2 * time.Second

// ctl returns the panel's units of the systems it controls: the heading
// bug and the autopilot modes are the autopilot system's; the throttle and
// the course go to the sim panel as SIM_SET commands, in the order sent.
func (p *Panel) ctl() *avsys.Controls {
	p.ctlOnce.Do(func() { p.controls = avsys.NewControls("flightctl", avsys.APC) })
	return p.controls
}

// simState is what flies in the cockpit now.
type simState struct {
	demo     bool   // the demo aircraft
	name     string // the simulator's name for people, "" for none
	canPause bool
	paused   bool
}

func (p *Panel) simState() (st simState) {
	p.mu.Lock()
	port := p.port
	p.mu.Unlock()
	if port == nil {
		return st
	}
	sp, ok := failures.SimPanel(port.Directory().List(), 0)
	if !ok {
		return st
	}
	st.demo, st.canPause = sp.Desc.HasCap(navbus.CapSimDemo), sp.Desc.HasCap(navbus.CapSimPause)
	st.name = "A simulator"
	if s, ok := p.signal(labels.SimInfo); ok {
		si := labels.DecodeSimInfo(s.Rec)
		st.paused = si.Paused
		if si.Sim != "" {
			st.name = navbus.SimTitle(si.Sim)
		}
	}
	return st
}

func (p *Panel) apState() (labels.APStateRec, bool) {
	s, ok := p.signal(labels.APState)
	if !ok {
		return labels.APStateRec{}, false
	}
	return labels.DecodeAPState(s.Rec), true
}

func (p *Panel) airData() (labels.AirDataRec, bool) {
	s, ok := p.signal(labels.AirData)
	if !ok {
		return labels.AirDataRec{}, false
	}
	return labels.DecodeAirData(s.Rec), true
}

func (p *Panel) attitude() (labels.AttitudeRec, bool) {
	s, ok := p.signal(labels.Attitude)
	if !ok {
		return labels.AttitudeRec{}, false
	}
	return labels.DecodeAttitude(s.Rec), true
}

// HeadingBug is the heading bug shown, degrees magnetic: the autopilot
// system's, which holds a change the pilot just made against the
// simulator's read-back (AGENTS.md, "Systems and primaries", rule 4); the
// simulator's without one.
func (p *Panel) HeadingBug() float64 {
	if a, ok := p.ctl().APC(); ok {
		return float64(a.Heading)
	}
	ap, _ := p.apState()
	return float64(ap.HeadingLock)
}

// TurnHeading turns the heading bug n degrees.
func (p *Panel) TurnHeading(n int) {
	p.ctl().Set("HEADING_BUG", 0, float32(geo.Norm360(math.Round(p.HeadingBug())+float64(n))))
}

// FlyingHeading reports whether the demo's pilot or fshub's autopilot flies
// the heading bug.
func (p *Panel) FlyingHeading() bool {
	const on = labels.APModeMaster | labels.APModeHDG
	a, ok := p.ctl().APC()
	return ok && a.Modes&on == on
}

// FlyHeading has the heading bug flown, at the present altitude, or stops
// that: the aircraft then keeps the altitude and the heading it has. The
// stick lets go.
func (p *Panel) FlyHeading() {
	if p.FlyingHeading() {
		p.ctl().Set("AP_HEADING_HOLD", 0, 0)
		return
	}
	p.Level()
	p.ctl().Set("AP_MASTER", 0, 1)
	p.ctl().Set("AP_HEADING_HOLD", 0, 1)
}

// Course is the course shown, degrees magnetic: NAV 1's OBS.
func (p *Panel) Course() float64 {
	var crs float64
	if s, ok := p.signal(labels.NavReceiver); ok {
		crs = float64(labels.DecodeNavReceiver(s.Rec).ObsCourseMag)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.crs.at.IsZero() && p.now().Sub(p.crs.at) < pendingFor {
		return p.crs.v
	}
	return crs
}

// TurnCourse turns the course n degrees (NAV 1's OBS, which also sets the
// navigator's course in OBS mode).
func (p *Panel) TurnCourse(n int) {
	v := geo.Norm360(math.Round(p.Course()) + float64(n))
	p.mu.Lock()
	p.crs = pending{v, p.now()}
	p.mu.Unlock()
	p.ctl().Set("NAV_OBS", 1, float32(v))
}

// Speed is the speed shown: what the panel last set, else the indicated
// airspeed.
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
// throttle (demo.FullThrottleKt): the scale for THROTTLE.
const fullThrottleKt = 300.0

// SetSpeed sets the throttle so the demo aircraft flies level at kt. The
// selected airspeed is the autopilot's target and is not touched. 0 stops
// the aircraft where it is; below MinFlight the speed goes to 0 or
// MinFlight, whichever is nearer.
func (p *Panel) SetSpeed(kt float64) {
	kt = math.Round(clamp(kt, MinSpeed, MaxSpeed))
	if kt < MinFlight {
		if kt >= MinFlight/2 {
			kt = MinFlight
		} else {
			kt = MinSpeed
		}
	}
	p.mu.Lock()
	same := !p.speed.at.IsZero() && p.speed.v == kt
	p.speed = pending{kt, p.now()}
	p.mu.Unlock()
	if !same {
		p.ctl().Set("THROTTLE", 1, float32(throttlePct(kt)))
	}
}

// changeSpeed changes the speed by kt knots. Below MinFlight a step down
// stops and a step up starts.
func (p *Panel) changeSpeed(kt float64) {
	v := math.Round(p.Speed()) + kt
	if v < MinFlight {
		v = MinSpeed
		if kt > 0 {
			v = MinFlight
		}
	}
	p.SetSpeed(v)
}

// stepSpeed moves the speed n steps, to a multiple of SpeedStep.
func (p *Panel) stepSpeed(n int) {
	v := p.Speed()
	to := math.Round(v/SpeedStep)*SpeedStep + float64(n*SpeedStep)
	p.changeSpeed(to - math.Round(v))
}

// throttlePct is the throttle, %, for a level speed of kt.
func throttlePct(kt float64) float64 {
	return math.Min(100, math.Round(kt/fullThrottleKt*1000)/10)
}

// Pause stops the demo aircraft's clock, or starts it again (SIM_PAUSE).
func (p *Panel) Pause() {
	st := p.simState()
	if st.demo && st.canPause {
		p.ctl().Send(labels.CmdSimPause, labels.SimPauseCmd{Paused: !st.paused}.Append(nil))
	}
}

// APEngaged reports whether an autopilot flies the aircraft: the demo's own
// pilot (AP_STATE) or fshub's (AFCS_STATE).
func (p *Panel) APEngaged() bool {
	ap, ok := p.apState()
	return ok && ap.Master || p.autopilot()
}

// autopilot reports whether one of fshub's autopilots flies the aircraft.
// The stick is off while it does.
func (p *Panel) autopilot() bool {
	s, ok := p.signal(labels.AFCSState)
	return ok && labels.DecodeAFCSState(s.Rec).AP
}

// taken reports whether something other than the stick flies the aircraft.
func (p *Panel) taken() bool {
	if p.autopilot() {
		return true
	}
	p.mu.Lock()
	grabbed := p.grabbed
	p.mu.Unlock()
	return p.now().Sub(grabbed) > grabFor && p.APEngaged()
}

// take gives the aircraft to the stick: the demo's own pilot lets go. It
// reports false while fshub's autopilot flies, which keeps the aircraft
// until AP DISENGAGE.
func (p *Panel) take() bool {
	if p.autopilot() {
		return false
	}
	if p.APEngaged() {
		p.mu.Lock()
		p.grabbed = p.now()
		p.mu.Unlock()
		p.Disengage()
	}
	return true
}

// Disengage turns the autopilot off (AP DISENGAGE), through the AP
// controls as any autopilot head does (panels/avsys).
func (p *Panel) Disengage() { p.ctl().Set("AP_MASTER", 0, 0) }

// Pilot says who flies the aircraft and how.
func (p *Panel) Pilot() (who, how string) {
	if p.autopilot() {
		s, _ := p.signal(labels.AFCSState)
		r := labels.DecodeAFCSState(s.Rec)
		return "Autopilot", strings.TrimSpace(r.LatActive + "  " + r.VertActive)
	}
	if _, _, held := p.Stick(); held {
		return "You", "with the stick"
	}
	ap, _ := p.apState()
	switch {
	case ap.HeadingHold:
		how = "to the heading"
	case ap.NavHold:
		how = "along the GPS course"
	case ap.VsHold, ap.FLC:
		how = "to a new altitude"
	case ap.AltitudeHold:
		how = "holding altitude"
	default:
		how = "straight and level"
	}
	return "Demo pilot", how
}

// levelPitch is the pitch attitude that flies level now: the angle of
// attack, without the part a turn adds.
func (p *Panel) levelPitch() float64 {
	s, ok := p.signal(labels.Airframe)
	if !ok {
		return 0
	}
	a := labels.DecodeAirframe(s.Rec)
	bank := 0.0
	if at, ok := p.attitude(); ok {
		bank = clamp(float64(at.Roll), -60, 60) * math.Pi / 180
	}
	zero := float64(a.ZeroLiftAOADeg)
	return zero + (float64(a.AOADeg)-zero)*math.Cos(bank)
}

// Roll moves the stick n steps of BankStep further right (negative: left),
// up to MaxBank.
func (p *Panel) Roll(n int) {
	bank, pitch, _ := p.Stick()
	p.putStick(bank+n*BankStep, pitch)
}

// Pitch moves the stick n steps of PitchStep nose up (negative: down), up
// to MaxPitch.
func (p *Panel) Pitch(n int) {
	bank, pitch, _ := p.Stick()
	p.putStick(bank, pitch+n*PitchStep)
}

// putStick selects a bank and a pitch, to the nearest step.
func (p *Panel) putStick(bank, pitch int) {
	if !p.take() {
		return
	}
	snap := func(v, step, lim int) int {
		return min(max(round(float64(v)/float64(step))*step, -lim), lim)
	}
	bank, pitch = snap(bank, BankStep, MaxBank), snap(pitch, PitchStep, MaxPitch)
	level := p.levelPitch()
	p.moveStick(func(s *stick) {
		if s.pitch == 0 {
			s.level = level // kept while a pitch is held, so it stays put
		}
		s.bank, s.pitch = bank, pitch
	})
}

// knob is the middle of the stick's knob on its pad.
func (p *Panel) knob() image.Point {
	bank, pitch, _ := p.Stick()
	return padMid().Add(image.Pt(bank*padTravelX/MaxBank, -pitch*padTravelY/MaxPitch))
}

// dragStick has the knob follow the finger that took it at grip.
func (p *Panel) dragStick(at, grip image.Point) {
	d := at.Sub(grip).Sub(padMid())
	p.putStick(round(float64(d.X)*MaxBank/padTravelX), round(float64(-d.Y)*MaxPitch/padTravelY))
}

// touchStick is a touch on the pad: on the knob it takes hold of it, without
// moving it; beside it, it moves the stick one step toward that side.
func (p *Panel) touchStick(at image.Point) hit {
	d := at.Sub(padMid())
	edge := abs(d.X) >= padArrowX || abs(d.Y) >= padArrowY
	if g := at.Sub(p.knob()); !edge && g.X*g.X+g.Y*g.Y <= (knobR+3)*(knobR+3) {
		p.rmu.Lock()
		p.grip = g
		p.rmu.Unlock()
		return hitDrag
	}
	switch across := abs(d.X)*stickPad.Dy() > abs(d.Y)*stickPad.Dx(); {
	case across && d.X > 0:
		p.Roll(1)
	case across:
		p.Roll(-1)
	case d.Y < 0:
		p.Pitch(1)
	default:
		p.Pitch(-1)
	}
	return hitOnce
}

func abs(v int) int { return max(v, -v) }

// Level lets go of the controls. The demo aircraft then rolls its wings
// level and holds the altitude it is at.
func (p *Panel) Level() { p.moveStick(func(s *stick) { *s = stick{} }) }

// FlyLevel is the LEVEL button: the aircraft flies straight and level,
// whether the stick or the demo's pilot had it.
func (p *Panel) FlyLevel() {
	if p.take() {
		p.Level()
	}
}

// Stick is the bank (right positive) and the pitch (nose up from level
// flight) the stick holds, degrees, and whether it has the aircraft.
func (p *Panel) Stick() (bank, pitch int, held bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stick.bank, p.stick.pitch, p.stick.held()
}

// moveStick changes the stick and sends it (STICK) if it moved. The bus
// resends it at the label's minimum rate, which keeps the sim panel holding
// it.
func (p *Panel) moveStick(f func(*stick)) {
	p.mu.Lock()
	was := p.stick
	f(&p.stick)
	st, port := p.stick, p.port
	p.mu.Unlock()
	if port != nil && st != was {
		port.Publish(labels.Stick, bus.Normal, st.rec().Append(nil))
	}
}

// Key implements bus.Input: "LEFT", "RIGHT", "UP" (nose up), "DN" or
// "DOWN" (nose down), "LEVEL", "FLY_HDG", "PAUSE", and "AP_DISC" (AP
// DISENGAGE).
func (p *Panel) Key(name string, hold bool) {
	if !p.simState().demo {
		return
	}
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
		p.FlyLevel()
	case "FLY_HDG":
		p.FlyHeading()
	case "PAUSE":
		p.Pause()
	}
}

// Knob implements bus.Input: "CRS" and "HDG" in degrees, "SPD" in knots,
// "ROLL" in steps of BankStep, "PITCH" in steps of PitchStep, and "CLOUD",
// the cloud base, in steps of 10 ft.
func (p *Panel) Knob(name string, n int) {
	if n == 0 || !p.simState().demo {
		return
	}
	switch strings.ToUpper(name) {
	case "CRS", "OBS":
		p.TurnCourse(n)
	case "HDG":
		p.TurnHeading(n)
	case "SPD":
		p.changeSpeed(float64(n))
	case "ROLL":
		p.Roll(n)
	case "PITCH":
		p.Pitch(n)
	case "CLOUD":
		p.stepCloud(n)
	}
}

// Touch implements bus.Input for a local screen (a panel window or the
// Pi's screen), which says when the finger comes up (Release): a control
// held down repeats until then, and the stick follows the finger.
func (p *Panel) Touch(x, y int) {
	p.stopRepeat()
	h := p.touch(x, y, 1)
	p.rmu.Lock()
	p.holds = h
	p.rmu.Unlock()
	if h == hitRepeat {
		p.startRepeat(image.Pt(x, y))
	}
}

// Release is told by a local screen when the finger or button comes up.
// The stick stays where it is.
func (p *Panel) Release(x, y int) {
	p.stopRepeat()
	p.rmu.Lock()
	was := p.holds
	p.holds = hitNone
	p.rmu.Unlock()
	if was == hitCloud {
		p.showCloud(cloudLinger)
	}
}

// Wheel turns whatever is under the mouse on a local screen n steps, ten
// times as far with Shift.
func (p *Panel) Wheel(x, y, n int, shift bool) {
	if shift {
		n *= 10
	}
	pt := image.Pt(x, y)
	switch {
	case !p.simState().demo:
	case pt.In(hdgBox):
		p.TurnHeading(n)
	case pt.In(crsBox):
		p.TurnCourse(n)
	case pt.In(spdBox):
		p.stepSpeed(n)
	case pt.In(cloudBtn):
		p.stepCloud(n)
	case pt.In(cloudBox) && p.cloudNow().open(p.now()):
		p.showCloud(cloudLinger)
		p.stepCloud(n)
	}
}

// Drag implements bus.Input: the stick follows the finger that took it, off
// its pad too. A finger that slides off a held control stops its repeat.
func (p *Panel) Drag(x, y, dx, dy int) {
	pt := image.Pt(x, y)
	p.rmu.Lock()
	off, holds, grip := p.rtimer != nil && !sameControl(p.rat, pt), p.holds, p.grip
	p.rmu.Unlock()
	if off {
		p.stopRepeat()
	}
	switch {
	case holds != hitDrag && holds != hitCloud, !p.simState().demo:
	case holds == hitCloud:
		p.slideCloud(x)
	default:
		p.dragStick(pt, grip)
	}
}

func (p *Panel) startRepeat(at image.Point) {
	p.rmu.Lock()
	defer p.rmu.Unlock()
	p.rgen++
	gen, count := p.rgen, 0
	p.rat = at
	var tick func()
	tick = func() {
		p.rmu.Lock()
		if gen != p.rgen {
			p.rmu.Unlock()
			return
		}
		p.rtimer = time.AfterFunc(repeatEvery, tick)
		count++
		n := 1
		if count > fastAfter {
			n = fastBy
		}
		p.rmu.Unlock()
		p.touch(at.X, at.Y, n)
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
// mirrors). They send no release, so a touch never starts a repeat; one that
// takes the stick's knob has the drags after it move the stick, until the
// next touch.
type remote struct{ p *Panel }

func (r remote) Key(name string, hold bool) { r.p.Key(name, hold) }
func (r remote) Knob(name string, n int)    { r.p.Knob(name, n) }
func (r remote) Touch(x, y int) {
	h := r.p.touch(x, y, 1)
	r.p.rmu.Lock()
	r.p.holds = h
	r.p.rmu.Unlock()
}
func (r remote) Drag(x, y, dx, dy int) { r.p.Drag(x, y, dx, dy) }

// touch acts on a tap, n steps for a − or +, and returns what it hit, so
// the front end knows whether holding should repeat it or a drag should
// follow.
func (p *Panel) touch(x, y, n int) hit {
	if !p.simState().demo {
		return hitNone
	}
	pt := image.Pt(x, y)
	if p.cloudNow().open(p.now()) {
		if pt.In(cloudBox) {
			p.slideCloud(x)
			return hitCloud
		}
		p.showCloud(0) // a touch anywhere else closes it
		if pt.In(cloudBtn) {
			return hitOnce
		}
	}
	switch {
	case pt.In(cloudBtn):
		p.showCloud(cloudIdle)
		return hitOnce
	case pt.In(hdgBox):
		p.TurnHeading(n * signAt(pt, hdgBox))
		return hitRepeat
	case pt.In(crsBox):
		p.TurnCourse(n * signAt(pt, crsBox))
		return hitRepeat
	case pt.In(spdBox):
		p.stepSpeed(signAt(pt, spdBox)) // the range is short: no fast steps
		return hitRepeat
	case pt.In(flyBtn):
		p.FlyHeading()
		return hitOnce
	case pt.In(pauseBtn):
		p.Pause()
		return hitOnce
	case p.autopilot():
		if pt.In(apBtn) {
			p.Disengage()
			return hitOnce
		}
		return hitNone // the stick is off while fshub's autopilot flies
	case pt.In(levelBtn):
		p.FlyLevel()
		return hitOnce
	case pt.In(stickPad):
		return p.touchStick(pt)
	}
	return hitNone
}

type hit int

const (
	hitNone hit = iota
	hitOnce
	hitRepeat
	hitDrag
	hitCloud
)

func (h hit) String() string { return [...]string{"none", "once", "repeat", "drag", "cloud"}[h] }

// signAt: the left half of a box steps down, the right half up.
func signAt(pt image.Point, r image.Rectangle) int {
	if pt.X < r.Min.X+r.Dx()/2 {
		return -1
	}
	return 1
}

// sameControl reports whether two points are on the same half of the same
// box, so a finger that wobbles keeps its repeat.
func sameControl(a, b image.Point) bool {
	for _, r := range []image.Rectangle{hdgBox, crsBox, spdBox} {
		if a.In(r) {
			return b.In(r) && signAt(a, r) == signAt(b, r)
		}
	}
	return false
}
