package sim

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/avsys"
)

// Servo is the gateway's autopilot servos: the inner loops of fshub's own
// autopilot (panels/garmin/gfc600). Like the GFC 600's smart servos (PG
// 1.2), the flight control system works out the modes and the flight
// director and publishes SERVO_CMD (bank and pitch to hold, which axes to
// drive); the servos hold that attitude by moving the aileron, elevator and
// rudder, and unload the elevator onto the trim. They run here, next to
// the simulator, at its data rate, so delays on the network never enter
// the attitude loop, and only the sim panel writes to the simulator.
//
// The servos let go of everything (and publish why in SERVO_STATUS) when
// SERVO_CMD stops arriving, the simulator's own autopilot comes on, the
// attitude goes past the engagement limits, or the simulator stops sending
// data. They hold no state that can't be rebuilt: a new gateway after a
// failover starts its integrators from zero.
//
// The same extension carries the hand controls (STICK) of the Demo
// Aircraft window (panels/flightctl): while the autopilot drives no axis, the
// servos hold the bank and the pitch attitude the stick selects, or keep the
// elevator where an older panel's stick puts it. They give the controls back when the stick lets go or
// stops arriving.
type Servo struct {
	// Gains override the default gains (nil = DefaultServoGains).
	Gains *ServoGains
	// Dir is the folder where what the servos learn about each aircraft is
	// kept (servocache.go; Hooks.ServoDir fills it in). "" keeps nothing.
	Dir string
}

// ServoGains tunes the servos. Loop gains are for 120 KIAS and scale with
// the dynamic pressure: surfaces work harder at low speed. Above RefIAS the
// pitch gains scale less (see step).
//
// The roll gains are not in aileron: they are in roll rate, and the servos
// turn a roll rate into aileron with the aircraft's roll power, which they
// learn (rollPower). So the same gains suit an aircraft that rolls slowly
// and one that rolls fast.
type ServoGains struct {
	RefIAS float64 // speed the gains are for, kt

	// roll: the bank profile -> roll rate -> aileron
	BankToRate   float64 // how fast a bank error is closed, 1/s
	MaxRollRate  float64 // deg/s
	MaxRollAccel float64 // deg/s²: how fast the bank profile's roll rate changes
	// RollDamp is the part of a roll rate the aircraft was not asked for
	// that the aileron opposes, in the aileron that would give that rate.
	// Near 1 it is safe whatever the delay of the simulator; the first
	// servos had 3.5 on the demo aircraft and 9 on a light single in MSFS,
	// and with the simulator's delay in the loop the aileron turned back
	// nine times a second (2026-12-04).
	RollDamp    float64
	RollPower   float64 // roll rate from full aileron at RefIAS before it is learned, deg/s
	RollIntTime float64 // integrator time constant, s
	RollIntMax  float64 // aileron
	RollIntBand float64 // the integrator runs only within this bank error, degrees

	// pitch: pitch error and pitch rate -> elevator
	PitchGain   float64 // elevator per degree of pitch error
	PitchDamp   float64 // elevator per deg/s of pitch rate
	PitchInt    float64 // elevator per degree-second of pitch error
	PitchIntMax float64 // elevator
	// PitchIntBand is the most pitch error the integrator counts, degrees.
	// It is there for the trim load, which builds slowly; counting a large
	// error in full wound it up by half the elevator in each swing of a
	// gust (MSFS, 2026-12-04).
	PitchIntBand float64
	MaxPitchRate float64 // deg/s the pitch target moves at most

	// yaw damper: yaw rate -> rudder, and the slip ball, slowly -> rudder.
	// The rudder first followed the ball alone. The ball lags the sideslip,
	// so that pushed the Dutch roll on: live in MSFS, in a turn in gusts,
	// the heading and the rudder swung every 1.8 s and the swing grew
	// (2026-12-04). Now the rudder opposes the yaw rate the turn does not
	// account for, and centres the ball too slowly to follow a Dutch roll.
	YawDamp    float64 // rudder per deg/s of yaw rate
	YawBall    float64 // rudder per unit of ball
	YawBallInt float64 // rudder per unit-second of ball
	YawIntMax  float64 // rudder

	// autotrim: the trim follows the elevator the integrator holds
	TrimGain      float64 // part of the elevator load moved to the trim per second
	TrimRate      float64 // most load moved per second, in elevator
	TrimThreshold float64 // elevator load that starts the trim

	MaxSurface float64 // largest aileron, elevator or rudder command
	// SurfaceDeadband is the smallest move a servo makes. The rate loops
	// chase the simulator's frame-to-frame noise: live in MSFS the roll rate
	// swung ±0.1 deg/s at about 4 Hz in level flight, and the aileron and
	// elevator followed it, so the yokes never stopped shaking. A servo
	// holds its position until the command differs by more than this.
	SurfaceDeadband float64
	// engagement limits (PG 2.1): past these the servos let go
	MaxPitch, MaxBank float64
}

