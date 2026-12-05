package xplane

import (
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/irai/fshub/fs"
)

// Flight controls for fshub's own autopilot servos (fs.FlightControls).
//
// The servos read their own datarefs with RREF rather than the DATA
// output, whose rate is whatever X-Plane's data output settings say. The
// datarefs have the three rates of fs.ControlsRate; the shared
// fs.ControlsPacer says which, and which axis moves to write.
//
// The servos move the controls by taking the joystick over, one axis at a
// time (sim/operation/override/override_joystick_pitch and so on), and
// writing the yoke ratios. Trim needs no override.

var _ fs.FlightControls = (*XPlane12)(nil)

const (
	controlsFastHz = 40
	controlsSlowHz = 4
	// slipFullDeg is the ball deflection taken as full scale: slip_deg is
	// degrees of ball travel, and a turn coordinator's ball has about 8
	// degrees each way. Check live.
	slipFullDeg = 8
)

// The servos' datarefs, in the order of controlsRefs.
const (
	ctlTheta = iota
	ctlPhi
	ctlQ
	ctlP
	ctlR
	ctlSlip
	ctlIAS
	ctlVS
	ctlOnGround
	ctlElevator
	ctlTrim
	ctlServos
	numCtlRefs
)

// controlsRefs are the servos' datarefs. Their ids come from the same
// counter as fshub's other datarefs, so processRREF tells them apart.
var controlsRefs = [numCtlRefs]dataRef{
	ctlTheta:    {id: newDataRefID(), name: "sim/flightmodel/position/theta"}, // degrees, nose up positive
	ctlPhi:      {id: newDataRefID(), name: "sim/flightmodel/position/phi"},   // degrees, right bank positive
	ctlQ:        {id: newDataRefID(), name: "sim/flightmodel/position/Q"},     // pitch rate, deg/s
	ctlP:        {id: newDataRefID(), name: "sim/flightmodel/position/P"},     // roll rate, deg/s
	ctlR:        {id: newDataRefID(), name: "sim/flightmodel/position/R"},     // yaw rate, deg/s
	ctlSlip:     {id: newDataRefID(), name: "sim/cockpit2/gauges/indicators/slip_deg"},
	ctlIAS:      {id: newDataRefID(), name: "sim/flightmodel/position/indicated_airspeed"}, // knots
	ctlVS:       {id: newDataRefID(), name: "sim/flightmodel/position/vh_ind_fpm"},
	ctlOnGround: {id: newDataRefID(), name: "sim/flightmodel/failures/onground_any"},
	// the surfaces after any stability augmentation, -1 full down, 1 full up
	ctlElevator: {id: newDataRefID(), name: "sim/flightmodel2/controls/pitch_ratio"},
	ctlTrim:     {id: newDataRefID(), name: "sim/cockpit2/controls/elevator_trim"}, // -1 down, 1 up
	ctlServos:   {id: newDataRefID(), name: "sim/cockpit2/autopilot/servos_on"},
}

// xpBallSign turns X-Plane's ball (sim/cockpit2/gauges/indicators/
// slip_deg, ball left positive) into fshub's, ball right positive. Live
// (2026-12-05, Baron 58): in a 50° right bank with full right rudder,
// yawing at 9°/s where a coordinated turn yaws at 6°/s, a skid with the ball
// to the left, slip_deg read +4.4. Taken as ball right, the yaw damper
// stepped on the wrong side of the ball, ran the rudder to its limit, and
// the rudder rolled the aircraft against the ailerons: the AP lost the
// heading and the pitch trim ran to full nose up.
const xpBallSign = -1

