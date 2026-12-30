// Package usbcontrol hosts USB control devices: throttle quadrants, switch
// boxes and other units that Windows sees as a game controller. A device on
// USB becomes an adapter panel whose controls do what the settings say.
//
// Such a device can't be taken from the simulator: every program can read
// it. So a control does nothing here until it is given an action, and the
// simulator's own settings are never touched.
//
// Adding a device is adding a Device to Devices (see bravo.go): where its
// buttons are in its report, its controls and their usual actions, and how
// its lights are set. The settings page and the capture need no change.
package usbcontrol

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
)

// Type is the panel type name of every device.
const Type = "adapter.usbcontrol"

func init() {
	panels.Register(panels.Info{Type: Type, Title: "USB control device", New: func(panels.Config) (bus.Panel, error) {
		return nil, errors.New("usbcontrol: devices are found on USB")
	}})
}

// Control is one control of a device. Its buttons are numbered from 1, as
// the simulators number them; 0 is none.
type Control struct {
	ID    string // in the settings; never changes meaning
	Title string
	Kind  Kind
	// On is the button that is down while a Switch is on, and Off the one
	// that is down while it is off.
	On, Off int
	// Press is a Button's.
	Press int
	// Up and Down are pressed once for each detent of a Knob.
	Up, Down int
	// While is a selector position a Knob needs: one knob with a selector
	// is a control for each position.
	While int
	// Usual is the action the control is made for, "" for none.
	Usual string
}

// Device is a model of USB control device.
type Device struct {
	ID       string // in the settings; never changes
	Title    string
	VID, PID uint16
	// Buttons is where the buttons start in the input report (the report
	// id is byte 0), one bit each, and Count how many there are.
	Buttons, Count int
	Controls       []Control
	// Lights returns the feature report that shows the state of the
	// aircraft, nil for a device with no lights. With ok false it is the
	// report that turns them all off.
	Lights func(s State, ok bool) []byte
}

// Control returns a control by its id.
func (d *Device) Control(id string) (Control, bool) {
	for _, c := range d.Controls {
		if c.ID == id {
			return c, true
		}
	}
	return Control{}, false
}

// Usual is the mapping the device is made for.
func (d *Device) Usual() Mapping {
	m := Mapping{}
	for _, c := range d.Controls {
		if c.Usual != "" {
			m[c.ID] = c.Usual
		}
	}
	return m
}

// State is what the lights show.
type State struct {
	Modes uint16                // labels.APMode* bits
	Gear  labels.LandingGearRec // 0 up, 1 down, anything else moving
	Sys   map[string]float32    // aircraft systems by neutral name
}

// Conn is an open device (hid.Device).
type Conn interface {
	io.ReadCloser
	SetFeature(report []byte) error
}

// Panel is a device on the bus.
type Panel struct {
	dev  *Device
	conn Conn
	log  *slog.Logger
	ctl  *avsys.Controls
	done chan struct{}
	once sync.Once

	mu       sync.Mutex
	started  bool // Run has the device, and closes it
	stopped  bool // Close came first: Run must not start
	mapping  Mapping
	lights   bool
	used     func(Control) // tells the host which control was used
	port     bus.Port
	seen     bool // the first report came: was holds where the controls are
	was      []bool
	turned   map[string]time.Time // when each knob last turned
	course   float64              // the course asked for
	courseAt time.Time
}

// New makes the panel of an open device. used is called with each control
// the pilot works, mapped or not; it must not block.
func New(d *Device, c Conn, m Mapping, lights bool, used func(Control)) *Panel {
	return &Panel{dev: d, conn: c, log: slog.Default(), ctl: avsys.NewControls("usbcontrol", m.functions(d)...), done: make(chan struct{}),
		mapping: m, lights: lights, used: used, was: make([]bool, d.Count+1), turned: map[string]time.Time{}}
}

// SetMapping changes what the controls do. The new mapping must have the
// SameSystems as the old one.
func (p *Panel) SetMapping(m Mapping) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mapping = m
}

// SetLights turns the device's lights on or off.
func (p *Panel) SetLights(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.lights = on
}

// Controls returns the device's units of the systems its mapping changes.
func (p *Panel) Controls() *avsys.Controls { return p.ctl }

// Closed is closed when the device's connection ends (unplugged).
func (p *Panel) Closed() <-chan struct{} { return p.done }

// Close closes the device of a panel that has been removed from the bus,
// and returns when it is closed. The bus runs a panel only once it has an
// address, so one removed before that has no Run to close it.
func (p *Panel) Close() {
	p.mu.Lock()
	p.stopped = true
	started := p.started
	p.mu.Unlock()
	if started {
		<-p.done // Run turns the lights off first
		return
	}
	p.conn.Close()
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindAdapter)
	d.Impl = p.dev.Title
	d.Roles = []string{"usbcontrol"}
	d.Subscribes = []labels.Label{labels.APState, labels.AFCSState, labels.LandingGear, labels.SysState, labels.NavReceiver}
	p.ctl.Describe(&d)
	return d
}

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	p.mu.Lock()
	if p.stopped {
		p.mu.Unlock()
		return nil
	}
	p.started, p.port = true, port
	p.mu.Unlock()
	defer p.once.Do(func() { close(p.done) })
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	avsys.Watch(port)
	p.ctl.Start(ctx, port)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		p.runLights(ctx, port)
		p.conn.Close() // ends the read below
	}()
	defer func() { cancel(); <-stopped }()
	buf := make([]byte, 256)
	for {
		n, err := p.conn.Read(buf)
		if err != nil {
			return nil // unplugged or closed
		}
		p.report(buf[:n], time.Now())
	}
}