// DefaultServoGains suit the demo aircraft and light singles.
func DefaultServoGains() ServoGains {
	return ServoGains{
		RefIAS:     120,
		BankToRate: 2, MaxRollRate: 8, MaxRollAccel: 20, RollDamp: 1, RollPower: 80, RollIntTime: 4, RollIntMax: 0.3, RollIntBand: 3,
		PitchGain: 0.06, PitchDamp: 0.04, PitchInt: 0.03, PitchIntMax: 0.5, PitchIntBand: 1.5, MaxPitchRate: 3,
		YawDamp: 0.02, YawBall: 0.2, YawBallInt: 0.3, YawIntMax: 0.5,
		TrimGain: 0.3, TrimRate: 0.05, TrimThreshold: 0.01,
		MaxSurface: 0.6, SurfaceDeadband: 0.005,
		MaxPitch: 50, MaxBank: 75,
	}
}

// rollModel is how fast the bank profile follows the commanded bank,
// rad/s (see step).
const rollModel = 5.0

// Learning the roll power (rollLearn). A roll counts when the profile
// moved rollLearnBank and the aircraft followed; one roll moves the figure
// by at most rollLearnStep.
const (
	rollLearnRate = 1.0 // deg/s of profile roll rate that starts a measurement
	rollLearnBank = 8.0 // deg
	rollLearnStep = 1.5
	rollPowerMin  = 25.0
	rollPowerMax  = 400.0
)

// rateFilter smooths the roll and pitch rates the servos damp with,
// seconds. The simulator's body rates jitter from frame to frame (live in
// MSFS, ±0.1 deg/s in level flight), and the rate gains passed that
// straight to the surfaces. It is short: a filter is a delay in the loop.
const rateFilter = 0.04

// Yaw damper filters, seconds. The yaw rate of a steady turn is not to be
// damped: what the bank accounts for is taken off, and what is left is
// washed out. The ball is smoothed, so the rudder does not follow it
// through a Dutch roll.
const (
	yawWashout = 3.0
	ballSmooth = 1.0
)

// servoRate is how often the servos run.
const servoRate = 20 * time.Millisecond

// servoCmdMaxAge is how old the last SERVO_CMD may be before the servos let
// go. The label is resent at least 10 times a second. Until then they hold
// the last attitude commanded, which is safe for a moment; letting go
// disconnects the autopilot. At 500 ms an autopilot on a Pi on Wi-Fi did
// not stay engaged (2026-12-16).
const servoCmdMaxAge = 2 * time.Second

// servoDataMaxAge is how old the simulator's data may be.
const servoDataMaxAge = time.Second

// simAPGrace is how long the simulator's autopilot may stay on after the
// servos engage and switch it off.
const simAPGrace = 2 * time.Second

// Describe implements Extension.
func (Servo) Describe(d *bus.Descriptor) {
	d.Subscribes = append(d.Subscribes, labels.ServoCmd, labels.Stick)
	d.Publishes = append(d.Publishes, bus.LabelRate{Label: labels.ServoStatus, MaxHz: labels.Info(labels.ServoStatus).MaxHz})
	d.Caps = append(d.Caps, "servo", "stick")
}

// stickMaxAge is how old the last STICK may be before the hand controls
// let go. The label is resent at least 10 times a second.
const stickMaxAge = 500 * time.Millisecond

// maxStickBank and maxStickPitch are the most the hand controls ask for,
// degrees.
const (
	maxStickBank  = 45
	maxStickPitch = 30
)

