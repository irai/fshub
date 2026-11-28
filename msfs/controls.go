package msfs

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/simconnect"
)

// Flight controls for fshub's own autopilot servos (fs.FlightControls).
//
// The servos need attitude and body rates every frame while they fly the
// aircraft, but the sim panel polls ControlState all the time, engaged or
// not. So the data block has three rates:
//
//   - stopped: until the first ControlState, and again once nobody has
//     asked for controlsIdle;
//   - slow (a few times a second): while ControlState is polled but the
//     servos are not driving. Fresh enough for the servos' age check when
//     they engage, light on the simulator;
//   - every simulation frame: from the first SetControls until
//     controlsLinger after the servos last drove or let go.
//
// The block has no epsilons and is not counted as a change for
// fs.ChangeCounter: it would make the sim panel republish everything at
// the frame rate.

var _ fs.FlightControls = (*FS2020)(nil)

const (
	controlsLinger  = 5 * time.Second        // fast data after the servos last drove
	controlsIdle    = 10 * time.Second       // stop once ControlState is no longer polled
	controlsWatch   = 2 * time.Second        // how often the rate is checked between calls
	controlsRefresh = 250 * time.Millisecond // resend an unchanged axis this often
	// controlsDeadband is the smallest change sent, in -1..1 units: about
	// 1/1000 of the full axis range, so a steady servo doesn't flood
	// SimConnect.
	controlsDeadband = 0.002
	// controlsSlowInterval is the frames skipped at the slow rate: 4 Hz at
	// 60 frames a second, 2 Hz at 30. Either is younger than the servos'
	// one second limit.
	controlsSlowInterval = 14
)

// controlsVars is the servos' data block. Every field is a FLOAT64, so
// field i is at byte i*8.
var controlsVars = []*simVar{
	{Name: "PLANE PITCH DEGREES", Unit: "degrees", DataType: simconnect.FLOAT64},
	{Name: "PLANE BANK DEGREES", Unit: "degrees", DataType: simconnect.FLOAT64},
	{Name: "ROTATION VELOCITY BODY X", Unit: "degrees per second", DataType: simconnect.FLOAT64},
	{Name: "ROTATION VELOCITY BODY Y", Unit: "degrees per second", DataType: simconnect.FLOAT64},
	{Name: "ROTATION VELOCITY BODY Z", Unit: "degrees per second", DataType: simconnect.FLOAT64},
	{Name: "TURN COORDINATOR BALL", Unit: "position 128", DataType: simconnect.FLOAT64},
	{Name: "AIRSPEED INDICATED", Unit: "knots", DataType: simconnect.FLOAT64},
	{Name: "VERTICAL SPEED", Unit: "feet per minute", DataType: simconnect.FLOAT64},
	{Name: "SIM ON GROUND", Unit: "bool", DataType: simconnect.FLOAT64},
	{Name: "ELEVATOR POSITION", Unit: "position", DataType: simconnect.FLOAT64},
	{Name: "ELEVATOR TRIM PCT", Unit: "percent over 100", DataType: simconnect.FLOAT64},
	{Name: "AUTOPILOT MASTER", Unit: "bool", DataType: simconnect.FLOAT64},
}

// msfsStateSign turns MSFS signs into the fs.ControlState conventions
// (pitch up, right bank, pitch up / roll right / yaw right rates, ball
// right, elevator and trim nose up positive). All need a live check.
var msfsStateSign = struct {
	pitch, bank, pitchRate, rollRate, yawRate, ball, elevator, trim float64
}{
	// PLANE PITCH DEGREES is positive nose down (the flight director's
	// pitch, in the same signs, is negated in varsToAutopilot). Check live.
	pitch: -1,
	// PLANE BANK DEGREES is positive left wing down (varsToCoreInstruments
	// negates it too). Check live.
	bank: -1,
	// MSFS body axes are left-handed: X right, Y up, Z forward. A positive
	// turn about X is nose down, the same sense as PLANE PITCH DEGREES.
	// Check live.
	pitchRate: -1,
	// A positive turn about Z (forward) is left wing down, the same sense
	// as PLANE BANK DEGREES. Check live.
	rollRate: -1,
	// A positive turn about Y (up) is nose right: heading increases.
	// Check live.
	yawRate: 1,
	// TURN COORDINATOR BALL, -127..127, taken as positive right as the core
	// instruments block already does. Check live.
	ball: 1,
	// ELEVATOR POSITION and ELEVATOR TRIM PCT, taken as positive nose up.
	// Check live.
	elevator: 1,
	trim:     1,
}

// Servo axes, in the order of msfsAxes.
const (
	axisAileron = iota
	axisElevator
	axisRudder
	axisTrim
	numAxes
)

