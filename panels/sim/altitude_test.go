package sim

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim/simtest"
)

// A navigator on the bus gets both altitudes: the GPS altitude for terrain,
// traffic and the glidepath, and the altimeter's for charted altitudes.
// Without air data it has the GPS altitude for both.
func TestNavigatorAltitudes(t *testing.T) { synctest.Test(t, testNavigatorAltitudes) }

func testNavigatorAltitudes(t *testing.T) {
	fake := simtest.New()
	fake.Update(func(f *simtest.FakeSim) { f.CI.IndicatedAltitute, f.CI.GPSAltitude = 3500, 3920 })
	in, err := bus.New(bus.Config{InstanceID: 1, Transport: bus.NewMemNet().Endpoint("0"), Timing: bus.FastTiming(),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Sim: fakeHooks{fake}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	t.Cleanup(func() { fake.Close() })
	go in.Run(ctx)
	pr := &probe{d: bus.NewDescriptor("garmin.gtn650", bus.KindSoftware), ready: make(chan bus.Port, 1)}
	pr.d.Subscribes = []labels.Label{labels.GPSPosition, labels.AirData}
	in.AddPanel("gtn", pr)
	port := <-pr.ready

	var ns navbus.State
	for range 300 {
		if s, ok := ns.Read(port); ok && s.Valid && s.IndValid {
			if s.AltFt != 3920 || s.AltimeterFt() != 3500 {
				t.Fatalf("GPS altitude %.0f, altimeter %.0f; want 3920 and 3500", s.AltFt, s.AltimeterFt())
			}
			s.IndValid = false
			if s.AltimeterFt() != 3920 {
				t.Fatalf("no air data: %.0f, want the GPS altitude", s.AltimeterFt())
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no position with air data")
}
