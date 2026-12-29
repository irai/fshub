package sim

import (
	"fmt"
	"math"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/panels/garmin/gfc600"
	"github.com/irai/fshub/panels/sim/demo"
)

// The hand controls take the servos only while the autopilot drives no
// axis, and a fresh stick that lets go is a clean command, not a stale one.
func TestWithStick(t *testing.T) {
	roll := labels.StickRec{Axes: labels.AxisRoll | labels.AxisPitch, BankDeg: 10, Elevator: 0.05}
	ap := labels.ServoCmdRec{Engage: labels.AxisRoll | labels.AxisPitch, BankDeg: -5}
	for _, c := range []struct {
		name     string
		cmd      labels.ServoCmdRec
		cmdOK    bool
		st       labels.StickRec
		stOK     bool
		want     labels.ServoCmdRec
		wantOK   bool
		wantHand bool
		wantElev float64
	}{
		{"no stick", labels.ServoCmdRec{}, false, labels.StickRec{}, false, labels.ServoCmdRec{}, false, false, 0},
		{"stick, no autopilot", labels.ServoCmdRec{}, false, roll, true, labels.ServoCmdRec{Engage: labels.AxisRoll, BankDeg: 10}, true, true, 0.05},
		{"stick, autopilot off", labels.ServoCmdRec{}, true, roll, true, labels.ServoCmdRec{Engage: labels.AxisRoll, BankDeg: 10}, true, true, 0.05},
		{"autopilot first", ap, true, roll, true, ap, true, false, 0},
		{"bank limited", labels.ServoCmdRec{}, false, labels.StickRec{Axes: labels.AxisRoll, BankDeg: 80}, true, labels.ServoCmdRec{Engage: labels.AxisRoll, BankDeg: maxStickBank}, true, false, 0},
		{"pitch held", labels.ServoCmdRec{}, false, labels.StickRec{PitchHold: true, PitchDeg: 5}, true, labels.ServoCmdRec{Engage: labels.AxisPitch | labels.AxisTrim, PitchDeg: 5}, true, false, 0},
		{"let go", labels.ServoCmdRec{}, false, labels.StickRec{}, true, labels.ServoCmdRec{}, true, false, 0},
	} {
		got, ok, elev, hand := withStick(c.cmd, c.cmdOK, c.st, c.stOK)
		if got != c.want || ok != c.wantOK || hand != c.wantHand || math.Abs(elev-c.wantElev) > 1e-6 {
			t.Errorf("%s: %+v %v elev %.2f hand %v", c.name, got, ok, elev, hand)
		}
	}
}

// A pitch the stick holds stays put at any speed of the demo aircraft, up
// from level flight climbs and down descends, and letting go brings the
// nose back smoothly.
func TestStickPitchHeld(t *testing.T) {
	for _, kt := range []float64{65, 120, 230} {
		for _, up := range []float64{1, 5, -5} {
			t.Run(fmt.Sprintf("%.0f kt %+.0f", kt, up), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					s := demo.New(demo.Options{Start: geo.LatLon{Lat: -33.9, Lon: 151}, HeadingMag: 90, IASKt: kt, AltFt: 5000})
					sv := newServoLoop(DefaultServoGains())
					s.Step(servoRate) // the scripted aircraft is in trim
					af, _ := s.Airframe()
					want := af.AOADeg + up
					st := labels.StickRec{Axes: labels.AxisRoll, PitchHold: true, PitchDeg: float32(want)}
					step := func() {
						time.Sleep(servoRate)
						cmd, ok, _, _ := withStick(labels.ServoCmdRec{}, false, st, true)
						cs, csOK := s.ControlState()
						switch act := sv.step(time.Now(), cmd, ok, cs, csOK); act.do {
						case servoDrive:
							s.SetControls(act.in)
						case servoRelease:
							s.ReleaseControls()
						}
						s.Step(servoRate)
					}
					for at := time.Duration(0); at < 60*time.Second; at += servoRate {
						step()
						c := s.GetCoreInstruments()
						off := math.Abs(c.PitchDegrees - want)
						if at > 6*time.Second && off > 1.2 || at > 25*time.Second && off > 0.5 {
							t.Fatalf("%v: pitch %.1f, want %.1f", at, c.PitchDegrees, want)
						}
						if at > 6*time.Second && at < 12*time.Second && c.VSI*up <= 0 {
							t.Fatalf("%v: %+.0f fpm with the pitch %+.0f", at, c.VSI, up)
						}
					}
					st = labels.StickRec{}
					last := s.GetCoreInstruments().PitchDegrees
					for range 500 {
						step()
						p := s.GetCoreInstruments().PitchDegrees
						if math.Abs(p-last) > 0.5 {
							t.Fatalf("the nose jumped from %.1f to %.1f when let go", last, p)
						}
						last = p
					}
					if math.Abs(last) > 0.1 {
						t.Fatalf("pitch %.1f 10 s after letting go", last)
					}
				})
			})
		}
	}
}

