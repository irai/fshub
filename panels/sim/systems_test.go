package sim

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/msfs/bridge"
)

// systemsRig runs a gateway with the Systems extension on sim and returns
// a port on another instance.
func systemsRig(t *testing.T, connect func() *Panel) bus.Port {
	t.Helper()
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = funcHooks(connect)
		}
		in, _ := bus.New(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		if i == 1 {
			pr := &probe{d: bus.NewDescriptor("fshub.switches", bus.KindHardwareNative), ready: make(chan bus.Port, 1)}
			pr.d.Subscribes = []labels.Label{labels.SysState}
			in.AddPanel("sw", pr)
			return <-pr.ready
		}
	}
	return nil
}

type funcHooks func() *Panel

func (f funcHooks) Connect(context.Context) (bus.SimPanel, error) { return f(), nil }

// sysCmd sends SYS_SET or SYS_INC until the gateway is there.
func sysCmd(t *testing.T, port bus.Port, id labels.Cmd, name string, v float32) error {
	t.Helper()
	num, _ := labels.SysByName(name)
	var err error
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_, err = port.Command(context.Background(), bus.ToRole("sim"), id, labels.SysSetCmd{Num: num, Value: v}.Append(nil))
		if err == nil || err == bus.ErrUnsupported {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
	return err
}

func (f *calcFake) execsCopy() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, e := range f.execs {
		out = append(out, strings.Join(e, " | "))
	}
	return out
}

// MSFS: systems go through calculator code, with the profile file that
// matches the aircraft laid over Generic.
func TestSystemsMSFS(t *testing.T) { synctest.Test(t, testSystemsMSFS) }

func testSystemsMSFS(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "dakota.json"), []byte(`{"match":["Dakota"],"systems":{"LIGHT_TAXI":{"msfs":{"read":"(L:TAXI_SW)","write":"{v} (>L:TAXI_SW)"}}}}`), 0o644)
	f := newCalcFake()
	f.Title = "PA-28 Dakota"
	port := systemsRig(t, func() *Panel {
		p := New(f)
		p.AddExtension(Systems{Dir: dir})
		return p
	})
	if err := sysCmd(t, port, labels.CmdSysSet, "LIGHT_LANDING", 1); err != nil {
		t.Fatal(err)
	}
	if err := sysCmd(t, port, labels.CmdSysSet, "LIGHT_TAXI", 1); err != nil {
		t.Fatal(err)
	}
	if err := sysCmd(t, port, labels.CmdSysInc, "FLAPS_HANDLE", 2); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(f.execsCopy(), "\n")
	for _, want := range []string{"1 (>K:LANDING_LIGHTS_SET)", "1 (>L:TAXI_SW)", "1 0 > if{ (>K:FLAPS_INCR) } els{ (>K:FLAPS_DECR) } | 1 0 > if{"} {
		if !strings.Contains(got, want) {
			t.Errorf("executed:\n%s\nwant %q", got, want)
		}
	}
	if err := sysCmd(t, port, labels.CmdSysSet, "BUS_VOLTS", 28); err != bus.ErrUnsupported {
		t.Errorf("BUS_VOLTS is read-only: %v", err)
	}
	// a watched value comes out as SYS_STATE
	deadline := time.Now().Add(3 * time.Second)
	for !f.fire("(L:TAXI_SW)", bridge.CalcValue{Number: 1}) {
		if time.Now().After(deadline) {
			t.Fatal("no watch on the Dakota's taxi light")
		}
		time.Sleep(20 * time.Millisecond)
	}
	taxi, _ := labels.SysByName("LIGHT_TAXI")
	for {
		if s, ok := port.Latest(labels.SysState, 0); ok && labels.DecodeSysState(s.Rec).Profile == "dakota" {
			for _, it := range s.Items() {
				if r := labels.DecodeSysItem(it); r.Num == taxi && r.Value == 1 {
					return
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("no SYS_STATE with the taxi light on")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// xpFake is a simulator with datarefs and commands (X-Plane).
type xpFake struct {
	*calcFake // only for the FakeSim methods; calcSim is hidden below
	mu        sync.Mutex
	writes    []string
	cmds      []string
	next      int32
}

func (x *xpFake) WatchDataref(name string, hz int, fn func(float32)) (int32, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.next++
	return x.next, nil
}
func (x *xpFake) UnwatchDataref(int32) error { return nil }
func (x *xpFake) WriteDataref(name string, v float32) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.writes = append(x.writes, fmt.Sprintf("%s=%v", name, v))
	return nil
}
func (x *xpFake) RunCommand(name string) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.cmds = append(x.cmds, name)
	return nil
}

// xpSim hides calcFake's calculator methods, so the fake looks like X-Plane.
type xpSim struct {
	*xpFake
	ExecCalc, EvalCalc, WatchCalc, UnwatchCalc struct{}
}

func TestSystemsXPlane(t *testing.T) {
	x := &xpFake{calcFake: newCalcFake()}
	port := systemsRig(t, func() *Panel {
		p := New(xpSim{xpFake: x})
		p.AddExtension(Systems{})
		return p
	})
	if err := sysCmd(t, port, labels.CmdSysSet, "BATTERY_MASTER", 1); err != nil {
		t.Fatal(err)
	}
	if err := sysCmd(t, port, labels.CmdSysInc, "FLAPS_HANDLE", -2); err != nil {
		t.Fatal(err)
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if fmt.Sprint(x.writes) != "[sim/cockpit2/electrical/battery_on[0]=1]" {
		t.Errorf("writes %v", x.writes)
	}
	if fmt.Sprint(x.cmds) != "[sim/flight_controls/flaps_up sim/flight_controls/flaps_up]" {
		t.Errorf("commands %v", x.cmds)
	}
}