// msfsAxes are the key events that move each axis, -16383..16383, and the
// sign that turns an fs.ControlInput value (aileron right wing down,
// elevator nose up, rudder nose right, trim nose up positive) into the
// event's value. Every sign needs a live check; a wrong one makes the
// servos diverge until their pitch or bank limit lets go.
var msfsAxes = [numAxes]struct {
	event string
	sign  float64
}{
	// Checked live on MSFS 2024, 2026-11-28 (TestLiveControlsPulse and
	// TestLiveControlsPitch):
	//
	// a positive AXIS_AILERONS_SET rolls left
	axisAileron: {"AXIS_AILERONS_SET", -1},
	// a negative AXIS_ELEVATOR_SET pitches up (the vertical speed rose)
	axisElevator: {"AXIS_ELEVATOR_SET", -1},
	// a positive AXIS_RUDDER_SET yaws left
	axisRudder: {"AXIS_RUDDER_SET", -1},
	// a positive ELEVATOR_TRIM_SET trims nose up, and strongly: 0.2 of
	// trim pitched a light single 20° up
	axisTrim: {"ELEVATOR_TRIM_SET", 1},
}

// controlsState is the servos' side of the handler.
type controlsState struct {
	mu        sync.Mutex
	defineID  uint32
	requestID uint32
	events    [numAxes]*simEvent

	rate     int // controlsStopped, controlsSlow or controlsFast
	lastPoll time.Time
	lastUse  time.Time // last SetControls or ReleaseControls
	watching bool      // the watchdog timer is running

	state fs.ControlState
	ok    bool

	driving [numAxes]bool
	sent    [numAxes]float64 // last value sent, -1..1 in fs signs
	sentAt  [numAxes]time.Time

	count atomic.Uint64 // data blocks received, for LinkStats
}

// Data rates of the servos' block.
const (
	controlsStopped = iota
	controlsSlow
	controlsFast
)

