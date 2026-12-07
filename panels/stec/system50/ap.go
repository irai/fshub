package system50

import (
	"math"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus/labels"
)

// Mode selector positions.
const (
	ST = "ST" // stabilizer: wings level, the TURN knob commands a turn
	HD = "HD" // heading: flies the heading bug
	LO = "LO" // track, low sensitivity: VOR and GPS en route
	HI = "HI" // track, high sensitivity: localizer and approaches
)

// Selector is the mode selector's positions, counter-clockwise first.
var Selector = []string{ST, HD, LO, HI}

// TurnClicks is how far the TURN knob turns each way from its centre
// detent. At full travel it commands a standard rate turn.
const TurnClicks = 10

// Config holds the numbers the installation leaves to the aircraft.
type Config struct {
	MaxBank      float64 // never more than this bank, degrees (the turns are standard rate at most)
	MaxPitchUp   float64 // ALT hold pitch limits, degrees
	MaxPitchDown float64
	MaxRollRate  float64 // degrees per second
	MaxPitchRate float64
	// Intercept gains, degrees of intercept per CDI full scale, for TRK LO
	// and TRK HI, and the largest intercept angle.
	LoGain, HiGain float64
	MaxIntercept   float64
	// TrimLight is the elevator load the trim has not taken that lights a
	// TRIM arrow.
	TrimLight float64
}

// DefaultConfig is for a light single.
func DefaultConfig() Config {
	return Config{MaxBank: 25, MaxPitchUp: 15, MaxPitchDown: 10, MaxRollRate: 4, MaxPitchRate: 2,
		LoGain: 30, HiGain: 60, MaxIntercept: 45, TrimLight: 0.15}
}

// Inputs is what the autopilot reads each step.
type Inputs struct {
	Now time.Time

	AttOK                bool
	Pitch, Bank, Heading float64 // degrees, heading magnetic
	AirOK                bool
	IAS, TAS, Alt, VS    float64
	BugOK                bool
	HeadingBug           float64
	TrackOK              bool
	Track                float64 // ground track, magnetic
	GSKt                 float64 // ground speed, 0 if unknown
	CDI                  CDIInput
	Steer                SteerInput
	Servo                ServoInput
}

// CDIInput is the selected CDI source (CDI_SOURCE): what TRK LO and TRK HI
// fly.
type CDIInput struct {
	Valid  bool
	Course float64 // desired track or selected course, magnetic
	Dev    float64 // full scales, positive when the course is to the right
}

// SteerInput is the GPS roll steering the GNSS switch passes to HD mode
// (GPS_STEERING from the navigator coupled to the CDI).
type SteerInput struct {
	OK         bool
	Course     float64 // the steered path's course here, magnetic
	XTKNM      float64 // positive right of the path
	TurnRateOK bool
	TurnRate   float64 // the path's turn rate ahead, deg/s, right positive
}

// ServoInput is SERVO_STATUS.
type ServoInput struct {
	OK        bool
	Supported bool
	Engaged   uint8
	Fault     uint8
	Load      float64 // elevator the trim has not taken, -1..1
}

// Status is what the programmer shows.
type Status struct {
	AP      bool
	Mode    string // selector position
	Turn    int    // TURN knob, -TurnClicks..TurnClicks
	ALT     bool
	AltRef  float64
	GNSS    bool // the GNSS switch: HD mode flies GPS roll steering
	RDY     bool // attitude and servos are there: the AP can engage
	TrimUp  bool // trim nose up
	TrimDn  bool
	NoNav   bool // the selected mode has no valid signal (TRK without a CDI, GNSS without steering)
	Fault   bool // the AP let go by itself; cleared by the AP key or DISC
	BankCmd float64
}

// servoGrace is how long the servos may take to report engaged.
const servoGrace = 1500 * time.Millisecond

// AP is the System 50 programmer and computer. Its methods are safe for
// concurrent use.
type AP struct {
	cfg Config

	mu      sync.Mutex
	in      Inputs
	ap      bool
	mode    string
	turn    int
	alt     bool
	altRef  float64
	gnss    bool
	fault   bool
	engAt   time.Time
	altAt   time.Time
	pitBase float64
	bank    float64 // the bank commanded, rate limited
	pitch   float64
	last    time.Time
	noNav   bool
}

// New returns an autopilot with the AP off and the selector on ST.
func New(cfg Config) *AP { return &AP{cfg: cfg, mode: ST} }

// LastInputs returns the inputs of the latest step.
func (a *AP) LastInputs() Inputs {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.in
}