// withStick puts the hand controls (STICK, from the Demo Aircraft window) in
// place of an autopilot command that drives no axis: a bank
// or a pitch attitude it holds becomes a command for the servos, which also
// trim. An elevator position (hand) is added to what the servos drive. The
// autopilot comes first.
func withStick(cmd labels.ServoCmdRec, cmdOK bool, st labels.StickRec, stOK bool) (c labels.ServoCmdRec, ok bool, elev float64, hand bool) {
	if !stOK || (cmdOK && cmd.Engage != 0) {
		return cmd, cmdOK, 0, false
	}
	// a fresh stick is a command, even with no axes: letting go is a clean
	// release, not a stale command
	if st.Axes&labels.AxisRoll != 0 {
		c.Engage, c.BankDeg = labels.AxisRoll, float32(clamp(float64(st.BankDeg), maxStickBank))
	}
	if st.PitchHold {
		c.Engage |= labels.AxisPitch | labels.AxisTrim
		c.PitchDeg = float32(clamp(float64(st.PitchDeg), maxStickPitch))
		return c, true, 0, false
	}
	return c, true, clamp(float64(st.Elevator), 1), st.Axes&labels.AxisPitch != 0
}

// Run implements Extension.
func (sv Servo) Run(ctx context.Context, p *Panel, port bus.Port) {
	g := DefaultServoGains()
	if sv.Gains != nil {
		g = *sv.Gains
	}
	s := newServoLoop(g)
	fc, ok := p.Sim.(fs.FlightControls)
	// attitude at the full rate while engaged: the sim panel asks the
	// simulator for its core data at the rate its labels are wanted
	port.Subscribe(labels.ServoCmd, labels.Stick, labels.Attitude)
	tk := time.NewTicker(servoRate)
	defer tk.Stop()
	stickOn := false   // the hand controls hold the surfaces
	var apSrc bus.Addr // AP 1's active unit, the last there was
	defer func() {
		if ok && (s.status().Engaged != 0 || stickOn) {
			fc.ReleaseControls()
		}
	}()
	var lastErr time.Time
	report := func(err error) {
		if err != nil && time.Since(lastErr) > 10*time.Second {
			lastErr = time.Now()
			slog.Error("sim: servos", "error", err)
		}
	}
	// what the servos learn is kept by aircraft (servocache.go)
	kept := newServoKeeper(newServoStore(sv.Dir), p.Sim, s)
	defer kept.flush()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tk.C:
			// only AP 1's active unit drives the servos (panels/avsys)
			var cmd labels.ServoCmdRec
			var sig bus.Signal
			if src, ok := avsys.ActiveUnit(port, avsys.AP, 1); ok {
				apSrc = src
			}
			// with no active unit, the last one's command still counts until
			// it is too old: a unit that goes quiet for a moment loses its
			// place (avsys.MaxAge) before that, and another unit on AP 1
			// takes over then
			cmdOK := apSrc != 0
			if cmdOK {
				sig, cmdOK = port.Latest(labels.ServoCmd, apSrc)
			}
			cmdOK = cmdOK && now.Sub(sig.At) < servoCmdMaxAge && sig.Status == bus.Normal
			if cmdOK {
				cmd = labels.DecodeServoCmd(sig.Rec)
			}
			if !ok {
				// this simulator can't move the controls
				fault := labels.ServoOK
				if cmd.Engage != 0 {
					fault = labels.ServoUnsupported
				}
				port.Publish(labels.ServoStatus, bus.Normal, labels.ServoStatusRec{Fault: fault}.Append(nil))
				continue
			}
			// the hand controls, while the autopilot drives nothing: the
			// newest STICK from any Demo Aircraft window
			var stick labels.StickRec
			stickOK := false
			if sig, sok := port.Latest(labels.Stick, 0); sok && now.Sub(sig.At) < stickMaxAge && sig.Status == bus.Normal {
				stick, stickOK = labels.DecodeStick(sig.Rec), true
			}
			cmd, cmdOK, elev, hand := withStick(cmd, cmdOK, stick, stickOK)
			cs, csOK := fc.ControlState()
			act := s.step(now, cmd, cmdOK, cs, csOK)
			switch act.do {
			case servoDrive:
				if hand && !act.in.UseElevator {
					act.in.UseElevator, act.in.Elevator = true, elev
				}
				report(fc.SetControls(act.in))
				stickOn = hand
			case servoRelease:
				report(fc.ReleaseControls())
				stickOn = false
			}
			if act.do != servoDrive {
				// the servos drive nothing: the stick's elevator alone
				switch {
				case hand:
					report(fc.SetControls(fs.ControlInput{UseElevator: true, Elevator: elev}))
					stickOn = true
				case stickOn:
					report(fc.ReleaseControls())
					stickOn = false
				}
			}
			if act.simAPOff {
				report(p.Sim.FSSet(fs.AutopilotMaster, 0, 0))
			}
			port.Publish(labels.ServoStatus, bus.Normal, s.status().Append(nil))
			kept.check(now)
		}
	}
}

