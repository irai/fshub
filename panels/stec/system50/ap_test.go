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

// settle steps the autopilot long enough for the bank command to reach
// its target, and returns the last command.
func settle(a *AP, in Inputs) (labels.ServoCmdRec, Status) {
	var c labels.ServoCmdRec
	var s Status
	for i := 0; i < 400; i++ {
		in.Now = in.Now.Add(40 * time.Millisecond)
		c, s = a.Step(in)
	}
	return c, s
}

func TestEngageNeedsServosAndAttitude(t *testing.T) {
	a := New(DefaultConfig())
	in := level(0, false)
	in.Servo = ServoInput{}
	a.Step(in)
	a.Press("ON/OFF")
	if c, s := a.Step(in); s.AP || s.RDY || c.Engage != 0 {
		t.Fatalf("engaged without servos: %+v", s)
	}
	in = level(time.Second, false)
	a.Step(in)
	a.Press("ON/OFF")
	c, s := a.Step(in)
	if !s.AP || !s.RDY || s.Mode != STB || c.Engage != labels.AxisRoll {
		t.Fatalf("not engaged in STB on the roll axis alone: engage %b, %+v", c.Engage, s)
	}
	if st := s.State(); !st.AP || st.LatActive != "ROL" || st.VertActive != "" || st.FD {
		t.Fatalf("state %+v", st)
	}
	a.Press("ON/OFF")
	if c, s := a.Step(in); s.AP || c.Engage != 0 {
		t.Fatalf("ON/OFF again did not disengage: %+v", s)
	}
}

func TestPushHdgStb(t *testing.T) {
	a := New(DefaultConfig())
	a.Step(level(0, false))
	a.Press("PUSH")
	if s := a.status(); s.AP || s.Mode != STB {
		t.Fatalf("PUSH with the AP off changed the mode: %+v", s)
	}
	a.Press("ON/OFF")
	a.Knob("TURN", 4)
	a.Press("PUSH")
	if s := a.status(); s.Mode != HDG {
		t.Fatalf("PUSH in STB: %s, want HDG", s.Mode)
	}
	a.Press("PUSH")
	if s := a.status(); s.Mode != STB || s.Turn != 0 {
		t.Fatalf("PUSH in HDG: %s turn %d, want STB wings level", s.Mode, s.Turn)
	}
	a.Press("NAV")
	a.Press("PUSH")
	if s := a.status(); s.Mode != STB {
		t.Fatalf("PUSH in NAV: %s, want STB", s.Mode)
	}
	a.Press("APR")
	a.Press("APR")
	if s := a.status(); s.Mode != HDG {
		t.Fatalf("APR twice: %s, want HDG", s.Mode)
	}
}

