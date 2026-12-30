package system50

import (
	"testing"
	"time"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/avsys"
)

// Every state of the programmer arrives the same on another System 50.
func TestSettingsRoundTrip(t *testing.T) {
	now := time.Unix(1000, 0)
	in := Inputs{Now: now, AttOK: true, AirOK: true, Alt: 3512.4, Servo: ServoInput{OK: true, Supported: true}, Standby: true}
	for _, keys := range [][]string{{}, {"GNSS", "TURN+"}, {"AP"}, {"AP", "HDG"}, {"AP", "HDG", "ALT", "GNSS"}, {"AP", "NAV"}, {"AP", "APR", "ALT"}, {"AP", "REV", "TURN-"}} {
		a, b := New(DefaultConfig()), New(DefaultConfig())
		a.Step(in)
		b.Step(in)
		for _, k := range keys {
			a.Press(k)
		}
		want, _ := a.APSettings(avsys.APSettings{})
		if !b.LoadAPSettings(want, 0) {
			t.Fatalf("%v: not taken", keys)
		}
		if got, _ := b.APSettings(avsys.APSettings{}); got != want || b.now().Mode != a.now().Mode || b.now().AP != a.now().AP {
			t.Errorf("%v: %+v (%s), want %+v (%s)", keys, got, b.now().Mode, want, a.now().Mode)
		}
	}
}

// A key pressed since the settings were read wins over another unit's.
func TestSettingsKeepAPress(t *testing.T) {
	a := New(DefaultConfig())
	_, presses := a.APSettings(avsys.APSettings{})
	a.Press("GNSS")
	if a.LoadAPSettings(avsys.APSettings{Modes: labels.APModeMaster | labels.APModeHDG}, presses) || a.now().AP || !a.now().GNSS {
		t.Fatal("the press was lost")
	}
}

// A standby that loses its attitude or its servos (a stalled network) does
// not let go: it would switch off the unit that flies. Once it flies, it
// does.
func TestStandbyDoesNotDisengage(t *testing.T) {
	now := time.Unix(1000, 0)
	a := New(DefaultConfig())
	in := Inputs{Now: now, AttOK: true, AirOK: true, Servo: ServoInput{OK: true, Supported: true}, Standby: true}
	a.Step(in)
	a.LoadAPSettings(avsys.APSettings{Modes: labels.APModeMaster | labels.APModeHDG}, 0)
	in.AttOK, in.Servo = false, ServoInput{}
	for i := 0; i < 100; i++ {
		in.Now = in.Now.Add(stepRate)
		if _, s := a.Step(in); !s.AP {
			t.Fatal("the standby disengaged")
		}
	}
	in.Standby = false
	in.Now = in.Now.Add(stepRate)
	if _, s := a.Step(in); s.AP {
		t.Fatal("it flies with no attitude")
	}
}
