package fs

import "time"

// FlightControls is implemented by simulator handlers that let fshub move
// the aircraft's flight controls itself, bypassing the simulator's
// autopilot: the servos of fshub's own autopilot (panels/sim servo.go). It
// is optional: use a type assertion.
//
// Conventions, the same in every simulator: surface commands are -1..1
// with aileron right wing down, elevator nose up, rudder nose right and
// trim nose up positive. Attitude is degrees with pitch up and right bank
// positive; body rates are degrees per second with pitch up, roll right
// and yaw right positive.
type FlightControls interface {
	// ControlState returns what the servos need, as fresh as the handler
	// has it. ok is false before the simulator has sent any.
	ControlState() (ControlState, bool)
	// SetControls moves the axes whose Use flag is set and leaves the
	// others to the pilot.
	SetControls(c ControlInput) error
	// ReleaseControls gives every axis back to the pilot.
	ReleaseControls() error
}

// ControlState is the aircraft state the servos fly by.
type ControlState struct {
	PitchDeg, BankDeg            float64
	PitchRate, RollRate, YawRate float64 // body rates, degrees per second
	// SlipBall is the turn coordinator ball, -1..1, right positive.
	SlipBall   float64
	IASKt      float64
	VSFPM      float64
	OnGround   bool
	Elevator   float64 // the elevator position now, -1..1
	Trim       float64 // the elevator trim position now, -1..1
	SimAPOn    bool    // the simulator's own autopilot is engaged
	SampleTime time.Time
}

// ControlInput is one servo command. Values are -1..1; an axis whose Use
// flag is false is left to the pilot.
type ControlInput struct {
	UseAileron, UseElevator, UseRudder, UseTrim bool
	Aileron, Elevator, Rudder, Trim             float64
}