// servoRig flies the servos against the demo aircraft in simulated time.
type servoRig struct {
	t   *testing.T
	sim *demo.Sim
	sv  *servoLoop
	now time.Time
	act servoAction
	// rateNoise is added to the roll and pitch rates, alternating in sign
	// each step, as MSFS's body rates jitter from frame to frame
	rateNoise float64
	moves     [3]int // aileron, elevator and rudder commands that changed
	simAP     bool   // report the simulator's own autopilot on
}

func newServoRig(t *testing.T) *servoRig {
	s := demo.New(demo.Options{Start: geo.LatLon{Lat: -33.9, Lon: 151}, HeadingMag: 90, IASKt: 120, AltFt: 5000})
	return &servoRig{t: t, sim: s, sv: newServoLoop(DefaultServoGains()), now: time.Now()}
}

// fly runs the servos and the aircraft for d with one command.
func (r *servoRig) fly(cmd labels.ServoCmdRec, d time.Duration) {
	for end := r.now.Add(d); r.now.Before(end); r.now = r.now.Add(servoRate) {
		cs, ok := r.sim.ControlState()
		cs.SampleTime = r.now
		cs.SimAPOn = cs.SimAPOn || r.simAP
		if r.rateNoise != 0 {
			cs.RollRate += r.rateNoise
			cs.PitchRate -= r.rateNoise
			r.rateNoise = -r.rateNoise
		}
		prev := r.act.in
		r.act = r.sv.step(r.now, cmd, true, cs, ok)
		for i, moved := range []bool{r.act.in.Aileron != prev.Aileron, r.act.in.Elevator != prev.Elevator, r.act.in.Rudder != prev.Rudder} {
			if moved {
				r.moves[i]++
			}
		}
		switch r.act.do {
		case servoDrive:
			r.sim.SetControls(r.act.in)
		case servoRelease:
			r.sim.ReleaseControls()
		}
		if r.act.simAPOff {
			r.sim.FSSet(fs.AutopilotMaster, 0, 0)
		}
		r.sim.Step(servoRate)
	}
}

func (r *servoRig) state() fs.ControlState {
	cs, _ := r.sim.ControlState()
	return cs
}

const allAxes = labels.AxisRoll | labels.AxisPitch | labels.AxisYaw | labels.AxisTrim

func TestServoHoldsBank(t *testing.T) {
	r := newServoRig(t)
	r.fly(labels.ServoCmdRec{Engage: allAxes, BankDeg: 20, PitchDeg: 2}, 15*time.Second)
	if cs := r.state(); math.Abs(cs.BankDeg-20) > 1 {
		t.Fatalf("bank %.1f, want 20", cs.BankDeg)
	}
	// the aircraft drifts into a bank on its own (roll out of trim): the
	// integrator holds the wings level
	r.fly(labels.ServoCmdRec{Engage: allAxes, BankDeg: 0, PitchDeg: 2}, 20*time.Second)
	if cs := r.state(); math.Abs(cs.BankDeg) > 0.5 {
		t.Fatalf("bank %.1f, want level", cs.BankDeg)
	}
}