// fastTurn is the time between detents under which a knob turns fast.
const fastTurn = 60 * time.Millisecond

// report takes an input report. The first one only says where the controls
// are: a switch found on is not a switch turned on.
func (p *Panel) report(b []byte, now time.Time) {
	if len(b) < p.dev.Buttons+(p.dev.Count+7)/8 {
		return
	}
	p.mu.Lock()
	is := make([]bool, p.dev.Count+1)
	for n := 1; n <= p.dev.Count; n++ {
		is[n] = b[p.dev.Buttons+(n-1)/8]>>((n-1)%8)&1 == 1
	}
	was, first := p.was, !p.seen
	p.was, p.seen = is, true
	type move struct {
		c Control
		n int
	}
	var moves []move
	if !first {
		pressed := func(n int) bool { return n > 0 && is[n] && !was[n] }
		for _, c := range p.dev.Controls {
			switch c.Kind {
			case Button:
				if pressed(c.Press) {
					moves = append(moves, move{c, 1})
				}
			case Switch:
				if pressed(c.On) {
					moves = append(moves, move{c, 1})
				} else if pressed(c.Off) {
					moves = append(moves, move{c, 0})
				}
			case Knob:
				if c.While > 0 && !is[c.While] {
					continue
				}
				if pressed(c.Up) {
					moves = append(moves, move{c, 1})
				} else if pressed(c.Down) {
					moves = append(moves, move{c, -1})
				}
			}
		}
	}
	mapping, used := p.mapping, p.used
	p.mu.Unlock()
	for _, m := range moves {
		if used != nil {
			used(m.c)
		}
		if a, ok := ActionByID(m.c.Kind, mapping[m.c.ID]); ok {
			p.act(a, m.c, m.n, now)
		}
	}
}

// act carries out a control's action.
func (p *Panel) act(a Action, c Control, n int, now time.Time) {
	if a.Kind == Knob {
		p.mu.Lock()
		fast := now.Sub(p.turned[c.ID]) < fastTurn
		p.turned[c.ID] = now
		p.mu.Unlock()
		if fast && a.Fast > 0 {
			n *= a.Fast
		}
	}
	if a.ID == Course {
		p.turnCourse(n, now)
		return
	}
	a.run(p.ctl, n)
}

// courseHold is how long a course set here is stepped from, before the
// simulator's own is again: it takes a moment to report the new one.
const courseHold = 2 * time.Second

// turnCourse steps the NAV 1 course. Without the simulator's course there
// is nothing to step from, and the turn is dropped.
func (p *Panel) turnCourse(n int, now time.Time) {
	p.mu.Lock()
	crs, port := p.course, p.port
	if now.Sub(p.courseAt) > courseHold {
		var s bus.Signal
		ok := false
		if port != nil {
			s, ok = port.Latest(labels.NavReceiver, 0)
		}
		if !ok || s.Status != bus.Normal {
			p.mu.Unlock()
			return
		}
		crs = math.Round(float64(labels.DecodeNavReceiver(s.Rec).ObsCourseMag))
	}
	crs = math.Mod(math.Mod(crs+float64(n), 360)+360, 360)
	p.course, p.courseAt = crs, now
	p.mu.Unlock()
	p.ctl.Set("NAV_OBS", 1, float32(crs))
}

// lightsEvery is how often the lights are compared with the aircraft.
const lightsEvery = 100 * time.Millisecond

// runLights keeps the lights in step until ctx ends, then turns them off.
// It writes only changes, and nothing at all while the lights are turned
// off here, so another program can have them.
func (p *Panel) runLights(ctx context.Context, port bus.Port) {
	if p.dev.Lights == nil {
		<-ctx.Done()
		return
	}
	var last []byte // nil: not ours
	failed := false
	write := func(b []byte) {
		if bytes.Equal(b, last) {
			return
		}
		if err := p.conn.SetFeature(b); err != nil {
			if !failed && ctx.Err() == nil { // once: it would repeat ten times a second
				p.log.Warn("usbcontrol: lights", "device", p.dev.ID, "error", err)
			}
			failed = true
			return
		}
		failed, last = false, append([]byte(nil), b...)
	}
	tk := time.NewTicker(lightsEvery)
	defer tk.Stop()
	for {
		p.mu.Lock()
		on := p.lights
		p.mu.Unlock()
		switch {
		case on:
			write(p.dev.Lights(readState(port)))
		case last != nil:
			write(p.dev.Lights(State{}, false))
			last = nil
		}
		select {
		case <-ctx.Done():
			if last != nil {
				write(p.dev.Lights(State{}, false))
			}
			return
		case <-tk.C:
		}
	}
}

// readState reads what the lights show from the bus; ok is false when no
// simulator is sending.
func readState(port bus.Port) (s State, ok bool) {
	apc, ok := avsys.APCReadback(port, 1)
	if !ok {
		return State{}, false
	}
	s.Modes, s.Sys = apc.Modes, map[string]float32{}
	if g, ok := port.Latest(labels.LandingGear, 0); ok && g.Status == bus.Normal {
		s.Gear = labels.DecodeLandingGear(g.Rec)
	}
	if y, ok := port.Latest(labels.SysState, 0); ok && y.Status == bus.Normal {
		for _, it := range y.Items() {
			v := labels.DecodeSysItem(it)
			if name, ok := labels.SysNameOf(v.Num); ok {
				s.Sys[name] = v.Value
			}
		}
	}
	return s, true
}
