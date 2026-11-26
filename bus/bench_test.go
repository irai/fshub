package bus

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/irai/fshub/bus/labels"
)

// benchPanel publishes one label and reads others, like a display.
type benchPanel struct {
	role  string
	ready chan Port
}

func (b *benchPanel) Descriptor() Descriptor {
	d := NewDescriptor("garmin.gdu", KindSoftware)
	d.Roles = []string{b.role}
	d.Subscribes = []labels.Label{labels.Attitude, labels.AirData}
	return d
}

func (b *benchPanel) Run(ctx context.Context, port Port) error {
	b.ready <- port
	<-ctx.Done()
	return nil
}

// benchCockpit is one instance with n panels on it.
func benchCockpit(b *testing.B, n int) (*Instance, []Port) {
	in, _ := New(Config{InstanceID: 1, Transport: NewMemNet().Endpoint("a"), Timing: FastTiming(),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	ctx, cancel := context.WithCancel(context.Background())
	b.Cleanup(cancel)
	go in.Run(ctx)
	var ports []Port
	for i := 0; i < n; i++ {
		p := &benchPanel{role: fmt.Sprintf("r%d", i%5), ready: make(chan Port, 1)}
		in.AddPanel(fmt.Sprintf("p%d", i), p)
		ports = append(ports, <-p.ready)
	}
	time.Sleep(50 * time.Millisecond)
	return in, ports
}

// BenchmarkInstance measures what panels do many times a second: publish
// a value, read the newest value of a label, look a panel up in the
// directory, find panels by role, and one scheduler tick.
func BenchmarkInstance(b *testing.B) {
	for _, n := range []int{10, 50, 100} {
		in, ports := benchCockpit(b, n)
		rec := labels.AttitudeRec{Pitch: 1}.Append(nil)
		b.Run(fmt.Sprintf("publish/%d", n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				rec[0] = byte(i)
				ports[i%n].Publish(labels.Attitude, Normal, rec)
			}
		})
		b.Run(fmt.Sprintf("latest-any/%d", n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				ports[i%n].Latest(labels.Attitude, 0)
			}
		})
		addr := ports[n/2].Addr()
		b.Run(fmt.Sprintf("directory-get/%d", n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				ports[i%n].Directory().Get(addr)
			}
		})
		b.Run(fmt.Sprintf("by-role/%d", n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				ports[i%n].Directory().ByRole("r1")
			}
		})
		b.Run(fmt.Sprintf("tick/%d", n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				rec[0] = byte(i)
				ports[i%n].Publish(labels.Attitude, Normal, rec)
				in.tick(time.Now().Add(time.Duration(i) * time.Second))
			}
		})
	}
}
