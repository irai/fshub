package gfc600

import (
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/bus/labels"
)

// level flight at 5000 ft, 120 kt, heading 090, servos ready
func level(now time.Time) Inputs {
	return Inputs{Now: now, AttOK: true, Pitch: 2, Bank: 0, Heading: 90,
		AirOK: true, IAS: 120, TAS: 130, Alt: 5000, VS: 0,
		BugOK: true, HeadingBug: 90, SelAltOK: true, SelAlt: 5000,
		Servo: ServoInput{OK: true, Supported: true, Engaged: labels.AxisRoll | labels.AxisPitch | labels.AxisYaw | labels.AxisTrim}}
}

type rig struct {
	t   *testing.T
	a   *AFCS
	in  Inputs
	out Output
}

func newRig(t *testing.T) *rig {
	r := &rig{t: t, a: New(DefaultConfig()), in: level(time.Unix(1000, 0))}
	r.step()
	return r
}

// step runs one 40 ms step with the current inputs.
func (r *rig) step() Output {
	r.in.Now = r.in.Now.Add(stepRate)
	r.out = r.a.Step(r.in)
	return r.out
}

func (r *rig) run(d time.Duration) {
	for i := 0; i < int(d/stepRate); i++ {
		r.step()
	}
}

// press presses keys one at a time, each after a step that delivers the
// current inputs, as the panel refreshes them every 40 ms.
func (r *rig) press(keys ...string) {
	for _, k := range keys {
		r.step()
		r.a.Press(k)
		r.step()
	}
}

func (r *rig) modes(lat, vert string) {
	r.t.Helper()
	if l, v := r.a.Modes(); l != lat || v != vert {
		r.t.Fatalf("modes %q %q, want %q %q", l, v, lat, vert)
	}
}

// The instructor station moves the aircraft: ALT holds the altitude it was
// moved to, not the one it held before (X-Plane, 2026-12-05: the AP dived
// 4000 ft to the old one). A fast descent, or a data gap while the
// simulator loads the new flight, is not a move.
func TestMoveTakesReferencesAgain(t *testing.T) {
	r := newRig(t)
	r.press("HDG", "ALT")
	r.modes(HDG, ALT)
	if r.a.altRef != 5000 {
		t.Fatalf("ALT holds %v", r.a.altRef)
	}
	// 6000 fpm down for 2 s: flown, not moved
	for i := 0; i < 50; i++ {
		r.in.Alt -= 100 * stepRate.Seconds()
		r.step()
	}
	if r.a.altRef != 5000 {
		t.Fatalf("a fast descent changed ALT to %v", r.a.altRef)
	}
	// moved, with 3 s of no data while the simulator loaded the flight
	r.in.Now = r.in.Now.Add(3 * time.Second)
	r.in.Alt = 1230
	r.step()
	r.modes(HDG, ALT)
	if r.a.altRef != 1230 {
		t.Fatalf("after the move ALT holds %v, want 1230", r.a.altRef)
	}
}

