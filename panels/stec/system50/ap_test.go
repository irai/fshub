package system50

import (
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/bus/labels"
)

var t0 = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

// level is an aircraft in level flight at 120 kt, heading 090, with
// servos holding roll (and pitch when pitch is true).
func level(at time.Duration, pitch bool) Inputs {
	eng := uint8(labels.AxisRoll)
	if pitch {
		eng |= labels.AxisPitch
	}
	return Inputs{Now: t0.Add(at), AttOK: true, Heading: 90, AirOK: true, IAS: 120, TAS: 125, Alt: 4000,
		BugOK: true, HeadingBug: 90, Servo: ServoInput{OK: true, Supported: true, Engaged: eng}}
}

// settle steps the autopilot for 16 s, long enough for the bank command
// to reach its target, and returns the last command.
func settle(a *AP, in *Inputs) (labels.ServoCmdRec, Status) {
	var c labels.ServoCmdRec
	var s Status
	for i := 0; i < 400; i++ {
		in.Now = in.Now.Add(40 * time.Millisecond)
		c, s = a.Step(*in)
	}
	return c, s
}

// maxBank is the bank for 90% of standard rate at 125 kt TAS (POH 4.1).
var maxBank = math.Atan(0.9*3*125.0/1091) * 180 / math.Pi

func TestEngageNeedsRDY(t *testing.T) {
	a := New(DefaultConfig())
	in := level(0, false)
	in.Servo = ServoInput{}
	a.Step(in)
	a.Press("ON/OFF")
	if c, s := a.Step(in); s.AP || s.RDY || c.Engage != 0 {
		t.Fatalf("engaged without RDY: %+v", s)
	}
	in = level(time.Second, false)
	a.Step(in)
	a.Press("ON/OFF")
	c, s := a.Step(in)
	if !s.AP || !s.RDY || s.Mode != STB || c.Engage != 0 {
		t.Fatalf("not in STB with the servos released: engage %b, %+v", c.Engage, s)
	}
	if st := s.State(); st.AP || st.LatActive != "" || st.VertActive != "" || st.FD {
		t.Fatalf("state %+v", st)
	}
	a.Press("PUSH")
	a.Press("ALT")
	a.Press("ON/OFF")
	if c, s := a.Step(in); s.AP || s.ALT || c.Engage != 0 || s.Lit(STB) || s.Lit(ALT) || !s.RDY {
		t.Fatalf("ON/OFF again: %+v, want everything out but RDY", s)
	}
}

// STB is a standby: it drives no axis, whatever the knob, and stays on with
// the servos released. A mode takes hold from the bank the aircraft has,
// and going back to STB lets go of both axes.
func TestStandbyDrivesNothing(t *testing.T) {
	a := New(DefaultConfig())
	in := level(0, false)
	in.Bank, in.Servo.Engaged = 20, 0
	a.Step(in)
	a.Press("ON/OFF")
	a.Knob("TURN", TurnClicks)
	a.Press("ALT")
	if c, s := settle(a, &in); !s.AP || s.Mode != STB || s.ALT || c.Engage != 0 {
		t.Fatalf("STB for 16 s with the knob turned: engage %b, %+v", c.Engage, s)
	}
	a.Press("PUSH")
	in.Now = in.Now.Add(40 * time.Millisecond)
	if c, s := a.Step(in); !s.AP || c.Engage != labels.AxisRoll || math.Abs(float64(c.BankDeg)-20) > 0.5 {
		t.Fatalf("HDG from STB: engage %b bank %.1f, want the roll axis from 20°, %+v", c.Engage, c.BankDeg, s)
	}
	in.Servo.Engaged = labels.AxisRoll | labels.AxisPitch
	a.Press("ALT")
	if c, _ := settle(a, &in); c.Engage != labels.AxisRoll|labels.AxisPitch {
		t.Fatalf("HDG and ALT: engage %b", c.Engage)
	}
	a.Press("PUSH")
	in.Servo.Engaged = 0
	if c, s := settle(a, &in); !s.AP || s.Mode != STB || s.ALT || c.Engage != 0 {
		t.Fatalf("back in STB: engage %b, %+v", c.Engage, s)
	}
}