type servoDo int

const (
	servoIdle servoDo = iota
	servoDrive
	servoRelease
)

type servoAction struct {
	do       servoDo
	in       fs.ControlInput
	simAPOff bool // switch the simulator's autopilot off
}

// servoLoop is the servos' state. step is a pure function of its inputs and
// this state, so tests fly it against the demo aircraft directly.
type servoLoop struct {
	g ServoGains

	mu        sync.Mutex
	engaged   uint8 // axes being driven
	fault     uint8
	latched   bool // released by a fault: wait for a command with no axes
	engagedAt time.Time
	last      time.Time

	bankCmd, pitchCmd    float64 // the bank and pitch profiles: where the aircraft should be now
	bankRate             float64 // roll rate of the bank profile, deg/s
	rollRate, pitchRate  float64 // filtered body rates, deg/s
	yawMean, ball        float64 // the yaw rate's slow part, deg/s; the smoothed ball
	rollI, pitchI, yawI  float64
	ail, elev, rud, trim float64
	trimRun              int8

	// trimPower is how strong this aircraft's trim is next to its
	// elevator, as learned: moving the trim by d takes trimPower·d of
	// elevator off the integrator. It differs by aircraft and nothing
	// reports it. In MSFS a light single's trim measured 2.3 times its
	// elevator; taken as 1, each trim move left more than as much again on
	// the aircraft, the trim overshot and came back, and in gusts the
	// pitch swung ±10° every 12 s with ELE TRM UP and DN (2026-12-04).
	// So the servos start at 1 and learn: trim that hunts (trimHunt) is
	// trim taken for too weak. Too high a figure only trims more slowly.
	// It is kept between engagements, as the aircraft is the same.
	trimPower float64

	// rollPower is the roll rate full aileron gives this aircraft at
	// RefIAS, deg/s, as learned. It turns the roll rate the servos want
	// into aileron: the profile's roll rate directly (feedforward), and the
	// corrections. Nothing reports it and it differs by aircraft: the demo
	// aircraft rolls 50 deg/s, a light single in MSFS about 125. It is
	// measured in each roll the flight director commands (rollLearn) and
	// kept between engagements.
	rollPower float64
	lrn       struct {
		on               bool
		bank0, cmd0, ail float64 // bank and profile at the start; aileron × seconds since, less the trim aileron
		i0               float64 // the integrator at the start: the aileron that holds the bank
		n                int     // rolls measured
	}

	trimDir   int8      // the way the trim last ran a real distance
	trimExt   float64   // the furthest it got that way
	trimRevAt time.Time // when it last turned back
}

// Trim hunting: the trim turned back by trimHuntTravel twice within
// trimHuntWindow. Each time, the trim is taken for trimPowerStep stronger,
// up to trimPowerMax.
const (
	trimHuntTravel = 0.01
	trimHuntWindow = 20 * time.Second
	trimPowerStep  = 1.5
	trimPowerMax   = 16.0
)

func newServoLoop(g ServoGains) *servoLoop {
	return &servoLoop{g: g, trimPower: 1, rollPower: math.Max(g.RollPower, rollPowerMin)}
}