// A turn entry: the flight director ramps the bank to 20° at 5°/s, as it
// does in HDG. The aircraft must follow the ramp without overshooting it
// (in MSFS a wound-up integrator carried it 2.9° past).
func TestServoTurnEntryNoOvershoot(t *testing.T) {
	r := newServoRig(t)
	r.fly(labels.ServoCmdRec{Engage: allAxes, PitchDeg: 2}, 5*time.Second)
	peak, bank := 0.0, 0.0
	// the FD ramps its command; the servo sees each step
	for i := 0; i < int(15*time.Second/servoRate); i++ {
		bank = math.Min(20, bank+5*servoRate.Seconds())
		r.fly(labels.ServoCmdRec{Engage: allAxes, PitchDeg: 2, BankDeg: float32(bank), MaxRollRate: 5}, servoRate)
		peak = math.Max(peak, r.state().BankDeg)
	}
	if cs := r.state(); math.Abs(cs.BankDeg-20) > 0.5 {
		t.Errorf("bank %.1f after 15 s, want 20", cs.BankDeg)
	}
	if peak > 21 {
		t.Errorf("peak bank %.1f, want at most 21", peak)
	}
	t.Logf("peak %.2f", peak)
}

// In level flight the surfaces hold still. Live in MSFS the body rates
// jittered ±0.1 deg/s from frame to frame and, without a deadband, the
// aileron and elevator followed every frame: the yokes shook all the time.
func TestServoStillInLevelFlight(t *testing.T) {
	r := newServoRig(t)
	r.fly(labels.ServoCmdRec{Engage: allAxes, PitchDeg: 2}, 20*time.Second)
	r.rateNoise, r.moves = 0.15, [3]int{}
	r.fly(labels.ServoCmdRec{Engage: allAxes, PitchDeg: 2}, 10*time.Second)
	cs := r.state()
	if math.Abs(cs.BankDeg) > 0.5 || math.Abs(cs.PitchDeg-2) > 0.5 {
		t.Fatalf("bank %.2f pitch %.2f, want level at 2° pitch", cs.BankDeg, cs.PitchDeg)
	}
	// 500 steps: a servo that moves more than once a second is shaking
	for i, n := range r.moves {
		if n > 10 {
			t.Errorf("%s moved %d times in 10 s", []string{"aileron", "elevator", "rudder"}[i], n)
		}
	}
	t.Logf("moves %v", r.moves)
}

func TestServoHoldsPitchAndTrims(t *testing.T) {
	r := newServoRig(t)
	r.fly(labels.ServoCmdRec{Engage: allAxes, PitchDeg: 6}, 10*time.Second)
	if cs := r.state(); math.Abs(cs.PitchDeg-6) > 0.5 {
		t.Fatalf("pitch %.1f, want 6", cs.PitchDeg)
	}
	trim0 := r.state().Trim
	// held for a minute the aircraft slows in the climb and needs nose-up
	// trim; autotrim takes the load off the elevator
	r.fly(labels.ServoCmdRec{Engage: allAxes, PitchDeg: 6}, 60*time.Second)
	cs, st := r.state(), r.sv.status()
	if math.Abs(cs.PitchDeg-6) > 0.5 {
		t.Fatalf("pitch %.1f, want 6", cs.PitchDeg)
	}
	if cs.VSFPM < 300 {
		t.Fatalf("vs %.0f fpm, want a climb", cs.VSFPM)
	}
	if cs.Trim <= trim0 {
		t.Fatalf("trim %.3f, was %.3f: want more nose up", cs.Trim, trim0)
	}
	if math.Abs(float64(st.ElevatorLoad)) > 0.05 {
		t.Fatalf("elevator load %.3f left on the servo", st.ElevatorLoad)
	}
}

func TestServoYawDamperCentresTheBall(t *testing.T) {
	r := newServoRig(t)
	r.fly(labels.ServoCmdRec{Engage: allAxes, BankDeg: 25, PitchDeg: 3}, 20*time.Second)
	if cs := r.state(); math.Abs(cs.SlipBall) > 0.05 {
		t.Fatalf("ball %.2f, want centred", cs.SlipBall)
	}
}

