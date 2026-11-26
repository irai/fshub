//go:build integration

package sim

// A whole gateway against a running MSFS: the election connects the sim
// panel, a second in-process instance sees its labels, and a SIM_SET goes
// through. Run with a flight loaded:
//
//	go test -tags integration -count=1 ./panels/sim/

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
)

func TestLiveGateway(t *testing.T) {
	if !RealSimRunning() {
		t.Skip("no simulator running")
	}
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var ins []*bus.Instance
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Logger: quiet}
		if i == 0 {
			cfg.Sim = Hooks{}
		}
		in, _ := bus.New(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		ins = append(ins, in)
	}
	pr := &probe{d: bus.NewDescriptor("fshub.switches", bus.KindHardwareNative), ready: make(chan bus.Port, 1)}
	pr.d.Subscribes = []labels.Label{labels.GPSPosition, labels.ComNav, labels.SimInfo}
	ins[1].AddPanel("sw", pr)
	port := <-pr.ready

	deadline := time.Now().Add(30 * time.Second)
	var cn labels.ComNavRec
	for {
		s, ok1 := port.Latest(labels.GPSPosition, 0)
		c, ok2 := port.Latest(labels.ComNav, 0)
		if ok1 && ok2 && labels.DecodeGPSPosition(s.Rec).Fix {
			cn = labels.DecodeComNav(c.Rec)
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no position or radios from the gateway")
		}
		time.Sleep(100 * time.Millisecond)
	}

	// set COM1 standby to its own value: a write that changes nothing
	f, err := strconv.ParseFloat(cn.Com1S, 64)
	if err != nil || f == 0 {
		t.Fatalf("COM1 standby %q", cn.Com1S)
	}
	num, _ := labels.SimVarByName("COM_RADIO_STANDBY_SET")
	if _, err := port.Command(context.Background(), bus.ToRole("sim"), labels.CmdSimSet,
		labels.SimSetCmd{Var: num, Index: 1, Value: float32(f * 1000)}.Append(nil)); err != nil {
		t.Fatal(err)
	}

	// the gateway reports its load on the simulator
	deadline = time.Now().Add(5 * time.Second)
	for {
		if s, ok := port.Latest(labels.SimInfo, 0); ok {
			if si := labels.DecodeSimInfo(s.Rec); si.SimRxHz > 0 {
				t.Logf("simulator %s: %.0f msgs/s in, %.0f out", si.Sim, si.SimRxHz, si.SimTxHz)
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("no link rates in SIM_INFO")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// TestLiveSystems flips the nav lights through the Generic aircraft
// profile and reads them back as SYS_STATE, then restores them. It needs
// the fshub bridge in MSFS (calculator code).
func TestLiveSystems(t *testing.T) {
	if !RealSimRunning() {
		t.Skip("no simulator running")
	}
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var port bus.Port
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Logger: quiet}
		if i == 0 {
			cfg.Sim = Hooks{}
		}
		in, _ := bus.New(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		if i == 1 {
			pr := &probe{d: bus.NewDescriptor("fshub.switches", bus.KindHardwareNative), ready: make(chan bus.Port, 1)}
			pr.d.Subscribes = []labels.Label{labels.SysState}
			in.AddPanel("sw", pr)
			port = <-pr.ready
		}
	}
	nav, _ := labels.SysByName("LIGHT_NAV")
	value := func() (float32, bool) {
		s, ok := port.Latest(labels.SysState, 0)
		if !ok {
			return 0, false
		}
		for _, it := range s.Items() {
			if r := labels.DecodeSysItem(it); r.Num == nav {
				return r.Value, true
			}
		}
		return 0, false
	}
	deadline := time.Now().Add(30 * time.Second)
	var old float32
	for {
		if v, ok := value(); ok {
			old = v
			break
		}
		if time.Now().After(deadline) {
			t.Skip("no SYS_STATE: is the fshub bridge installed?")
		}
		time.Sleep(200 * time.Millisecond)
	}
	set := func(v float32) {
		if _, err := port.Command(context.Background(), bus.ToRole("sim"), labels.CmdSysSet, labels.SysSetCmd{Num: nav, Value: v}.Append(nil)); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			if got, ok := value(); ok && got == v {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("nav lights did not read back %v", v)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	set(1 - old)
	set(old)
}
