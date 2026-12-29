package demo

import (
	"math"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
)

// Flight controls (fs.FlightControls). While fshub's servos hold an axis,
// that axis is flown by a small dynamic model instead of the scripted
// autopilot, so the servos have something real to control: the aileron
// sets a roll rate, the bank turns the aircraft, the elevator and trim set
// the angle of attack, the lift bends the flight path and the speed trades
// with the climb. The numbers are loosely those of a light single; they are
// for testing the servos and the flight control system, not for training.
//
// The model is deliberately not perfect: the aircraft drifts into a bank
// (a little spiral instability and a roll out of trim), the aileron yaws
// it the wrong way, and the trim it needs changes with speed, so the
// servos need their integrators, the yaw damper and autotrim.

const (
	rollTau    = 0.4  // roll mode time constant, s
	maxRollAt1 = 50.0 // roll rate at full aileron and 120 kt, deg/s
	spiral     = 0.04 // roll rate per degree of bank (spiral divergence), 1/s
	rollBias   = 0.6  // roll rate the aircraft drifts at with the aileron centred, deg/s
	// The sideslip swings as a Dutch roll, lightly damped. In MSFS a light
	// single's swung every 1.8 s (GFC 600 check record, 2026-12-04).
	dutchOmega = 3.5  // Dutch roll natural frequency, rad/s
	dutchZeta  = 0.12 // Dutch roll damping
	ballTau    = 0.3  // the slip ball lags the sideslip, s
	advYaw     = 3.0  // sideslip from full aileron, deg (adverse yaw)
	rudderSlip = 8.0  // sideslip from full rudder, deg
	ballDeg    = 8.0  // sideslip that puts the ball at the end of the tube, deg

	spOmega   = 3.0  // short period natural frequency, rad/s
	spZeta    = 0.6  // short period damping
	aoaRef    = 3.0  // angle of attack with elevator and trim centred, deg
	aoaPerCtl = 8.0  // angle of attack from full elevator or trim, deg
	powerGain = 0.1  // speed change toward the power setting, 1/s
	gKtS      = 19.0 // g in knots per second
	subStep   = 0.01 // integration step, s
)

// controlled reports which axes the servos hold now. A servo that stops
// sending gives the axes back after a second, as a real one releases.
func (s *Sim) controlled() (lat, lon bool) {
	if time.Since(s.ctlAt) > time.Second {
		return false, false
	}
	return s.ctl.UseAileron, s.ctl.UseElevator
}

// aoa1g is the angle of attack for 1 g at an indicated airspeed, matching
// the Airframe AOA.
func aoa1g(ias float64) float64 {
	ias = math.Max(ias, demoStallKt)
	return demoZeroLiftAOA + (demoStallAOA-demoZeroLiftAOA)*(demoStallKt/ias)*(demoStallKt/ias)
}

// trimFor is the trim that flies an indicated airspeed hands off.
func (s *Sim) trimFor(ias float64) float64 { return (aoa1g(ias) - aoaRef) / (aoaPerCtl * s.trimPower) }

func (s *Sim) tas() float64 { return s.ias * (1 + 0.02*s.alt/1000) }

// enterLat starts the lateral model from the scripted state.
func (s *Sim) enterLat() {
	s.p, s.beta, s.betaRate, s.ball = 0, 0, 0, 0
	s.dynLat = true
}

// enterLon starts the longitudinal model from the scripted state, in trim:
// the scripted aircraft is flown by a pilot who keeps it trimmed.
func (s *Sim) enterLon() {
	tas := s.tas()
	sg := 0.0
	if tas > 1 {
		sg = math.Max(-0.5, math.Min(0.5, s.vs/(tas*101.27)))
	}
	s.gamma = math.Asin(sg) * 180 / math.Pi
	s.theta = s.gamma + aoa1g(s.ias)
	s.q = 0
	if !s.ctl.UseTrim {
		s.trim = s.trimFor(s.ias)
	}
	s.dynLon = true
}

// How fast the scripted aircraft rolls and pitches, deg/s, so it eases back
// to level when the controls are let go.
const (
	easeRollRate  = 12.0
	easePitchRate = 4.0
)

// toward moves v toward target by at most step.
func toward(v, target, step float64) float64 {
	return v + math.Max(-step, math.Min(step, target-v))
}

// pitchDeg is the pitch attitude.
func (s *Sim) pitchDeg() float64 {
	if s.dynLon {
		return s.theta
	}
	return s.pitch
}

// stepControls flies the controlled axes for sec seconds. It returns which
// axes it flew; the scripted model flies the others.
func (s *Sim) stepControls(sec float64) (lat, lon bool) {
	lat, lon = s.controlled()
	// a speed of 0 stops the aircraft (velocity): the scripted model slows
	// it down and holds it, whatever the servos do
	if s.iasT <= 0 {
		lon = false
	}
	if s.ias <= 0 {
		lat = false
	}
	if lat && !s.dynLat {
		s.enterLat()
	}
	if lon && !s.dynLon {
		s.enterLon()
	}
	if !lat && s.dynLat {
		s.p, s.beta, s.betaRate, s.ball, s.yawRate = 0, 0, 0, 0, 0
	}
	if !lon && s.dynLon {
		// the scripted model holds the altitude it is at; the selected
		// altitude stays as the pilot set it
		s.altRef = math.Max(0, math.Round(s.alt/altStepFt)*altStepFt)
		s.pitch = s.theta
	}
	if !lon {
		// the scripted aircraft is flown by a pilot who keeps it trimmed, so
		// servos that take the pitch with autotrim start in trim too
		s.trim = s.trimFor(s.ias)
	}
	s.dynLat, s.dynLon = lat, lon
	if !lat && !lon {
		return false, false
	}
	for t := 0.0; t < sec-1e-9; t += subStep {
		dt := math.Min(subStep, sec-t)
		// the controls reach the surfaces after the delay
		s.act = s.ctl
		if n := len(s.ctlHist); n > 0 {
			s.act, s.ctlHist[s.ctlIdx] = s.ctlHist[s.ctlIdx], s.ctl
			s.ctlIdx = (s.ctlIdx + 1) % n
		}
		if s.act.UseTrim {
			s.trim = clamp1(s.act.Trim)
		}
		s.turb.step(dt)
		if lat {
			s.stepLat(dt)
		}
		if lon {
			s.stepLon(dt)
		}
	}
	return lat, lon
}

