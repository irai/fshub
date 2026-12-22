package all

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/panels/garmin/gfc600"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
	"github.com/irai/fshub/panels/stec/system50"
)

// An autopilot on a Raspberry Pi on Wi-Fi: the link goes dead both ways for
// a second and a half, as measured on 2026-12-16. The Pi keeps its gateway
// and the autopilot stays engaged. When the link stays dead the servos let
// go of the aircraft. Runs with the real timers, in a synctest bubble.
func TestAutopilotRidesOutANetworkStall(t *testing.T) {
	for _, tc := range []struct {
		name string
		add  func(in *bus.Instance) (press func(), engaged func() bool)
	}{
		{"GFC 600", func(in *bus.Instance) (func(), func() bool) {
			p := gfc600.NewPanel(gfc600.DefaultConfig())
			in.AddPanel("ap", p)
			return func() { p.Key("AP", false) }, func() bool { return p.State().AP && p.A.LastInputs().Servo.Engaged != 0 }
		}},
		{"S-TEC 50", func(in *bus.Instance) (func(), func() bool) {
			p := system50.NewPanel(system50.DefaultConfig())
			in.AddPanel("ap", p)
			return func() { p.Key("ON/OFF", false); p.Key("PUSH", false) }, func() bool { return p.Status().AP && p.A.LastInputs().Servo.Engaged != 0 }
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var planeP atomic.Pointer[demo.Sim]
				net := bus.NewMemNet()
				quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
				var ins []*bus.Instance
				for i := 0; i < 2; i++ {
					cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.DefaultTiming(), Logger: quiet}
					if i == 0 {
						cfg.Sim = sim.Hooks{NoReal: true, DemoOn: func() bool { return true }, NewDemo: func() fs.FlightSimulatorInterface {
							p := demo.New(demo.Options{Start: geo.LatLon{Lat: -33.9244, Lon: 150.9883}, HeadingMag: 90, IASKt: 120, AltFt: 3500})
							planeP.Store(p)
							return p
						}}
					}
					in, _ := bus.New(cfg)
					ctx, cancel := context.WithCancel(context.Background())
					t.Cleanup(cancel)
					go in.Run(ctx)
					ins = append(ins, in)
				}
				press, engaged := tc.add(ins[1])
				flown := func() bool { return planeP.Load().GetAutopilot().Master }
				time.Sleep(10 * time.Second)
				press()
				waitFor(t, "the autopilot engages", 5*time.Second, func() bool { return engaged() && flown() })
				time.Sleep(3 * time.Second)

				for n := 0; n < 3; n++ {
					net.Partition(func(a, b string) bool { return true })
					for i := 0; i < 15; i++ {
						time.Sleep(100 * time.Millisecond)
						if ins[1].GatewayID() != ins[0].ID() {
							t.Fatalf("stall %d: gateway lost after %d ms", n, (i+1)*100)
						}
					}
					net.Partition(nil)
					time.Sleep(5 * time.Second)
					if !engaged() || !flown() {
						t.Fatalf("stall %d: the autopilot disconnected", n)
					}
				}

				net.Partition(func(a, b string) bool { return true })
				time.Sleep(2500 * time.Millisecond)
				if flown() {
					t.Fatal("the servos still fly 2.5 s after the last command")
				}
			})
		})
	}
}
