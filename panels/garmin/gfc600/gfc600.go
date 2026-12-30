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
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sensor"
)

// Type is the panel type name.
const Type = "garmin.gfc600"

// Role is the role every flight control system has. It puts the panel on
// an AP system (panels/avsys): GFC#1 is AP 1. Every unit sends SERVO_CMD;
// the gateway takes the one from AP 1's active unit (the first to send,
// until it stops), and the units never know which that is.
const Role = avsys.RoleAFCS

func init() {
	panels.Register(panels.Info{Type: Type, Title: "GFC 600 autopilot", Group: panels.GroupAutopilots, Screen: true, User: true,
		New: func(panels.Config) (bus.Panel, error) { return NewPanel(DefaultConfig()), nil }})
}

// stepRate is how often the flight director runs and SERVO_CMD is sent.
const stepRate = 40 * time.Millisecond

// servoMaxAge is how old SERVO_STATUS may be. It is as long as for the
// attitude, so a short stall of the network does not disconnect the
// autopilot; a fault the servos report still does at once.
const servoMaxAge = navbus.MaxAge

// Panel is the GFC 600 panel. Its methods are safe for concurrent use.
type Panel struct {
	A *AFCS

	mu    sync.Mutex
	port  bus.Port
	out   Output
	share *share // settings shared with the GFCs on the same AP system
	// sys is what is shared with every flight control system on it,
	// whatever its type (apshare.go)
	sys   avsys.APShare
	latch avsys.PrimaryLatch
	heads avsys.Follower[avsys.APCtl] // the AP system's control heads
	// ctl sets the heading bug after a move (Output.SyncBug). The GFC is
	// no unit of the AP's controls, so this is the pilot's hand on the
	// bug: the control heads follow the simulator's read-back.
	ctl       *avsys.Controls
	bugSent   float64
	bugSentAt time.Time
}

// bugResend is how often a bug sync is sent again while the bug does not
// show it.
const bugResend = time.Second

// NewPanel returns a GFC 600 panel.
func NewPanel(cfg Config) *Panel {
	a := New(cfg)
	return &Panel{A: a, share: &share{a: a}, sys: avsys.APShare{Whole: sharesWhole}, ctl: avsys.NewControls("gfc600")}
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSoftware)
	d.Impl = "fshub GFC 600"
	d.Roles = []string{Role}
	d.Subscribes = []labels.Label{labels.Attitude, labels.AirData, labels.APState, labels.CDISource,
		labels.NavSolution, labels.GPSSteering, labels.NavReceiver, labels.ComNav, labels.ServoStatus, labels.GPSPosition, labels.APCmd}
	d.Publishes = []bus.LabelRate{
		{Label: labels.ServoCmd, MaxHz: labels.Info(labels.ServoCmd).MaxHz},
		{Label: labels.AFCSState, MaxHz: labels.Info(labels.AFCSState).MaxHz},
	}
	p.sys.Describe(&d)
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch, labels.CmdDrag}
	d.Caps = []string{"screen." + strconv.Itoa(W) + "x" + strconv.Itoa(H)}
	d.Owns = []bus.ObjectSchema{{Name: ObjSettings, Min: SettingsSchema, Max: SettingsSchema}}
	return d
}

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	p.mu.Lock()
	p.port = port
	p.mu.Unlock()
	port.Subscribe(p.Descriptor().Subscribes...)
	navbus.ServeInput(port, p)
	avsys.Watch(port) // the gateway's choice of AP 1's active unit
	p.share.start(port)
	p.ctl.Start(ctx, port)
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

// step runs the flight control system once and sends its outputs. It does
// not know whether it drives the aircraft: every unit always sends, and
// the gateway takes the active unit's SERVO_CMD (panels/avsys).
func (p *Panel) step(port bus.Port, now time.Time) {
	p.takeControls(port, now)
	in := readInputs(port, now)
	flownBy, standby := p.sys.FlownBy(port)
	in.Standby = standby
	out := p.A.Step(in)
	p.sys.Tick(port, now, p.A)
	p.share.tick(standby, sharesWhole(flownBy))
	// whether this unit was AP n's primary when the gateway last said: a
	// new gateway keeps that unit
	out.Servo.Primary = p.latch.Update(port, avsys.AP)
	p.mu.Lock()
	p.out = out
	p.mu.Unlock()
	port.Publish(labels.ServoCmd, bus.Normal, out.Servo.Append(nil))
	port.Publish(labels.AFCSState, bus.Normal, out.State.Append(nil))
	if out.SyncBug && (out.BugTo != p.bugSent || now.Sub(p.bugSentAt) >= bugResend) {
		p.ctl.Set("HEADING_BUG", 0, float32(out.BugTo))
		p.bugSent, p.bugSentAt = out.BugTo, now
	}
}