func (s *Sim) stepLat(dt float64) {
	ail, rud := clamp1(s.act.Aileron), 0.0
	if s.act.UseRudder {
		rud = clamp1(s.act.Rudder)
	}
	pmax := s.rollPower * math.Max(0.3, math.Min(2, s.ias/120))
	s.p += (pmax*ail + spiral*s.roll + rollBias + s.turb.pg - s.p) / s.rollTau * dt
	s.roll = math.Max(-90, math.Min(90, s.roll+s.p*dt))
	// the sideslip (nose right of the wind positive) swings about where the
	// rudder, the aileron's adverse yaw and a side gust put it
	betaEq := rudderSlip*rud - advYaw*ail + s.turb.gustBeta(s.tas())
	s.betaRate += (dutchOmega*dutchOmega*(betaEq-s.beta) - 2*dutchZeta*dutchOmega*s.betaRate) * dt
	s.beta += s.betaRate * dt
	// the ball moves away from the sideslip: nose left of the wind
	// (aileron right, adverse yaw) puts it right
	s.ball += (-s.beta/ballDeg - s.ball) / ballTau * dt
	// the nose turns with the bank and swings with the sideslip
	s.yawRate = 1091*math.Tan(s.roll*math.Pi/180)/math.Max(s.tas(), 30) + s.betaRate
	s.hdg = geo.Norm360(s.hdg + s.yawRate*dt)
}

func (s *Sim) stepLon(dt float64) {
	tas := math.Max(s.tas(), 30)
	// a vertical gust changes the angle of attack, a gust along the path
	// the airspeed the wing feels
	alpha := s.theta - s.gamma + s.turb.gustAOA(tas)
	aEq := aoaRef + aoaPerCtl*(clamp1(s.act.Elevator)+s.trimPower*s.trim)
	s.q += (spOmega*spOmega*(aEq-alpha) - 2*spZeta*spOmega*s.q) * dt
	s.theta = math.Max(-60, math.Min(60, s.theta+s.q*dt))
	// load factor from the angle of attack, the lift falling off past the
	// stall
	a := math.Min(alpha, demoStallAOA)
	n := (a - demoZeroLiftAOA) / (aoa1g(s.ias+s.turb.ug) - demoZeroLiftAOA)
	if alpha > demoStallAOA {
		n *= 0.6
	}
	g := s.gamma * math.Pi / 180
	cosBank := math.Cos(s.roll * math.Pi / 180)
	s.gamma += (32.17 / (tas * 1.6878)) * (n*cosBank - math.Cos(g)) * dt * 180 / math.Pi
	s.gamma = math.Max(-45, math.Min(45, s.gamma))
	power := s.iasT
	if s.fail.engine {
		power = 0
	}
	s.ias = math.Max(minIAS*0.5, math.Min(maxIAS, s.ias+(powerGain*(power-s.ias)-gKtS*math.Sin(g))*dt))
	s.vs = tas * math.Sin(s.gamma*math.Pi/180) * 101.27
	s.alt = math.Max(0, math.Min(maxAltFt, s.alt+s.vs/60*dt))
}

func clamp1(v float64) float64 { return math.Max(-1, math.Min(1, v)) }

// ControlState implements fs.FlightControls.
func (s *Sim) ControlState() (fs.ControlState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pitch := s.pitchDeg()
	elev := 0.0
	if s.ctl.UseElevator {
		elev = s.ctl.Elevator
	}
	// the body's rates: in a turn the banked aircraft feels part of the
	// turn as pitch rate, and part of a pitch change as yaw
	sb, cb := math.Sincos(s.roll * math.Pi / 180)
	turn := s.yawRate * math.Cos(pitch*math.Pi/180)
	return fs.ControlState{PitchDeg: pitch, BankDeg: s.roll, PitchRate: s.q*cb + turn*sb, RollRate: s.p,
		YawRate:  turn*cb - s.q*sb,
		SlipBall: math.Max(-1, math.Min(1, s.ball)), IASKt: s.ias + s.turb.ug, VSFPM: s.vs,
		// the demo has no autopilot to fight the servos: the test pilot
		// lets go when they switch AP_MASTER off, and the dynamic model
		// flies the axes they hold anyway
		Elevator: elev, Trim: s.trim, SampleTime: time.Now()}, true
}

// SetControls implements fs.FlightControls.
func (s *Sim) SetControls(c fs.ControlInput) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ctl, s.ctlAt = c, time.Now()
	return nil
}

// ReleaseControls implements fs.FlightControls. The scripted model takes
// the aircraft back, holding the altitude it is at.
func (s *Sim) ReleaseControls() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ctl, s.ctlAt = fs.ControlInput{}, time.Time{}
	clear(s.ctlHist)
	return nil
}

var _ fs.FlightControls = (*Sim)(nil)