// After a move the AP flies on in HDG and ALT at the heading and altitude
// moved to, so the pilot has time to take over. The bug is synced to the
// heading first, and the AP engages once the bug shows it and the servos
// answer again. A move at the same altitude counts too.
func TestMoveEngagesHDGAndALT(t *testing.T) {
	r := newRig(t)
	r.in.PosOK, r.in.Lat, r.in.Lon = true, -33.9, 151.0
	r.run(time.Second)
	if st := r.out.State; st.AP || st.FD || r.out.SyncBug {
		t.Fatalf("before the move: %+v, sync %v", st, r.out.SyncBug)
	}
	// moved 30 NM at the same altitude, heading 200; the simulator sent
	// nothing for 2 s, the bug is still at 90 and the servos are not back
	r.in.Now = r.in.Now.Add(2 * time.Second)
	r.in.Lat, r.in.Heading, r.in.Servo.OK = -34.4, 200, false
	r.step()
	if !r.out.SyncBug || r.out.BugTo != 200 {
		t.Fatalf("bug sync %v to %v, want 200", r.out.SyncBug, r.out.BugTo)
	}
	r.in.HeadingBug = 200 // the bug shows the sync
	r.run(500 * time.Millisecond)
	if r.out.State.AP {
		t.Fatal("engaged before the servos answered")
	}
	r.in.Servo.OK = true
	r.step()
	r.modes(HDG, ALT)
	if st := r.out.State; !st.AP || !st.FD || r.a.altRef != 5000 || r.out.SyncBug {
		t.Fatalf("after the move: %+v, ALT %v, sync %v", st, r.a.altRef, r.out.SyncBug)
	}
	// it stays in HDG at the bug
	r.run(2 * time.Second)
	if b := r.out.Servo.BankDeg; math.Abs(float64(b)) > 1 {
		t.Errorf("bank %v holding the heading", b)
	}

	// a move the bug never follows: nothing is engaged after the time
	r2 := newRig(t)
	r2.in.Alt = 9000
	r2.in.Now = r2.in.Now.Add(time.Second)
	r2.in.HeadingBug, r2.in.Heading = 10, 270
	r2.step()
	r2.run(moveEngageFor + time.Second)
	if r2.out.State.AP || r2.out.SyncBug {
		t.Fatalf("engaged without the bug: %+v, sync %v", r2.out.State, r2.out.SyncBug)
	}
}

// PG 2.1: AP with the FD off engages in ROL and PIT, with the YD, and
// arms ALTS; the servos are told to drive every axis.
func TestEngageDefaults(t *testing.T) {
	r := newRig(t)
	r.press("AP")
	r.modes(ROL, PIT)
	st := r.out.State
	if !st.AP || !st.FD || !st.YD || st.VertArm1 != ALTS {
		t.Fatalf("state %+v", st)
	}
	if r.out.Servo.Engage != labels.AxisRoll|labels.AxisPitch|labels.AxisTrim|labels.AxisYaw {
		t.Fatalf("engage %b", r.out.Servo.Engage)
	}
	// FD can't be turned off while the AP is engaged (PG 1.4)
	r.press("FD")
	if !r.out.State.FD {
		t.Fatal("FD went off with the AP engaged")
	}
}

// PG 2.1: no engagement past the attitude limits, or without servos.
func TestEngageRefused(t *testing.T) {
	r := newRig(t)
	r.in.Bank = 80
	r.press("AP")
	if r.a.Engaged() {
		t.Fatal("engaged at 80° of bank")
	}
	r.in.Bank, r.in.Servo = 0, ServoInput{}
	r.press("AP")
	if r.a.Engaged() {
		t.Fatal("engaged with no servos")
	}
	if r.out.State.Message != "AP FAIL" {
		t.Fatalf("message %q", r.out.State.Message)
	}
}

// PG 2.5: ROL levels the wings under 6° of bank, holds 6° to 20°, and
// holds 20° past that.
func TestROLReference(t *testing.T) {
	for _, c := range []struct{ bank, want float64 }{{4, 0}, {-4, 0}, {12, 12}, {-15, -15}, {30, 20}, {-35, -20}} {
		r := newRig(t)
		r.in.Bank = c.bank
		r.press("FD")
		r.run(10 * time.Second)
		if got := float64(r.out.State.FDBank); math.Abs(got-c.want) > 0.01 {
			t.Errorf("bank %v: FD %v, want %v", c.bank, got, c.want)
		}
	}
}

// PG 2.3: the wheel steps PIT by 0.5°, VS by 100 fpm, ALT by 10 ft, and
// IAS by 1 kt with nose up slowing down.
func TestWheel(t *testing.T) {
	r := newRig(t)
	r.press("FD")
	r.a.Wheel(2)
	if r.a.pitRef != 3 {
		t.Fatalf("PIT ref %v, want 3", r.a.pitRef)
	}
	r.in.VS = 480
	r.press("VS")
	r.a.Wheel(3)
	r.step()
	if r.out.State.VSRefFPM != 800 {
		t.Fatalf("VS ref %v, want 800", r.out.State.VSRefFPM)
	}
	r.in.IAS = 120.4
	r.press("IAS")
	r.a.Wheel(2)
	r.step()
	if r.out.State.IASRefKt != 118 {
		t.Fatalf("IAS ref %v, want 118", r.out.State.IASRefKt)
	}
	r.in.Alt = 5004
	r.press("ALT")
	r.a.Wheel(-3)
	r.a.Wheel(50) // at most 200 ft from the aircraft
	r.step()
	if r.out.State.SelAltFt != 5204 {
		t.Fatalf("ALT ref %v, want 5204", r.out.State.SelAltFt)
	}
}

