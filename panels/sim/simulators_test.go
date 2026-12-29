package sim

import (
	"regexp"
	"testing"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/sim/demo"
)

// Every simulator in the list describes itself fully, and the reason it is
// not connected survives the trip to another host.
func TestSimulators(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range Simulators {
		if !regexp.MustCompile(`^[a-z0-9]+$`).MatchString(s.ID) || seen[s.ID] {
			t.Errorf("%q: an id is lower case, with no dots, and used once", s.ID)
		}
		seen[s.ID] = true
		if s.Title == "" || s.Link == "" || s.State == nil || s.Connect == nil {
			t.Errorf("%s: incomplete %+v", s.ID, s)
		}
		for st := range waitStates {
			got, gotSt, ok := ParseWait(waitCode(s, st))
			if !ok || got.ID != s.ID || gotSt != st {
				t.Errorf("%s, state %d: read back as %s, %d, %t", s.ID, st, got.ID, gotSt, ok)
			}
		}
	}
	for _, bad := range []string{"", "xplane", "xplane.", "xplane.later", "other.flight"} {
		if _, _, ok := ParseWait(bad); ok {
			t.Errorf("%q was read as a simulator", bad)
		}
	}
	// the values older versions send and read
	for code, want := range map[string]fs.SimState{cockpit.SimWaitFlight: fs.SimNoFlight, cockpit.SimWaitAnswer: fs.SimNoAnswer} {
		if s, st, ok := ParseWait(code); !ok || s.ID != "xplane" || st != want {
			t.Errorf("%s: %s %d %t", code, s.ID, st, ok)
		}
	}
}

// The demo aircraft answers every control: it does it, or says it can't.
func TestDemoAnswersEveryControl(t *testing.T) {
	p := New(demo.New(demo.Options{}))
	defer p.Close()
	did := 0
	for _, v := range fs.Variables() {
		num, ok := labels.SimVarByName(v.Name)
		if !ok {
			t.Errorf("%s has no number", v.Name)
			continue
		}
		can := demoSupports(v)
		cmd := bus.Cmd{Rec: labels.SimSetCmd{Var: num, Index: 1, Value: 1}.Append(nil)}
		text := bus.Cmd{Rec: labels.SimSetStringCmd{Var: num, Index: 1, Value: "1"}.Append(nil)}
		for _, c := range []struct {
			name string
			can  bool
			got  bus.Result
		}{{"set", can.Set, p.simSet(cmd)}, {"step", can.Inc, p.simInc(cmd)}, {"text", can.SetString, p.simSetString(text)}} {
			want := labels.StatusUnsupported
			if c.can {
				want = labels.StatusOK
				did++
			}
			if c.got.Status != want {
				t.Errorf("%s %s: status %d, want %d", c.name, v.Name, c.got.Status, want)
			}
		}
	}
	if did < 20 {
		t.Errorf("the demo does only %d controls", did)
	}
}