// PUSH HDG/STB alternates STB and HDG, and from NAV, APR or REV goes to
// HDG (POH 1.4.1). The knob stays where it was turned.
func TestPushHdgStb(t *testing.T) {
	a := New(DefaultConfig())
	a.Step(level(0, false))
	a.Press("PUSH")
	if s := a.status(); s.AP || s.Mode != STB {
		t.Fatalf("PUSH with the AP off changed the mode: %+v", s)
	}
	a.Press("ON/OFF")
	a.Knob("TURN", 4)
	for i, want := range []string{HDG, STB, HDG} {
		a.Press("PUSH")
		if s := a.status(); s.Mode != want || s.Turn != 4 {
			t.Fatalf("push %d: %s turn %d, want %s with the knob left at 4", i+1, s.Mode, s.Turn, want)
		}
	}
	for _, m := range []string{NAV, APR, REV} {
		a.Press(m)
		if s := a.status(); s.Mode != m {
			t.Fatalf("%s key: %s", m, s.Mode)
		}
		a.Press(m) // pressed again, the mode stays
		if s := a.status(); s.Mode != m {
			t.Fatalf("%s key again: %s, want %s", m, s.Mode, m)
		}
		a.Press("PUSH")
		if s := a.status(); s.Mode != HDG {
			t.Fatalf("PUSH in %s: %s, want HDG", m, s.Mode)
		}
	}
}

// Each roll mode lights alone (POH 2.1.2), with ALT beside it.
func TestAnnunciations(t *testing.T) {
	for _, tc := range []struct {
		s    Status
		want []string
	}{
		{Status{}, nil},
		{Status{AP: true, Mode: STB}, []string{STB}},
		{Status{AP: true, Mode: HDG, ALT: true}, []string{HDG, ALT}},
		{Status{AP: true, Mode: NAV}, []string{NAV}},
		{Status{AP: true, Mode: APR}, []string{APR}},
		{Status{AP: true, Mode: REV, ALT: true}, []string{REV, ALT}},
	} {
		lit := map[string]bool{}
		for _, m := range tc.want {
			lit[m] = true
		}
		for _, m := range []string{STB, HDG, NAV, APR, ALT, REV} {
			if tc.s.Lit(m) != lit[m] {
				t.Errorf("%+v: %s lit %v, want %v", tc.s, m, tc.s.Lit(m), lit[m])
			}
		}
	}
}

