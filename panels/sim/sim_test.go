package sim

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/sim/simtest"
)

type fakeHooks struct{ sim *simtest.FakeSim }

func (h fakeHooks) Connect(context.Context) (bus.SimPanel, error) { return New(h.sim), nil }

func TestSimVarsMatchFS(t *testing.T) {
	for _, v := range labels.SimVars {
		if fs.FindVariable(v.Name) == fs.InvalidVariable {
			t.Errorf("labels.SimVars %d %s is not an fs variable", v.Num, v.Name)
		}
	}
}

type probe struct {
	d     bus.Descriptor
	ready chan bus.Port
}

func (p *probe) Descriptor() bus.Descriptor { return p.d }
func (p *probe) Run(ctx context.Context, port bus.Port) error {
	p.ready <- port
	<-ctx.Done()
	return nil
}

func TestSimPanelOnTheBus(t *testing.T) { synctest.Test(t, testSimPanelOnTheBus) }

func testSimPanelOnTheBus(t *testing.T) {
	net := bus.NewMemNet()
	fake := simtest.New()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var ins []*bus.Instance
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = fakeHooks{fake}
		}
		in, _ := bus.New(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		ins = append(ins, in)
	}
	pr := &probe{d: bus.NewDescriptor("fshub.switches", bus.KindHardwareNative), ready: make(chan bus.Port, 1)}
	pr.d.Subscribes = []labels.Label{labels.GPSPosition}
	ins[1].AddPanel("sw", pr)
	port := <-pr.ready
	deadline := time.Now().Add(3 * time.Second)
	for {
		if s, ok := port.Latest(labels.GPSPosition, 0); ok && labels.DecodeGPSPosition(s.Rec).Lat == -33.9 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no position from the sim panel")
		}
		time.Sleep(10 * time.Millisecond)
	}
	var err error
	for time.Now().Before(deadline) {
		num, _ := labels.SimVarByName("MASTER_BATTERY")
		_, err = port.Command(context.Background(), bus.ToRole("sim"), labels.CmdSimSet, labels.SimSetCmd{Var: num, Value: 1}.Append(nil))
		if err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	num, _ := labels.SimVarByName("TRANSPONDER_STATE")
	if _, err := port.Command(context.Background(), bus.ToRole("sim"), labels.CmdSimSetString, labels.SimSetStringCmd{Var: num, Index: 1, Value: fs.TransponderStateAlt}.Append(nil)); err != nil {
		t.Fatal(err)
	}
	got := fake.SetsCopy()
	want := []string{"set MASTER_BATTERY 0 1", "sets TRANSPONDER_STATE 1 xpdr_alt"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("sim got %v, want %v", got, want)
	}
	// the sim closes: the gateway steps down and the sim panel leaves
	fake.Close()
	deadline = time.Now().Add(3 * time.Second)
	for len(ins[1].Directory().ByRole("sim")) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("sim panel still listed after the simulator closed")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