// xpStateSign turns X-Plane signs into the fs.ControlState conventions.
// X-Plane's flight model uses the usual aircraft signs, so all are 1; they
// still need a live check.
var xpStateSign = struct {
	pitch, bank, pitchRate, rollRate, yawRate, ball, elevator, trim float64
}{
	pitch: 1, // theta: nose up positive. Check live.
	bank:  1, // phi: right wing down positive, as DATA output 17 the core instruments use. Check live.
	// P, Q, R are body rates: roll right, pitch up and yaw right positive.
	// Check live.
	pitchRate: 1, rollRate: 1, yawRate: 1,
	// slip_deg is ball left positive (xpBallSign).
	ball: xpBallSign,
	// pitch_ratio and elevator_trim: 1 is full up (nose up), per
	// DataRefs.txt. Check live.
	elevator: 1, trim: 1,
}

// xpAxes are the dataref each axis writes, the override that hands the
// axis to fshub ("" for trim, which needs none), and the sign from
// fs.ControlInput (aileron right wing down, elevator nose up, rudder nose
// right, trim nose up positive). Check live.
var xpAxes = [fs.NumAxes]struct {
	ref, override string
	sign          float64
}{
	// -1 full left, 1 full right
	fs.AxisAileron: {"sim/joystick/yoke_roll_ratio", "sim/operation/override/override_joystick_roll", 1},
	// -1 full down (push), 1 full up (pull)
	fs.AxisElevator: {"sim/joystick/yoke_pitch_ratio", "sim/operation/override/override_joystick_pitch", 1},
	// -1 full left, 1 full right; overriding it turns auto-coordination off
	fs.AxisRudder: {"sim/joystick/yoke_heading_ratio", "sim/operation/override/override_joystick_heading", 1},
	// -1 down, 1 up
	fs.AxisTrim: {"sim/cockpit2/controls/elevator_trim", "", 1},
}

// xpControls is the servos' side of the handler.
type xpControls struct {
	mu   sync.Mutex
	pace fs.ControlsPacer

	val   [numCtlRefs]float32
	have  [numCtlRefs]bool
	at    time.Time // when theta last arrived
	valid bool      // values are from the current subscription
}

// controlsValue stores one of the servos' datarefs (processRREF); false if
// id is not one.
func (h *XPlane12) controlsValue(id int32, v float32) bool {
	i := -1
	for k := range controlsRefs {
		if controlsRefs[k].id == id {
			i = k
			break
		}
	}
	if i < 0 {
		return false
	}
	c := &h.ctl
	c.mu.Lock()
	if c.pace.Rate() != fs.ControlsStopped {
		c.val[i], c.have[i] = v, true
		if i == ctlTheta {
			c.at = time.Now()
		}
	}
	c.mu.Unlock()
	return true
}

// controlState builds the fs.ControlState from the dataref values.
func controlState(v [numCtlRefs]float32, at time.Time) fs.ControlState {
	f := func(i int) float64 { return float64(v[i]) }
	sg := xpStateSign
	return fs.ControlState{
		PitchDeg:   sg.pitch * f(ctlTheta),
		BankDeg:    sg.bank * f(ctlPhi),
		PitchRate:  sg.pitchRate * f(ctlQ),
		RollRate:   sg.rollRate * f(ctlP),
		YawRate:    sg.yawRate * f(ctlR),
		SlipBall:   fs.Clamp1(sg.ball * f(ctlSlip) / slipFullDeg),
		IASKt:      f(ctlIAS),
		VSFPM:      f(ctlVS),
		OnGround:   v[ctlOnGround] >= 1,
		Elevator:   fs.Clamp1(sg.elevator * f(ctlElevator)),
		Trim:       fs.Clamp1(sg.trim * f(ctlTrim)),
		SimAPOn:    v[ctlServos] >= 1,
		SampleTime: at,
	}
}

// ControlState implements fs.FlightControls. ok waits for every dataref
// of the current subscription.
func (h *XPlane12) ControlState() (fs.ControlState, bool) {
	c := &h.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	c.pace.Polled(now)
	h.controlsRateLocked(now)
	if !c.valid {
		for _, ok := range c.have {
			if !ok {
				return fs.ControlState{}, false
			}
		}
		c.valid = true
	}
	return controlState(c.val, c.at), true
}