// setupControls adds the servos' data definition and maps the axis events
// (setupVars). The events are not added to a notification group: that
// would echo every joystick movement back to fshub.
func (s *FS2020) setupControls() {
	c := &s.ctl
	c.defineID = s.simConnect.NewDefineID()
	for _, e := range controlsVars {
		s.simConnect.AddToDataDefinition(c.defineID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
		s.sent("simvar " + e.Name)
	}
	c.requestID = s.simConnect.NewRequestID()
	for i, a := range msfsAxes {
		e := &simEvent{Name: a.event, DefineID: s.simConnect.NewEventID()}
		s.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		s.sent("event " + e.Name)
		c.events[i] = e
	}
}

// controlsData stores a servos' data block (processData).
func (s *FS2020) controlsData(b []byte) {
	s.ctl.count.Add(1)
	st, ok := varsToControlState(b, time.Now())
	if !ok {
		return
	}
	s.ctl.mu.Lock()
	if s.ctl.rate != controlsStopped {
		s.ctl.state, s.ctl.ok = st, true
	}
	s.ctl.mu.Unlock()
}

// varsToControlState reads the servos' data block in fs signs.
func varsToControlState(b []byte, at time.Time) (fs.ControlState, bool) {
	if len(b) < len(controlsVars)*8 {
		return fs.ControlState{}, false
	}
	v := func(i int) float64 { return simconnect.ToFloat64(b[i*8 : i*8+8]) }
	sg := msfsStateSign
	return fs.ControlState{
		PitchDeg:   sg.pitch * v(0),
		BankDeg:    sg.bank * v(1),
		PitchRate:  sg.pitchRate * v(2),
		YawRate:    sg.yawRate * v(3),
		RollRate:   sg.rollRate * v(4),
		SlipBall:   clamp1(sg.ball * v(5) / 127),
		IASKt:      v(6),
		VSFPM:      v(7),
		OnGround:   v(8) >= 0.5,
		Elevator:   clamp1(sg.elevator * v(9)),
		Trim:       clamp1(sg.trim * v(10)),
		SimAPOn:    v(11) >= 0.5,
		SampleTime: at,
	}, true
}

// clamp1 limits v to -1..1.
func clamp1(v float64) float64 { return math.Max(-1, math.Min(1, v)) }

// axisEventValue is the key event value for an fs axis value: -1..1 in fs
// signs to -16383..16383 in the event's signs.
func axisEventValue(axis int, v float64) int32 {
	return int32(math.Round(clamp1(v*msfsAxes[axis].sign) * (ms2020AxisResolution - 1)))
}

// ControlState implements fs.FlightControls.
func (s *FS2020) ControlState() (fs.ControlState, bool) {
	c := &s.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	c.lastPoll = now
	s.controlsRateLocked(now)
	return c.state, c.ok
}

// SetControls implements fs.FlightControls. An axis is sent only when it
// moved by more than controlsDeadband, or controlsRefresh after it was
// last sent (a joystick may have moved it since). An axis the servos stop
// using is centred once, as ReleaseControls does.
func (s *FS2020) SetControls(in fs.ControlInput) error {
	c := &s.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	c.lastUse, c.lastPoll = now, now
	s.controlsRateLocked(now)
	use := [numAxes]bool{in.UseAileron, in.UseElevator, in.UseRudder, in.UseTrim}
	val := [numAxes]float64{in.Aileron, in.Elevator, in.Rudder, in.Trim}
	var errs []error
	for i := 0; i < numAxes; i++ {
		switch {
		case use[i]:
			v := clamp1(val[i])
			if c.driving[i] && math.Abs(v-c.sent[i]) < controlsDeadband && now.Sub(c.sentAt[i]) < controlsRefresh {
				continue
			}
			if err := s.sendAxis(i, v); err != nil {
				errs = append(errs, err)
				continue
			}
			c.driving[i], c.sent[i], c.sentAt[i] = true, v, now
		case c.driving[i]:
			if err := s.letGoLocked(i); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// ReleaseControls implements fs.FlightControls: the surfaces it was
// driving go back to the centre once, and trim stays where it is.
func (s *FS2020) ReleaseControls() error {
	c := &s.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	c.lastUse = now
	var errs []error
	for i := 0; i < numAxes; i++ {
		if c.driving[i] {
			if err := s.letGoLocked(i); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// letGoLocked stops driving an axis: a surface is centred, trim is left.
func (s *FS2020) letGoLocked(axis int) error {
	s.ctl.driving[axis] = false
	if axis == axisTrim {
		return nil
	}
	return s.sendAxis(axis, 0)
}

// sendAxis sends one axis event. It does not log: the servos report
// errors, rate-limited, and this runs 50 times a second.
func (s *FS2020) sendAxis(axis int, v float64) error {
	e := s.ctl.events[axis]
	if e == nil {
		return fmt.Errorf("msfs: %s not mapped: %w", msfsAxes[axis].event, ErrSimconnect)
	}
	// SimConnect carries the signed value in a DWORD
	val := uint32(axisEventValue(axis, v))
	if err := s.simConnect.TransmitClientEvent(uint32(simconnect.OBJECT_ID_USER), e.DefineID, val,
		simconnect.GROUP_PRIORITY_HIGHEST, simconnect.EVENT_FLAG_GROUPID_IS_PRIORITY); err != nil {
		return fmt.Errorf("msfs: %s: %w", e.Name, err)
	}
	s.sent("transmit " + e.Name)
	return nil
}

// controlsRateLocked asks for the servos' block at the rate it is needed
// now, when that differs from the rate asked for.
func (s *FS2020) controlsRateLocked(now time.Time) {
	c := &s.ctl
	want := controlsSlow
	switch {
	case s.shutdown || c.lastPoll.IsZero() || now.Sub(c.lastPoll) > controlsIdle:
		want = controlsStopped
	case !c.lastUse.IsZero() && now.Sub(c.lastUse) < controlsLinger:
		want = controlsFast
	}
	if s.shutdown {
		// the connection is closing: nothing more to ask for
		c.rate, c.ok = controlsStopped, false
		return
	}
	if want == c.rate {
		return
	}
	period, interval := uint32(simconnect.SIMOBJECT_PERIOD_NEVER), uint32(0)
	switch want {
	case controlsSlow:
		period, interval = simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, controlsSlowInterval
	case controlsFast:
		period = simconnect.SIMOBJECT_PERIOD_SIM_FRAME
	}
	if err := s.simConnect.RequestDataOnSimObject(c.requestID, c.defineID, simconnect.OBJECT_ID_USER, period,
		simconnect.DATA_REQUEST_FLAG_DEFAULT, 0, interval, 0); err != nil {
		slog.Error("msfs: servo data request", "error", err)
		return
	}
	s.sent("servo data request")
	slog.Debug("msfs: servo data rate", "rate", want)
	c.rate = want
	if want == controlsStopped {
		c.ok = false // the last block will only get older
		return
	}
	if !c.watching {
		c.watching = true
		time.AfterFunc(controlsWatch, s.controlsWatch)
	}
}

// controlsWatch slows and stops the servos' block when the calls that
// would otherwise do it have stopped coming.
func (s *FS2020) controlsWatch() {
	c := &s.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	s.controlsRateLocked(time.Now())
	if c.rate == controlsStopped {
		c.watching = false
		return
	}
	time.AfterFunc(controlsWatch, s.controlsWatch)
}