// headKeys are the GMC 605 keys for the modes an autopilot control head
// asks for (AP_CMD). IAS is the GFC's flight level change.
var headKeys = []struct {
	bit uint16
	key string
}{
	{labels.APModeMaster, "AP"}, {labels.APModeFD, "FD"}, {labels.APModeHDG, "HDG"}, {labels.APModeNAV, "NAV"},
	{labels.APModeAPR, "APR"}, {labels.APModeALT, "ALT"}, {labels.APModeVS, "VS"}, {labels.APModeFLC, "IAS"},
}

// takeControls presses the keys the AP system's control heads ask for. The
// heads (an autopilot controller, a hardware AP panel) are units of the
// controls of AP n (panels/avsys); while a flight control system flies
// AP n, it is their autopilot. Only AP n's active unit takes them, and the
// other units get the result through the shared settings. Like the gateway's
// actuators it acts once per change: on the modes a new version moved, and
// of those only the ones it does not already have.
func (p *Panel) takeControls(port bus.Port, now time.Time) {
	n := avsys.NumberOf(cockpit.Current(port), port.Descriptor().Name(), avsys.AP)
	if a, ok := avsys.ActiveUnit(port, avsys.AP, n); !ok || a != port.Addr() {
		if ok {
			// another unit takes the heads' keys: what they ask meanwhile
			// is not for this one, also when it becomes the active unit
			p.heads = avsys.Follower[avsys.APCtl]{}
		}
		return
	}
	first := !p.heads.Seen()
	mine := avsys.AFCSModes(p.State())
	old, cur, ok := p.heads.Next(port, avsys.APC, n, now, avsys.DecodeAPCtl, avsys.APCtl{Modes: mine})
	if !ok || first { // the first state seen is where the heads are, not a key pressed
		return
	}
	for _, k := range headKeys {
		if (old.Modes^cur.Modes)&k.bit != 0 && (cur.Modes^mine)&k.bit != 0 {
			p.A.Press(k.key)
		}
	}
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
	if rec, ok := fresh(port, labels.GPSPosition, 0, now); ok {
		g := labels.DecodeGPSPosition(rec)
		in.PosOK, in.Lat, in.Lon = g.Fix, g.Lat, g.Lon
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
	scale := 0.0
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
			scale = float64(s.CDIScaleNM)
			n.ScaleNM = scale
		}
		n.GSKt, n.Susp = float64(s.GSKt), s.OBSAnnun == "SUSP"
		if s.GPValid && n.Valid {
			n.VOK, n.VDevFt, n.VFullFt, n.VAngle = true, float64(s.GPDevFt), float64(s.GPFullScaleFt), float64(s.GPAngleDeg)
		}
	}
	if rec, ok := fresh(port, labels.GPSSteering, bus.Addr(src.Src), now); ok {
		g := labels.DecodeGPSSteering(rec)
		// roll steering needs the CDI scale for its deviation
		n.SteerOK, n.Steer = g.Valid && scale > 0, float64(g.SteerMag)
		if n.SteerOK {
			n.SteerDev = -float64(g.SteerXTKNM) / scale
			n.TurnRateOK, n.TurnRate = g.TurnRateOK, float64(g.TurnRateDegS)
		}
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
// 8 pixels. Rolling it down is nose up, as the unit's DN and UP labels
// show (DN at the top, UP at the bottom; PG 1.2 figure).
func (p *Panel) Drag(x, y, dx, dy int) {
	if inWheel(x, y) && dy != 0 {
		n := dy / 8
		if n == 0 {
			n = sign(dy)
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