func TestServoLetsGo(t *testing.T) {
	r := newServoRig(t)
	r.fly(labels.ServoCmdRec{Engage: allAxes}, time.Second)
	if r.sv.status().Engaged != allAxes {
		t.Fatalf("engaged %b", r.sv.status().Engaged)
	}

	// the command stops arriving
	cs := r.state()
	cs.SampleTime = r.now
	if act := r.sv.step(r.now, labels.ServoCmdRec{}, false, cs, true); act.do != servoRelease {
		t.Fatalf("stale command: %v, want release", act.do)
	}
	if st := r.sv.status(); st.Engaged != 0 || st.Fault != labels.ServoStale {
		t.Fatalf("status %+v, want released, stale", st)
	}

	// the command comes back still engaged: the servos stay off until the
	// flight control system lets go and engages again
	r.fly(labels.ServoCmdRec{Engage: allAxes}, 200*time.Millisecond)
	if st := r.sv.status(); st.Engaged != 0 {
		t.Fatalf("re-engaged by itself after a fault: %+v", st)
	}
	r.fly(labels.ServoCmdRec{}, 100*time.Millisecond)
	r.fly(labels.ServoCmdRec{Engage: allAxes}, 3*time.Second)
	if st := r.sv.status(); st.Fault != labels.ServoOK || st.Engaged == 0 {
		t.Fatalf("status %+v, want engaged", st)
	}

	// the simulator's own autopilot comes on after the grace time (the
	// demo has none, so the rig reports one)
	r.simAP = true
	r.fly(labels.ServoCmdRec{Engage: allAxes}, 200*time.Millisecond)
	if st := r.sv.status(); st.Fault != labels.ServoSimAP || st.Engaged != 0 {
		t.Fatalf("status %+v, want released for the simulator's autopilot", st)
	}
}

// The GFC 600 holds an altitude through the servos at speed. With the
// pitch gains cut by the dynamic pressure the attitude loop was weak above
// 200 kt: in ALT the aircraft went up and down by hundreds of feet, and at
// 260 kt the swing never died out.
func TestServoAltitudeHoldAtSpeed(t *testing.T) {
	for _, c := range []struct {
		name          string
		start, target float64 // IAS, kt
	}{
		{"fast", 260, 260},
		{"accelerating", 120, 260},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newServoRig(t)
			r.sim = demo.New(demo.Options{Start: geo.LatLon{Lat: -33.9, Lon: 151}, HeadingMag: 90, IASKt: c.start, AltFt: 5000})
			a := gfc600.New(gfc600.DefaultConfig())
			var cmd labels.ServoCmdRec
			var ref, lo, hi float64
			// the flight control system runs at half the servos' rate
			step := func() {
				cs, st, ci := r.state(), r.sv.status(), r.sim.GetCoreInstruments()
				cmd = a.Step(gfc600.Inputs{Now: r.now, AttOK: true, Pitch: cs.PitchDeg, Bank: cs.BankDeg, Heading: ci.HeadingIndicator,
					AirOK: true, IAS: cs.IASKt, TAS: cs.IASKt, Alt: ci.IndicatedAltitute, VS: cs.VSFPM,
					Servo: gfc600.ServoInput{OK: true, Supported: true, Engaged: st.Engaged, Fault: st.Fault, Load: float64(st.ElevatorLoad)}}).Servo
				r.fly(cmd, 2*servoRate)
			}
			flyFor := func(d time.Duration, each func(alt float64)) {
				for end := r.now.Add(d); r.now.Before(end); {
					step()
					if each != nil {
						each(r.sim.GetCoreInstruments().IndicatedAltitute - ref)
					}
				}
			}
			step()
			a.Press("AP") // PIT and ROL: let the servos take the aircraft
			flyFor(10*time.Second, nil)
			a.Press("ALT")
			ref = r.sim.GetCoreInstruments().IndicatedAltitute
			r.sim.FSSet(fs.EngineThrottle, 1, float32(c.target/demo.FullThrottleKt*100)) // the power for the new speed
			flyFor(60*time.Second, nil)
			// a minute on, the altitude stays put
			flyFor(60*time.Second, func(alt float64) { lo, hi = math.Min(lo, alt), math.Max(hi, alt) })
			if lo < -20 || hi > 20 {
				t.Errorf("altitude %+.0f..%+.0f ft from the reference, want within 20 ft", lo, hi)
			}
			if ias := r.state().IASKt; math.Abs(ias-c.target) > 5 {
				t.Errorf("IAS %.0f, want %.0f", ias, c.target)
			}
			t.Logf("altitude %+.1f..%+.1f ft", lo, hi)
		})
	}
}

