// Package gfc600 is a GFC 600-style automatic flight control system
// (GFC#n): fshub's own autopilot, which flies the aircraft through the
// controls instead of the simulator's autopilot, coupled to fshub's own
// navigators.
//
// It is split like the real system (PG 1.2). This panel is the GMC 605
// mode controller and flight director: it reads attitude, air data, the
// heading bug and selected altitude (AP_STATE, set from the PFD) and the
// selected nav source (CDI_SOURCE and that navigator's NAV_SOLUTION and
// GPS_STEERING, or the NAV receiver), works out the modes and the flight
// director commands, and publishes them as AFCS_STATE for displays and
// SERVO_CMD for the servos. The servos run on the gateway's sim panel
// (panels/sim servo.go), which is the only thing that writes to the
// simulator.
//
// Behaviour follows the GFC 600 Pilot's Guide (190-01488-00 Rev H); see
// README.md for what is done and checks/ for what was checked.
package gfc600

import (
	"context"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sensor"
)

// Type is the panel type name.
const Type = "garmin.gfc600"

// Role is the role every flight control system has. Only one drives the
// servos: the one with the lowest address.
const Role = "afcs"

func init() {
	panels.Register(panels.Info{Type: Type, Title: "GFC 600 autopilot", Screen: true, User: true,
		New: func(panels.Config) (bus.Panel, error) { return NewPanel(DefaultConfig()), nil }})
}

// stepRate is how often the flight director runs and SERVO_CMD is sent.
const stepRate = 40 * time.Millisecond

// servoMaxAge is how old SERVO_STATUS may be.
const servoMaxAge = time.Second

// Panel is the GFC 600 panel. Its methods are safe for concurrent use.
type Panel struct {
	A *AFCS

	mu      sync.Mutex
	port    bus.Port
	standby bool // another flight control system drives the servos
	out     Output
}

// NewPanel returns a GFC 600 panel.
func NewPanel(cfg Config) *Panel { return &Panel{A: New(cfg)} }

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSoftware)
	d.Impl = "fshub GFC 600"
	d.Roles = []string{Role, "ap-controller"}
	d.Subscribes = []labels.Label{labels.Attitude, labels.AirData, labels.APState, labels.CDISource,
		labels.NavSolution, labels.GPSSteering, labels.NavReceiver, labels.ComNav, labels.ServoStatus, labels.GPSPosition}
	d.Publishes = []bus.LabelRate{
		{Label: labels.ServoCmd, MaxHz: labels.Info(labels.ServoCmd).MaxHz},
		{Label: labels.AFCSState, MaxHz: labels.Info(labels.AFCSState).MaxHz},
	}
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch, labels.CmdDrag}
	d.Caps = []string{"screen." + strconv.Itoa(W) + "x" + strconv.Itoa(H)}
	return d
}

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	p.mu.Lock()
	p.port = port
	p.mu.Unlock()
	port.Subscribe(p.Descriptor().Subscribes...)
	navbus.ServeInput(port, p)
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

func (p *Panel) step(port bus.Port, now time.Time) {
	standby := p.otherAFCS(port)
	in := Inputs{Now: now}
	if !standby {
		in = readInputs(port, now)
	}
	out := p.A.Step(in)
	p.mu.Lock()
	p.standby, p.out = standby, out
	p.mu.Unlock()
	if standby {
		out.State.Message = "STANDBY"
	} else {
		port.Publish(labels.ServoCmd, bus.Normal, out.Servo.Append(nil))
	}
	port.Publish(labels.AFCSState, bus.Normal, out.State.Append(nil))
}

// otherAFCS reports whether a flight control system with a lower address
// is in the cockpit: it drives the servos, and this one stands by.
func (p *Panel) otherAFCS(port bus.Port) bool {
	me := port.Addr()
	for _, o := range port.Directory().ByRole(Role) {
		if o.Addr != me && o.Addr < me {
			return true
		}
	}
	return false
}

// State is the latest AFCS_STATE.
func (p *Panel) State() labels.AFCSStateRec {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.out.State
}

func fresh(port bus.Port, l labels.Label, src bus.Addr, now time.Time) ([]byte, bool) {
	s, ok := port.Latest(l, src)
	if !ok || s.Status == bus.FailureWarning || s.Status == bus.NoComputedData || now.Sub(s.At) > navbus.MaxAge {
		return nil, false
	}
	return s.Rec, true
}

// readInputs gathers what the flight control system needs from the bus.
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
	// the heading bug and selected altitude are set on the PFD and kept in
	// the simulator (PG 2.3, 2.5: the GMC 605 has no knobs for them)
	if s, ok := sensor.Latest(port, labels.APState); ok && now.Sub(s.At) < navbus.MaxAge {
		a := labels.DecodeAPState(s.Rec)
		in.BugOK, in.HeadingBug = true, float64(a.HeadingLock)
		in.SelAltOK, in.SelAlt = true, float64(a.AltitudeTarget)
	}
	in.Nav = readNav(port, now)
	if s, ok := port.Latest(labels.ServoStatus, 0); ok && now.Sub(s.At) < servoMaxAge {
		st := labels.DecodeServoStatus(s.Rec)
		in.Servo = ServoInput{OK: true, Supported: st.Supported, Engaged: st.Engaged, Fault: st.Fault, Load: float64(st.ElevatorLoad)}
	}
	return in
}

