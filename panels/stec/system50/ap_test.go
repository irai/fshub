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
	a.Press("AP")
	if c, s := a.Step(in); s.AP || s.RDY || c.Engage != 0 {
		t.Fatalf("engaged without servos: %+v", s)
	}
	in = level(time.Second, false)
	a.Step(in)
	a.Press("AP")
	c, s := a.Step(in)
	if !s.AP || !s.RDY || c.Engage != labels.AxisRoll {
		t.Fatalf("not engaged on the roll axis alone: engage %b, %+v", c.Engage, s)
	}
	if st := s.State(); !st.AP || st.LatActive != "ROL" || st.VertActive != "" || st.FD {
		t.Fatalf("state %+v", st)
	}
}

func TestLateralModes(t *testing.T) {
	stdRate := math.Atan(3*125.0/1091) * 180 / math.Pi // about 19°
	cases := []struct {
		name  string
		keys  []string
		in    func(*Inputs)
		bank  float64 // want, within 0.5°
		lat   string
		noNav bool
	}{
		{"ST knob centred: wings level", []string{"ST"}, func(*Inputs) {}, 0, "ROL", false},
		{"ST knob half right", []string{"ST", "TURN+", "TURN+", "TURN+", "TURN+", "TURN+"}, func(*Inputs) {}, stdRate / 2, "ROL", false},
		{"ST knob full left", []string{"ST"}, func(*Inputs) {}, 0, "ROL", false},
		{"HD: 60° right is a standard rate turn", []string{"HD"}, func(in *Inputs) { in.HeadingBug = 150 }, stdRate, "HDG", false},
		{"HD: 4° left", []string{"HD"}, func(in *Inputs) { in.HeadingBug = 86 }, -6, "HDG", false},
		{"HD: the short way across north", []string{"HD"}, func(in *Inputs) { in.Heading, in.HeadingBug = 350, 20 }, stdRate, "HDG", false},
		{"TRK LO: on course", []string{"LO"}, func(in *Inputs) { in.CDI = CDIInput{Valid: true, Course: 90} }, 0, "NAV", false},
		{"TRK LO: full scale right intercepts at 30°", []string{"LO"}, func(in *Inputs) {
			in.CDI = CDIInput{Valid: true, Course: 90, Dev: 1}
			in.Heading = 120
		}, 0, "NAV", false},
		{"TRK HI: full scale right intercepts at 45°", []string{"HI"}, func(in *Inputs) {
			in.CDI = CDIInput{Valid: true, Course: 90, Dev: 1}
			in.Heading = 135
		}, 0, "NAV", false},
		{"TRK with no CDI: wings level, flashing", []string{"LO"}, func(*Inputs) {}, 0, "NAV", true},
		{"GNSS: steering 10° right", []string{"HD", "GNSS"}, func(in *Inputs) {
			in.Steer = SteerInput{OK: true, Course: 100}
		}, 15, "GPS", false},
		{"GNSS: the path's turn ahead is rolled into at once", []string{"HD", "GNSS"}, func(in *Inputs) {
			in.Steer = SteerInput{OK: true, Course: 90, TurnRateOK: true, TurnRate: 3}
			in.GSKt = 125
		}, stdRate, "GPS", false},
		{"GNSS: no steering, wings level, flashing", []string{"HD", "GNSS"}, func(in *Inputs) { in.HeadingBug = 150 }, 0, "GPS", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := New(DefaultConfig())
			in := level(0, false)
			tc.in(&in)
			a.Step(in)
			a.Press("AP")
			for _, k := range tc.keys {
				a.Press(k)
			}
			if tc.name == "ST knob full left" {
				a.Knob("TURN", -30)
				tc.bank = -stdRate
			}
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

func TestSelectorStops(t *testing.T) {
	a := New(DefaultConfig())
	a.Knob("MODE", 10)
	if s := a.status(); s.Mode != HI {
		t.Fatalf("selector %s, want HI at the clockwise stop", s.Mode)
	}
	a.Press("MODE-")
	if s := a.status(); s.Mode != LO {
		t.Fatalf("selector %s, want LO", s.Mode)
	}
	a.Knob("MODE", -10)
	if s := a.status(); s.Mode != ST {
		t.Fatalf("selector %s, want ST at the stop", s.Mode)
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
	a.Press("AP")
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
	a.Press("AP")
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
	a.Press("AP") // acknowledges
	if _, s := a.Step(level(time.Minute+time.Second, false)); s.Fault || s.AP {
		t.Fatalf("after acknowledging: %+v", s)
	}
}

func TestTouch(t *testing.T) {
	for _, tc := range []struct {
		x, y int
		want string
	}{
		{turnC.X, turnC.Y, "TURN0"},
		{turnC.X - 30, turnC.Y, "TURN-"},
		{modeC.X + 30, modeC.Y, "MODE+"},
		{keys[0].r.Min.X + 5, keys[0].r.Min.Y + 5, "AP"},
		{keys[3].r.Min.X + 5, keys[3].r.Min.Y + 5, "GNSS"},
		{W / 2, 5, ""},
	} {
		if got := keyAt(tc.x, tc.y); got != tc.want {
			t.Errorf("keyAt(%d, %d) = %q, want %q", tc.x, tc.y, got, tc.want)
		}
	}
}
