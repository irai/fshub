package system50

import (
	"math"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus/labels"
)

// The behaviour follows the S-TEC System Forty / Fifty Pilot's Operating
// Handbook, PN 8780, 3rd Ed. (Mar 15, 07), cited as "POH", and a System
// 50 Aircraft Flight Manual Supplement for a PA-28 with an Aspen PFD,
// cited as "AFMS".

// Roll modes, as the MODES window shows them (POH 1.4.1).
const (
	STB = "STB" // standby: on, with the servos released (see AP.axes)
	HDG = "HDG" // heading: flies the heading bug
	NAV = "NAV" // tracks a VOR course with low gain
	APR = "APR" // tracks a LOC, GPS or VOR course with high gain
	REV = "REV" // tracks a localizer back course: APR gain, sensing reversed
)

// ALT is the altitude hold annunciation (POH 1.4.2).
const ALT = "ALT"

// TurnClicks is how far the knob turns each way from its index.
const TurnClicks = 10

// Config holds the numbers the installation leaves to the aircraft.
type Config struct {
	// TurnRate is the largest turn rate, as a part of standard rate
	// (3°/s): 0.9 on a piston aircraft, 0.75 on a turboprop (POH 4.1).
	TurnRate     float64
	MaxPitchUp   float64 // ALT hold pitch limits, degrees
	MaxPitchDown float64
	MaxRollRate  float64 // degrees per second
	MaxPitchRate float64
	// Course gains, degrees of intercept per CDI full scale, for NAV and
	// for APR and REV (APR and REV have the same gain, AFMS 4-1 item 7),
	// and the largest intercept angle. The handbook has the aircraft
	// within one needle width and 10° of the course before NAV, APR or REV
	// is engaged (POH 3.1.3 to 3.1.5).
	NavGain, AprGain float64
	MaxIntercept     float64
	// NavSmooth is how long, in seconds, NAV smooths the needle over: it
	// tracks with minimum authority and ignores short needle swings, so
	// the aircraft does not scallop past a VOR (POH 3.1.3).
	NavSmooth float64
	// TrimLoad is the elevator load the trim has not taken that prompts a
	// manual trim. The handbook gives no number ("a preset threshold",
	// POH 3.1.7).
	TrimLoad float64
}

// DefaultConfig is for a piston single.
func DefaultConfig() Config {
	return Config{TurnRate: 0.9, MaxPitchUp: 15, MaxPitchDown: 10, MaxRollRate: 4, MaxPitchRate: 2,
		NavGain: 30, AprGain: 60, MaxIntercept: 45, NavSmooth: 5, TrimLoad: 0.15}
}

// Trim prompt timing (POH 3.1.7): a TRIM light comes on after the load
// has been over the threshold for trimOn, and flashes if it is still
// there trimFlash after that.
const (
	trimOn    = 3 * time.Second
	trimFlash = 4 * time.Second
)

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
	// Standby: another unit flies the AP system. This one shows what that
	// one does, and nothing it senses itself lets go.
	Standby bool
}

// CDIInput is the selected CDI source (CDI_SOURCE): what NAV, APR and REV
// fly.
type CDIInput struct {
	Valid  bool
	Course float64 // desired track or selected course, magnetic
	Dev    float64 // full scales, positive when the course is to the right
}

// SteerInput is the GPS roll steering the GNSS switch passes to HDG mode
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
	AP        bool
	Mode      string // roll mode
	Turn      int    // knob, -TurnClicks..TurnClicks
	ALT       bool
	AltRef    float64
	GNSS      bool // the GNSS switch: HDG mode flies GPS roll steering
	RDY       bool // attitude and servos are there: the AP can engage
	TrimUp    bool // trim nose up
	TrimDn    bool
	TrimFlash bool // the lit TRIM light flashes: the prompt was not acted on
	BankCmd   float64
}

// Lit reports whether the MODES window lights an annunciation: the
// engaged roll mode alone (POH 2.1.2, steps 8 to 33), and ALT with it.
func (s Status) Lit(m string) bool {
	if m == ALT {
		return s.ALT
	}
	return s.AP && s.Mode == m
}

