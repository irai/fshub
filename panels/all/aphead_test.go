package all

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/adapters/usbcontrol"
	"github.com/irai/fshub/panels/garmin/gfc600"
	"github.com/irai/fshub/panels/stec/system50"
)

// bravoHead puts a Bravo with its usual actions on the bus. The function
// it returns presses and releases a control's button.
func bravoHead(t *testing.T, in *bus.Instance) func(id string) {
	dev := usbcontrol.Devices[0]
	c := &usbConn{in: make(chan []byte), closed: make(chan struct{})}
	p := usbcontrol.New(dev, c, dev.Usual(), false, nil)
	in.AddPanel("usb:bravo", p)
	waitFor(t, "the Bravo has the autopilot's state", 10*time.Second, func() bool { _, ok := p.Controls().APC(); return ok })
	c.in <- make([]byte, 19) // as it is when plugged in
	return func(id string) {
		x, _ := dev.Control(id)
		b := make([]byte, 19)
		b[13+(x.Press-1)/8] |= 1 << ((x.Press - 1) % 8)
		c.in <- b
		c.in <- make([]byte, 19)
	}
}

// settle is longer than a control head holds its own change against the
// autopilot's read-back.
func settle() { time.Sleep(3 * time.Second) }

// The Bravo's autopilot buttons work the demo aircraft as they do a
// simulator's own autopilot, also after it was switched off elsewhere.
func TestBravoWorksTheDemo(t *testing.T) { synctest.Test(t, testBravoWorksTheDemo) }

func testBravoWorksTheDemo(t *testing.T) {
	ins, _, plane := demoRig(t, 2)
	press := bravoHead(t, ins[1])
	plane().FSSet(fs.AutopilotMaster, 0, 0) // it starts flown by the test pilot
	settle()
	press("ap")
	waitFor(t, "AP on", 3*time.Second, func() bool { return plane().GetAutopilot().Master })
	settle()
	press("hdg")
	waitFor(t, "HDG", 3*time.Second, func() bool { return plane().GetAutopilot().HeadingHold })
	settle()
	plane().FSSet(fs.AutopilotMaster, 0, 0) // by another hand
	settle()
	press("ap")
	waitFor(t, "AP on again", 3*time.Second, func() bool { return plane().GetAutopilot().Master })
}

// They work the GFC 600 when it flies the aircraft.
func TestBravoWorksTheGFC600(t *testing.T) { synctest.Test(t, testBravoWorksTheGFC600) }

func testBravoWorksTheGFC600(t *testing.T) {
	ins, _, _ := demoRig(t, 2)
	g := gfc600.NewPanel(gfc600.DefaultConfig())
	ins[1].AddPanel("gfc", g)
	press := bravoHead(t, ins[1])
	waitFor(t, "the servos", 10*time.Second, func() bool { return g.A.Ready() })
	settle()
	press("ap")
	waitFor(t, "AP on", 3*time.Second, func() bool { return g.State().AP })
	settle()
	g.Key("AP", false) // off at the unit
	waitFor(t, "AP off", 3*time.Second, func() bool { return !g.State().AP })
	settle()
	press("ap")
	waitFor(t, "AP on again", 3*time.Second, func() bool { return g.State().AP })
}

// They work the System 50, in its own way: AP switches it on in STB, HDG
// again goes back to STB, and AP switches it off.
func TestBravoWorksTheSTEC50(t *testing.T) { synctest.Test(t, testBravoWorksTheSTEC50) }

func testBravoWorksTheSTEC50(t *testing.T) {
	ins, _, plane := demoRig(t, 2)
	s := system50.NewPanel(system50.DefaultConfig())
	ins[1].AddPanel("stec", s)
	press := bravoHead(t, ins[1])
	waitFor(t, "RDY", 10*time.Second, func() bool { return s.Status().RDY })
	settle()
	is := func(what string, ap bool, mode string, alt bool) {
		t.Helper()
		waitFor(t, what, 3*time.Second, func() bool {
			x := s.Status()
			return x.AP == ap && (!ap || x.Mode == mode) && x.ALT == alt
		})
	}
	if s.Status().AP {
		t.Fatal("it did not start off")
	}
	press("hdg")
	settle()
	if s.Status().AP {
		t.Fatal("HDG switched it on")
	}
	press("ap")
	is("on in STB", true, system50.STB, false)
	settle()
	press("hdg")
	is("HDG", true, system50.HDG, false)
	waitFor(t, "the aircraft shows HDG", 3*time.Second, func() bool { a := plane().GetAutopilot(); return a.Master && a.HeadingHold })
	settle()
	press("alt")
	is("ALT with HDG", true, system50.HDG, true)
	settle()
	press("alt")
	is("ALT off", true, system50.HDG, false)
	settle()
	press("nav")
	is("NAV", true, system50.NAV, false)
	settle()
	press("apr")
	is("APR", true, system50.APR, false)
	settle()
	press("nav")
	is("NAV from APR", true, system50.NAV, false)
	settle()
	press("hdg")
	is("HDG from NAV", true, system50.HDG, false)
	settle()
	press("hdg")
	is("STB from HDG", true, system50.STB, false)
	settle()
	press("hdg")
	is("HDG from STB", true, system50.HDG, false)
	settle()
	press("ap")
	is("off", false, "", false)
	settle()
	press("ap")
	press("hdg") // at once, before the read-back
	is("on and HDG", true, system50.HDG, false)
	settle()
	s.Key("DISC", false)
	settle()
	press("ap")
	is("on again after AP DISC", true, system50.STB, false)

	// it always starts off, whatever the heads asked for before
	ins[1].RemovePanel("stec")
	s = system50.NewPanel(system50.DefaultConfig())
	ins[1].AddPanel("stec", s)
	waitFor(t, "RDY again", 10*time.Second, func() bool { return s.Status().RDY })
	settle()
	if s.Status().AP {
		t.Fatal("restarted, it is on")
	}
}
