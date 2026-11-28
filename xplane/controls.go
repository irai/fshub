package xplane

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/irai/fshub/fs"
)

// Flight controls for fshub's own autopilot servos (fs.FlightControls).
//
// The servos read their own datarefs with RREF rather than the DATA
// output, whose rate is whatever X-Plane's data output settings say. The
// sim panel polls ControlState all the time, engaged or not, so the
// datarefs have three rates: stopped until the first ControlState and
// again once nobody has asked for controlsIdle; slow while ControlState is
// polled but the servos are not driving (fresh enough for the servos' age
// check when they engage); and fast from the first SetControls until
// controlsLinger after the servos last drove or let go.
//
// The servos move the controls by taking the joystick over, one axis at a
// time (sim/operation/override/override_joystick_pitch and so on), and
// writing the yoke ratios. Trim needs no override.

var _ fs.FlightControls = (*XPlane12)(nil)

const (
	controlsLinger  = 5 * time.Second  // fast datarefs after the servos last drove
	controlsIdle    = 10 * time.Second // stop once ControlState is no longer polled
	controlsWatch   = 2 * time.Second  // how often the rate is checked between calls
	controlsRefresh = 250 * time.Millisecond
	// controlsDeadband is the smallest change written, in -1..1 units.
	controlsDeadband = 0.002
	controlsFastHz   = 40
	controlsSlowHz   = 4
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
	// slip_deg is taken as ball right positive, as the core instruments
	// already take it. Check live.
	ball: 1,
	// pitch_ratio and elevator_trim: 1 is full up (nose up), per
	// DataRefs.txt. Check live.
	elevator: 1, trim: 1,
}

// Servo axes, in the order of xpAxes.
const (
	axisAileron = iota
	axisElevator
	axisRudder
	axisTrim
	numAxes
)

// xpAxes are the dataref each axis writes, the override that hands the
// axis to fshub ("" for trim, which needs none), and the sign from
// fs.ControlInput (aileron right wing down, elevator nose up, rudder nose
// right, trim nose up positive). Check live.
var xpAxes = [numAxes]struct {
	ref, override string
	sign          float64
}{
	// -1 full left, 1 full right
	axisAileron: {"sim/joystick/yoke_roll_ratio", "sim/operation/override/override_joystick_roll", 1},
	// -1 full down (push), 1 full up (pull)
	axisElevator: {"sim/joystick/yoke_pitch_ratio", "sim/operation/override/override_joystick_pitch", 1},
	// -1 full left, 1 full right; overriding it turns auto-coordination off
	axisRudder: {"sim/joystick/yoke_heading_ratio", "sim/operation/override/override_joystick_heading", 1},
	// -1 down, 1 up
	axisTrim: {"sim/cockpit2/controls/elevator_trim", "", 1},
}

// Dataref rates of the servos' datarefs.
const (
	controlsStopped = iota
	controlsSlow
	controlsFast
)

// xpControls is the servos' side of the handler.
type xpControls struct {
	mu       sync.Mutex
	rate     int
	lastPoll time.Time
	lastUse  time.Time // last SetControls or ReleaseControls
	watching bool

	val   [numCtlRefs]float32
	have  [numCtlRefs]bool
	at    time.Time // when theta last arrived
	valid bool      // values are from the current subscription

	driving [numAxes]bool
	sent    [numAxes]float64
	sentAt  [numAxes]time.Time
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
	if c.rate != controlsStopped {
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
		SlipBall:   clamp1(sg.ball * f(ctlSlip) / slipFullDeg),
		IASKt:      f(ctlIAS),
		VSFPM:      f(ctlVS),
		OnGround:   v[ctlOnGround] >= 1,
		Elevator:   clamp1(sg.elevator * f(ctlElevator)),
		Trim:       clamp1(sg.trim * f(ctlTrim)),
		SimAPOn:    v[ctlServos] >= 1,
		SampleTime: at,
	}
}

// clamp1 limits v to -1..1.
func clamp1(v float64) float64 { return math.Max(-1, math.Min(1, v)) }