// SetControls implements fs.FlightControls. The axes are written as
// fs.ControlsPacer.Apply says; the override is written with an axis's
// first value and again on each refresh, in case UDP dropped it. An axis
// the servos stop using is given back, as ReleaseControls does.
func (h *XPlane12) SetControls(in fs.ControlInput) error {
	if h.conn == nil {
		return errNotConnected
	}
	c := &h.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	c.pace.Polled(now)
	c.pace.Used(now)
	h.controlsRateLocked(now)
	return c.pace.Apply(in, now, h.writeAxis, h.letGo)
}

// writeAxis writes one axis, taking it from the joystick first if asked.
func (h *XPlane12) writeAxis(axis int, v float64, takeOver bool) error {
	a := xpAxes[axis]
	if a.override != "" && takeOver {
		if err := h.sendDREF(a.override, 1); err != nil {
			return fmt.Errorf("xplane: %s: %w", a.override, err)
		}
	}
	if err := h.sendDREF(a.ref, float32(v*a.sign)); err != nil {
		return fmt.Errorf("xplane: %s: %w", a.ref, err)
	}
	return nil
}

// ReleaseControls implements fs.FlightControls: every axis fshub took
// over goes back to the joystick. Trim stays where it is.
func (h *XPlane12) ReleaseControls() error {
	if h.conn == nil {
		return errNotConnected
	}
	c := &h.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pace.Used(time.Now())
	return c.pace.Release(h.letGo)
}

// letGo gives an axis back to the joystick.
func (h *XPlane12) letGo(axis int) error {
	a := xpAxes[axis]
	if a.override == "" {
		return nil
	}
	if err := h.sendDREF(a.override, 0); err != nil {
		return fmt.Errorf("xplane: %s: %w", a.override, err)
	}
	return nil
}

// controlsRateLocked subscribes the servos' datarefs at the rate they are
// needed now, when that differs from the rate asked for.
func (h *XPlane12) controlsRateLocked(now time.Time) {
	c := &h.ctl
	changed, watch := c.pace.Update(now, h.shutdown || h.conn == nil, h.subscribeControls)
	if changed && c.pace.Rate() == fs.ControlsStopped {
		// the next subscription waits for every value again
		c.have, c.valid = [numCtlRefs]bool{}, false
	}
	if watch {
		time.AfterFunc(fs.ControlsWatch, h.controlsWatch)
	}
}

// subscribeControls subscribes the servos' datarefs at a rate. RREF with
// the same id changes the rate in place; rate 0 stops it.
func (h *XPlane12) subscribeControls(r fs.ControlsRate) error {
	hz := int32(0)
	switch r {
	case fs.ControlsSlow:
		hz = controlsSlowHz
	case fs.ControlsFast:
		hz = controlsFastHz
	}
	for _, d := range controlsRefs {
		if err := h.sendRREF(hz, d.id, d.name); err != nil {
			slog.Error("xplane: servo dataref", "dataref", d.name, "error", err)
			return err
		}
	}
	slog.Debug("xplane: servo dataref rate", "hz", hz)
	return nil
}

// controlsWatch slows and stops the servos' datarefs when the calls that
// would otherwise do it have stopped coming.
func (h *XPlane12) controlsWatch() {
	c := &h.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	h.controlsRateLocked(time.Now())
	if c.pace.Watched() {
		time.AfterFunc(fs.ControlsWatch, h.controlsWatch)
	}
}

// stopControls gives every axis back and stops the servos' datarefs
// (Close, through unsubscribeAll). An override left on would keep the
// pilot's joystick disconnected until X-Plane restarts.
func (h *XPlane12) stopControls() {
	c := &h.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.pace.Release(h.letGo); err != nil {
		slog.Error("xplane: servo release", "error", err)
	}
	if c.pace.Rate() != fs.ControlsStopped {
		for _, d := range controlsRefs {
			h.sendRREF(0, d.id, d.name)
		}
		c.pace.SetRate(fs.ControlsStopped)
		c.have, c.valid = [numCtlRefs]bool{}, false
	}
}