// Press acts on a control: "AP" (engage, or disengage when engaged),
// "DISC" (the yoke's disconnect), "ALT" (altitude hold on and off),
// "GNSS" (the GPS steering switch), "MODE+" and "MODE-" (the selector one
// position clockwise or counter-clockwise), the selector positions "ST",
// "HD", "LO" and "HI", "TURN+", "TURN-" and "TURN0" (centre the knob).
func (a *AP) Press(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	in := a.in
	switch k := strings.ToUpper(key); k {
	case "AP":
		switch {
		case a.ap:
			a.disengage(false)
		case a.fault:
			a.fault = false
		default:
			a.engage(in)
		}
	case "DISC":
		a.disengage(false)
		a.fault = false
	case "ALT":
		switch {
		case a.alt:
			a.alt = false
		case a.ap && in.AirOK:
			a.alt, a.altRef, a.altAt, a.pitBase = true, in.Alt, in.Now, in.Pitch
		}
	case "GNSS", "GPSS":
		a.gnss = !a.gnss
	case "MODE+", "MODE-":
		a.selector(map[bool]int{true: 1, false: -1}[k == "MODE+"])
	case ST, HD, LO, HI:
		a.mode = k
	case "TURN+":
		a.turnKnob(1)
	case "TURN-":
		a.turnKnob(-1)
	case "TURN0":
		a.turn = 0
	}
}

// Knob turns "MODE" n positions or "TURN" n clicks, clockwise positive.
func (a *AP) Knob(name string, n int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch strings.ToUpper(name) {
	case "MODE":
		a.selector(n)
	case "TURN":
		a.turnKnob(n)
	}
}

func (a *AP) selector(n int) {
	i := 0
	for j, m := range Selector {
		if m == a.mode {
			i = j
		}
	}
	i = max(0, min(len(Selector)-1, i+n))
	a.mode = Selector[i]
}

func (a *AP) turnKnob(n int) { a.turn = max(-TurnClicks, min(TurnClicks, a.turn+n)) }

func (a *AP) ready(in Inputs) bool { return in.AttOK && in.Servo.OK && in.Servo.Supported }

func (a *AP) engage(in Inputs) {
	if !a.ready(in) {
		return
	}
	a.ap, a.engAt, a.fault = true, in.Now, false
	a.bank, a.pitch = in.Bank, in.Pitch
}

// disengage lets go of the controls. Altitude hold goes off with the AP.
// abnormal: the AP let go by itself, which the programmer shows until the
// pilot acknowledges it.
func (a *AP) disengage(abnormal bool) {
	a.ap, a.alt = false, false
	a.fault = abnormal
}

// Step runs the autopilot once and returns the servo command and what the
// programmer shows.
func (a *AP) Step(in Inputs) (labels.ServoCmdRec, Status) {
	a.mu.Lock()
	defer a.mu.Unlock()
	dt := in.Now.Sub(a.last).Seconds()
	if a.last.IsZero() || dt <= 0 || dt > 0.5 {
		dt = 0.04
	}
	a.last, a.in = in.Now, in
	a.monitor(in)
	var cmd labels.ServoCmdRec
	if a.ap {
		bank := a.lateral(in)
		a.bank = toward(a.bank, bank, a.cfg.MaxRollRate*dt)
		cmd.Engage = labels.AxisRoll
		if a.alt {
			a.pitch = toward(a.pitch, a.vertical(in, dt), a.cfg.MaxPitchRate*dt)
			cmd.Engage |= labels.AxisPitch
		} else {
			a.pitch = in.Pitch
		}
	} else {
		a.bank, a.pitch = in.Bank, in.Pitch
	}
	cmd.BankDeg, cmd.PitchDeg = float32(a.bank), float32(a.pitch)
	cmd.MaxRollRate, cmd.MaxPitchRate = float32(a.cfg.MaxRollRate), float32(a.cfg.MaxPitchRate)
	return cmd, a.status()
}

// monitor lets go when the servos fail or the attitude is lost.
func (a *AP) monitor(in Inputs) {
	if !a.ap {
		return
	}
	want := uint8(labels.AxisRoll)
	since := a.engAt
	if a.alt {
		want |= labels.AxisPitch
		if a.altAt.After(since) {
			since = a.altAt
		}
	}
	switch {
	case !in.AttOK:
		a.disengage(true)
	case in.Servo.OK && in.Servo.Fault != labels.ServoOK && in.Now.Sub(a.engAt) > servoGrace:
		a.disengage(true)
	case (!in.Servo.OK || in.Servo.Engaged&want != want) && in.Now.Sub(since) > servoGrace:
		a.disengage(true)
	}
	if a.alt && !in.AirOK {
		a.alt = false
	}
}

// standardRate is the bank for a standard rate turn (3°/s) at this speed,
// at most the configured bank: the System 50 is a rate autopilot.
func (a *AP) standardRate(in Inputs) float64 {
	tas := in.TAS
	if tas < 40 {
		tas = math.Max(in.IAS, 60)
	}
	return math.Min(a.cfg.MaxBank, math.Atan(3*tas/1091)*180/math.Pi)
}

// hdgGain is degrees of bank per degree of heading or track error.
const hdgGain = 1.5

