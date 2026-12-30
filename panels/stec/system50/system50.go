// Package system50 is an S-TEC System 50-style autopilot (STEC#n): a
// two-axis rate autopilot with a standby (STB), a roll axis (HDG, NAV, APR and REV)
// and altitude hold, with the remote GNSS switch that feeds the
// navigator's GPS roll steering to its heading mode.
//
// Like the GFC 600 panel it flies through the gateway's servos (SERVO_CMD,
// panels/sim servo.go) and leaves the simulator's autopilot off, so it
// couples to fshub's navigators the same way in every simulator. It drives
// the aileron in a roll mode and the elevator only in altitude hold; it has no
// autotrim and no yaw damper. The TRIM lights tell the pilot which way to
// trim. See README.md for what is done and where the behaviour comes from.
package system50

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/garmin/efis"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sensor"
)

// Type is the panel type name.
const Type = "stec.system50"

// Role puts the panel on an AP system (panels/avsys), as the GFC 600: the
// gateway's servos take the commands of AP 1's active unit.
const Role = avsys.RoleAFCS

func init() {
	panels.Register(panels.Info{Type: Type, Title: "S-TEC System 50 autopilot", Group: panels.GroupAutopilots, Screen: true, User: true,
		New: func(panels.Config) (bus.Panel, error) { return NewPanel(DefaultConfig()), nil }})
}

// stepRate is how often the autopilot runs and SERVO_CMD is sent.
const stepRate = 40 * time.Millisecond

// servoMaxAge is how old SERVO_STATUS may be. It is as long as for the
// attitude, so a short stall of the network does not disconnect the
// autopilot; a fault the servos report still does at once.
const servoMaxAge = navbus.MaxAge

// Panel is the System 50 panel. Its methods are safe for concurrent use.
type Panel struct {
	A *AP

	mu    sync.Mutex
	st    Status
	latch avsys.PrimaryLatch
	heads avsys.Follower[avsys.APCtl] // the AP system's control heads
	share avsys.APShare               // the settings of the AP system's units
}

// NewPanel returns a System 50 panel.
func NewPanel(cfg Config) *Panel { return &Panel{A: New(cfg)} }

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSoftware)
	d.Impl = "fshub S-TEC System 50"
	d.Roles = []string{Role}
	d.Subscribes = []labels.Label{labels.Attitude, labels.AirData, labels.APState, labels.CDISource,
		labels.NavSolution, labels.GPSSteering, labels.NavReceiver, labels.ServoStatus, labels.APCmd}
	d.Publishes = []bus.LabelRate{
		{Label: labels.ServoCmd, MaxHz: labels.Info(labels.ServoCmd).MaxHz},
		{Label: labels.AFCSState, MaxHz: labels.Info(labels.AFCSState).MaxHz},
	}
	p.share.Describe(&d)
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch, labels.CmdDrag}
	d.Caps = []string{"screen." + strconv.Itoa(W) + "x" + strconv.Itoa(H)}
	return d
}

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	port.Subscribe(p.Descriptor().Subscribes...)
	navbus.ServeInput(port, p)
	avsys.Watch(port) // the gateway's choice of AP 1's active unit
	tk := time.NewTicker(stepRate)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			// release the servos at once rather than waiting for SERVO_CMD
			// to go stale
			port.Publish(labels.ServoCmd, bus.Normal, labels.ServoCmdRec{}.Append(nil))
			return nil
		case now := <-tk.C:
			p.step(port, now)
		}
	}
}

// takeControls does what the AP system's control heads ask for: an
// autopilot controller or a hardware autopilot panel (panels/avsys). Only
// AP n's active unit takes them, and the other units get the result through
// the shared settings. The first state seen is where the heads are, not a
// key pressed: an autopilot that starts alone starts off.
func (p *Panel) takeControls(port bus.Port, now time.Time) {
	n := avsys.NumberOf(cockpit.Current(port), port.Descriptor().Name(), avsys.AP)
	if a, ok := avsys.ActiveUnit(port, avsys.AP, n); !ok || a != port.Addr() {
		p.heads = avsys.Follower[avsys.APCtl]{}
		return
	}
	first := !p.heads.Seen()
	old, cur, ok := p.heads.Next(port, avsys.APC, n, now, avsys.DecodeAPCtl, avsys.APCtl{})
	if ok && !first {
		p.A.Head(old.Modes^cur.Modes, cur.Modes)
	}
}

func (p *Panel) step(port bus.Port, now time.Time) {
	p.takeControls(port, now)
	in := readInputs(port, now)
	_, in.Standby = p.share.FlownBy(port)
	cmd, st := p.A.Step(in)
	p.share.Tick(port, now, p.A)
	cmd.Primary = p.latch.Update(port, avsys.AP)
	p.mu.Lock()
	p.st = st
	p.mu.Unlock()
	port.Publish(labels.ServoCmd, bus.Normal, cmd.Append(nil))
	port.Publish(labels.AFCSState, bus.Normal, st.State().Append(nil))
}

