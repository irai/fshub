package sensor

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
)

type gps struct{ ready chan bus.Port }

func (g *gps) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor("fshub.gps", bus.KindSim)
	d.Roles = []string{RoleGPS}
	return d
}
func (g *gps) Run(ctx context.Context, port bus.Port) error {
	g.ready <- port
	<-ctx.Done()
	return nil
}

func TestSource(t *testing.T) {
	in, _ := bus.New(bus.Config{InstanceID: 1, Transport: bus.NewMemNet().Endpoint("a"), Timing: bus.FastTiming(),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go in.Run(ctx)

	g1, g2 := &gps{make(chan bus.Port, 1)}, &gps{make(chan bus.Port, 1)}
	in.AddPanel("gps1", g1)
	p1 := <-g1.ready
	if got := Source(p1, labels.GPSPosition); got != p1.Addr() {
		t.Fatalf("one GPS: source %d, want %d", got, p1.Addr())
	}
	in.AddPanel("gps2", g2)
	p2 := <-g2.ready
	if p2.Descriptor().Unit != 2 {
		t.Fatalf("second GPS is unit %d", p2.Descriptor().Unit)
	}
	deadline := time.Now().Add(2 * time.Second)
	for len(p1.Directory().ByRole(RoleGPS)) != 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := Source(p1, labels.GPSPosition); got != p1.Addr() {
		t.Errorf("two GPS, no binding: source %d, want GPS#1 %d", got, p1.Addr())
	}
	SetBinding(func(bus.Port, string) int { return 2 })
	defer SetBinding(nil)
	if got := Source(p1, labels.GPSPosition); got != p2.Addr() {
		t.Errorf("bound to GPS#2: source %d, want %d", got, p2.Addr())
	}
	if got := Source(p1, labels.ComNav); got != 0 {
		t.Errorf("COM_NAV is not a sensor label: source %d", got)
	}
	if got := Source(p1, labels.Attitude); got != 0 {
		t.Errorf("no AHRS on the bus: source %d, want 0 (any)", got)
	}
}