// rollLearn measures the aircraft's roll power in a commanded roll: the
// bank it gained over the aileron it took (aileron × seconds, at RefIAS).
// It reads the bank, not the roll rate, so gusts and rate noise count for
// little. speed is IAS/RefIAS: the same aileron rolls faster at speed.
func (s *servoLoop) rollLearn(bank, speed, dt float64) {
	l := &s.lrn
	moving := math.Abs(s.bankRate) > rollLearnRate
	switch {
	case !l.on && moving:
		l.on, l.bank0, l.cmd0, l.ail, l.i0 = true, bank, s.bankCmd, 0, s.rollI
	case l.on && moving:
		l.ail += (s.ail - l.i0) * speed * dt
	case l.on:
		l.on = false
		d := bank - l.bank0
		if math.Abs(s.bankCmd-l.cmd0) < rollLearnBank || math.Abs(d) < rollLearnBank/2 || d*l.ail <= 0 {
			return
		}
		// Work in aileron per roll rate, 1/rollPower: there a gust during
		// the roll is an error that averages out. The first rolls count
		// for half, to learn a new aircraft quickly; later ones for a
		// fifth, so gusts move the figure little.
		inv := 1 / s.rollPower
		m := math.Max(inv/rollLearnStep, math.Min(inv*rollLearnStep, l.ail/d))
		w := 0.2
		if l.n < 3 {
			w = 0.5
		}
		switch {
		case m <= inv/rollLearnStep:
			// far stronger than taken: a whole step. Too high a roll
			// power only makes the servo softer
			w = 1
		case l.n >= 3 && m > inv:
			// a weaker aileron means more gain: believe that more slowly
			w /= 2
		}
		l.n++
		s.rollPower = math.Max(rollPowerMin, math.Min(rollPowerMax, 1/(inv+(m-inv)*w)))
	}
}

// trimHunt watches the trim for hunting, after each move, and learns from
// it (trimPower). A trim that runs one way, as in a climb, or turns back
// once, as at a level-off, is not hunting.
func (s *servoLoop) trimHunt(now time.Time) {
	switch {
	case s.trimDir == 0:
		// engaged: no direction yet
		if d := s.trim - s.trimExt; math.Abs(d) >= trimHuntTravel {
			s.trimDir, s.trimExt = int8(math.Copysign(1, d)), s.trim
		}
		return
	case float64(s.trimDir)*(s.trim-s.trimExt) > 0:
		s.trimExt = s.trim // further the same way
		return
	case math.Abs(s.trim-s.trimExt) < trimHuntTravel:
		return
	}
	// it turned back
	s.trimDir, s.trimExt = -s.trimDir, s.trim
	if !s.trimRevAt.IsZero() && now.Sub(s.trimRevAt) < trimHuntWindow {
		s.trimPower = math.Min(s.trimPower*trimPowerStep, trimPowerMax)
	}
	s.trimRevAt = now
}