func TestServoEngagementLimits(t *testing.T) {
	r := newServoRig(t)
	cs := r.state()
	cs.SampleTime, cs.BankDeg = r.now, 80
	if act := r.sv.step(r.now, labels.ServoCmdRec{Engage: allAxes}, true, cs, true); act.do == servoDrive {
		t.Fatal("drove at 80° of bank")
	}
	if st := r.sv.status(); st.Fault != labels.ServoLimits {
		t.Fatalf("fault %d, want limits", st.Fault)
	}
}

// The autopilot holds an altitude in a storm whatever the strength of the
// aircraft's trim. Live in MSFS 2024 (2026-12-04, storms at YBTH) the pitch
// swung ±10° every 12 s in ALT, the vertical speed ±2000 fpm, the elevator
// to its limit and the trim back and forth over 0.3 of its travel, with
// ELE TRM UP and DN. That aircraft's trim is about 2.3 times as strong as
// its elevator, and autotrim took it for the same: each move of the trim
// left more on the aircraft than it took off the elevator, so the trim
// overshot and came back. The demo aircraft with the same trim and gusts
// did the same (pitch 20° peak to peak, trim 0.35).
func TestServoAltitudeHoldInTurbulence(t *testing.T) {
	for _, power := range []float64{0.5, 1, 2.3, 4, 8} {
		t.Run(fmt.Sprintf("trim x%.1f", power), func(t *testing.T) {
			r := newServoRig(t)
			r.sim = demo.New(demo.Options{Start: geo.LatLon{Lat: -33.9, Lon: 151}, HeadingMag: 90, IASKt: 120, AltFt: 5000, TrimPower: power})
			a := gfc600.New(gfc600.DefaultConfig())
			type span struct{ lo, hi float64 }
			var pitch, vs, alt, trim, elev, bank span
			add := func(s *span, v float64) { s.lo, s.hi = math.Min(s.lo, v), math.Max(s.hi, v) }
			var ref float64
			// the flight control system runs at half the servos' rate
			flyFor := func(d time.Duration) {
				inf := math.Inf(1)
				pitch, vs, alt, trim, elev, bank = span{inf, -inf}, span{inf, -inf}, span{inf, -inf}, span{inf, -inf}, span{inf, -inf}, span{inf, -inf}
				for end := r.now.Add(d); r.now.Before(end); {
					cs, st, ci := r.state(), r.sv.status(), r.sim.GetCoreInstruments()
					cmd := a.Step(gfc600.Inputs{Now: r.now, AttOK: true, Pitch: cs.PitchDeg, Bank: cs.BankDeg, Heading: ci.HeadingIndicator,
						AirOK: true, IAS: cs.IASKt, TAS: cs.IASKt, Alt: ci.IndicatedAltitute, VS: cs.VSFPM,
						Servo: gfc600.ServoInput{OK: true, Supported: true, Engaged: st.Engaged, Fault: st.Fault, Load: float64(st.ElevatorLoad)}}).Servo
					r.fly(cmd, 2*servoRate)
					add(&pitch, cs.PitchDeg)
					add(&vs, cs.VSFPM)
					add(&alt, ci.IndicatedAltitute-ref)
					add(&trim, float64(st.Trim))
					add(&elev, float64(st.Elevator))
					add(&bank, cs.BankDeg)
				}
			}
			flyFor(2 * servoRate)
			a.Press("AP")
			flyFor(10 * time.Second)
			a.Press("ALT")
			ref = r.sim.GetCoreInstruments().IndicatedAltitute
			flyFor(30 * time.Second)

			// a storm: the aircraft is thrown about, and the autopilot must
			// not add to it
			r.sim.SetTurbulence(2)
			flyFor(2 * time.Minute)
			flyFor(time.Minute)
			t.Logf("storm: pitch %.1f° vs %.0f fpm altitude %+.0f..%+.0f ft elevator %.2f trim %.3f bank %.1f°, trim taken as x%.1f",
				pitch.hi-pitch.lo, vs.hi-vs.lo, alt.lo, alt.hi, elev.hi-elev.lo, trim.hi-trim.lo, bank.hi-bank.lo, r.sv.trimPower)
			if r.sv.status().Engaged != allAxes {
				t.Fatalf("the servos let go: %+v", r.sv.status())
			}
			// the gusts alone swing the pitch 5° and the vertical speed
			// 2300 fpm, peak to peak, with the pitch held (PIT)
			if d := pitch.hi - pitch.lo; d > 13 {
				t.Errorf("pitch swings %.1f° in the storm, want under 13", d)
			}
			if d := vs.hi - vs.lo; d > 3800 {
				t.Errorf("vertical speed swings %.0f fpm in the storm, want under 3800", d)
			}
			if alt.lo < -100 || alt.hi > 100 {
				t.Errorf("altitude %+.0f..%+.0f ft in the storm, want within 100 ft", alt.lo, alt.hi)
			}
			// the trim does not chase the gusts (in elevator, trim times power)
			if d := (trim.hi - trim.lo) * power; d > 0.15 {
				t.Errorf("trim moves %.3f (%.2f of elevator) in the storm, want under 0.15 of elevator", trim.hi-trim.lo, d)
			}
			// the roll servo is not stiff: a stiffer one shook the yoke in
			// MSFS (see TestServoNoShakeWithDelay)
			if d := bank.hi - bank.lo; d > 12 {
				t.Errorf("bank swings %.1f° in the storm, want under 12", d)
			}

			// out of the storm it settles: no swing is left going
			r.sim.SetTurbulence(0)
			flyFor(time.Minute)
			flyFor(30 * time.Second)
			t.Logf("calm: pitch %.2f° vs %.0f fpm altitude %+.0f..%+.0f ft elevator %.3f trim %.4f", pitch.hi-pitch.lo, vs.hi-vs.lo, alt.lo, alt.hi, elev.hi-elev.lo, trim.hi-trim.lo)
			if d := pitch.hi - pitch.lo; d > 0.5 {
				t.Errorf("pitch still swings %.2f° in calm air", d)
			}
			if vs.lo < -100 || vs.hi > 100 {
				t.Errorf("vertical speed %+.0f..%+.0f fpm in calm air, want level", vs.lo, vs.hi)
			}
			if alt.lo < -20 || alt.hi > 20 {
				t.Errorf("altitude %+.0f..%+.0f ft in calm air, want within 20 ft", alt.lo, alt.hi)
			}
			if d := elev.hi - elev.lo; d > 0.05 {
				t.Errorf("elevator still moves %.3f in calm air", d)
			}
		})
	}
}

