package fs

import (
	"errors"
	"math"
	"time"
)

// Servo axes, in the order ControlInput.Axes gives them.
const (
	AxisAileron = iota
	AxisElevator
	AxisRudder
	AxisTrim
	NumAxes
)

// Axes returns the input by axis: which axes to move, and to what.
func (in ControlInput) Axes() (use [NumAxes]bool, val [NumAxes]float64) {
	return [NumAxes]bool{in.UseAileron, in.UseElevator, in.UseRudder, in.UseTrim},
		[NumAxes]float64{in.Aileron, in.Elevator, in.Rudder, in.Trim}
}

// Clamp1 limits v to -1..1.
func Clamp1(v float64) float64 { return math.Max(-1, math.Min(1, v)) }

// ControlsRate is the rate a simulator handler asks for the servos' data.
type ControlsRate int

// The servos need attitude and body rates every frame while they fly the
// aircraft, but the sim panel polls ControlState all the time, engaged or
// not. So the data has three rates.
const (
	// ControlsStopped: until the first ControlState, and again once nobody
	// has asked for ControlsIdle.
	ControlsStopped ControlsRate = iota
	// ControlsSlow, a few times a second: while ControlState is polled but
	// the servos are not driving. Fresh enough for the servos' age check
	// when they engage, light on the simulator.
	ControlsSlow
	// ControlsFast, every simulation frame: from the first SetControls
	// until ControlsLinger after the servos last drove or let go.
	ControlsFast
)

const (
	ControlsLinger = 5 * time.Second  // fast data after the servos last drove
	ControlsIdle   = 10 * time.Second // stop once ControlState is no longer polled
	// ControlsWatch is how often the rate is checked between calls, so it
	// slows and stops when the calls that would otherwise do it stop.
	ControlsWatch = 2 * time.Second
	// ControlsRefresh is how often an unchanged axis is sent again: a
	// joystick may have moved it, or a UDP packet may have been lost.
	ControlsRefresh = 250 * time.Millisecond
	// ControlsDeadband is the smallest change sent, in -1..1 units: about
	// 1/1000 of the full axis range, so a steady servo doesn't flood the
	// simulator.
	ControlsDeadband = 0.002
)

// ControlsPacer is what the MSFS and X-Plane handlers share for
// FlightControls: the rate they ask for the servos' data, and which axis
// moves they send. The handler keeps the simulator's side: what it reads,
// how an axis is moved and let go. It is not safe for concurrent use: the
// handler calls it under its own lock.
type ControlsPacer struct {
	rate     ControlsRate
	lastPoll time.Time
	lastUse  time.Time // last SetControls or ReleaseControls
	watching bool      // the watch timer is running

	driving [NumAxes]bool
	sent    [NumAxes]float64 // last value sent, -1..1 in fs signs
	sentAt  [NumAxes]time.Time
}

// Rate is the rate asked of the simulator now.
func (p *ControlsPacer) Rate() ControlsRate { return p.rate }

// SetRate sets the rate asked for, for a handler that asked for it itself
// (on close) and for tests.
func (p *ControlsPacer) SetRate(r ControlsRate) { p.rate = r }

// Polled records a ControlState call.
func (p *ControlsPacer) Polled(now time.Time) { p.lastPoll = now }

// Used records a SetControls or ReleaseControls call. SetControls counts
// as a poll too.
func (p *ControlsPacer) Used(now time.Time) { p.lastUse = now }

func (p *ControlsPacer) want(now time.Time, closed bool) ControlsRate {
	switch {
	case closed || p.lastPoll.IsZero() || now.Sub(p.lastPoll) > ControlsIdle:
		return ControlsStopped
	case !p.lastUse.IsZero() && now.Sub(p.lastUse) < ControlsLinger:
		return ControlsFast
	}
	return ControlsSlow
}

// Update asks the simulator, through apply, for the rate needed now when
// it differs from the rate asked for. If apply fails the rate is left as
// it was, to be asked again; apply logs. With closed (the connection is
// closing) the rate is stopped without asking. changed reports a new rate;
// startWatch that the handler must start its watch timer, which calls
// Update again and then Watched.
func (p *ControlsPacer) Update(now time.Time, closed bool, apply func(ControlsRate) error) (changed, startWatch bool) {
	want := p.want(now, closed)
	if want == p.rate {
		return false, false
	}
	if closed {
		p.rate = ControlsStopped // nothing more to ask for
		return true, false
	}
	if err := apply(want); err != nil {
		return false, false
	}
	p.rate = want
	if want == ControlsStopped || p.watching {
		return true, false
	}
	p.watching = true
	return true, true
}

// Watched is called by the watch timer after Update: it reports whether
// the timer runs again. It stops with the data.
func (p *ControlsPacer) Watched() bool {
	if p.rate == ControlsStopped {
		p.watching = false
		return false
	}
	return true
}

// Apply moves the axes in. An axis is sent only when it moved by more than
// ControlsDeadband, or ControlsRefresh after it was last sent. takeOver is
// true on an axis's first send and on each refresh, for a simulator that
// must take the axis from the joystick (again, if a packet was lost). An
// axis the servos stop using is let go, as Release does. It returns every
// error.
func (p *ControlsPacer) Apply(in ControlInput, now time.Time, send func(axis int, v float64, takeOver bool) error, letGo func(axis int) error) error {
	use, val := in.Axes()
	var errs []error
	for i := range NumAxes {
		switch {
		case use[i]:
			v := Clamp1(val[i])
			refresh := now.Sub(p.sentAt[i]) >= ControlsRefresh
			if p.driving[i] && math.Abs(v-p.sent[i]) < ControlsDeadband && !refresh {
				continue
			}
			if err := send(i, v, !p.driving[i] || refresh); err != nil {
				errs = append(errs, err)
				continue
			}
			p.driving[i], p.sent[i], p.sentAt[i] = true, v, now
		case p.driving[i]:
			p.driving[i] = false
			if err := letGo(i); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// Release lets go of every axis the servos are driving.
func (p *ControlsPacer) Release(letGo func(axis int) error) error {
	var errs []error
	for i := range NumAxes {
		if p.driving[i] {
			p.driving[i] = false
			if err := letGo(i); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}
