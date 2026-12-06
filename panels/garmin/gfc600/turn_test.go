package gfc600

import (
	"math"
	"testing"
	"time"
)

// arcFlight flies the GFC 600 in GPS (approach) through a fly-by turn: a
// straight leg on course c1, a 15° bank arc as the navigator builds it
// (gns/nav turn.go), and a straight leg on c2, through the fix at the
// origin. The aircraft is a point that banks toward the flight director
// with a lag (servoLag, s) and turns at 1091·tan(bank)/gs degrees per
// second. Positions are NM, x east and y north.
type arcFlight struct {
	gs, scale, c1, c2, r, lead float64
	cx, cy                     float64
	x, y, track, bank          float64
	servoLag                   float64
	rateAhead                  bool // the navigator gives its turn rate ahead
}

func rad(d float64) float64 { return d * math.Pi / 180 }

func newArcFlight(gs, c1, change, scale float64) *arcFlight {
	v := gs * 1852 / 3600
	f := &arcFlight{gs: gs, scale: scale, c1: c1, c2: math.Mod(c1+change+360, 360), servoLag: 0.6}
	f.r = v * v / (9.80665 * math.Tan(rad(15))) / 1852
	f.lead = f.r * math.Tan(rad(math.Abs(change))/2)
	si, ci := math.Sincos(rad(c1))
	nx, ny := ci, -si // inside of the turn
	if change < 0 {
		nx, ny = -ci, si
	}
	f.cx, f.cy = -f.lead*si+f.r*nx, -f.lead*ci+f.r*ny
	f.x, f.y = -(f.lead+0.6)*si, -(f.lead+0.6)*ci
	f.track = c1
	return f
}

func (f *arcFlight) change() float64 { return norm180(f.c2 - f.c1) }

// along is how far the aircraft is along the path from where the arc
// starts, NM.
func (f *arcFlight) along() float64 {
	si, ci := math.Sincos(rad(f.c1))
	so, co := math.Sincos(rad(f.c2))
	switch crs, _ := f.path(); {
	case crs == f.c1:
		return f.x*si + f.y*ci + f.lead
	case crs == f.c2:
		return f.r*rad(math.Abs(f.change())) + f.x*so + f.y*co - f.lead
	default:
		return f.r * rad(math.Abs(norm180(crs-f.c1)))
	}
}

// path is the steering course and the cross-track from the path (right
// positive), as the navigator gives them.
func (f *arcFlight) path() (crs, xtk float64) {
	ch := f.change()
	dx, dy := f.x-f.cx, f.y-f.cy
	d := math.Hypot(dx, dy)
	tan, x := math.Atan2(dx, dy)*180/math.Pi+90, f.r-d
	if ch < 0 {
		tan, x = tan-180, d-f.r
	}
	if a := norm180(tan-f.c1) * math.Copysign(1, ch); a >= 0 && a <= math.Abs(ch) {
		return math.Mod(tan+360, 360), x
	}
	leg := func(c float64) float64 {
		si, ci := math.Sincos(rad(c))
		return f.x*ci - f.y*si
	}
	if si, ci := math.Sincos(rad(f.c1)); f.x*si+f.y*ci < -f.lead+f.r {
		if a := norm180(tan-f.c1) * math.Copysign(1, ch); a < 0 {
			return f.c1, leg(f.c1)
		}
	}
	return f.c2, leg(f.c2)
}

// turnRate is the navigator's turn rate 2 s ahead (half the roll-in to
// 15° at 5°/s, plus half a second).
func (f *arcFlight) turnRate() float64 {
	a := f.along() + f.gs/3600*2
	if a < 0 || a > f.r*rad(math.Abs(f.change())) {
		return 0
	}
	return math.Copysign(f.gs/3600/f.r*180/math.Pi, f.change())
}