// Autotrim unloads the elevator whatever the strength of the aircraft's
// trim, and learns a strong one from the trim's hunting.
func TestServoTrimsAnyTrimPower(t *testing.T) {
	for _, power := range []float64{0.5, 1, 2.3, 4, 8} {
		t.Run(fmt.Sprintf("trim x%.1f", power), func(t *testing.T) {
			r := newServoRig(t)
			r.sim = demo.New(demo.Options{Start: geo.LatLon{Lat: -33.9, Lon: 151}, HeadingMag: 90, IASKt: 120, AltFt: 5000, TrimPower: power})
			cmd := labels.ServoCmdRec{Engage: allAxes, PitchDeg: 6}
			r.fly(cmd, 70*time.Second)
			// the last 20 s of a climb: the pitch holds still and the
			// elevator carries no load
			lo, hi := math.Inf(1), math.Inf(-1)
			for i := 0; i < 100; i++ {
				r.fly(cmd, 200*time.Millisecond)
				p := r.state().PitchDeg
				lo, hi = math.Min(lo, p), math.Max(hi, p)
			}
			st := r.sv.status()
			t.Logf("pitch %.2f..%.2f, load %.3f, trim taken as x%.1f", lo, hi, st.ElevatorLoad, r.sv.trimPower)
			if lo < 5.5 || hi > 6.5 {
				t.Errorf("pitch %.2f..%.2f, want 6 held", lo, hi)
			}
			if math.Abs(float64(st.ElevatorLoad)) > 0.05 {
				t.Errorf("elevator load %.3f left on the servo", st.ElevatorLoad)
			}
		})
	}
}

