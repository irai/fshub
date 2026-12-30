package usbcontrol

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/irai/fshub/bus/labels"
)

// Every device must be usable: ids that are not repeated, buttons that
// exist, and usual actions a control of that kind can have.
func TestDevices(t *testing.T) {
	for _, d := range Devices {
		seen := map[string]bool{}
		for _, c := range d.Controls {
			if seen[c.ID] {
				t.Errorf("%s: two controls are %q", d.ID, c.ID)
			}
			seen[c.ID] = true
			for _, n := range []int{c.On, c.Off, c.Press, c.Up, c.Down, c.While} {
				if n < 0 || n > d.Count {
					t.Errorf("%s %s: no button %d", d.ID, c.ID, n)
				}
			}
			if _, ok := ActionByID(c.Kind, c.Usual); !ok && c.Usual != "" {
				t.Errorf("%s %s: no action %q for it", d.ID, c.ID, c.Usual)
			}
		}
	}
}

func TestActions(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range Actions {
		if seen[a.ID] {
			t.Errorf("two actions are %q", a.ID)
		}
		seen[a.ID] = true
		if _, ok := labels.SimVarByName(a.Var); !ok && a.Var != "" {
			t.Errorf("%s: no variable %q", a.ID, a.Var)
		}
	}
	for _, n := range []string{"AVIONICS_MASTER", "FLAPS_HANDLE"} {
		if _, ok := labels.SysByName(n); !ok {
			t.Errorf("no system %q", n)
		}
	}
}

// report builds a Bravo report with these buttons down.
func bravoReport(down ...int) []byte {
	b := make([]byte, 19)
	for _, n := range down {
		b[13+(n-1)/8] |= 1 << ((n - 1) % 8)
	}
	return b
}

// The controls as they are when the device is plugged in are not worked,
// levers do nothing, and a knob is the control its selector says.
func TestReport(t *testing.T) {
	var used []string
	p := New(&bravo, nil, Mapping{}, false, func(c Control) { used = append(used, c.ID) })
	hdg, _ := bravo.Control("knob-hdg")
	alt, _ := bravo.Control("knob-alt")
	sw, _ := bravo.Control("sw1")
	now := time.Now()
	want := func(what string, ids ...string) {
		t.Helper()
		if len(used) != len(ids) {
			t.Fatalf("%s: used %v, want %v", what, used, ids)
		}
		for i := range ids {
			if used[i] != ids[i] {
				t.Fatalf("%s: used %v, want %v", what, used, ids)
			}
		}
		used = nil
	}
	p.report(bravoReport(hdg.While, sw.On), now)
	want("the first report")
	lever := bravoReport(hdg.While, sw.On)
	lever[1], lever[2] = 0x12, 0x03
	p.report(lever, now)
	want("a lever moved")
	p.report(bravoReport(hdg.While, sw.On, hdg.Up), now)
	p.report(bravoReport(hdg.While, sw.On), now)
	want("the knob at HDG", "knob-hdg")
	p.report(bravoReport(alt.While, sw.On), now)
	want("the selector turned")
	p.report(bravoReport(alt.While, sw.On, alt.Down), now)
	want("the knob at ALT", "knob-alt")
	p.report(bravoReport(alt.While), now) // between the two positions
	want("the switch leaving on")
	p.report(bravoReport(alt.While, sw.Off), now)
	want("the switch off", "sw1")
	p.report([]byte{0, 1}, now) // short: skipped
	want("a short report")
}

func TestSameSystems(t *testing.T) {
	d := &bravo
	if !d.SameSystems(Mapping{}, Mapping{"sw1": "landing", "flaps": "flaps"}) {
		t.Error("lights and flaps belong to no system")
	}
	if d.SameSystems(Mapping{}, Mapping{"hdg": "hdg"}) {
		t.Error("the HDG button makes it a unit of the autopilot's controls")
	}
	if !d.SameSystems(Mapping{"hdg": "hdg"}, Mapping{"knob-hdg": "hdgbug"}) {
		t.Error("both are the autopilot's controls")
	}
}

func TestBravoLights(t *testing.T) {
	if got := bravoLights(State{Modes: 0xFFFF}, false); string(got) != "\x00\x00\x00\x00\x00" {
		t.Errorf("with no simulator % x, want all off", got)
	}
	got := bravoLights(State{Modes: labels.APModeMaster | labels.APModeHDG,
		Gear: labels.LandingGearRec{Left: 1, Nose: 2, Right: 0}, Sys: map[string]float32{"PARKING_BRAKE": 1}}, true)
	// HDG and AP; left leg green, nose red, right dark; parking brake
	if want := "\x00\x81\x09\x00\x02"; string(got) != want {
		t.Errorf("lights % x, want % x", got, want)
	}
}

// closeConn counts how often it is closed.
type closeConn struct{ n int }

func (c *closeConn) Read([]byte) (int, error) { return 0, os.ErrClosed }
func (c *closeConn) SetFeature([]byte) error  { return nil }
func (c *closeConn) Close() error             { c.n++; return nil }

// A panel removed before the bus ran it still closes its device, and does
// not run afterwards.
func TestCloseBeforeRun(t *testing.T) {
	c := &closeConn{}
	p := New(&bravo, c, Mapping{}, true, nil)
	p.Close()
	if err := p.Run(context.Background(), nil); err != nil || c.n != 1 {
		t.Fatalf("closed %d times, error %v; want once", c.n, err)
	}
}