// fly flies the turn and returns how far the track went past the final
// course, degrees, how far the aircraft went outside the arc and how far
// to the other side of the final course, NM.
func (f *arcFlight) fly(t *testing.T) (past, wide, across float64) {
	r := newRig(t)
	r.in.TAS, r.in.IAS, r.in.Heading, r.in.HeadingBug = f.gs-2, 100, f.track, f.track
	var crs, xtk float64
	nav := func() {
		crs, xtk = f.path()
		r.in.Nav = NavInput{Source: "GPS", ID: "GPS 1", Valid: true, Course: crs, Dev: -xtk / f.scale, ScaleNM: f.scale,
			TrackOK: true, Track: f.track, GSKt: f.gs, SteerOK: true, Steer: crs, SteerDev: -xtk / f.scale,
			TurnRateOK: f.rateAhead}
		if f.rateAhead {
			r.in.Nav.TurnRate = f.turnRate()
		}
	}
	nav()
	r.press("AP", "APR")
	r.run(time.Second)
	if l, _ := r.a.Modes(); l != "GPS" || !r.a.apr {
		t.Fatalf("lateral mode %s, approach %v", l, r.a.apr)
	}
	dt, sign := stepRate.Seconds(), math.Copysign(1, f.change())
	onFinal := false
	for i := 0; float64(i)*dt < 40+math.Abs(f.change())/2; i++ {
		if i%5 == 0 { // the navigator, 5 times a second
			nav()
		}
		r.in.Nav.Track, r.in.Bank, r.in.Heading = f.track, f.bank, f.track
		r.step()
		f.bank += (float64(r.out.State.FDBank) - f.bank) * dt / f.servoLag
		f.track += 1091 * math.Tan(rad(f.bank)) / f.gs * dt
		si, ci := math.Sincos(rad(f.track))
		f.x += f.gs / 3600 * dt * si
		f.y += f.gs / 3600 * dt * ci
		_, x := f.path()
		wide = math.Max(wide, -sign*x)
		if crs == f.c2 {
			onFinal = true
		}
		if onFinal {
			past = math.Max(past, sign*norm180(f.track-f.c2))
			across = math.Max(across, sign*x)
		}
	}
	return past, wide, across
}

// The GFC 600 flies a fly-by arc onto final with the navigator's turn rate
// ahead (GPS_STEERING, protocol 1.10): it rolls in before the arc starts
// and out before it ends, so it stays on the arc and rolls out on the
// final course. Waiting for the steering course to turn, it rolled in 3 s
// late, ran wide of the arc at the standard rate bank limit, and went 14°
// past the final course (X-Plane, YSBK RNAV 11C Z, 2026-12-06).
func TestNAVRollsInOnTheNavigatorsTurnRate(t *testing.T) {
	for _, c := range []struct{ gs, change, scale float64 }{
		{107, 30.6, 0.108}, // flight 5 at SB3SF
		{107, 90, 0.3},
		{140, 30, 0.108},
		{107, -60, 1},
		{150, 90, 0.3},
	} {
		f := newArcFlight(c.gs, 76, c.change, c.scale)
		f.rateAhead = true
		past, wide, across := f.fly(t)
		t.Logf("%3.0f kt, %+3.0f° turn: %.1f° past the final course, %.4f NM wide, %.4f NM across", c.gs, c.change, past, wide, across)
		if past > 1.5 || wide > 0.006 || across > 0.004 {
			t.Errorf("%.0f kt, %+.0f° turn: %.1f° past the final course, %.4f NM wide of the arc, %.4f NM across final",
				c.gs, c.change, past, wide, across)
		}
	}
}

// Without the navigator's turn rate (an older navigator), the aircraft
// still runs wide of the arc, but on a narrow approach scale the
// cross-track gain stays damped (xtkGain): it comes back to the final
// course without crossing it.
func TestNAVComesBackFromWideWithoutCrossing(t *testing.T) {
	f := newArcFlight(107, 76, 30.6, 0.108)
	past, wide, across := f.fly(t)
	t.Logf("%.1f° past the final course, %.4f NM wide, %.4f NM across", past, wide, across)
	if wide < 0.015 {
		t.Fatalf("%.4f NM wide of the arc: the case is not tested", wide)
	}
	if past > 6 || across > 0.002 {
		t.Errorf("%.1f° past the final course, %.4f NM across it", past, across)
	}
}

// The cross-track gain is the CDI's on a wide scale, and is held where the
// loop would be underdamped: on a narrow approach scale, and more so the
// faster the aircraft.
func TestXTKGain(t *testing.T) {
	if k := xtkGain(45, 1, 120); k != 45 {
		t.Errorf("1 NM scale: %.0f°/NM, want the CDI's 45", k)
	}
	k107, k140 := xtkGain(60, 0.108, 107), xtkGain(60, 0.108, 140)
	if k107 > 200 || k107 < 120 || k140 >= k107 {
		t.Errorf("0.108 NM scale: %.0f°/NM at 107 kt, %.0f°/NM at 140 kt; the CDI's is 555", k107, k140)
	}
}