// The yaw damper damps the Dutch roll in a turn. Live in MSFS 2024
// (2026-12-04) the rudder followed the slip ball and nothing else: in a
// 19° banked turn the heading and the rudder swung every 1.8 s and the
// swing grew, the rudder from 0.03 to 0.15 in 8 s. It stopped with YD off.
// The ball lags the sideslip, so a rudder that follows it pushes the
// Dutch roll on. The demo aircraft, with a Dutch roll of that period and a
// lagging ball, did the same in calm air.
func TestServoYawDamperInTurn(t *testing.T) {
	// the swing of the yaw rate and of the rudder over the last 20 s of a
	// 40 s turn, with the yaw damper on or off
	turn := func(level float64, axes uint8) (yaw, rud, ball float64) {
		r := newServoRig(t)
		cmd := labels.ServoCmdRec{Engage: axes, PitchDeg: 2}
		r.fly(cmd, 10*time.Second)
		r.sim.SetTurbulence(level)
		cmd.BankDeg = 18
		r.fly(cmd, 20*time.Second)
		inf := math.Inf(1)
		yl, yh, rl, rh := inf, -inf, inf, -inf
		for i := 0; i < 1000; i++ {
			r.fly(cmd, servoRate)
			cs := r.state()
			yl, yh = math.Min(yl, cs.YawRate), math.Max(yh, cs.YawRate)
			rl, rh = math.Min(rl, r.sv.rud), math.Max(rh, r.sv.rud)
			ball = math.Max(ball, math.Abs(cs.SlipBall))
		}
		if r.sv.status().Engaged != axes {
			t.Fatalf("the servos let go: %+v", r.sv.status())
		}
		return yh - yl, rh - rl, ball
	}
	yaw, rud, ball := turn(0, allAxes)
	t.Logf("calm: yaw rate swings %.2f deg/s, rudder %.3f, ball within %.3f", yaw, rud, ball)
	if yaw > 0.3 || rud > 0.02 || ball > 0.05 {
		t.Errorf("calm turn: yaw rate swings %.2f deg/s, rudder %.3f, ball %.3f: want a steady, centred turn", yaw, rud, ball)
	}
	// in a storm the damper must leave less yaw than no damper at all
	off, _, _ := turn(2, allAxes&^labels.AxisYaw)
	yaw, rud, ball = turn(2, allAxes)
	t.Logf("storm: yaw rate swings %.1f deg/s with the damper, %.1f without, rudder %.2f, ball within %.2f", yaw, off, rud, ball)
	if yaw > 0.8*off {
		t.Errorf("storm: yaw rate swings %.1f deg/s with the damper and %.1f without, want it damped", yaw, off)
	}
}

// delayRig is an aircraft like the light single flown in MSFS 2024: it
// rolls 125 deg/s per unit of aileron, quickly, and the controls take
// 80 ms to reach it.
func delayRig(t *testing.T) *servoRig {
	r := newServoRig(t)
	r.sim = demo.New(demo.Options{Start: geo.LatLon{Lat: -33.9, Lon: 151}, HeadingMag: 90, IASKt: 120, AltFt: 5000,
		TrimPower: 2.3, RollPower: 125, RollTau: 0.15, ControlDelay: 80 * time.Millisecond})
	return r
}

// reversals flies cmd for d and returns how often the aileron and the
// elevator turned back, per second, and how far the aileron swung.
func (r *servoRig) reversals(cmd labels.ServoCmdRec, d time.Duration) (ail, elev, swing float64) {
	var dir [2]float64
	var n [2]int
	lo, hi := math.Inf(1), math.Inf(-1)
	prev := [2]float64{r.act.in.Aileron, r.act.in.Elevator}
	for end := r.now.Add(d); r.now.Before(end); {
		r.fly(cmd, servoRate)
		for i, v := range [2]float64{r.act.in.Aileron, r.act.in.Elevator} {
			if dv := v - prev[i]; dv != 0 {
				if dv*dir[i] < 0 {
					n[i]++
				}
				dir[i] = dv
			}
			prev[i] = v
		}
		lo, hi = math.Min(lo, r.act.in.Aileron), math.Max(hi, r.act.in.Aileron)
	}
	return float64(n[0]) / d.Seconds(), float64(n[1]) / d.Seconds(), hi - lo
}