func TestLateralModes(t *testing.T) {
	cases := []struct {
		name string
		keys []string
		knob int
		in   func(*Inputs)
		bank float64 // want, within 0.5°
		lat  string
	}{
		{"HDG: 60° right is the largest turn", []string{"PUSH"}, 0, func(in *Inputs) { in.HeadingBug = 150 }, maxBank, "HDG"},
		{"HDG: 4° left", []string{"PUSH"}, 0, func(in *Inputs) { in.HeadingBug = 86 }, -6, "HDG"},
		{"HDG: the short way across north", []string{"PUSH"}, 0, func(in *Inputs) { in.Heading, in.HeadingBug = 350, 20 }, maxBank, "HDG"},
		{"HDG: the knob does nothing", []string{"PUSH"}, 10, func(*Inputs) {}, 0, "HDG"},
		{"NAV: on course", []string{"NAV"}, 0, func(in *Inputs) { in.CDI = CDIInput{Valid: true, Course: 90} }, 0, "NAV"},
		{"NAV: full scale right intercepts at 30°", []string{"NAV"}, 0, func(in *Inputs) {
			in.CDI = CDIInput{Valid: true, Course: 90, Dev: 1}
			in.Heading = 120
		}, 0, "NAV"},
		{"APR: full scale right intercepts at 45°", []string{"APR"}, 0, func(in *Inputs) {
			in.CDI = CDIInput{Valid: true, Course: 90, Dev: 1}
			in.Heading = 135
		}, 0, "VAPP"},
		{"REV: back course, sensing reversed", []string{"REV"}, 0, func(in *Inputs) {
			// front course 090 set; flying 270 with the needle right is a
			// turn left, toward the localizer seen from behind
			in.CDI = CDIInput{Valid: true, Course: 90, Dev: 0.1}
			in.Heading = 270
		}, -9, "VAPP"},
		{"NAV with no CDI: wings level", []string{"NAV"}, 0, func(*Inputs) {}, 0, "NAV"},
		{"GPSS: steering 10° right", []string{"PUSH", "GNSS"}, 0, func(in *Inputs) {
			in.Steer = SteerInput{OK: true, Course: 100}
		}, 15, "GPS"},
		{"GPSS: the path's turn ahead is rolled into at once", []string{"PUSH", "GNSS"}, 0, func(in *Inputs) {
			in.Steer = SteerInput{OK: true, Course: 90, TurnRateOK: true, TurnRate: 3}
			in.GSKt = 125
		}, maxBank, "GPS"},
		{"GPSS: no steering, wings level", []string{"PUSH", "GNSS"}, 0, func(in *Inputs) { in.HeadingBug = 150 }, 0, "GPS"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := New(DefaultConfig())
			in := level(0, false)
			tc.in(&in)
			a.Step(in)
			a.Press("ON/OFF")
			for _, k := range tc.keys {
				a.Press(k)
			}
			a.Knob("TURN", tc.knob)
			c, s := settle(a, &in)
			if math.Abs(float64(c.BankDeg)-tc.bank) > 0.5 {
				t.Errorf("bank %.1f, want %.1f", c.BankDeg, tc.bank)
			}
			if st := s.State(); st.LatActive != tc.lat {
				t.Errorf("lateral %q, want %q", st.LatActive, tc.lat)
			}
		})
	}
}

// NAV ignores a short needle swing, as at VOR station passage; APR follows
// it (POH 3.1.3, 3.1.4).
func TestNavIgnoresShortSwings(t *testing.T) {
	bankAfterSwing := func(mode string) float64 {
		cfg := DefaultConfig()
		cfg.MaxRollRate = 1000 // compare the commands, not the roll rate limit
		a := New(cfg)
		in := level(0, false)
		in.CDI = CDIInput{Valid: true, Course: 90}
		a.Step(in)
		a.Press("ON/OFF")
		a.Press(mode)
		settle(a, &in)
		in.CDI.Dev = 1 // a full-scale swing for one second
		var c labels.ServoCmdRec
		for i := 0; i < 25; i++ {
			in.Now = in.Now.Add(40 * time.Millisecond)
			c, _ = a.Step(in)
		}
		return float64(c.BankDeg)
	}
	nav, apr := bankAfterSwing(NAV), bankAfterSwing(APR)
	// APR takes a 45° intercept at once (the largest bank); NAV has seen a
	// fifth of the swing
	if nav > 10 || apr < maxBank-0.5 || apr < 1.8*nav {
		t.Fatalf("bank after a 1 s swing: NAV %.1f, APR %.1f; want NAV small and APR far more", nav, apr)
	}
}