// step runs the servos once. cmdOK is false when SERVO_CMD is missing or
// too old.
func (s *servoLoop) step(now time.Time, cmd labels.ServoCmdRec, cmdOK bool, cs fs.ControlState, csOK bool) servoAction {
	s.mu.Lock()
	defer s.mu.Unlock()
	dt := now.Sub(s.last).Seconds()
	s.last = now
	if dt <= 0 || dt > 0.2 {
		dt = servoRate.Seconds()
	}
	want := cmd.Engage
	if !cmdOK {
		want = 0
	}
	release := func(fault uint8) servoAction {
		was := s.engaged
		s.engaged, s.trimRun = 0, 0
		if fault != labels.ServoOK {
			s.fault, s.latched = fault, true
		}
		if was != 0 {
			return servoAction{do: servoRelease}
		}
		return servoAction{}
	}
	if !cmdOK && s.engaged != 0 {
		return release(labels.ServoStale)
	}
	if want == 0 {
		// a fault stays reported until the next engagement, and that
		// engagement needs a command with no axes first
		s.latched = !cmdOK && s.latched
		return release(labels.ServoOK)
	}
	if s.latched {
		// after a fault the servos stay off until the flight control
		// system has let go: it disconnects and the pilot engages again
		return release(labels.ServoOK)
	}
	if !csOK || now.Sub(cs.SampleTime) > servoDataMaxAge {
		return release(labels.ServoNoData)
	}
	if math.Abs(cs.PitchDeg) > s.g.MaxPitch || math.Abs(cs.BankDeg) > s.g.MaxBank {
		return release(labels.ServoLimits)
	}
	act := servoAction{do: servoDrive}
	if s.engaged == 0 {
		// engaging: start from where the aircraft is, and switch the
		// simulator's own autopilot off
		s.engagedAt, s.fault = now, labels.ServoOK
		s.bankCmd, s.pitchCmd = cs.BankDeg, cs.PitchDeg
		s.rollI, s.pitchI, s.yawI = 0, 0, 0
		s.trim = cs.Trim
		act.simAPOff = true
	} else if cs.SimAPOn {
		if now.Sub(s.engagedAt) > simAPGrace {
			return release(labels.ServoSimAP)
		}
		act.simAPOff = true
	}
	newAxes := want &^ s.engaged
	s.engaged = want
	// a newly engaged surface starts from the centre, where the last
	// release left it
	if newAxes&labels.AxisRoll != 0 {
		s.bankCmd, s.rollI, s.bankRate, s.ail, s.rollRate = cs.BankDeg, 0, 0, 0, cs.RollRate
		s.lrn.on = false
	}
	if newAxes&labels.AxisPitch != 0 {
		s.pitchCmd, s.pitchI, s.elev, s.pitchRate = cs.PitchDeg, 0, 0, cs.PitchRate
	}
	if newAxes&labels.AxisYaw != 0 {
		s.yawI, s.rud, s.yawMean, s.ball = 0, 0, 0, cs.SlipBall
	}
	if newAxes&labels.AxisTrim != 0 {
		s.trim = cs.Trim
		// what was learned about the trim is kept, less one step: gusts
		// can look like hunting, and a calm engagement gets some back
		s.trimPower = math.Max(1, s.trimPower/trimPowerStep)
		s.trimDir, s.trimExt, s.trimRevAt = 0, s.trim, time.Time{}
	}

	g := s.g
	// gains scale with the dynamic pressure, within reason
	q := g.RefIAS / math.Max(cs.IASKt, 0.5*g.RefIAS)
	q = math.Min(q*q, 4)
	in := &act.in
	f := math.Min(1, dt/rateFilter)
	s.rollRate += (cs.RollRate - s.rollRate) * f
	// the rate the pitch attitude changes at, from the body rates. In a
	// turn the banked aircraft feels part of the turn as pitch rate (1 deg/s
	// in a standard rate turn), and a swing of the nose as more: damping
	// the body's pitch rate pushed the elevator down in every turn and
	// shook it with every yaw.
	sinB, cosB := math.Sincos(cs.BankDeg * math.Pi / 180)
	s.pitchRate += (cs.PitchRate*cosB - cs.YawRate*sinB - s.pitchRate) * f

	if want&labels.AxisRoll != 0 {
		maxRate := g.MaxRollRate
		if cmd.MaxRollRate > 0 {
			maxRate = float64(cmd.MaxRollRate)
		}
		// The bank profile: where the bank should be now, and its roll
		// rate. It follows the command smoothly (a critically damped
		// second-order model, within the roll rate and acceleration
		// limits), so its roll rate is a clean signal whatever steps and
		// noise the command has.
		acc := clamp(rollModel*rollModel*(float64(cmd.BankDeg)-s.bankCmd)-2*rollModel*s.bankRate, g.MaxRollAccel)
		s.bankRate = clamp(s.bankRate+acc*dt, maxRate)
		s.bankCmd += s.bankRate * dt
		// Two ways to the aileron. Forward: the aileron that gives the
		// profile's roll rate on this aircraft, with nothing read back, so a
		// turn entry is flown at once and the same way every time. Back:
		// what the aircraft did is read, the bank error is closed at
		// BankToRate, and roll rate that was not asked for is opposed.
		// Both are worked out in roll rate and turned into aileron with the
		// roll power, which the aileron's effect at this speed scales.
		speed := math.Max(cs.IASKt, 0.5*g.RefIAS) / g.RefIAS
		perRate := 1 / (s.rollPower * speed)
		err := s.bankCmd - cs.BankDeg
		kp := g.BankToRate * (1 + g.RollDamp)
		// integrate only near the target: during a roll-in the error is
		// large for seconds, and an integrator that ran then carried the
		// bank 3° past the command in MSFS
		if math.Abs(err) < g.RollIntBand {
			s.rollI = clamp(s.rollI+kp*perRate/g.RollIntTime*err*dt, g.RollIntMax)
		}
		rate := s.bankRate + kp*err - g.RollDamp*(s.rollRate-s.bankRate)
		s.ail = hold(s.ail, clamp(rate*perRate+s.rollI, g.MaxSurface), g.SurfaceDeadband)
		in.UseAileron, in.Aileron = true, s.ail
		s.rollLearn(cs.BankDeg, speed, dt)
	}
	if want&labels.AxisPitch != 0 {
		maxRate := g.MaxPitchRate
		if cmd.MaxPitchRate > 0 {
			maxRate = float64(cmd.MaxPitchRate)
		}
		s.pitchCmd = toward(s.pitchCmd, float64(cmd.PitchDeg), maxRate*dt)
		err := s.pitchCmd - cs.PitchDeg
		s.pitchI = clamp(s.pitchI+g.PitchInt*clamp(err, g.PitchIntBand)*dt*q, g.PitchIntMax)
		s.trimRun = 0
		if want&labels.AxisTrim != 0 {
			// autotrim: move the trim toward the elevator the integrator
			// holds, and take what that is worth off the integrator, so the
			// attitude doesn't move.
			// The trim moves in proportion to the load, slowly, and by
			// less the stronger this aircraft's trim is (trimPower). A
			// fixed rate with the trim taken as strong as the elevator
			// made the trim hunt: see trimPower.
			if math.Abs(s.pitchI) > g.TrimThreshold {
				d := math.Min(g.TrimGain*math.Abs(s.pitchI), g.TrimRate) / s.trimPower * dt
				if s.pitchI < 0 {
					d = -d
				}
				nt := clamp(s.trim+d, 1)
				d = nt - s.trim
				s.trim, s.pitchI = nt, s.pitchI-d*s.trimPower
				s.trimHunt(now)
				if d > 0 {
					s.trimRun = 1
				} else if d < 0 {
					s.trimRun = -1
				}
			}
			in.UseTrim, in.Trim = true, s.trim
		}
		// above RefIAS the pitch gain stays at its reference and the damping
		// falls with the speed only. The elevator's moment and the
		// aircraft's pitch stiffness both grow with the dynamic pressure, so
		// the angle of attack an elevator gives does not change with speed,
		// while the damping the aircraft needs does (its short period gets
		// faster with the speed). Cutting the pitch gain with the dynamic
		// pressure left a weak attitude loop at speed: ALT went up and down
		// by hundreds of feet above 200 kt on the demo aircraft.
		qp, qd := q, q
		if cs.IASKt > g.RefIAS {
			qp, qd = 1, g.RefIAS/cs.IASKt
		}
		s.elev = hold(s.elev, clamp(g.PitchGain*err*qp-g.PitchDamp*s.pitchRate*qd+s.pitchI, g.MaxSurface), g.SurfaceDeadband)
		in.UseElevator, in.Elevator = true, s.elev
	}
	if want&labels.AxisYaw != 0 {
		// damp the yaw the turn does not account for (a coordinated turn
		// yaws the body at 1091·sin(bank)/TAS deg/s; IAS is near enough,
		// and the washout takes the rest)
		r := cs.YawRate - 1091*math.Sin(cs.BankDeg*math.Pi/180)/math.Max(cs.IASKt, 40)
		s.yawMean += (r - s.yawMean) * math.Min(1, dt/yawWashout)
		// and step on the ball, slowly
		s.ball += (cs.SlipBall - s.ball) * math.Min(1, dt/ballSmooth)
		s.yawI = clamp(s.yawI+g.YawBallInt*s.ball*dt, g.YawIntMax)
		s.rud = hold(s.rud, clamp(-g.YawDamp*(r-s.yawMean)*q+g.YawBall*s.ball+s.yawI, g.MaxSurface), g.SurfaceDeadband)
		in.UseRudder, in.Rudder = true, s.rud
	}
	return act
}

