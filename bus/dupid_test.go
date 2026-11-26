package bus

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
)

// Two instances started with one instance id (two fshubs sharing a
// settings folder) find out, one takes a new id, and they then see each
// other as peers. Before, each took the other's heartbeat for its own echo.
func TestSameInstanceID(t *testing.T) {
	net := NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var ins []*Instance
	for _, ep := range []string{"a", "b"} {
		in, _ := New(Config{InstanceID: 42, Transport: net.Endpoint(ep), Timing: FastTiming(), Logger: quiet})
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		ins = append(ins, in)
	}
	deadline := time.Now().Add(3 * time.Second)
	for len(ins[0].Peers()) != 1 || len(ins[1].Peers()) != 1 {
		if time.Now().After(deadline) {
			t.Fatalf("instances with one id never saw each other: %d and %d peers", len(ins[0].Peers()), len(ins[1].Peers()))
		}
		time.Sleep(10 * time.Millisecond)
	}
	a, b := ins[0], ins[1]
	if a.ID() == b.ID() {
		t.Fatal("both kept the same id")
	}
	if a.ID() != 42 && b.ID() != 42 {
		t.Error("both changed their id; one should keep it")
	}
	// the one with the higher session is the one that changed
	changed, kept := a, b
	if a.ID() == 42 {
		changed, kept = b, a
	}
	if changed.session < kept.session {
		t.Errorf("the lower session changed its id")
	}
	if got := a.Peers()[0].ID; got != b.ID() {
		t.Errorf("a sees peer %x, want %x", got, b.ID())
	}
}