// readNav reads the nav source the gateway's coupler selected (the same
// one the HSI shows): a navigator's NAV_SOLUTION and GPS_STEERING on GPS,
// the simulator's NAV receiver on VLOC.
func readNav(port bus.Port, now time.Time) NavInput {
	rec, ok := fresh(port, labels.CDISource, 0, now)
	if !ok {
		return NavInput{}
	}
	src := labels.DecodeCDISource(rec)
	if src.VLOC {
		var n NavInput
		freq := ""
		if rec, ok := fresh(port, labels.ComNav, 0, now); ok {
			freq = labels.DecodeComNav(rec).Nav1A
		}
		n.Source, n.ID = "VOR", "VLOC "+freq
		if isLOC(freq) {
			n.Source = "LOC"
		}
		if rec, ok := fresh(port, labels.NavReceiver, 0, now); ok {
			r := labels.DecodeNavReceiver(rec)
			n.Valid, n.Course, n.Dev = r.CdiValid, float64(r.ObsCourseMag), float64(r.CdiNeedle)/127
			n.TrackOK, n.Track = true, float64(r.GroundTrackMag)
			if r.GlideslopeValid && n.Source == "LOC" {
				// the glideslope needle is ±119 full scale, positive with
				// the aircraft below; full scale is 0.7° (ILS), turned into
				// feet at the DME distance (4 NM without DME)
				d := float64(r.DistanceNM)
				if d <= 0 {
					d = 4
				}
				n.VOK, n.VAngle = true, 3
				n.VFullFt = math.Max(30, d*6076.12*math.Tan(0.7*math.Pi/180))
				n.VDevFt = -float64(r.GlideslopeDev) / 119 * n.VFullFt
			}
		}
		if rec, ok := fresh(port, labels.GPSPosition, 0, now); ok {
			n.GSKt = float64(labels.DecodeGPSPosition(rec).GSKt)
		}
		return n
	}
	n := NavInput{Source: "GPS", ID: "GPS " + strconv.Itoa(int(src.Src))}
	if src.Src == 0 {
		return n
	}
	if rec, ok := fresh(port, labels.NavSolution, bus.Addr(src.Src), now); ok {
		s := labels.DecodeNavSolution(rec)
		n.Valid, n.Course = s.Valid && s.Active, float64(s.DTKMag)
		n.TrackOK, n.Track = s.GSKt > 30, float64(s.TRKMag)
		if s.CDIScaleNM > 0 {
			// right of course (positive cross-track): the course is left
			n.Dev = -float64(s.XTKNM / s.CDIScaleNM)
		}
		n.GSKt, n.Susp = float64(s.GSKt), s.OBSAnnun == "SUSP"
		if s.GPValid && n.Valid {
			n.VOK, n.VDevFt, n.VFullFt, n.VAngle = true, float64(s.GPDevFt), float64(s.GPFullScaleFt), float64(s.GPAngleDeg)
		}
	}
	if rec, ok := fresh(port, labels.GPSSteering, bus.Addr(src.Src), now); ok {
		g := labels.DecodeGPSSteering(rec)
		n.SteerOK, n.Steer = g.Valid, float64(g.SteerMag)
	}
	return n
}

// isLOC reports whether a NAV frequency is a localizer: 108.10 to 111.95
// MHz with an odd tenths digit.
func isLOC(freq string) bool {
	mhz, err := strconv.ParseFloat(strings.TrimSpace(freq), 64)
	if err != nil || mhz < 108 || mhz >= 112 {
		return false
	}
	tenths := int(math.Round(mhz*100)) / 10 % 10
	return tenths%2 == 1
}

// Key implements bus.Input: the GMC 605 keys (Press), "UP" and "DN" for
// the wheel.
func (p *Panel) Key(name string, hold bool) { p.A.Press(name) }

// Knob implements bus.Input: "WHEEL" (or "PITCH"), up positive.
func (p *Panel) Knob(name string, n int) {
	switch strings.ToUpper(name) {
	case "WHEEL", "PITCH", "NOSE":
		p.A.Wheel(n)
	}
}

// Touch implements bus.Input.
func (p *Panel) Touch(x, y int) {
	if k := keyAt(x, y); k != "" {
		p.A.Press(k)
	}
}

// Drag implements bus.Input: dragging on the wheel turns it, one click per
// 8 pixels, up is nose up.
func (p *Panel) Drag(x, y, dx, dy int) {
	if inWheel(x, y) && dy != 0 {
		n := -dy / 8
		if n == 0 {
			n = -sign(dy)
		}
		p.A.Wheel(n)
	}
}

func sign(v int) int {
	if v < 0 {
		return -1
	}
	return 1
}
