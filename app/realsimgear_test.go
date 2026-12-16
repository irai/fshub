package app

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"testing"

	"go.bug.st/serial/enumerator"

	"github.com/irai/fshub/bus"
)

// fakeUSB is the serial port list and one RealSimGear unit behind a pipe.
type fakeUSB struct {
	mu      sync.Mutex
	ports   []*enumerator.PortDetails
	opens   int
	unit    net.Conn // the unit's end of the open port
	closed  chan struct{}
	failing bool
}

func (f *fakeUSB) list() ([]*enumerator.PortDetails, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*enumerator.PortDetails(nil), f.ports...), nil
}

func (f *fakeUSB) open(port string) (io.ReadWriteCloser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failing {
		return nil, errors.New("access denied")
	}
	host, unit := net.Pipe()
	f.opens++
	f.unit = unit
	closed := make(chan struct{})
	f.closed = closed
	go func() {
		unit.Write([]byte(`\####RealSimGear#RealSimGear-GNS530#1#4.2.7-g4#SN42#/` + "\n"))
		io.Copy(io.Discard, unit) // returns when the host closes its end
		close(closed)
	}()
	return host, nil
}

func (f *fakeUSB) portClosed() bool {
	f.mu.Lock()
	c := f.closed
	f.mu.Unlock()
	if c == nil {
		return false
	}
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// The RealSimGear section shows only with a unit plugged in; the unit is
// captured by default, and turning it off removes it and frees its port,
// across a restart too.
func TestRealSimGearSwitch(t *testing.T) {
	store := bus.NewMemStore()
	a := newTestApp(t, store, false)
	usb := &fakeUSB{}
	a.rsg.list, a.rsg.open = usb.list, usb.open
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go a.startRealSimGear(ctx)
	const id = setRSG + "SN42"

	if _, ok := section(a, "RealSimGear"); ok {
		t.Fatal("RealSimGear section shown with no unit plugged in")
	}

	usb.mu.Lock()
	usb.ports = []*enumerator.PortDetails{
		{Name: "COM1"},
		{Name: "COM4", IsUSB: true, VID: "32b6", PID: "0802", SerialNumber: "SN42"},
	}
	usb.mu.Unlock()
	a.SetRealSimGear("SN42", true) // look now instead of in 5 s
	waitFor(t, "the bezel on the bus", func() bool { return a.keyOfType("adapter.realsimgear") != "" })
	if it, _ := setting(a, id); !it.On || it.Title != "RealSimGear GNS530" || !strings.Contains(it.Note, "COM4") || !strings.Contains(it.Note, "SN42") {
		t.Fatalf("the unit in the settings: %+v", it)
	}

	set(t, a, id, "0")
	waitFor(t, "the bezel off the bus", func() bool { return a.keyOfType("adapter.realsimgear") == "" })
	waitFor(t, "the port closed", usb.portClosed)
	if it, ok := setting(a, id); !ok || it.On || it.Value != "" {
		t.Fatalf("unit not shown as off: %+v", it)
	}

	// still off after a restart: the unit is listed but its port is not opened
	b := newTestApp(t, store, false)
	b.rsg.list, b.rsg.open = usb.list, usb.open
	usb.mu.Lock()
	opens := usb.opens
	usb.mu.Unlock()
	go b.startRealSimGear(ctx)
	waitFor(t, "the unit listed after a restart", func() bool { return len(b.RealSimGearUnits()) == 1 })
	b.scanRealSimGear(ctx)
	usb.mu.Lock()
	reopened := usb.opens != opens
	usb.mu.Unlock()
	if reopened || b.keyOfType("adapter.realsimgear") != "" {
		t.Fatal("a unit turned off was captured after a restart")
	}

	// turned back on: captured again
	set(t, b, id, "1")
	waitFor(t, "the bezel back on the bus", func() bool { return b.keyOfType("adapter.realsimgear") != "" })

	// unplugged: it leaves the bus and the section goes away
	usb.mu.Lock()
	usb.ports = usb.ports[:1]
	usb.unit.Close()
	usb.mu.Unlock()
	waitFor(t, "the bezel gone", func() bool { return b.keyOfType("adapter.realsimgear") == "" })
	b.SetRealSimGear("SN42", true) // look now
	waitFor(t, "the section gone", func() bool { _, ok := section(b, "RealSimGear"); return !ok })
}

// A port another program holds is shown as waiting and not on the bus.
func TestRealSimGearPortInUse(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	usb := &fakeUSB{failing: true, ports: []*enumerator.PortDetails{{Name: "COM4", IsUSB: true, VID: "32B6", SerialNumber: "SN42"}}}
	a.rsg.list, a.rsg.open = usb.list, usb.open
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go a.startRealSimGear(ctx)
	waitFor(t, "waiting state", func() bool {
		u := a.RealSimGearUnits()
		return len(u) == 1 && strings.HasPrefix(u[0].State, "waiting")
	})
	if a.keyOfType("adapter.realsimgear") != "" {
		t.Fatal("bezel on the bus without its port")
	}
}