// PG 2.3: ALTS is armed in VS, captures toward the selected altitude, and
// hands over to ALT within 50 ft.
func TestAltitudeCapture(t *testing.T) {
	r := newRig(t)
	r.in.SelAlt, r.in.VS = 6000, 700
	r.press("AP", "VS")
	r.modes(ROL, VS)
	if r.out.State.VertArm1 != ALTS {
		t.Fatalf("armed %q, want ALTS", r.out.State.VertArm1)
	}
	// still far: VS
	r.in.Alt = 5500
	r.step()
	r.modes(ROL, VS)
	// 700 fpm levels off over 68 ft at 60 fpm/s, 85 ft with the lead, and
	// ALTS starts no closer than 100 ft: still VS at 110 ft out, ALTS at
	// 80, with ALT armed
	r.in.Alt = 5890
	r.step()
	r.modes(ROL, VS)
	r.in.Alt = 5920
	r.step()
	r.modes(ROL, ALTS)
	if st := r.out.State; st.VertArm1 != ALT || !st.VertFlash || st.SelAltFt != 6000 {
		t.Fatalf("state %+v", st)
	}
	r.in.Alt, r.in.VS = 5960, 100
	r.step()
	r.modes(ROL, ALT)
	if r.out.State.SelAltFt != 6000 {
		t.Fatalf("ALT ref %v", r.out.State.SelAltFt)
	}
}

// PG 2.3: a new selected altitude during ALTS reverts to PIT with ALTS
// armed for the new one.
func TestAltitudeChangeDuringCapture(t *testing.T) {
	r := newRig(t)
	r.in.SelAlt, r.in.VS, r.in.Alt = 6000, 700, 5920
	r.in.Now = r.in.Now.Add(3 * time.Second) // flown there, not moved (movedTo)
	r.press("AP", "VS")
	r.step()
	r.modes(ROL, ALTS)
	r.in.SelAlt = 7000
	r.step()
	r.modes(ROL, PIT)
	if r.out.State.VertArm1 != ALTS {
		t.Fatalf("armed %q", r.out.State.VertArm1)
	}
}

// PG 2.5: NAV arms with the CDI past half scale and captures under it;
// it shows the source; changing the source reverts to ROL wings level.
func TestNAVArmCaptureRevert(t *testing.T) {
	r := newRig(t)
	r.in.Nav = NavInput{Source: "GPS", ID: "GPS 5", Valid: true, Course: 45, Dev: -0.8, TrackOK: true, Track: 90}
	r.press("AP", "HDG", "NAV")
	r.modes(HDG, PIT)
	if r.out.State.LatArmed != "GPS" {
		t.Fatalf("armed %q", r.out.State.LatArmed)
	}
	r.in.Nav.Dev = -0.4
	r.step()
	r.modes("GPS", PIT)
	if !r.out.State.LatFlash {
		t.Fatal("capture didn't flash")
	}
	// on course (dev 0) with the track 45° off: turn left toward the course
	r.in.Nav.Dev = 0
	r.run(5 * time.Second)
	if r.out.State.FDBank > -10 {
		t.Fatalf("FD bank %v, want a left turn", r.out.State.FDBank)
	}
	// the source changes
	r.in.Bank = 15
	r.in.Nav.ID = "VLOC 110.30"
	r.step()
	r.modes(ROL, PIT)
	if r.a.rolRef != 0 {
		t.Fatalf("ROL ref %v after a reversion, want wings level", r.a.rolRef)
	}
}

