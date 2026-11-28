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
	"github.com/irai/fshub/panels/sensor"
	"github.com/irai/fshub/panels/sim/simtest"
)

// The sensors join the bus with the sim panel, publish with a sample time,
// and leave with it.
func TestSensorPanels(t *testing.T) { synctest.Test(t, testSensorPanels) }

func testSensorPanels(t *testing.T) {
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
	pr := &probe{d: bus.NewDescriptor("garmin.gdu", bus.KindSoftware), ready: make(chan bus.Port, 1)}
	pr.d.Subscribes = []labels.Label{labels.GPSPosition, labels.Attitude, labels.AirData}
	ins[1].AddPanel("gdu", pr)
	port := <-pr.ready

	deadline := time.Now().Add(3 * time.Second)
	for _, role := range []string{sensor.RoleGPS, sensor.RoleADC, sensor.RoleAHRS} {
		for len(port.Directory().ByRole(role)) != 1 {
			if time.Now().After(deadline) {
				t.Fatalf("no %s sensor panel on the bus", role)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	for {
		s, ok := sensor.Latest(port, labels.Attitude)
		if ok && s.Src == sensor.Source(port, labels.Attitude) {
			if a := labels.DecodeAttitude(s.Rec); a.HeadingMag != 90 || a.SampleMs == 0 {
				t.Fatalf("attitude %+v", a)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no attitude from AHRS#1")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if p, ok := port.Directory().Get(sensor.Source(port, labels.GPSPosition)); !ok || p.Name() != "GPS#1" {
		t.Fatalf("GPS source is %+v", p)
	}

	fake.Close()
	deadline = time.Now().Add(3 * time.Second)
	for len(port.Directory().ByRole(sensor.RoleAHRS)) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("AHRS#1 still listed after the simulator closed")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
