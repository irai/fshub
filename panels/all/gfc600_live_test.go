//go:build integration

package all

// The GFC 600 flies the aircraft loaded in a running MSFS, through its own
// in-process cockpit: a private bus with a gateway (sim panel and servos)
// and the GFC. It moves the aircraft, so it runs only with
// FSHUB_LIVE_FLY=1, with the aircraft in level cruise at a safe height:
//
//	$env:FSHUB_LIVE_FLY=1; install\test.ps1 -Only panels/all -Tags integration -Run LiveGFC
//
// A watchdog disconnects and gives the aircraft back to the simulator's
// autopilot past 35° of bank, 15° of pitch or under 70 kt, and the test
// does the same at the end.

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/garmin/gfc600"
	"github.com/irai/fshub/panels/sim"
)

// livePort is a panel that only lends the test its port.
type livePort struct{ ready chan bus.Port }

func (p *livePort) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor("fshub.switches", bus.KindSoftware)
	d.Subscribes = []labels.Label{labels.APState, labels.ServoStatus}
	return d
}

func (p *livePort) Run(ctx context.Context, port bus.Port) error {
	port.Subscribe(p.Descriptor().Subscribes...)
	p.ready <- port
	<-ctx.Done()
	return nil
}

func TestLiveGFCFliesMSFS(t *testing.T) {
	if os.Getenv("FSHUB_LIVE_FLY") != "1" {
		t.Skip("flies the aircraft: set FSHUB_LIVE_FLY=1")
	}
	if !sim.RealSimRunning() {
		t.Skip("no simulator running")
	}
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var ins []*bus.Instance
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(100 + i), Transport: net.Endpoint(fmt.Sprint(i)), Logger: quiet}
		if i == 0 {
			cfg.Sim = sim.Hooks{}
		}
		in, _ := bus.New(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		ins = append(ins, in)
	}
	gfc := gfc600.NewPanel(gfc600.DefaultConfig())
	ins[1].AddPanel("gfc", gfc)
	lp := &livePort{ready: make(chan bus.Port, 1)}
	ins[1].AddPanel("probe", lp)
	port := <-lp.ready

	// simSet retries for a few seconds: the gateway may still be joining
	simSet := func(name string, v float64) {
		num, _ := labels.SimVarByName(name)
		var err error
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_, err = port.Command(ctx, bus.ToRole("sim"), labels.CmdSimSet, labels.SimSetCmd{Var: num, Value: float32(v)}.Append(nil))
			cancel()
			if err == nil {
				return
			}
		}
		t.Logf("SIM_SET %s: %v", name, err)
	}
	// hand the aircraft back to the simulator's autopilot
	var handedBack atomic.Bool
	handBack := func(why string) {
		if handedBack.Swap(true) {
			return
		}
		t.Logf("handing back to the simulator's autopilot: %s", why)
		gfc.Key("DISC", false)
		time.Sleep(300 * time.Millisecond)
		simSet("AP_MASTER", 1)
		simSet("AP_ALTITUDE_HOLD", 1)
	}
	t.Cleanup(func() { handBack("end of test") })

	waitFor(t, "the GFC has attitude, air data, servos, bug and selected altitude", 30*time.Second, func() bool {
		in := gfc.A.LastInputs()
		return gfc.A.Ready() && in.AirOK && in.BugOK && in.SelAltOK
	})

	// watchdog and log
	stop := make(chan struct{})
	defer close(stop)
	var tripped atomic.Bool
	go func() {
		tk := time.NewTicker(100 * time.Millisecond)
		defer tk.Stop()
		n := 0
		for {
			select {
			case <-stop:
				return
			case <-tk.C:
			}
			in := gfc.A.LastInputs()
			if !in.AttOK || !gfc.A.Engaged() {
				continue
			}
			if math.Abs(in.Bank) > 35 || math.Abs(in.Pitch) > 15 || (in.AirOK && in.IAS < 70) {
				tripped.Store(true)
				handBack(fmt.Sprintf("limits: bank %.1f pitch %.1f ias %.0f", in.Bank, in.Pitch, in.IAS))
				return
			}
			if n++; n%20 == 0 {
				s := gfc.State()
				var sv labels.ServoStatusRec
				if sig, ok := port.Latest(labels.ServoStatus, 0); ok {
					sv = labels.DecodeServoStatus(sig.Rec)
				}
				t.Logf("%-4s %-4s %-4s | pitch %5.1f (fd %5.1f) bank %5.1f (fd %5.1f) hdg %5.1f bug %3.0f | ias %5.1f alt %6.0f vs %6.0f sel %5.0f | ail %5.2f elev %5.2f rud %5.2f trim %5.2f load %5.2f %s",
					s.LatActive, s.VertActive, s.VertArm1, in.Pitch, s.FDPitch, in.Bank, s.FDBank, in.Heading, in.HeadingBug,
					in.IAS, in.Alt, in.VS, in.SelAlt, sv.Aileron, sv.Elevator, sv.Rudder, sv.Trim, sv.ElevatorLoad, s.Message)
			}
		}
	}()
	check := func() {
		t.Helper()
		if tripped.Load() {
			t.Fatal("the watchdog disconnected the autopilot")
		}
		if s := gfc.State(); !s.AP {
			t.Fatalf("the autopilot disconnected: %+v", s)
		}
	}
	fly := func(d time.Duration) {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
			check()
		}
	}

	in := gfc.A.LastInputs()
	alt0 := math.Round(in.Alt/100) * 100
	hdg0 := math.Round(in.Heading)
	simSet("HEADING_BUG", hdg0)
	simSet("AP_ALTITUDE", alt0)
	t.Logf("start: heading %.0f altitude %.0f ias %.0f", in.Heading, in.Alt, in.IAS)

	t.Log("LVL: engage, wings level and 0 fpm")
	gfc.Key("LVL", false)
	waitFor(t, "AP engaged in LVL", 3*time.Second, func() bool { return gfc.State().AP })
	waitFor(t, "the servos fly", 3*time.Second, func() bool { return gfc.A.LastInputs().Servo.Engaged != 0 })
	fly(20 * time.Second)

	t.Log("ALT: hold this altitude")
	gfc.Key("ALT", false)
	fly(20 * time.Second)

	t.Log("HDG: bug 30° right")
	simSet("HEADING_BUG", math.Mod(hdg0+30, 360))
	gfc.Key("HDG", false)
	// the turn entry: the bank must not overshoot the flight director's
	peakBank, peakFD := 0.0, 0.0
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		check()
		peakBank = math.Max(peakBank, math.Abs(gfc.A.LastInputs().Bank))
		peakFD = math.Max(peakFD, math.Abs(float64(gfc.State().FDBank)))
	}
	in = gfc.A.LastInputs()
	t.Logf("turn: peak bank %.1f, peak FD bank %.1f, overshoot %.1f; heading %.1f for bug %.0f",
		peakBank, peakFD, peakBank-peakFD, in.Heading, in.HeadingBug)
	if peakBank-peakFD > 1.5 {
		t.Errorf("bank overshot the flight director by %.1f°", peakBank-peakFD)
	}

	t.Log("VS +500 to 300 ft above")
	simSet("AP_ALTITUDE", alt0+300)
	time.Sleep(500 * time.Millisecond)
	gfc.Key("VS", false)
	gfc.Knob("WHEEL", 5)
	// the level-off: from ALTS to within 10 ft and under 100 fpm, and the
	// largest overshoot
	sel := alt0 + 300
	var capAt time.Time
	sawVS := false
	over := 0.0
	for end := time.Now().Add(90 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		check()
		s, in := gfc.State(), gfc.A.LastInputs()
		if s.VertActive == "VS" {
			sawVS = true
		}
		// ALTS may hand over to ALT between two samples at a slow climb
		if capAt.IsZero() && sawVS && (s.VertActive == "ALTS" || s.VertActive == "ALT") {
			capAt = time.Now()
			t.Logf("ALTS at %.0f ft, %.0f fpm", in.Alt, in.VS)
		}
		if !capAt.IsZero() {
			over = math.Max(over, in.Alt-sel)
		}
		if !capAt.IsZero() && math.Abs(in.Alt-sel) < 10 && math.Abs(in.VS) < 100 {
			took := time.Since(capAt)
			t.Logf("level at %.0f ft %.1f s after ALTS (mode %s)", in.Alt, took.Seconds(), s.VertActive)
			fly(15 * time.Second)
			in = gfc.A.LastInputs()
			over = math.Max(over, in.Alt-sel)
			t.Logf("15 s later: %.0f ft, %.0f fpm, mode %s; largest overshoot %.0f ft", in.Alt, in.VS, gfc.State().VertActive, over)
			if took > 25*time.Second {
				t.Errorf("the level-off took %.0f s", took.Seconds())
			}
			if over > 30 {
				t.Errorf("overshot the selected altitude by %.0f ft", over)
			}
			return
		}
	}
	t.Fatal("not level at the selected altitude in 90 s")
}
