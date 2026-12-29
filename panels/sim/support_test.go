package sim

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/msfs"
	"github.com/irai/fshub/panels/sim/demo"
	"github.com/irai/fshub/panels/sim/simtest"
	"github.com/irai/fshub/xplane"
)

// supportFile lists what each simulator link can do with each variable. It
// is written from the links' own action tables: run TestSupportTable with
// UPDATE_SUPPORT=1 after changing one.
const supportFile = "../../docs/simulator-controls.md"

const supportHead = `# Simulator controls

What a panel can change in each simulator with SIM_SET (set), SIM_INC
(step) and SIM_SET_STRING (text). Anything else is answered UNSUPPORTED,
and nothing is sent to the simulator.

This file is written from the code. Don't edit it. Change msfs/actions.go,
xplane/actions.go or panels/sim/demo, set UPDATE_SUPPORT=1 and run
"go test ./panels/sim -run TestSupportTable".

A control listed here is sent to the simulator. The aircraft may still
ignore it, and the table does not say it was tried in the simulator.

| Variable | MSFS | X-Plane | Demo aircraft |
|---|---|---|---|
`

const supportFoot = `
The AP_*_ARM variables are states to read, not controls.

MASTER_BATTERY and ALTERNATOR: the index is the battery or alternator; 0
is the first.

MAGNETO_BOTH, MAGNETO_LEFT and MAGNETO_RIGHT are the positions of a
magneto switch. 1 turns the switch to that position and 0 turns it to off.
The index is the engine, 1 to 4; 0 is every engine.
`

// demoSupports asks the demo aircraft itself: it has no table of actions.
func demoSupports(v fs.Variable) fs.Support {
	d := demo.New(demo.Options{})
	defer d.Close()
	can := func(err error) bool { return !errors.Is(err, fs.ErrUnsupported) }
	return fs.Support{Set: can(d.FSSet(v, 1, 1)), Inc: can(d.FSInc(v, 1, 1)), SetString: can(d.FSSetString(v, 1, "1"))}
}

func supportTable() string {
	cell := func(s fs.Support) string {
		var can []string
		if s.Set {
			can = append(can, "set")
		}
		if s.Inc {
			can = append(can, "step")
		}
		if s.SetString {
			can = append(can, "text")
		}
		if len(can) == 0 {
			return "no"
		}
		return strings.Join(can, ", ")
	}
	var b strings.Builder
	b.WriteString(supportHead)
	for _, v := range fs.Variables() {
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s |\n", v.Name, cell(msfs.Supports(v)), cell(xplane.Supports(v)), cell(demoSupports(v)))
	}
	b.WriteString(supportFoot)
	return b.String()
}

func TestSupportTable(t *testing.T) {
	want := supportTable()
	if os.Getenv("UPDATE_SUPPORT") != "" {
		if err := os.WriteFile(supportFile, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(supportFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ReplaceAll(string(got), "\r\n", "\n") != want {
		t.Errorf("%s does not match the action tables: run this test with UPDATE_SUPPORT=1", supportFile)
	}
	// the states are the only variables a simulator cannot change
	for _, v := range fs.Variables() {
		state := strings.HasSuffix(v.Name, "_ARM")
		if (msfs.Supports(v) == fs.Support{}) != state || (xplane.Supports(v) == fs.Support{}) != state {
			t.Errorf("%s: MSFS %+v, X-Plane %+v", v.Name, msfs.Supports(v), xplane.Supports(v))
		}
	}
}

// refusingSim has no action for any variable.
type refusingSim struct{ *simtest.FakeSim }

func (refusingSim) FSSet(v fs.Variable, _ uint32, _ float32) error { return fs.Unsupported("set", v) }
func (refusingSim) FSInc(v fs.Variable, _ uint32, _ float32) error { return fs.Unsupported("step", v) }
func (refusingSim) FSSetString(v fs.Variable, _ uint32, _ string) error {
	return fs.Unsupported("set text", v)
}

// A panel that sends a control the simulator link lacks is told, every
// time: the second write of a burst must not be merged into an OK.
func TestUnsupportedAnswer(t *testing.T) {
	p := New(refusingSim{simtest.New()})
	defer p.Close()
	num, _ := labels.SimVarByName("THROTTLE")
	set := bus.Cmd{Rec: labels.SimSetCmd{Var: num, Index: 1, Value: 1}.Append(nil)}
	text := bus.Cmd{Rec: labels.SimSetStringCmd{Var: num, Value: "x"}.Append(nil)}
	for i := 0; i < 2; i++ {
		for name, r := range map[string]bus.Result{"set": p.simSet(set), "inc": p.simInc(set), "text": p.simSetString(text)} {
			if r.Status != labels.StatusUnsupported || !strings.Contains(string(r.Rec), "THROTTLE") {
				t.Errorf("%s, try %d: status %d %q, want unsupported", name, i+1, r.Status, r.Rec)
			}
		}
	}
}

// The same over the bus, as a switch panel sees it.
func TestUnsupportedOverBus(t *testing.T) {
	p := New(refusingSim{simtest.New()})
	defer p.Close()
	in, _ := bus.New(bus.Config{InstanceID: 1, Transport: bus.NewMemNet().Endpoint("0"), Timing: bus.FastTiming(),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go in.Run(ctx)
	in.AddPanel("sim", p)
	pr := &probe{d: bus.NewDescriptor("test.switch", bus.KindSoftware), ready: make(chan bus.Port, 1)}
	in.AddPanel("switch", pr)
	port := <-pr.ready
	num, _ := labels.SimVarByName("AP_NAV_ARM")
	var err error
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		_, err = port.Command(ctx, bus.ToRole("sim"), labels.CmdSimSet, labels.SimSetCmd{Var: num, Value: 1}.Append(nil))
		if !errors.Is(err, bus.ErrNoTarget) && !errors.Is(err, bus.ErrNotReady) {
			break
		}
	}
	if !errors.Is(err, bus.ErrUnsupported) {
		t.Errorf("answer %v, want ErrUnsupported", err)
	}
}