// ControlState implements fs.FlightControls. ok waits for every dataref
// of the current subscription.
func (h *XPlane12) ControlState() (fs.ControlState, bool) {
	c := &h.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	c.lastPoll = now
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

// SetControls implements fs.FlightControls. A value is written only when
// it moved by more than controlsDeadband, or controlsRefresh after it was
// last written (UDP may drop a packet). An axis the servos stop using is
// given back, as ReleaseControls does.
func (h *XPlane12) SetControls(in fs.ControlInput) error {
	if h.conn == nil {
		return errNotConnected
	}
	c := &h.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	c.lastUse, c.lastPoll = now, now
	h.controlsRateLocked(now)
	use := [numAxes]bool{in.UseAileron, in.UseElevator, in.UseRudder, in.UseTrim}
	val := [numAxes]float64{in.Aileron, in.Elevator, in.Rudder, in.Trim}
	var errs []error
	for i, a := range xpAxes {
		switch {
		case use[i]:
			v := clamp1(val[i])
			refresh := now.Sub(c.sentAt[i]) >= controlsRefresh
			if c.driving[i] && math.Abs(v-c.sent[i]) < controlsDeadband && !refresh {
				continue
			}
			// take the axis over (again on a refresh, in case a packet was lost)
			if a.override != "" && (!c.driving[i] || refresh) {
				if err := h.sendDREF(a.override, 1); err != nil {
					errs = append(errs, fmt.Errorf("xplane: %s: %w", a.override, err))
					continue
				}
			}
			if err := h.sendDREF(a.ref, float32(v*a.sign)); err != nil {
				errs = append(errs, fmt.Errorf("xplane: %s: %w", a.ref, err))
				continue
			}
			c.driving[i], c.sent[i], c.sentAt[i] = true, v, now
		case c.driving[i]:
			if err := h.letGoLocked(i); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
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
	c.lastUse = time.Now()
	var errs []error
	for i := range xpAxes {
		if c.driving[i] {
			if err := h.letGoLocked(i); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// letGoLocked gives an axis back to the joystick.
func (h *XPlane12) letGoLocked(axis int) error {
	h.ctl.driving[axis] = false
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
// needed now, when that differs from the rate asked for. RREF with the
// same id changes the rate in place; rate 0 stops it.
func (h *XPlane12) controlsRateLocked(now time.Time) {
	c := &h.ctl
	want := controlsSlow
	switch {
	case h.shutdown || h.conn == nil || c.lastPoll.IsZero() || now.Sub(c.lastPoll) > controlsIdle:
		want = controlsStopped
	case !c.lastUse.IsZero() && now.Sub(c.lastUse) < controlsLinger:
		want = controlsFast
	}
	if want == c.rate {
		return
	}
	if h.shutdown || h.conn == nil {
		c.rate = controlsStopped // Close stops the subscriptions
		return
	}
	hz := int32(0)
	switch want {
	case controlsSlow:
		hz = controlsSlowHz
	case controlsFast:
		hz = controlsFastHz
	}
	for _, d := range controlsRefs {
		if err := h.sendRREF(hz, d.id, d.name); err != nil {
			slog.Error("xplane: servo dataref", "dataref", d.name, "error", err)
			return
		}
	}
	slog.Debug("xplane: servo dataref rate", "hz", hz)
	c.rate = want
	if want == controlsStopped {
		// the next subscription waits for every value again
		c.have, c.valid = [numCtlRefs]bool{}, false
		return
	}
	if !c.watching {
		c.watching = true
		time.AfterFunc(controlsWatch, h.controlsWatch)
	}
}

// controlsWatch slows and stops the servos' datarefs when the calls that
// would otherwise do it have stopped coming.
func (h *XPlane12) controlsWatch() {
	c := &h.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	h.controlsRateLocked(time.Now())
	if c.rate == controlsStopped {
		c.watching = false
		return
	}
	time.AfterFunc(controlsWatch, h.controlsWatch)
}

// stopControls gives every axis back and stops the servos' datarefs
// (Close, through unsubscribeAll). An override left on would keep the
// pilot's joystick disconnected until X-Plane restarts.
func (h *XPlane12) stopControls() {
	c := &h.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range xpAxes {
		if c.driving[i] {
			if err := h.letGoLocked(i); err != nil {
				slog.Error("xplane: servo release", "error", err)
			}
		}
	}
	if c.rate != controlsStopped {
		for _, d := range controlsRefs {
			h.sendRREF(0, d.id, d.name)
		}
		c.rate = controlsStopped
		c.have, c.valid = [numCtlRefs]bool{}, false
	}
}