// Status is what the programmer shows now.
func (p *Panel) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.st
}

// State is the latest AFCS_STATE.
func (p *Panel) State() labels.AFCSStateRec { return p.Status().State() }

func fresh(port bus.Port, l labels.Label, src bus.Addr, now time.Time) ([]byte, bool) {
	s, ok := port.Latest(l, src)
	if !ok || s.Status == bus.FailureWarning || s.Status == bus.NoComputedData || now.Sub(s.At) > navbus.MaxAge {
		return nil, false
	}
	return s.Rec, true
}

// readInputs gathers what the autopilot needs from the bus.
func readInputs(port bus.Port, now time.Time) Inputs {
	in := Inputs{Now: now}
	if rec, ok := fresh(port, labels.Attitude, sensor.Source(port, labels.Attitude), now); ok {
		a := labels.DecodeAttitude(rec)
		in.AttOK, in.Pitch, in.Bank, in.Heading = true, float64(a.Pitch), float64(a.Roll), float64(a.HeadingMag)
	}
	if rec, ok := fresh(port, labels.AirData, sensor.Source(port, labels.AirData), now); ok {
		a := labels.DecodeAirData(rec)
		in.AirOK, in.IAS, in.TAS, in.Alt, in.VS = true, float64(a.IAS), float64(a.TAS), float64(a.AltIndFt), float64(a.VSFPM)
	}
	// the heading bug is on the DG or HSI, kept in the simulator
	if s, ok := sensor.Latest(port, labels.APState); ok && now.Sub(s.At) < navbus.MaxAge {
		in.BugOK, in.HeadingBug = true, float64(labels.DecodeAPState(s.Rec).HeadingLock)
	}
	// TRK flies what the CDI shows (CDI_SOURCE: a navigator on GPS, NAV 1
	// on VLOC)
	cdi := efis.ReadNav(port)
	in.CDI = CDIInput{Valid: cdi.OK && cdi.Valid, Course: cdi.Crs, Dev: cdi.Dev}
	if cdi.VLOC {
		if rec, ok := fresh(port, labels.NavReceiver, 0, now); ok {
			r := labels.DecodeNavReceiver(rec)
			in.TrackOK, in.Track = true, float64(r.GroundTrackMag)
		}
	}
	// the GNSS switch takes roll steering from the navigator coupled to
	// the CDI, which stays coupled on VLOC
	if cdi.Src != 0 {
		if rec, ok := fresh(port, labels.NavSolution, cdi.Src, now); ok {
			s := labels.DecodeNavSolution(rec)
			in.GSKt = float64(s.GSKt)
			if !cdi.VLOC && s.GSKt > 30 {
				in.TrackOK, in.Track = true, float64(s.TRKMag)
			}
		}
		if rec, ok := fresh(port, labels.GPSSteering, cdi.Src, now); ok {
			g := labels.DecodeGPSSteering(rec)
			in.Steer = SteerInput{OK: g.Valid, Course: float64(g.SteerMag), XTKNM: float64(g.SteerXTKNM),
				TurnRateOK: g.TurnRateOK, TurnRate: float64(g.TurnRateDegS)}
		}
	}
	if s, ok := port.Latest(labels.ServoStatus, 0); ok && now.Sub(s.At) < servoMaxAge {
		st := labels.DecodeServoStatus(s.Rec)
		in.Servo = ServoInput{OK: true, Supported: st.Supported, Engaged: st.Engaged, Fault: st.Fault, Load: float64(st.ElevatorLoad)}
	}
	return in
}

// Key implements bus.Input: the controls AP.Press takes.
func (p *Panel) Key(name string, hold bool) { p.A.Press(name) }

// Knob implements bus.Input: "TURN", clockwise (right) positive.
func (p *Panel) Knob(name string, n int) { p.A.Knob(name, n) }

// Touch implements bus.Input: a key; the knob's cap pushes it (HDG/STB),
// its ring left or right of centre turns it one click that way.
func (p *Panel) Touch(x, y int) {
	if k := keyAt(x, y); k != "" {
		p.A.Press(k)
	}
}

// Drag implements bus.Input: dragging sideways on the knob turns it, one
// click per 12 pixels.
func (p *Panel) Drag(x, y, dx, dy int) {
	name := knobAt(x, y)
	if name == "" || dx == 0 {
		return
	}
	n := dx / 12
	if n == 0 {
		n = 1
		if dx < 0 {
			n = -1
		}
	}
	p.A.Knob(name, n)
}