func (a *AP) lateral(in Inputs) float64 {
	maxBank := a.standardRate(in)
	a.noNav = false
	track := in.Heading
	if in.TrackOK {
		track = in.Track
	}
	switch a.mode {
	case ST:
		return maxBank * float64(a.turn) / TurnClicks
	case HD:
		if a.gnss {
			// the GPS steering converter: the navigator's path in place of
			// the heading bug
			s := in.Steer
			if !s.OK {
				a.noNav = true
				return 0
			}
			gs := in.GSKt
			if gs < 40 {
				gs = math.Max(in.TAS, 60)
			}
			lead := 0.0
			if s.TurnRateOK {
				lead = math.Atan(gs*s.TurnRate/1091) * 180 / math.Pi
			}
			want := s.Course - clamp(s.XTKNM*xtkGain(gs), 30)
			return clamp(lead+hdgGain*norm180(want-track), maxBank)
		}
		if !in.BugOK {
			return 0
		}
		return clamp(hdgGain*norm180(in.HeadingBug-in.Heading), maxBank)
	case LO, HI:
		if !in.CDI.Valid {
			a.noNav = true
			return 0
		}
		gain := a.cfg.LoGain
		if a.mode == HI {
			gain = a.cfg.HiGain
		}
		want := in.CDI.Course + clamp(in.CDI.Dev*gain, a.cfg.MaxIntercept)
		return clamp(hdgGain*norm180(want-track), maxBank)
	}
	return 0
}

// xtkGain is the GPS steering intercept, degrees per NM off the path: at
// most what keeps the cross-track loop damped at this ground speed (see
// gfc600 xtkGain), and never more than 100°/NM.
func xtkGain(gs float64) float64 {
	const damping = 0.9
	r := hdgGain * 1091 * math.Pi / 180 / gs
	return math.Min(100, math.Pow(r/(2*damping), 2)*10833/hdgGain)
}

// Altitude hold: the vertical speed toward the altitude held falls at a
// steady rate as it nears, and in proportion to the feet to go in the last
// feet, at most altMaxVS. The pitch follows that vertical speed.
const (
	levelDecel = 60.0 // fpm per second
	levelLin   = 15.0 // fpm per foot
	altMaxVS   = 500.0
	vsP        = 0.8
	vsTi       = 4.0
)

func (a *AP) vertical(in Inputs, dt float64) float64 {
	up, down := a.cfg.MaxPitchUp, -a.cfg.MaxPitchDown
	lim := func(v float64) float64 { return math.Max(down, math.Min(up, v)) }
	tas := in.TAS
	if tas < 40 {
		tas = math.Max(in.IAS, 60)
	}
	h := a.altRef - in.Alt
	v := math.Copysign(math.Min(math.Min(math.Sqrt(120*levelDecel*math.Abs(h)), levelLin*math.Abs(h)), altMaxVS), h)
	err := (v - in.VS) / (tas * 1.77)
	a.pitBase = lim(a.pitBase + err/vsTi*dt)
	return lim(a.pitBase + vsP*err)
}

func (a *AP) status() Status {
	in := a.in
	s := Status{AP: a.ap, Mode: a.mode, Turn: a.turn, ALT: a.alt, AltRef: a.altRef, GNSS: a.gnss,
		RDY: a.ready(in), Fault: a.fault, BankCmd: a.bank}
	if a.ap {
		s.NoNav = a.noNav
	}
	if a.alt && in.Servo.OK {
		s.TrimUp, s.TrimDn = in.Servo.Load > a.cfg.TrimLight, in.Servo.Load < -a.cfg.TrimLight
	}
	return s
}

// State is the AFCS_STATE for status, a display's view of the autopilot:
// ST is ROL, HD is HDG (GPS with the GNSS switch on), TRK is NAV, and ALT
// hold is ALT. There is no flight director.
func (s Status) State() labels.AFCSStateRec {
	r := labels.AFCSStateRec{AP: s.AP}
	if s.AP {
		switch s.Mode {
		case ST:
			r.LatActive = "ROL"
		case HD:
			r.LatActive = "HDG"
			if s.GNSS {
				r.LatActive = "GPS"
			}
		case LO, HI:
			r.LatActive = "NAV"
		}
		if s.ALT {
			r.VertActive, r.SelAltFt = "ALT", int32(math.Round(s.AltRef))
		}
	}
	if s.Fault {
		r.Alert, r.AlertLevel, r.Flash = "AP", labels.AlertWarning, true
	}
	switch {
	case s.TrimUp:
		r.Message = "TRIM UP"
	case s.TrimDn:
		r.Message = "TRIM DN"
	}
	return r
}

func clamp(v, lim float64) float64 { return math.Max(-lim, math.Min(lim, v)) }

func toward(v, target, step float64) float64 {
	if d := target - v; math.Abs(d) > step {
		return v + math.Copysign(step, d)
	}
	return target
}

func norm180(d float64) float64 {
	d = math.Mod(d+180, 360)
	if d < 0 {
		d += 360
	}
	return d - 180
}