// PG 2.3, 2.5: APR on GPS arms GPS and GP with HDG and ALT still active;
// GPS captures under half scale; GP captures on reaching the path (not
// while SUSP), drops ALTS, and flies down the path; NAV cancels GP.
func TestAPRGlidepath(t *testing.T) {
	r := newRig(t)
	r.in.Nav = NavInput{Source: "GPS", ID: "GPS 5", Valid: true, Course: 90, Dev: -0.8, TrackOK: true, Track: 90, GSKt: 120}
	r.in.SelAlt = 3000
	r.press("AP", "HDG", "ALT", "APR")
	r.modes(HDG, ALT)
	st := r.out.State
	if st.LatArmed != "GPS" || st.VertArm1 != GP {
		t.Fatalf("armed %q %q %q", st.LatArmed, st.VertArm1, st.VertArm2)
	}
	// glidepath valid but GPS not captured yet: GP stays armed
	r.in.Nav.VOK, r.in.Nav.VFullFt, r.in.Nav.VAngle, r.in.Nav.VDevFt = true, 150, 3, -10
	r.step()
	r.modes(HDG, ALT)
	r.in.Nav.VDevFt = -200 // below the path: not reached yet
	r.in.Nav.Dev = -0.3
	r.step()
	r.modes("GPS", ALT)
	// SUSP holds GP off
	r.in.Nav.Susp, r.in.Nav.VDevFt = true, -10
	r.step()
	r.modes("GPS", ALT)
	r.in.Nav.Susp = false
	r.in.Nav.VDevFt = -200
	r.step()
	r.modes("GPS", ALT)
	r.in.Nav.VDevFt = -20
	r.step()
	r.modes("GPS", GP)
	if st := r.out.State; !st.VertFlash || st.VertArm1 != "" {
		t.Fatalf("GP capture: flash %v armed %q", st.VertFlash, st.VertArm1)
	}
	// on the path the FD asks for the path's descent: about 640 fpm at 120 kt
	r.in.Nav.VDevFt = 0
	if v := pathVS(r.in, 130, 2000); math.Abs(v+637) > 5 {
		t.Fatalf("path VS %v", v)
	}
	// 50 ft above: steeper
	r.in.Nav.VDevFt = 50
	if v := pathVS(r.in, 130, 2000); v > -700 {
		t.Fatalf("path VS 50 ft high %v", v)
	}
	r.run(3 * time.Second)
	if r.out.State.FDPitch > 1 {
		t.Fatalf("FD pitch %v on the glidepath, want a descent", r.out.State.FDPitch)
	}
	// NAV cancels GP (PG 1.4)
	r.press("NAV")
	r.modes("GPS", PIT)
}

// PG 2.3, 2.5: APR on a localizer arms LOC and GS; GS captures only once
// LOC is active; LOC is not captured more than 105° from the course; a
// lost glideslope reverts GS to PIT; VOR with APR is VAPP.
func TestAPRLocalizer(t *testing.T) {
	r := newRig(t)
	r.in.Nav = NavInput{Source: "LOC", ID: "VLOC 109.10", Valid: true, Course: 270, Dev: 0.2, TrackOK: true, Track: 90,
		VOK: true, VFullFt: 200, VAngle: 3, VDevFt: 0}
	r.press("AP", "HDG", "APR")
	// heading 090, course 270: 180° off, no capture even under half scale
	r.modes(HDG, PIT)
	if st := r.out.State; st.LatArmed != "LOC" || st.VertArm1 != ALTS || st.VertArm2 != GS {
		t.Fatalf("armed %q %q %q", st.LatArmed, st.VertArm1, st.VertArm2)
	}
	r.in.Heading, r.in.Nav.Track = 250, 250
	r.step()
	r.modes("LOC", GS)
	r.in.Nav.VOK = false
	r.step()
	r.modes("LOC", PIT)
	if !r.out.State.VertFlash {
		t.Fatal("the GS reversion didn't flash")
	}

	v := newRig(t)
	v.in.Nav = NavInput{Source: "VOR", ID: "VLOC 113.10", Valid: true, Course: 90, Dev: 0.1, TrackOK: true, Track: 90}
	v.press("AP", "APR")
	v.modes(VAPP, PIT)
	if st := v.out.State; st.VertArm2 != "" || st.VertArm1 != ALTS {
		t.Fatalf("VAPP armed %q %q", st.VertArm1, st.VertArm2)
	}
	v.press("APR")
	v.modes(ROL, PIT)
}

