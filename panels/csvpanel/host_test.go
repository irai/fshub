package csvpanel

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/firmware/fsbuspico"
	"github.com/irai/fshub/panels/native"
)

// bufPort is a Pico's serial port with the host's bytes already received.
type bufPort struct{ in, out bytes.Buffer }

func (p *bufPort) Buffered() int               { return p.in.Len() }
func (p *bufPort) ReadByte() (byte, error)     { return p.in.ReadByte() }
func (p *bufPort) Write(b []byte) (int, error) { return p.out.Write(b) }

// connectCSV returns a CSV panel and the function that unplugs it.
func connectCSV(t *testing.T) (connected, func() error) {
	conn := newFakeConn()
	a := NewConn(conn, "RadioPanel", "serial-1.0.1", "1.0.0")
	a.log = slog.New(slog.NewTextHandler(io.Discard, nil))
	return a, conn.Close
}

// connectNative returns a native panel and the function that unplugs it.
func connectNative(t *testing.T) (connected, func() error) {
	t.Helper()
	pp := &bufPort{}
	pp.in.WriteString("panel\n")
	fsbuspico.New(pp, fsbuspico.Descriptor{Type: "fshub.radio", Name: "RadioPanel", Version: "1.0.0"}).Poll()
	r, w := io.Pipe() // silent until it is unplugged
	br := bufio.NewReader(io.MultiReader(&pp.out, r))
	if _, err := br.ReadString('\n'); err != nil { // the identify answer
		t.Fatal(err)
	}
	px, err := native.Open(br, io.Discard, w.Close, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return px, w.Close
}

func TestReleaseAfterReconnect(t *testing.T) {
	const key = "RadioPanel@COM5"
	for _, tt := range []struct {
		name    string
		connect func(*testing.T) (connected, func() error)
	}{
		{"csv", connectCSV},
		{"native", connectNative},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in, err := bus.New(bus.Config{InstanceID: 1, Transport: bus.NewMemNet().Endpoint("a"), Timing: bus.FastTiming(),
				Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			go in.Run(ctx)
			wait := func(what string, ch <-chan struct{}) {
				t.Helper()
				select {
				case <-ch:
				case <-time.After(3 * time.Second):
					t.Fatalf("timed out: %s", what)
				}
			}

			// the first connection ends, and its handler is slow to close it
			old, unplugOld := tt.connect(t)
			in.AddPanel(key, old)
			closing, proceed, oldDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
			go func() {
				defer close(oldDone)
				release(ctx, in, key, old, func() error {
					close(closing)
					<-proceed
					return nil
				})
			}()
			unplugOld()
			wait("old handler closing", closing)

			// the panel reconnects before the old handler finishes
			cur, unplugCur := tt.connect(t)
			in.AddPanel(key, cur)
			curDone := make(chan struct{})
			go func() {
				defer close(curDone)
				release(ctx, in, key, cur, func() error { return nil })
			}()
			close(proceed)
			wait("old handler", oldDone)
			if p, _, ok := in.Panel(key); !ok || p != bus.Panel(cur) {
				t.Fatalf("after the old handler finished: panel %v, registered %v; want the new panel", p, ok)
			}

			// a normal disconnect removes the panel
			unplugCur()
			wait("new handler", curDone)
			if _, _, ok := in.Panel(key); ok {
				t.Fatal("panel still registered after it disconnected")
			}
		})
	}
}