func TestAnnunciations(t *testing.T) {
	for _, tc := range []struct {
		s    Status
		want []string
	}{
		{Status{}, nil},
		{Status{AP: true, Mode: STB}, []string{STB}},
		{Status{AP: true, Mode: HDG, ALT: true}, []string{HDG, ALT}},
		{Status{AP: true, Mode: NAV}, []string{NAV}},
		{Status{AP: true, Mode: APR}, []string{NAV, APR}},
		{Status{AP: true, Mode: REV}, []string{NAV, APR, REV}},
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
	stdRate := math.Atan(3*125.0/1091) * 180 / math.Pi // about 19°
	cases := []struct {
		name  string
		keys  []string
		knob  int
		in    func(*Inputs)
		bank  float64 // want, within 0.5°
		lat   string
		noNav bool
	}{
		{"STB knob centred: wings level", nil, 0, func(*Inputs) {}, 0, "ROL", false},
		{"STB knob half right", nil, 5, func(*Inputs) {}, stdRate / 2, "ROL", false},
		{"STB knob full left", nil, -30, func(*Inputs) {}, -stdRate, "ROL", false},
		{"HDG: 60° right is a standard rate turn", []string{"PUSH"}, 0, func(in *Inputs) { in.HeadingBug = 150 }, stdRate, "HDG", false},
		{"HDG: 4° left", []string{"PUSH"}, 0, func(in *Inputs) { in.HeadingBug = 86 }, -6, "HDG", false},
		{"HDG: the short way across north", []string{"PUSH"}, 0, func(in *Inputs) { in.Heading, in.HeadingBug = 350, 20 }, stdRate, "HDG", false},
		{"NAV: on course", []string{"NAV"}, 0, func(in *Inputs) { in.CDI = CDIInput{Valid: true, Course: 90} }, 0, "NAV", false},
		{"NAV: full scale right intercepts at 30°", []string{"NAV"}, 0, func(in *Inputs) {
			in.CDI = CDIInput{Valid: true, Course: 90, Dev: 1}
			in.Heading = 120
		}, 0, "NAV", false},
		{"APR: full scale right intercepts at 45°", []string{"APR"}, 0, func(in *Inputs) {
			in.CDI = CDIInput{Valid: true, Course: 90, Dev: 1}
			in.Heading = 135
		}, 0, "VAPP", false},
		{"REV: back course, sensing reversed", []string{"REV"}, 0, func(in *Inputs) {
			// front course 090 set; flying 270 with the needle right is a
			// turn left, toward the localizer seen from behind
			in.CDI = CDIInput{Valid: true, Course: 90, Dev: 0.1}
			in.Heading = 270
		}, -9, "VAPP", false},
		{"NAV with no CDI: wings level, flashing", []string{"NAV"}, 0, func(*Inputs) {}, 0, "NAV", true},
		{"GNSS: steering 10° right", []string{"PUSH", "GNSS"}, 0, func(in *Inputs) {
			in.Steer = SteerInput{OK: true, Course: 100}
		}, 15, "GPS", false},
		{"GNSS: the path's turn ahead is rolled into at once", []string{"PUSH", "GNSS"}, 0, func(in *Inputs) {
			in.Steer = SteerInput{OK: true, Course: 90, TurnRateOK: true, TurnRate: 3}
			in.GSKt = 125
		}, stdRate, "GPS", false},
		{"GNSS: no steering, wings level, nothing flashes", []string{"PUSH", "GNSS"}, 0, func(in *Inputs) { in.HeadingBug = 150 }, 0, "GPS", false},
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
			c, s := settle(a, in)
			if math.Abs(float64(c.BankDeg)-tc.bank) > 0.5 {
				t.Errorf("bank %.1f, want %.1f", c.BankDeg, tc.bank)
			}
			if st := s.State(); st.LatActive != tc.lat {
				t.Errorf("lateral %q, want %q", st.LatActive, tc.lat)
			}
			if s.NoNav != tc.noNav {
				t.Errorf("no nav %v, want %v", s.NoNav, tc.noNav)
			}
		})
	}
}

func TestAltitudeHold(t *testing.T) {
	a := New(DefaultConfig())
	in := level(0, true)
	a.Step(in)
	a.Press("ALT")
	if _, s := a.Step(in); s.ALT {
		t.Fatal("ALT engaged with the AP off")
	}
	a.Press("ON/OFF")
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
	if c, _ := settle(a, in); c.PitchDeg <= 0 {
		t.Fatalf("pitch %.1f 100 ft low, want nose up", c.PitchDeg)
	}
	// the elevator carries a nose-up load: TRIM UP
	in.Alt, in.Servo.Load = 4000, 0.3
	if _, s := a.Step(in); !s.TrimUp || s.TrimDn || s.State().Message != "TRIM UP" {
		t.Fatalf("trim lights %+v", s)
	}
	a.Press("ALT")
	if c, s := a.Step(in); s.ALT || c.Engage != labels.AxisRoll {
		t.Fatalf("ALT off: %+v, engage %b", s, c.Engage)
	}
	// DISC takes ALT with it
	a.Press("ALT")
	a.Press("DISC")
	if c, s := a.Step(in); s.AP || s.ALT || c.Engage != 0 {
		t.Fatalf("after DISC: %+v", s)
	}
}

func TestServoFaultDisconnects(t *testing.T) {
	a := New(DefaultConfig())
	in := level(0, false)
	a.Step(in)
	a.Press("ON/OFF")
	settle(a, in)
	in = level(time.Minute, false)
	in.Servo.Engaged, in.Servo.Fault = 0, labels.ServoLimits
	_, s := a.Step(in)
	if s.AP || !s.Fault {
		t.Fatalf("after a servo fault: %+v", s)
	}
	if st := s.State(); st.Alert != "AP" || st.AlertLevel != labels.AlertWarning {
		t.Fatalf("state %+v", st)
	}
	a.Press("ON/OFF") // acknowledges
	if _, s := a.Step(level(time.Minute+time.Second, false)); s.Fault || s.AP {
		t.Fatalf("after acknowledging: %+v", s)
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