// The yoke does not shake on an aircraft that rolls fast and answers late.
// Live in MSFS 2024 (2026-12-04) the aileron turned back about nine times a
// second, level and in a turn, by 0.05 to 0.3 of its travel: the roll rate
// gain suited the demo aircraft, which rolled 50 deg/s per unit of aileron
// with no delay, and was eight times too much for an aircraft that rolls
// 125 deg/s with the simulator's delay in the loop.
func TestServoNoShakeWithDelay(t *testing.T) {
	r := delayRig(t)
	r.rateNoise = 0.15
	level := labels.ServoCmdRec{Engage: allAxes, PitchDeg: 2, MaxRollRate: 5}
	turn := level
	turn.BankDeg = 18
	r.fly(level, 10*time.Second)
	for i, c := range []labels.ServoCmdRec{level, turn, level, turn} {
		r.fly(c, 10*time.Second)
		ail, elev, swing := r.reversals(c, 10*time.Second)
		cs := r.state()
		t.Logf("%d: bank %.2f (want %.0f) aileron turns back %.1f/s, swings %.3f; elevator %.1f/s; roll power taken as %.0f",
			i, cs.BankDeg, c.BankDeg, ail, swing, elev, r.sv.rollPower)
		if math.Abs(cs.BankDeg-float64(c.BankDeg)) > 1 {
			t.Errorf("%d: bank %.2f, want %.0f", i, cs.BankDeg, c.BankDeg)
		}
		// what is left is the servo stepping by half its deadband
		if ail > 2 || elev > 2 {
			t.Errorf("%d: the aileron turns back %.1f times a second and the elevator %.1f, want under 2", i, ail, elev)
		}
		if swing > 0.03 {
			t.Errorf("%d: the aileron swings %.3f in a steady attitude, want under 0.03", i, swing)
		}
	}
}

// The servos learn how fast the aircraft rolls, and then every aircraft
// flies the same turn entry: the bank follows the profile, whether full
// aileron rolls it 30 or 250 deg/s.
func TestServoLearnsRollPower(t *testing.T) {
	for _, power := range []float64{30, 50, 125, 250} {
		t.Run(fmt.Sprintf("%.0f deg/s", power), func(t *testing.T) {
			r := newServoRig(t)
			r.sim = demo.New(demo.Options{Start: geo.LatLon{Lat: -33.9, Lon: 151}, HeadingMag: 90, IASKt: 120, AltFt: 5000,
				RollPower: power, RollTau: 0.2, ControlDelay: 60 * time.Millisecond})
			cmd := labels.ServoCmdRec{Engage: allAxes, PitchDeg: 2, MaxRollRate: 5}
			r.fly(cmd, 10*time.Second)
			// six turn entries and roll-outs, the last one measured: how far
			// the bank is from the profile, and the aileron's turns
			var off, peak, rev float64
			for i := 0; i < 6; i++ {
				cmd.BankDeg = 20 - cmd.BankDeg
				off, peak = 0, 0
				for j := 0; j < 500; j++ {
					r.fly(cmd, servoRate)
					off = math.Max(off, math.Abs(r.state().BankDeg-r.sv.bankCmd))
					peak = math.Max(peak, r.state().BankDeg)
				}
				rev, _, _ = r.reversals(cmd, 5*time.Second)
			}
			t.Logf("roll power taken as %.0f; bank within %.2f° of the profile, peak %.2f°, aileron turns back %.1f/s", r.sv.rollPower, off, peak, rev)
			if e := r.sv.rollPower / power; e < 0.75 || e > 1.33 {
				t.Errorf("roll power taken as %.0f, want about %.0f", r.sv.rollPower, power)
			}
			if off > 1 {
				t.Errorf("the bank is %.2f° from the profile in a roll-out, want within 1", off)
			}
			if rev > 2 {
				t.Errorf("the aileron turns back %.1f times a second", rev)
			}
		})
	}
}