// PG 2.5: with a Garmin PFD, HDG turns the way the bug was turned, even
// past 180°.
func TestHDGTurnsTheWayTheBugWasTurned(t *testing.T) {
	r := newRig(t)
	r.press("AP", "HDG")
	// bug turned right through 270° in steps
	for b := 90.0; b <= 360; b += 10 {
		r.in.HeadingBug = math.Mod(b, 360)
		r.step()
	}
	r.run(3 * time.Second)
	if r.out.State.FDBank <= 0 {
		t.Fatalf("FD bank %v, want a right turn (the bug went right)", r.out.State.FDBank)
	}
	// a bug set straight to the left turns left
	r2 := newRig(t)
	r2.press("AP", "HDG")
	r2.in.HeadingBug = 30
	r2.run(3 * time.Second)
	if r2.out.State.FDBank >= 0 {
		t.Fatalf("FD bank %v, want a left turn", r2.out.State.FDBank)
	}
}

// PG 2.1: the AP key and AP DISC disconnect normally (amber, 5 s); a
// servo fault disconnects abnormally (red, until acknowledged).
func TestDisconnects(t *testing.T) {
	r := newRig(t)
	r.press("AP", "AP")
	st := r.out.State
	if st.AP || st.Alert != "AP" || st.AlertLevel != labels.AlertCaution || !st.Flash || !st.FD || !st.YD {
		t.Fatalf("after the AP key: %+v", st)
	}
	r.run(6 * time.Second)
	if r.out.State.Alert != "" {
		t.Fatalf("alert %q after 6 s", r.out.State.Alert)
	}
	r.press("AP", "DISC")
	if st := r.out.State; st.AP || st.YD {
		t.Fatalf("AP DISC left %+v", st)
	}

	r.press("AP")
	r.run(2 * time.Second)
	r.in.Servo.Fault, r.in.Servo.Engaged = labels.ServoStale, 0
	r.step()
	st = r.out.State
	if st.AP || st.Alert != "AP" || st.AlertLevel != labels.AlertWarning {
		t.Fatalf("after a servo fault: %+v", st)
	}
	r.run(10 * time.Second)
	if r.out.State.Alert != "AP" {
		t.Fatal("abnormal alert cleared by itself")
	}
	// the first AP press acknowledges, the second engages
	r.in.Servo = level(r.in.Now).Servo
	r.press("AP")
	if r.a.Engaged() || r.out.State.Alert != "" {
		t.Fatalf("first press: %+v", r.out.State)
	}
	r.press("AP")
	if !r.a.Engaged() {
		t.Fatal("second press didn't engage")
	}
}

// PG 2.3: LVL engages the AP and clears every mode; a mode key afterwards
// leaves LVL on that axis.
func TestLVL(t *testing.T) {
	r := newRig(t)
	r.in.Bank, r.in.VS = 25, -900
	r.press("LVL")
	r.modes(LVL, LVL)
	if !r.a.Engaged() {
		t.Fatal("LVL didn't engage the AP")
	}
	r.run(10 * time.Second)
	if r.out.State.FDBank != 0 || r.out.State.FDPitch <= 2 {
		t.Fatalf("FD %v %v, want wings level and pitch up from the descent", r.out.State.FDBank, r.out.State.FDPitch)
	}
	r.press("HDG")
	r.modes(HDG, PIT)
}

// CWS releases pitch and roll and resyncs the references on release.
func TestCWS(t *testing.T) {
	r := newRig(t)
	r.press("AP")
	r.press("CWS")
	if r.out.Servo.Engage&(labels.AxisRoll|labels.AxisPitch) != 0 {
		t.Fatalf("CWS: engage %b", r.out.Servo.Engage)
	}
	r.in.Servo.Engaged = labels.AxisYaw
	r.in.Pitch, r.in.Bank = 7, 15
	r.run(3 * time.Second)
	if !r.a.Engaged() {
		t.Fatal("disconnected during CWS")
	}
	r.press("CWS")
	r.in.Servo.Engaged = labels.AxisRoll | labels.AxisPitch | labels.AxisYaw | labels.AxisTrim
	if r.a.pitRef != 7 || r.a.rolRef != 15 {
		t.Fatalf("refs %v %v after CWS, want 7 15", r.a.pitRef, r.a.rolRef)
	}
}