func TestAltitudeHold(t *testing.T) {
	a := New(DefaultConfig())
	in := level(0, true)
	a.Step(in)
	a.Press("ALT")
	if _, s := a.Step(in); s.ALT {
		t.Fatal("ALT engaged with no roll mode")
	}
	a.Press("ON/OFF")
	a.Press("PUSH")
	a.Press("ALT")
	c, s := a.Step(in)
	if !s.ALT || s.AltRef != 4000 || c.Engage != labels.AxisRoll|labels.AxisPitch {
		t.Fatalf("ALT: %+v, engage %b", s, c.Engage)
	}
	if st := s.State(); st.VertActive != "ALT" || st.SelAltFt != 4000 {
		t.Fatalf("state %+v", st)
	}
	// 100 ft low: pitch up
	in.Alt = 3900
	if c, _ := settle(a, &in); c.PitchDeg <= 0 {
		t.Fatalf("pitch %.1f 100 ft low, want nose up", c.PitchDeg)
	}
	a.Press("ALT")
	if c, s := a.Step(in); s.ALT || c.Engage != labels.AxisRoll {
		t.Fatalf("ALT off: %+v, engage %b", s, c.Engage)
	}
	// AP DISC takes ALT with it
	a.Press("ALT")
	a.Press("DISC")
	if c, s := a.Step(in); s.AP || s.ALT || c.Engage != 0 {
		t.Fatalf("after DISC: %+v", s)
	}
}

// A load over the threshold lights its TRIM light after 3 s, which
// flashes after 4 s more, and goes out once trimmed (POH 3.1.7).
func TestTrimPrompts(t *testing.T) {
	a := New(DefaultConfig())
	in := level(0, true)
	a.Step(in)
	a.Press("ON/OFF")
	a.Press("PUSH")
	a.Press("ALT")
	in.Servo.Load = -0.3 // the elevator holds the nose down: trim down
	at := func(d time.Duration) Status {
		x := in
		x.Now = in.Now.Add(d)
		_, s := a.Step(x)
		return s
	}
	for _, tc := range []struct {
		at            time.Duration
		up, dn, flash bool
	}{
		{0, false, false, false},
		{2900 * time.Millisecond, false, false, false},
		{3100 * time.Millisecond, false, true, false},
		{6900 * time.Millisecond, false, true, false},
		{7100 * time.Millisecond, false, true, true},
	} {
		if s := at(tc.at); s.TrimUp != tc.up || s.TrimDn != tc.dn || s.TrimFlash != tc.flash {
			t.Fatalf("at %v: up %v dn %v flash %v, want %v %v %v", tc.at, s.TrimUp, s.TrimDn, s.TrimFlash, tc.up, tc.dn, tc.flash)
		}
	}
	in.Servo.Load = 0.05 // trimmed
	if s := at(8 * time.Second); s.TrimUp || s.TrimDn || s.TrimFlash {
		t.Fatalf("after trimming: %+v", s)
	}
}

func TestServoFaultDisconnects(t *testing.T) {
	a := New(DefaultConfig())
	in := level(0, false)
	a.Step(in)
	a.Press("ON/OFF")
	a.Press("PUSH")
	settle(a, &in)
	in = level(time.Minute, false)
	in.Servo.Engaged, in.Servo.Fault = 0, labels.ServoLimits
	_, s := a.Step(in)
	if s.AP || s.Lit(HDG) {
		t.Fatalf("after a servo fault: %+v", s)
	}
	if st := s.State(); st.AP || st.Alert != "" {
		t.Fatalf("state %+v, want no annunciation", st)
	}
}

func TestTouch(t *testing.T) {
	for _, tc := range []struct {
		x, y int
		want string
	}{
		{knobC.X, knobC.Y, "PUSH"},
		{knobC.X - 42, knobC.Y, "TURN-"},
		{knobC.X + 42, knobC.Y, "TURN+"},
		{100, 208, "ON/OFF"},
		{200, 208, "ALT"},
		{300, 208, "NAV"},
		{150, 402, "APR"},
		{260, 402, "REV"},
		{keys[6].r.Min.X + 5, keys[6].r.Min.Y + 5, "GNSS"},
		{W / 2, 20, ""},
	} {
		if got := keyAt(tc.x, tc.y); got != tc.want {
			t.Errorf("keyAt(%d, %d) = %q, want %q", tc.x, tc.y, got, tc.want)
		}
	}
}
