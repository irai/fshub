package sim

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/sim/simtest"
)

// The demo aircraft runs only when it is turned on, and ends when it is
// turned off or a real simulator starts on this host, so the gateway
// steps down and the next election finds the real one.
func TestDemoHooks(t *testing.T) {
	old := demoCheck
	demoCheck = 10 * time.Millisecond
	t.Cleanup(func() { demoCheck = old })

	var on, realUp atomic.Bool
	h := Hooks{NoReal: true, Extensions: []Extension{},
		DemoOn:      on.Load,
		NewDemo:     func() fs.FlightSimulatorInterface { return simtest.New() },
		RealRunning: realUp.Load}
	if _, err := h.Connect(context.Background()); err == nil {
		t.Fatal("connected with the demo off")
	}

	on.Store(true)
	sp, err := h.Connect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !sp.Connected() || sp.Descriptor().Caps[0] != "sim.FAKE" {
		t.Fatalf("demo sim panel %v %v", sp.Connected(), sp.Descriptor().Caps)
	}
	on.Store(false)
	waitDisconnected(t, sp.Connected)

	// NoReal: a real simulator is never looked for, so it can't end the demo
	on.Store(true)
	realUp.Store(true)
	sp, _ = h.Connect(context.Background())
	time.Sleep(50 * time.Millisecond)
	if !sp.Connected() {
		t.Fatal("-nosim demo ended for a real simulator")
	}
	sp.Close()

	// without NoReal, a real simulator starting ends the demo
	h.NoReal = false
	realUp.Store(false)
	h.RealRunning = realUp.Load
	sp = New(simtest.New()) // as Connect would build it with the demo
	go h.watchDemo(sp.(*Panel))
	time.Sleep(30 * time.Millisecond)
	if !sp.Connected() {
		t.Fatal("demo ended with no real simulator")
	}
	realUp.Store(true)
	waitDisconnected(t, sp.Connected)
}

func waitDisconnected(t *testing.T, connected func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for connected() {
		if time.Now().After(deadline) {
			t.Fatal("the demo did not end")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