// servoGrace is how long the servos may take to report engaged.
const servoGrace = 1500 * time.Millisecond

// AP is the System 50 programmer and computer. Its methods are safe for
// concurrent use.
type AP struct {
	cfg Config

	mu        sync.Mutex
	presses   uint64 // controls worked, for the shared settings (share.go)
	in        Inputs
	ap        bool
	mode      string
	turn      int
	alt       bool
	altRef    float64
	gnss      bool
	engAt     time.Time
	altAt     time.Time
	pitBase   float64
	bank      float64 // the bank commanded, rate limited
	pitch     float64
	last      time.Time
	navDev    float64 // NAV's smoothed needle
	navSeen   bool
	trimDir   int       // the way the load asks to trim, 0 when under the threshold
	trimSince time.Time // since when
}

// New returns an autopilot with the AP off.
func New(cfg Config) *AP { return &AP{cfg: cfg, mode: STB} }

// LastInputs returns the inputs of the latest step.
func (a *AP) LastInputs() Inputs {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.in
}

// Press acts on a control: "ON/OFF" (or "AP"), "ALT", "NAV", "APR", "REV",
// "PUSH" (the knob pushed: HDG/STB), "DISC" (the yoke's AP DISC switch),
// "GNSS" (the GPS steering switch), and "TURN+", "TURN-" to turn the knob
// one click.
func (a *AP) Press(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.presses++
	in := a.in
	switch k := strings.ToUpper(key); k {
	case "ON/OFF", "ONOFF", "AP":
		// engages the roll axis in STB once RDY is lit; when operating,
		// disengages and cancels every annunciation (AFMS 4-1 item 3)
		if a.ap {
			a.disengage()
		} else {
			a.engage(in)
		}
	case "DISC":
		a.disengage() // POH 3.4
	case "ALT":
		// alternately engages and disengages altitude hold, which needs a
		// roll mode engaged first (so not STB), and holds the altitude when
		// engaged (POH 1.4.2, 3.1.6)
		switch {
		case a.alt:
			a.alt = false
		case a.ap && a.mode != STB && in.AirOK:
			a.alt, a.altRef, a.altAt, a.pitBase = true, in.Alt, in.Now, in.Pitch
		}
	case "GNSS", "GPSS":
		a.gnss = !a.gnss
	case "PUSH", "HDG/STB":
		// STB and HDG alternate; from NAV, APR or REV the push goes to HDG
		// (POH 1.4.1; AFMS 4-1 item 6)
		if !a.ap {
			return
		}
		if a.mode == HDG {
			a.setMode(STB)
		} else {
			a.setMode(HDG)
		}
	case NAV, APR, REV:
		if a.ap {
			a.setMode(k)
		}
	case STB, HDG:
		if a.ap {
			a.setMode(k)
		}
	case "TURN+":
		a.turnKnob(1)
	case "TURN-":
		a.turnKnob(-1)
	}
}

// Head presses the controls a control head asks for: changed are the mode
// keys worked on it, and modes the modes it now shows (labels.APMode*).
// Heads see STB as AP off, as the aircraft's displays do, so AP asked for in
// STB leaves it on. HDG off is the knob's push back to STB. NAV and APR
// pressed again stay, as on the programmer. The unit has no flight
// director, VS or IAS mode.
func (a *AP) Head(changed, modes uint16) {
	press := func(bit uint16, key string, want func(on bool, s Status) bool) {
		if changed&bit != 0 && want(modes&bit != 0, a.now()) {
			a.Press(key)
		}
	}
	press(labels.APModeMaster, "AP", func(on bool, s Status) bool { return on != s.AP })
	press(labels.APModeHDG, "PUSH", func(on bool, s Status) bool { return on != (s.Mode == HDG) })
	press(labels.APModeNAV, NAV, func(_ bool, s Status) bool { return s.Mode != NAV })
	press(labels.APModeAPR, APR, func(_ bool, s Status) bool { return s.Mode != APR })
	press(labels.APModeALT, "ALT", func(on bool, s Status) bool { return on != s.ALT })
}