// The level-off asks for a vertical speed that falls at a steady rate as
// the altitude nears, and in proportion in the last feet, so it never
// creeps: flying the profile exactly, 700 fpm reaches 5 ft to go in about
// 14 s.
func TestLevelOffProfile(t *testing.T) {
	for _, c := range []struct{ togo, want float64 }{
		{-200, -700}, {50, 600}, {20, 300}, {-5, -75}, {0, 0},
	} {
		if got := levelVS(c.togo, 700); math.Abs(got-c.want) > 1 {
			t.Errorf("levelVS(%v) = %.0f, want %.0f", c.togo, got, c.want)
		}
	}
	h, sec := captureDistance(700), 0.0
	for ; h > 5 && sec < 60; sec += 0.1 {
		h -= levelVS(h, 700) / 60 * 0.1
	}
	if sec > 16 {
		t.Errorf("%.0f s from the capture to 5 ft to go", sec)
	}
}

func TestIsLOC(t *testing.T) {
	for f, want := range map[string]bool{"110.30": true, "109.90": true, "110.20": false, "113.00": false, "108.10": true, "": false} {
		if isLOC(f) != want {
			t.Errorf("isLOC(%q) = %v", f, !want)
		}
	}
}

// GPS roll steering (FAA-H-8083-6 ch. 4, GPS steering): the autopilot
// follows the path the navigator steers. While the steering course turns
// at standard rate, as in a fly-by turn or a hold, the flight director
// commands the bank of that turn with the track on the course, and takes
// its deviation from the steered path, not from the CDI.
func TestNAVFollowsRollSteering(t *testing.T) {
	r := newRig(t)
	r.in.Nav = NavInput{Source: "GPS", ID: "GPS 5", Valid: true, Course: 90, TrackOK: true, Track: 90, GSKt: 120,
		SteerOK: true, Steer: 90}
	r.press("AP", "NAV")
	r.modes("GPS", PIT)
	r.run(5 * time.Second)
	if b := r.out.State.FDBank; math.Abs(float64(b)) > 0.5 {
		t.Fatalf("FD bank %.1f on a straight leg, want level", b)
	}
	// the path turns right at 3°/s and the aircraft is on it
	for i := 0; i < int(10*time.Second/stepRate); i++ {
		r.in.Nav.Steer += 3 * stepRate.Seconds()
		r.in.Nav.Track = r.in.Nav.Steer
		r.step()
	}
	// 120 kt at 3°/s: 18.3° of bank
	if b := float64(r.out.State.FDBank); b < 16 || b > 20 {
		t.Fatalf("FD bank %.1f in a standard rate turn of the path, want about 18", b)
	}
	// the path straightens: wings level again
	r.run(8 * time.Second)
	if b := r.out.State.FDBank; math.Abs(float64(b)) > 1 {
		t.Fatalf("FD bank %.1f after the turn, want level", b)
	}
	// a new leg is a jump of the course, not a turn rate
	r.in.Nav.Steer += 40
	r.in.Nav.Track = r.in.Nav.Steer
	r.run(2 * time.Second)
	if b := r.out.State.FDBank; math.Abs(float64(b)) > 1 {
		t.Fatalf("FD bank %.1f after the course jumped with the track on it, want level", b)
	}
	// in a hold the CDI is on the inbound course, a mile away, while the
	// aircraft is on the racetrack: the steered path's deviation counts
	r.in.Nav.Dev, r.in.Nav.SteerDev = 1, 0
	r.run(5 * time.Second)
	if b := r.out.State.FDBank; math.Abs(float64(b)) > 1 {
		t.Fatalf("FD bank %.1f on the steered path with the CDI at full scale, want level", b)
	}
}
