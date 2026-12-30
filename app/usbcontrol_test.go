package app

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/hid"
	"github.com/irai/fshub/panels/adapters/usbcontrol"
	"github.com/irai/fshub/panels/cockpit"
)

// fakeHID is a Bravo on USB.
type fakeHID struct {
	mu      sync.Mutex
	plugged bool
	opens   int
	c       *fakeConn
}

type fakeConn struct {
	in     chan []byte
	closed chan struct{}
	once   sync.Once
	mu     sync.Mutex
	lights []byte
}

func (c *fakeConn) Read(b []byte) (int, error) {
	select {
	case r := <-c.in:
		return copy(b, r), nil
	case <-c.closed:
		return 0, os.ErrClosed
	}
}

func (c *fakeConn) Close() error { c.once.Do(func() { close(c.closed) }); return nil }

func (c *fakeConn) SetFeature(b []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lights = append([]byte(nil), b...)
	return nil
}

func (f *fakeHID) attach(a *App) {
	a.usb.list = func(vid, pid uint16) ([]string, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.plugged && vid == 0x294B && pid == 0x1901 {
			return []string{"path"}, nil
		}
		return nil, nil
	}
	a.usb.describe = func(string) (hid.Info, error) { return hid.Info{Serial: "SN7"}, nil }
	a.usb.open = func(string) (usbcontrol.Conn, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.opens++
		f.c = &fakeConn{in: make(chan []byte), closed: make(chan struct{})}
		return f.c, nil
	}
}

// press presses and releases a button of the Bravo; n 0 only reports.
func (f *fakeHID) press(t *testing.T, n int) {
	t.Helper()
	f.mu.Lock()
	c := f.c
	f.mu.Unlock()
	for _, down := range []bool{false, true, false} {
		b := make([]byte, 19)
		if down && n > 0 {
			b[13+(n-1)/8] |= 1 << ((n - 1) % 8)
		}
		select {
		case c.in <- b:
		case <-c.closed:
			t.Fatal("the device was closed")
		}
	}
}

func (f *fakeHID) opened() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.opens
}

// A Bravo starts with every control doing its usual action. Actions are
// kept, a change of the systems it is a unit of joins the bus again, and
// unplugging it removes its section.
func TestUSBControl(t *testing.T) {
	store := bus.NewMemStore()
	a := newTestApp(t, store, true)
	f := &fakeHID{}
	f.attach(a)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	a.scan0(ctx)
	if _, ok := section(a, "Honeycomb Bravo"); ok {
		t.Fatal("a section with no device plugged in")
	}
	f.mu.Lock()
	f.plugged = true
	f.mu.Unlock()
	go a.startUSB(ctx)
	waitFor(t, "the Bravo on the bus", func() bool { return a.keyOfType(usbcontrol.Type) != "" })

	const pre = setUSB + "bravo.SN7|"
	sec, _ := section(a, "Honeycomb Bravo")
	for _, it := range sec.Items {
		if it.Kind != cockpit.KindPick {
			continue
		}
		c, _ := usbcontrol.Devices[0].Control(strings.TrimPrefix(it.ID, pre+"do."))
		if it.Value != c.Usual {
			t.Errorf("%s starts with the action %q, want %q", it.Title, it.Value, c.Usual)
		}
		if len(sec.Lists[it.List]) < 3 {
			t.Errorf("%s has no actions to pick", it.Title)
		}
	}
	hdg, _ := usbcontrol.Devices[0].Control("hdg")
	f.press(t, hdg.Press)
	waitFor(t, "the control used", func() bool { s, _ := section(a, "Honeycomb Bravo"); return s.Items[1].Value == hdg.Title })

	// all left to the simulator: it is no unit of the autopilot now, and
	// joins again
	set(t, a, pre+"none", "")
	waitFor(t, "the device opened again", func() bool { return f.opened() == 2 && a.keyOfType(usbcontrol.Type) != "" })
	if it, _ := setting(a, pre+"do.hdg"); it.Value != "" {
		t.Fatalf("the HDG button does %q after Clear all", it.Value)
	}
	// an action of no system: it stays on the bus
	set(t, a, pre+"do.sw1", "landing")
	if f.opened() != 2 {
		t.Fatal("opened again for a switch")
	}
	// the autopilot's: it joins again
	set(t, a, pre+"do.hdg", "hdg")
	waitFor(t, "the device opened once more", func() bool { return f.opened() == 3 && a.keyOfType(usbcontrol.Type) != "" })
	if it, _ := setting(a, pre+"do.hdg"); it.Value != "hdg" {
		t.Fatalf("the HDG button does %q", it.Value)
	}

	for id, v := range map[string]string{"do.hdg": "landing", "do.nothing": "ap", "nothing": "1"} {
		if _, err := a.SetSetting(pre+id, v); err == nil {
			t.Errorf("%s = %s was taken", id, v)
		}
	}
	set(t, a, pre+"usual", "")
	if it, _ := setting(a, pre+"do.gear"); it.Value != "gear" {
		t.Errorf("the gear lever does %q after Use all", it.Value)
	}

	// off: closed and off the bus, its actions kept, across a scan too
	set(t, a, pre+"on", "0")
	waitFor(t, "the Bravo off the bus", func() bool { return a.keyOfType(usbcontrol.Type) == "" })
	<-f.c.closed
	opens := f.opened()
	a.scan0(ctx)
	if it, ok := setting(a, pre+"on"); !ok || it.On || f.opened() != opens {
		t.Fatalf("turned off: %+v, opened %d times more", it, f.opened()-opens)
	}
	if it, _ := setting(a, pre+"do.gear"); it.Value != "gear" {
		t.Errorf("the gear lever does %q after turning the device off", it.Value)
	}
	set(t, a, pre+"on", "1")
	waitFor(t, "the Bravo back on the bus", func() bool { return f.opened() > opens && a.keyOfType(usbcontrol.Type) != "" })

	set(t, a, pre+"none", "")
	if it, _ := setting(a, pre+"do.gear"); it.Value != "" {
		t.Errorf("the gear lever does %q after Clear all", it.Value)
	}

	f.mu.Lock()
	f.plugged = false
	f.mu.Unlock()
	waitFor(t, "a device to unplug", func() bool { return a.keyOfType(usbcontrol.Type) != "" })
	f.mu.Lock()
	f.c.Close()
	f.mu.Unlock()
	waitFor(t, "the section gone", func() bool { a.scan0(ctx); _, ok := section(a, "Honeycomb Bravo"); return !ok })
}

// scan0 looks for devices once, now.
func (a *App) scan0(ctx context.Context) {
	a.usb.mu.Lock()
	if a.usb.units == nil {
		a.usb.units = map[string]*usbUnit{}
	}
	if a.usb.kick == nil {
		a.usb.kick = make(chan struct{}, 1)
	}
	a.usb.mu.Unlock()
	a.scanUSB(ctx)
}
