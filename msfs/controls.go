package msfs

import (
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
// The servos' data block has the three rates of fs.ControlsRate: stopped,
// slow (a few visual frames a second) and every simulation frame; the
// shared fs.ControlsPacer says which, and which axis moves to send.
//
// The block has no epsilons and is not counted as a change for
// fs.ChangeCounter: it would make the sim panel republish everything at
// the frame rate.

var _ fs.FlightControls = (*FS2020)(nil)

// controlsSlowInterval is the frames skipped at the slow rate: 4 Hz at 60
// frames a second, 2 Hz at 30. Either is younger than the servos' one
// second limit.
const controlsSlowInterval = 14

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

// msfsAxes are the key events that move each axis, -16383..16383, and the
// sign that turns an fs.ControlInput value (aileron right wing down,
// elevator nose up, rudder nose right, trim nose up positive) into the
// event's value. Every sign needs a live check; a wrong one makes the
// servos diverge until their pitch or bank limit lets go.
var msfsAxes = [fs.NumAxes]struct {
	event string
	sign  float64
}{
	// Checked live on MSFS 2024, 2026-11-28 (TestLiveControlsPulse and
	// TestLiveControlsPitch):
	//
	// a positive AXIS_AILERONS_SET rolls left
	fs.AxisAileron: {"AXIS_AILERONS_SET", -1},
	// a negative AXIS_ELEVATOR_SET pitches up (the vertical speed rose)
	fs.AxisElevator: {"AXIS_ELEVATOR_SET", -1},
	// a positive AXIS_RUDDER_SET yaws left
	fs.AxisRudder: {"AXIS_RUDDER_SET", -1},
	// a positive ELEVATOR_TRIM_SET trims nose up, and strongly: 0.2 of
	// trim pitched a light single 20Â° up
	fs.AxisTrim: {"ELEVATOR_TRIM_SET", 1},
}

// controlsState is the servos' side of the handler.
type controlsState struct {
	mu        sync.Mutex
	defineID  uint32
	requestID uint32
	events    [fs.NumAxes]*simEvent

	pace fs.ControlsPacer

	state fs.ControlState
	ok    bool

	count atomic.Uint64 // data blocks received, for LinkStats
}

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
	if s.ctl.pace.Rate() != fs.ControlsStopped {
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
		SlipBall:   fs.Clamp1(sg.ball * v(5) / 127),
		IASKt:      v(6),
		VSFPM:      v(7),
		OnGround:   v(8) >= 0.5,
		Elevator:   fs.Clamp1(sg.elevator * v(9)),
		Trim:       fs.Clamp1(sg.trim * v(10)),
		SimAPOn:    v(11) >= 0.5,
		SampleTime: at,
	}, true
}

// axisEventValue is the key event value for an fs axis value: -1..1 in fs
// signs to -16383..16383 in the event's signs.
func axisEventValue(axis int, v float64) int32 {
	return int32(math.Round(fs.Clamp1(v*msfsAxes[axis].sign) * (ms2020AxisResolution - 1)))
}

// ControlState implements fs.FlightControls.
func (s *FS2020) ControlState() (fs.ControlState, bool) {
	c := &s.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	c.pace.Polled(now)
	s.controlsRateLocked(now)
	return c.state, c.ok
}

// SetControls implements fs.FlightControls. The axes are sent as
// fs.ControlsPacer.Apply says; an axis the servos stop using is centred
// once, as ReleaseControls does.
func (s *FS2020) SetControls(in fs.ControlInput) error {
	c := &s.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	c.pace.Polled(now)
	c.pace.Used(now)
	s.controlsRateLocked(now)
	return c.pace.Apply(in, now, func(axis int, v float64, _ bool) error { return s.sendAxis(axis, v) }, s.letGo)
}

// ReleaseControls implements fs.FlightControls: the surfaces it was
// driving go back to the centre once, and trim stays where it is.
func (s *FS2020) ReleaseControls() error {
	c := &s.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pace.Used(time.Now())
	return c.pace.Release(s.letGo)
}

// letGo stops driving an axis: a surface is centred, trim is left.
func (s *FS2020) letGo(axis int) error {
	if axis == fs.AxisTrim {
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
	changed, watch := c.pace.Update(now, s.shutdown, s.requestControls)
	if changed && c.pace.Rate() == fs.ControlsStopped {
		c.ok = false // the last block will only get older
	}
	if watch {
		time.AfterFunc(fs.ControlsWatch, s.controlsWatch)
	}
}

// requestControls asks SimConnect for the servos' block at a rate.
func (s *FS2020) requestControls(r fs.ControlsRate) error {
	c := &s.ctl
	period, interval := uint32(simconnect.SIMOBJECT_PERIOD_NEVER), uint32(0)
	switch r {
	case fs.ControlsSlow:
		period, interval = simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, controlsSlowInterval
	case fs.ControlsFast:
		period = simconnect.SIMOBJECT_PERIOD_SIM_FRAME
	}
	if err := s.simConnect.RequestDataOnSimObject(c.requestID, c.defineID, simconnect.OBJECT_ID_USER, period,
		simconnect.DATA_REQUEST_FLAG_DEFAULT, 0, interval, 0); err != nil {
		slog.Error("msfs: servo data request", "error", err)
		return err
	}
	s.sent("servo data request")
	slog.Debug("msfs: servo data rate", "rate", r)
	return nil
}

// controlsWatch slows and stops the servos' block when the calls that
// would otherwise do it have stopped coming.
func (s *FS2020) controlsWatch() {
	c := &s.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	s.controlsRateLocked(time.Now())
	if c.pace.Watched() {
		time.AfterFunc(fs.ControlsWatch, s.controlsWatch)
	}
}
