package all

import (
	"os"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/panels/adapters/usbcontrol"
)

// usbConn is a device behind a channel of reports.
type usbConn struct {
	in     chan []byte
	closed chan struct{}
	once   sync.Once
}

func (c *usbConn) Read(b []byte) (int, error) {
	select {
	case r := <-c.in:
		return copy(b, r), nil
	case <-c.closed:
		return 0, os.ErrClosed
	}
}
func (c *usbConn) Close() error            { c.once.Do(func() { close(c.closed) }); return nil }
func (c *usbConn) SetFeature([]byte) error { return nil }

// A Bravo's controls reach the simulator: the ones given an action once
// each, the others not at all.
func TestUSBControlDevice(t *testing.T) { synctest.Test(t, testUSBControlDevice) }

func testUSBControlDevice(t *testing.T) {
	r := newRig(t, 2)
	dev := usbcontrol.Devices[0]
	c := &usbConn{in: make(chan []byte), closed: make(chan struct{})}
	m := usbcontrol.Mapping{"ap": "ap", "knob-hdg": "hdgbug", "sw1": "landing", "knob-crs": usbcontrol.Course}
	p := usbcontrol.New(dev, c, m, true, nil)
	waitFor(t, "gateway up", 4*time.Second, func() bool { return len(r.ins[1].Directory().ByRole("sim")) == 1 })
	r.ins[1].AddPanel("usb:bravo", p)
	waitFor(t, "the Bravo has the autopilot's state", 5*time.Second, func() bool { _, ok := p.Controls().APC(); return ok })
	time.Sleep(time.Second)

	send := func(down ...int) {
		b := make([]byte, 19)
		for _, n := range down {
			b[13+(n-1)/8] |= 1 << ((n - 1) % 8)
		}
		c.in <- b
	}
	ctl := func(id string) usbcontrol.Control { x, _ := dev.Control(id); return x }
	sets := func(prefix string) (out []string) {
		for _, s := range r.sim.SetsCopy() {
			if strings.HasPrefix(s, prefix) {
				out = append(out, s)
			}
		}
		return out
	}
	hdg, sw := ctl("knob-hdg"), ctl("sw1")
	send(hdg.While, sw.On) // as it is when plugged in
	time.Sleep(time.Second)
	if s := sets("set LANDING_LIGHTS"); len(s) != 0 {
		t.Fatalf("a switch found on was worked: %v", s)
	}
	send(hdg.While, sw.On, ctl("ap").Press)
	send(hdg.While, sw.On, ctl("nav").Press) // left to the simulator
	waitFor(t, "the autopilot on", 5*time.Second, hasSet(r, "set AP_MASTER 0 1"))
	send(hdg.While, sw.On, hdg.Down)
	send(hdg.While, sw.On)
	waitFor(t, "the heading bug one degree left", 5*time.Second, hasSet(r, "set HEADING_BUG 0 359"))
	send(hdg.While, sw.Off)
	waitFor(t, "the landing lights off", 5*time.Second, hasSet(r, "set LANDING_LIGHTS 0 0"))
	crs := ctl("knob-crs")
	send(crs.While, sw.Off)
	send(crs.While, sw.Off, crs.Up)
	waitFor(t, "a course", 5*time.Second, func() bool { return len(sets("set NAV_OBS 1 ")) == 1 })
	time.Sleep(3 * time.Second)
	for prefix, want := range map[string]int{"set AP_MASTER": 1, "set HEADING_BUG": 1, "set LANDING_LIGHTS": 1, "set AP_NAV_HOLD": 0} {
		if s := sets(prefix); len(s) != want {
			t.Errorf("%s: %v, want %d", prefix, s, want)
		}
	}
}