func (a *AP) now() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.status()
}

func (a *AP) setMode(m string) {
	if m == NAV && a.mode != NAV {
		a.navSeen = false
	}
	switch {
	case m == STB:
		a.alt = false // standby holds nothing
	case a.mode == STB:
		// the servos take hold now, from the bank the aircraft has
		a.engAt, a.bank, a.pitch = a.in.Now, a.in.Bank, a.in.Pitch
	}
	a.mode = m
}

// axes is what the servos drive: the roll axis in a roll mode, and the
// pitch axis in altitude hold. In STB they drive nothing. The handbook's STB
// is a stabilizer that holds the wings level and turns with the knob (POH
// 3.1.1); the user wants a standby that leaves the ailerons alone
// (2026-12-22).
func (a *AP) axes() uint8 {
	switch {
	case !a.ap || a.mode == STB:
		return 0
	case a.alt:
		return labels.AxisRoll | labels.AxisPitch
	}
	return labels.AxisRoll
}

// Knob turns "TURN" n clicks, clockwise (right) positive. The knob stays
// where it is turned. It commands nothing: on the unit it turns the aircraft
// in STB (POH 3.1.1), which is a standby here (axes).
func (a *AP) Knob(name string, n int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if strings.ToUpper(name) == "TURN" {
		a.presses++
		a.turnKnob(n)
	}
}

func (a *AP) turnKnob(n int) { a.turn = max(-TurnClicks, min(TurnClicks, a.turn+n)) }

func (a *AP) ready(in Inputs) bool { return in.AttOK && in.Servo.OK && in.Servo.Supported }

// engage turns the autopilot on in STB (POH 1.4.1), which drives nothing
// until a mode is selected. The AP can't be engaged unless RDY is lit (AFMS
// 4-1).
func (a *AP) engage(in Inputs) {
	if !a.ready(in) {
		return
	}
	a.ap, a.engAt, a.mode = true, in.Now, STB
	a.bank, a.pitch = in.Bank, in.Pitch
}

// disengage lets go of both axes and cancels the annunciations.
func (a *AP) disengage() { a.ap, a.alt = false, false }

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
	if cmd.Engage = a.axes(); cmd.Engage != 0 {
		bank := a.lateral(in, dt)
		a.bank = toward(a.bank, bank, a.cfg.MaxRollRate*dt)
		if a.alt {
			a.pitch = toward(a.pitch, a.vertical(in, dt), a.cfg.MaxPitchRate*dt)
		} else {
			a.pitch = in.Pitch
		}
	} else {
		a.bank, a.pitch = in.Bank, in.Pitch
	}
	a.trimPrompt(in)
	cmd.BankDeg, cmd.PitchDeg = float32(a.bank), float32(a.pitch)
	cmd.MaxRollRate, cmd.MaxPitchRate = float32(a.cfg.MaxRollRate), float32(a.cfg.MaxPitchRate)
	return cmd, a.status()
}

// monitor lets go when the servos fail or the attitude is lost, as the
// unit disconnects on a low gyro RPM (AFMS 4-1). The handbook gives no
// annunciation for it: everything goes out.
func (a *AP) monitor(in Inputs) {
	if !a.ap {
		return
	}
	if in.Standby {
		a.engAt = in.Now // the servos' grace starts when this unit takes over
		return
	}
	want := a.axes()
	since := a.engAt
	if a.alt && a.altAt.After(since) {
		since = a.altAt
	}
	switch {
	case !in.AttOK:
		a.disengage()
	case want == 0:
		// STB: the servos are released, so nothing of theirs can fail it
	case in.Servo.OK && in.Servo.Fault != labels.ServoOK && in.Now.Sub(a.engAt) > servoGrace:
		a.disengage()
	case (!in.Servo.OK || in.Servo.Engaged&want != want) && in.Now.Sub(since) > servoGrace:
		a.disengage()
	}
	if a.alt && !in.AirOK {
		a.alt = false
	}
}