// status is SERVO_STATUS now.
func (s *servoLoop) status() labels.ServoStatusRec {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := labels.ServoStatusRec{Supported: true, Engaged: s.engaged, Fault: s.fault, Trim: float32(s.trim), TrimRunning: s.trimRun}
	if s.engaged&labels.AxisRoll != 0 {
		st.Aileron = float32(s.ail)
	}
	if s.engaged&labels.AxisPitch != 0 {
		st.Elevator, st.ElevatorLoad = float32(s.elev), float32(s.pitchI)
	}
	if s.engaged&labels.AxisYaw != 0 {
		st.Rudder = float32(s.rud)
	}
	return st
}

func clamp(v, lim float64) float64 { return math.Max(-lim, math.Min(lim, v)) }

// hold is a servo with a deadband: it stays at pos until cmd is more than
// db away, then moves to half of db short of it. Moving all the way put
// it past where the loop settles, and the elevator stepped back and forth
// by db about once a second in still air.
func hold(pos, cmd, db float64) float64 {
	if d := cmd - pos; math.Abs(d) > db {
		return cmd - math.Copysign(db/2, d)
	}
	return pos
}

// toward moves v toward target by at most step.
func toward(v, target, step float64) float64 {
	if d := target - v; math.Abs(d) > step {
		return v + math.Copysign(step, d)
	}
	return target
}
