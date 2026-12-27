package panel

import (
	"sync"
	"sync/atomic"
	"testing"
)

type countingPort struct {
	testPort
	closes atomic.Int32
}

func (p *countingPort) Close() error {
	p.closes.Add(1)
	return nil
}

func attachSerial(t *testing.T, h *PanelCtxt, name string) (*Panel, *countingPort) {
	t.Helper()
	conn := &countingPort{}
	p := &Panel{Id: "radio:" + name, PortName: name, Comm: &SerialTransport{P: conn}, PanelCtxt: h}
	if _, err := h.register(p); err != nil {
		t.Fatal(err)
	}
	return p, conn
}

// On exit both the host and the adapter can close each panel while the
// serial scanner is still running.
func TestConcurrentPanelClose(t *testing.T) {
	h := &PanelCtxt{panels: map[string]*Panel{}, serialPortInUse: map[string]port{}}
	a, first := attachSerial(t, h, "COM3")
	b, second := attachSerial(t, h, "COM4")
	if !h.portInUse("COM3") || !h.portInUse("COM4") {
		t.Fatal("scanner can reopen a connected port")
	}

	var wg sync.WaitGroup
	wg.Go(func() { h.forgetGonePorts(nil) })
	wg.Go(h.Shutdown)
	wg.Go(func() { a.Close() })
	wg.Go(func() { b.Close() })
	wg.Wait()

	if len(h.panels) != 0 || len(h.serialPortInUse) != 0 {
		t.Fatal("a disconnected panel or its port is still registered")
	}
	if first.closes.Load() != 1 || second.closes.Load() != 1 {
		t.Fatalf("got %d and %d closes, want one per port", first.closes.Load(), second.closes.Load())
	}
}

func TestCloseAfterReconnect(t *testing.T) {
	h := &PanelCtxt{panels: map[string]*Panel{}, serialPortInUse: map[string]port{}}
	old, conn := attachSerial(t, h, "COM3")
	old.Close()
	current, _ := attachSerial(t, h, "COM3")
	old.Close()

	if h.panels[current.Id] != current || h.serialPortInUse["COM3"].panel != current {
		t.Fatal("closing the old panel removed its replacement")
	}
	if conn.closes.Load() != 1 {
		t.Fatal("old port closed twice")
	}
}

func TestRegisterAfterShutdown(t *testing.T) {
	h := &PanelCtxt{panels: map[string]*Panel{}, serialPortInUse: map[string]port{}}
	h.Shutdown()
	conn := &countingPort{}
	p := &Panel{Id: "radio:COM3", PortName: "COM3", Comm: &SerialTransport{P: conn}, PanelCtxt: h}
	if got, err := h.register(p); got != nil || err != ErrPanelShutdown {
		t.Fatalf("register returned %v, %v, want nil, ErrPanelShutdown", got, err)
	}
	if conn.closes.Load() != 1 || len(h.panels) != 0 || h.portInUse("COM3") {
		t.Fatal("panel accepted during shutdown")
	}
}