// trimPrompt keeps the time the elevator load has been over the threshold
// one way (POH 3.1.7).
func (a *AP) trimPrompt(in Inputs) {
	dir := 0
	if a.alt && in.Servo.OK {
		switch {
		case in.Servo.Load > a.cfg.TrimLoad:
			dir = 1
		case in.Servo.Load < -a.cfg.TrimLoad:
			dir = -1
		}
	}
	if dir != a.trimDir {
		a.trimDir, a.trimSince = dir, in.Now
	}
}

// maxBank is the bank for the largest turn rate at this speed (POH 4.1).
func (a *AP) maxBank(in Inputs) float64 {
	tas := in.TAS
	if tas < 40 {
		tas = math.Max(in.IAS, 60)
	}
	return math.Atan(a.cfg.TurnRate*3*tas/1091) * 180 / math.Pi
}

// hdgGain is degrees of bank per degree of heading or track error.
const hdgGain = 1.5

func (a *AP) lateral(in Inputs, dt float64) float64 {
	maxBank := a.maxBank(in)
	track := in.Heading
	if in.TrackOK {
		track = in.Track
	}
	switch a.mode {
	case HDG:
		if a.gnss {
			// GPSS: the steering of the GPS in place of the heading bug,
			// flown in HDG mode, with turn anticipation (AFMS 4-3, GPS
			// tracking). With no steering (no flight plan) the wings stay
			// level.
			s := in.Steer
			if !s.OK {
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
	case NAV, APR, REV:
		if !in.CDI.Valid {
			a.navSeen = false
			return 0
		}
		dev, gain := in.CDI.Dev, a.cfg.AprGain
		if a.mode == NAV {
			if !a.navSeen {
				a.navDev, a.navSeen = dev, true
			}
			a.navDev += (dev - a.navDev) * math.Min(1, dt/a.cfg.NavSmooth)
			dev, gain = a.navDev, a.cfg.NavGain
		}
		want := in.CDI.Course + clamp(dev*gain, a.cfg.MaxIntercept)
		if a.mode == REV {
			// the back course, or the front course outbound: the
			// reciprocal of the front course, with the needle's sensing
			// reversed (AFMS 4-1 item 7, 4-3)
			want = in.CDI.Course + 180 - clamp(dev*gain, a.cfg.MaxIntercept)
		}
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
// feet, at most altMaxVS. The pitch follows that vertical speed. The
// handbook limits the pitch axis to 0.6 g (POH 4.2), far more than this
// asks for.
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
	s := Status{AP: a.ap, Mode: a.mode, Turn: a.turn, ALT: a.alt, AltRef: a.altRef, GNSS: a.gnss,
		RDY: a.ready(a.in), BankCmd: a.bank}
	if a.trimDir != 0 {
		held := a.in.Now.Sub(a.trimSince)
		on := held >= trimOn
		s.TrimUp, s.TrimDn = on && a.trimDir > 0, on && a.trimDir < 0
		s.TrimFlash = held >= trimOn+trimFlash
	}
	return s
}

// State is the AFCS_STATE for status, a display's view of the autopilot:
// off in STB, where it flies nothing, HDG is HDG (GPS with the GNSS switch
// on), NAV is NAV, APR and REV are approaches (VAPP), and altitude hold is
// ALT. There is no flight director.
func (s Status) State() labels.AFCSStateRec {
	r := labels.AFCSStateRec{AP: s.AP && s.Mode != STB}
	if r.AP {
		switch s.Mode {
		case HDG:
			r.LatActive = "HDG"
			if s.GNSS {
				r.LatActive = "GPS"
			}
		case NAV:
			r.LatActive = "NAV"
		case APR, REV:
			r.LatActive = "VAPP"
		}
		if s.ALT {
			r.VertActive, r.SelAltFt = "ALT", int32(math.Round(s.AltRef))
		}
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
