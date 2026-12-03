package demo

import "math"

// Turbulence for the dynamic model (controls.go), so the servos and the
// flight control system can be tested in rough air. It is off unless a
// test turns it on with SetTurbulence.
//
// Four gusts, each a first-order filtered noise (the shape of the Dryden
// model, with round numbers): a rolling gust, a vertical gust, a side gust and a
// gust along the flight path. The noise comes from a fixed-seed generator, so
// a flight in turbulence is the same every time.

// Gust sizes at intensity 1 (about moderate turbulence; 2 is a storm) and
// their time constants.
const (
	gustRollDegS = 4.0 // rolling gust, as the roll rate it would give, deg/s RMS
	gustRollTau  = 0.3 // s
	gustVertFtS  = 6.0 // vertical gust, ft/s RMS
	gustVertTau  = 1.0 // s
	gustSideFtS  = 2.0 // side gust, ft/s RMS
	gustSideTau  = 2.0 // s
	gustLongKt   = 3.0 // gust along the flight path, kt RMS
	gustLongTau  = 2.0 // s
)

// turbulence is the gust state.
type turbulence struct {
	level  float64 // 0 is calm air
	seed   uint64
	pg     float64 // rolling gust, deg/s
	wg, ug float64 // vertical gust, ft/s up; gust along the path, kt
	vg     float64 // side gust, ft/s from the left
}

// SetTurbulence sets the turbulence of the air the dynamic model flies
// in: 0 is calm, 1 about moderate, 2 a storm. The gusts are the same
// sequence every time it is turned on.
func (s *Sim) SetTurbulence(level float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.turb = turbulence{level: math.Max(0, level), seed: 0x9E3779B97F4A7C15}
}

// noise returns a sample of about unit variance: the sum of four uniform
// numbers from a 64-bit linear congruential generator.
func (t *turbulence) noise() float64 {
	sum := 0.0
	for i := 0; i < 4; i++ {
		t.seed = t.seed*6364136223846793005 + 1442695040888963407
		sum += float64(t.seed>>11)/(1<<53) - 0.5
	}
	return sum * math.Sqrt(3) // each has a variance of 1/12
}

// step moves the gusts on by dt seconds.
func (t *turbulence) step(dt float64) {
	if t.level <= 0 {
		return
	}
	walk := func(x *float64, rms, tau float64) {
		*x += -*x/tau*dt + t.level*rms*math.Sqrt(2*dt/tau)*t.noise()
	}
	walk(&t.pg, gustRollDegS, gustRollTau)
	walk(&t.wg, gustVertFtS, gustVertTau)
	walk(&t.ug, gustLongKt, gustLongTau)
	walk(&t.vg, gustSideFtS, gustSideTau)
}

// gustAOA is the angle of attack the vertical gust adds, degrees.
func (t *turbulence) gustAOA(tasKt float64) float64 {
	if t.level <= 0 {
		return 0
	}
	return math.Atan2(t.wg, math.Max(tasKt, 30)*1.6878) * 180 / math.Pi
}

// gustBeta is the sideslip the side gust adds, degrees.
func (t *turbulence) gustBeta(tasKt float64) float64 {
	if t.level <= 0 {
		return 0
	}
	return math.Atan2(t.vg, math.Max(tasKt, 30)*1.6878) * 180 / math.Pi
}
