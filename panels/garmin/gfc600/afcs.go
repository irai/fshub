package gfc600

import (
	"math"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus/labels"
)

// Config holds the numbers the pilot's guide leaves to the aircraft's
// flight manual supplement (PG 2.2, "pertinent manual"), with defaults for
// a light single.
type Config struct {
	MaxBank        float64 // FD bank limit in HDG and NAV, degrees
	RolHold        float64 // ROL holds at most this bank (PG 2.5: 20°)
	RolLevel       float64 // ROL rolls level below this bank (PG 2.5: 6°)
	MaxPitchUp     float64 // FD pitch limits, degrees
	MaxPitchDown   float64
	MaxVS          float64 // VS reference range, fpm
	MinIAS         float64 // IAS reference range, kt
	MaxIAS         float64
	AltWheelMax    float64 // ALT reference may move this far from the aircraft, ft (PG 2.3: 200 ft)
	EngagePitch    float64 // engagement limits (PG 2.1: ±50° pitch, ±75° roll)
	EngageBank     float64
	MaxRollRate    float64 // FD roll rate, deg/s
	MaxPitchRate   float64 // FD pitch rate, deg/s
	YawDamper      bool    // a yaw servo is installed
	FlashFor       time.Duration
	ManualAlertFor time.Duration
}

// DefaultConfig is for a light single.
func DefaultConfig() Config {
	return Config{MaxBank: 25, RolHold: 20, RolLevel: 6, MaxPitchUp: 15, MaxPitchDown: 10,
		MaxVS: 2000, MinIAS: 60, MaxIAS: 200, AltWheelMax: 200, EngagePitch: 50, EngageBank: 75,
		MaxRollRate: 5, MaxPitchRate: 2, YawDamper: true,
		FlashFor: 10 * time.Second, ManualAlertFor: 5 * time.Second}
}

// Lateral and vertical modes, as the controller shows them.
const (
	ROL  = "ROL"
	HDG  = "HDG"
	NAV  = "NAV" // shown as the nav source: GPS, VOR or LOC
	LVL  = "LVL"
	PIT  = "PIT"
	ALT  = "ALT"
	ALTS = "ALTS"
	VS   = "VS"
	IAS  = "IAS"
	GS   = "GS"   // glideslope (ILS), with LOC approach
	GP   = "GP"   // GPS glidepath, with GPS approach
	VAPP = "VAPP" // VOR approach: NAV on a VOR selected with APR
)

// Inputs is what the flight control system reads each step.
type Inputs struct {
	Now time.Time

	AttOK                bool
	Pitch, Bank, Heading float64 // degrees, heading magnetic
	AirOK                bool
	IAS, TAS, Alt, VS    float64
	BugOK                bool
	HeadingBug           float64
	SelAltOK             bool
	SelAlt               float64
	PosOK                bool
	Lat, Lon             float64 // GPS position, to see a move (movedTo)
	Nav                  NavInput
	Servo                ServoInput
	// Standby: another flight control system flies the AP system. This one
	// shows what that one does, and changes no mode by itself.
	Standby bool
}

// NavInput is the selected nav source (CDI_SOURCE) as the autopilot needs
// it.
type NavInput struct {
	Source string // "GPS", "VOR", "LOC"; "" with no source
	ID     string // changes when the source or the frequency changes
	Valid  bool
	Course float64 // desired track or selected course, magnetic
	// Steer is the GPS roll steering course, when SteerOK: the course along
	// the path the navigator wants flown here, which turns through a
	// fly-by turn, a hold or a procedure turn. SteerDev is the deviation
	// from that path, in CDI full scales, positive when the path is to the
	// right. The CDI (Dev) stays on the leg's course: in a hold it shows
	// the inbound course while the path goes round the racetrack.
	Steer    float64
	SteerDev float64
	SteerOK  bool
	// TurnRate is the turn rate of the steered path a roll-in time ahead,
	// degrees per second, positive to the right, when TurnRateOK
	// (GPS_STEERING, protocol 1.10): the turn to be rolling into now.
	// Without it the turn rate is taken from how Steer changes, which only
	// starts to roll in once the path has started to turn.
	TurnRate   float64
	TurnRateOK bool
	// Dev is the course deviation in CDI full scales, positive when the
	// course is to the right.
	Dev float64
	// ScaleNM is the CDI full scale in NM on GPS, 0 when not known (VOR
	// and LOC, whose scale is an angle).
	ScaleNM float64
	TrackOK bool
	Track   float64 // ground track, magnetic
	GSKt    float64 // ground speed, 0 if unknown
	// Susp: the navigator's automatic sequencing is suspended (SUSP).
	Susp bool
	// Vertical deviation for GP and GS: VDevFt is the height above the
	// glidepath or glideslope (positive above), VFullFt its full scale and
	// VAngle the path angle, degrees.
	VOK     bool
	VDevFt  float64
	VFullFt float64
	VAngle  float64
}

// ServoInput is SERVO_STATUS.
type ServoInput struct {
	OK        bool // a status arrived recently
	Supported bool
	Engaged   uint8
	Fault     uint8
	Load      float64 // elevator the trim has not taken
}

// Output is what one step produces.
type Output struct {
	Servo labels.ServoCmdRec
	State labels.AFCSStateRec
	// SyncBug asks for the heading bug to be set to BugTo, degrees
	// magnetic: after a move, so HDG holds the heading moved to (afterMove).
	SyncBug bool
	BugTo   float64
}

// servoGrace is how long the servos may take to report engaged.
const servoGrace = 1500 * time.Millisecond

// AFCS is the GFC 600 mode logic and flight director. Its methods are safe
// for concurrent use.
type AFCS struct {
	cfg Config

	mu sync.Mutex
	in Inputs // the latest inputs, for references taken on a key press
	// presses counts the controls worked, for the settings shared with
	// other types of autopilot (apshare.go)
	presses uint64
	ap, fd  bool
	yd      bool
	cws     bool
	engAt   time.Time
	// servoOut is when the servos stopped holding roll and pitch with the
	// AP engaged (zero while they hold)
	servoOut time.Time
	lat      string
	latArm   string // NAV armed
	navSrc   string // the source NAV was selected on
	navID    string
	apr      bool // NAV was selected with APR: an approach mode (PG 2.5)
	vert     string
	vertArm  string // GS or GP armed (PG 2.3)
	altsArm  bool
	altArm   bool

	rolRef, pitRef, vsRef, iasRef, altRef float64
	altsTarget, altsVS                    float64
	pitBase                               float64 // VS and IAS pitch integrator
	iasPrev, iasRate                      float64
	hdgErr, bugPrev, hdgPrev              float64 // HDG unwrapped error (PG 2.5)
	bugSeen                               bool
	steerPrev, steerRate                  float64 // GPS steering course and how fast it turns, deg/s
	steerSeen                             bool

	fdBank, fdPitch  float64
	last             time.Time
	altPrev          float64   // altitude at altPrevAt, to see a move (movedTo)
	altPrevAt        time.Time // zero: no altitude yet
	latPrev, lonPrev float64   // position at posPrevAt
	posPrevAt        time.Time // zero: no position yet
	moveUntil        time.Time // after a move, until when AP is engaged in HDG and ALT
	syncBug          bool      // Output.SyncBug
	bugTo            float64

	alert       string
	alertLevel  uint8
	alertUntil  time.Time // zero: until acknowledged
	latFlash    time.Time
	latFlashes  uint32 // counts the flashes, as vertFlashes, for the other GFCs (share.go)
	vertFlashes uint32
	vertFlash   time.Time
	keyMsg      string
	keyMsgUntil time.Time
	airFailed   bool
}

// New returns a flight control system with FD and AP off.
func New(cfg Config) *AFCS { return &AFCS{cfg: cfg} }

// Engaged reports whether the autopilot is engaged.
func (a *AFCS) Engaged() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ap
}

// Ready reports whether the autopilot can engage: attitude is valid and
// the servos are there.
func (a *AFCS) Ready() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.in.AttOK && a.servoReady(a.in)
}

// LastInputs returns the inputs of the latest step.
func (a *AFCS) LastInputs() Inputs {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.in
}

// Modes returns the active lateral and vertical modes ("" with the FD off).
func (a *AFCS) Modes() (lat, vert string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.latText(), a.vert
}

func (a *AFCS) latText() string {
	if a.lat == NAV {
		return a.navSrcFor()
	}
	return a.lat
}

// Press acts on a key of the GMC 605 (PG 1.4) or the yoke: "AP", "FD",
// "YD", "LVL", "HDG", "NAV", "APR", "BC", "VNV", "ALT", "VS", "IAS",
// "DISC" (AP DISC / TRIM INT) and "CWS". UP and DN turn the wheel one
// click.
func (a *AFCS) Press(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.presses++
	in := a.in
	switch strings.ToUpper(key) {
	case "AP":
		switch {
		case a.ap:
			a.disconnect(false)
		case a.alert != "" && a.alertLevel == labels.AlertWarning:
			a.clearAlert() // the first press acknowledges an abnormal disconnect
		default:
			a.engage(in, false)
		}
	case "FD":
		switch {
		case a.ap: // disabled while the AP is engaged (PG 1.4)
		case a.fd:
			a.fdOff()
		default:
			a.fdOn(in)
		}
	case "YD":
		switch {
		case !a.cfg.YawDamper:
			a.keyMessage("DISABLD KEY", in.Now)
		case a.yd:
			a.yd = false
		case a.servoReady(in):
			a.yd = true
		}
	case "LVL":
		if !a.ap {
			a.engage(in, true)
			return
		}
		a.setLVL()
	case "HDG":
		if a.lat == HDG {
			a.setROL(in, false)
			return
		}
		if !in.BugOK || !a.ensureFD(in) {
			return
		}
		a.setLat(HDG, in.Now, false)
		a.bugSeen = false // the turn starts the short way
	case "NAV", "APR":
		apr := strings.ToUpper(key) == "APR"
		if (a.lat == NAV || a.latArm == NAV) && a.apr == apr {
			// the same key again deselects the mode
			a.cancelNav(in)
			return
		}
		a.selectNav(in, apr)
	case "BC", "VNV":
		a.keyMessage("DISABLD KEY", in.Now) // not in this version
	case "ALT":
		if a.vert == ALT {
			a.setPIT(in, false)
			return
		}
		if !in.AirOK || !a.ensureFD(in) {
			return
		}
		a.setVert(ALT, in.Now, false)
		a.altRef = math.Round(in.Alt/10) * 10
	case "VS":
		if a.vert == VS {
			a.setPIT(in, false)
			return
		}
		if !in.AirOK || !a.ensureFD(in) {
			return
		}
		a.setVert(VS, in.Now, false)
		a.vsRef = clamp(math.Round(in.VS/100)*100, a.cfg.MaxVS)
	case "IAS":
		if a.vert == IAS {
			a.setPIT(in, false)
			return
		}
		if !in.AirOK || !a.ensureFD(in) {
			return
		}
		a.setVert(IAS, in.Now, false)
		a.iasRef = math.Max(a.cfg.MinIAS, math.Min(a.cfg.MaxIAS, math.Round(in.IAS)))
	case "DISC":
		switch {
		case a.ap:
			a.disconnect(false)
			a.yd = false // AP DISC also disengages the YD (PG 2.2)
		case a.yd:
			a.yd = false
		default:
			a.clearAlert()
		}
	case "CWS":
		if !a.ap {
			return
		}
		a.cws = !a.cws
		if !a.cws {
			a.resync(in)
		}
	case "UP":
		a.wheel(1)
	case "DN", "DOWN":
		a.wheel(-1)
	}
}

// selectNav selects NAV, or APR with apr, on the nav source.
func (a *AFCS) selectNav(in Inputs, apr bool) {
	if !in.Nav.Valid || !a.ensureFD(in) {
		return
	}
	// NAV after APR cancels GS and GP (PG 1.4); APR after NAV turns
	// the navigation mode into the approach mode
	a.vertArm = ""
	if !apr && (a.vert == GS || a.vert == GP) {
		a.setPIT(in, false)
	}
	a.navSrc, a.navID, a.apr = in.Nav.Source, in.Nav.ID, apr
	// CDI under half scale captures at once, else NAV arms (PG 2.5)
	if a.lat == NAV || math.Abs(in.Nav.Dev) < 0.5 && a.locCaptureOK(in) {
		a.setLat(NAV, in.Now, false)
	} else {
		a.latArm = NAV
	}
	if apr {
		// GPS approach arms GP, LOC approach arms GS (PG 2.3, 2.5)
		switch in.Nav.Source {
		case "GPS":
			a.vertArm = GP
		case "LOC":
			a.vertArm = GS
		}
	}
}

// cancelNav deselects NAV or APR, armed or active, with the GS or GP that
// came with it: the lateral mode rolls wings level in ROL and the
// vertical mode goes to PIT.
func (a *AFCS) cancelNav(in Inputs) {
	a.latArm, a.vertArm = "", ""
	if a.lat == NAV {
		a.setROL(in, false)
	}
	if a.vert == GS || a.vert == GP {
		a.setPIT(in, false)
	}
	a.apr = false
}

// locCaptureOK: a localizer is not captured with the heading more than
// 105° from its course (PG 2.5).
func (a *AFCS) locCaptureOK(in Inputs) bool {
	return in.Nav.Source != "LOC" || math.Abs(norm180(in.Heading-in.Nav.Course)) <= 105
}

// Wheel turns the NOSE UP/DN wheel n clicks, up positive.
func (a *AFCS) Wheel(n int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.presses++
	a.wheel(n)
}

// wheel changes the vertical reference in PIT, VS, IAS and ALT only
// (PG 2.3).
func (a *AFCS) wheel(n int) {
	switch a.vert {
	case PIT:
		a.pitRef = math.Max(-a.cfg.MaxPitchDown, math.Min(a.cfg.MaxPitchUp, a.pitRef+0.5*float64(n)))
	case VS:
		a.vsRef = clamp(a.vsRef+100*float64(n), a.cfg.MaxVS)
	case IAS:
		// nose up slows down (PG 2.3)
		a.iasRef = math.Max(a.cfg.MinIAS, math.Min(a.cfg.MaxIAS, a.iasRef-float64(n)))
	case ALT:
		ref := a.altRef + 10*float64(n)
		a.altRef = math.Max(a.in.Alt-a.cfg.AltWheelMax, math.Min(a.in.Alt+a.cfg.AltWheelMax, ref))
	}
}

func (a *AFCS) keyMessage(m string, now time.Time) {
	a.keyMsg, a.keyMsgUntil = m, now.Add(3*time.Second)
}

func (a *AFCS) servoReady(in Inputs) bool {
	return in.Servo.OK && in.Servo.Supported
}

// engage engages the AP: in the FD modes, PIT and ROL with the FD off, or
// LVL (PG 2.1).
func (a *AFCS) engage(in Inputs, lvl bool) {
	if !in.AttOK || math.Abs(in.Pitch) > a.cfg.EngagePitch || math.Abs(in.Bank) > a.cfg.EngageBank {
		return
	}
	if !a.servoReady(in) {
		a.keyMessage("AP FAIL", in.Now)
		return
	}
	if !a.fd {
		a.fdOn(in)
	}
	a.ap, a.cws, a.engAt = true, false, in.Now
	a.clearAlert()
	if a.cfg.YawDamper {
		a.yd = true
	}
	if lvl {
		a.setLVL()
	}
}

// disconnect disengages the AP. The FD stays on in its modes.
func (a *AFCS) disconnect(abnormal bool) {
	a.ap, a.cws = false, false
	a.alert = "AP"
	if abnormal {
		// flashes red until acknowledged (PG 2.1)
		a.alertLevel, a.alertUntil = labels.AlertWarning, time.Time{}
		a.yd = false
	} else {
		a.alertLevel, a.alertUntil = labels.AlertCaution, a.in.Now.Add(a.cfg.ManualAlertFor)
	}
}

func (a *AFCS) clearAlert() { a.alert, a.alertLevel, a.alertUntil = "", labels.AlertNone, time.Time{} }

func (a *AFCS) fdOn(in Inputs) bool {
	if !in.AttOK {
		return false
	}
	a.fd = true
	a.fdBank, a.fdPitch = in.Bank, in.Pitch
	a.setROL(in, false)
	a.setPIT(in, false)
	a.latFlash, a.vertFlash = time.Time{}, time.Time{}
	return true
}

// ensureFD turns the FD on (in PIT and ROL) for a mode key pressed with it
// off.
func (a *AFCS) ensureFD(in Inputs) bool {
	if a.fd {
		return true
	}
	return a.fdOn(in)
}

func (a *AFCS) fdOff() {
	a.fd = false
	a.lat, a.latArm, a.vert, a.vertArm, a.apr = "", "", "", "", false
	a.altsArm, a.altArm = false, false
}

func (a *AFCS) setLat(m string, now time.Time, flash bool) {
	if a.lat == LVL && m != LVL {
		a.vert = ""
		a.setPIT(a.in, false)
	}
	a.lat = m
	if m == NAV {
		a.latArm = ""
	} else if a.latArm == "" {
		a.apr = false
	}
	a.latFlash = time.Time{}
	if flash {
		a.latFlash = now.Add(a.cfg.FlashFor)
		a.latFlashes++
	}
}

// setROL selects ROL. From a reversion it rolls wings level (PG 2.5);
// otherwise it holds the bank: level below 6°, at most 20°.
func (a *AFCS) setROL(in Inputs, reversion bool) {
	a.setLat(ROL, in.Now, reversion)
	a.rolRef = 0
	if !reversion {
		a.rolRef = rolRef(in.Bank, a.cfg)
	}
}

func rolRef(bank float64, cfg Config) float64 {
	switch b := math.Abs(bank); {
	case b < cfg.RolLevel:
		return 0
	case b > cfg.RolHold:
		return math.Copysign(cfg.RolHold, bank)
	default:
		return bank
	}
}

func (a *AFCS) setVert(m string, now time.Time, flash bool) {
	if a.vert == LVL && m != LVL {
		a.lat = ""
		a.setROL(a.in, false)
	}
	a.vert = m
	a.pitBase = a.in.Pitch
	a.altArm = m == ALTS
	// ALTS arms with PIT, VS and IAS (PG 2.3)
	a.altsArm = m == PIT || m == VS || m == IAS
	a.vertFlash = time.Time{}
	if flash {
		a.vertFlash = now.Add(a.cfg.FlashFor)
		a.vertFlashes++
	}
}

func (a *AFCS) setPIT(in Inputs, reversion bool) {
	a.setVert(PIT, in.Now, reversion)
	a.pitRef = math.Max(-a.cfg.MaxPitchDown, math.Min(a.cfg.MaxPitchUp, in.Pitch))
}

// setLVL clears every mode for LVL/LVL (PG 2.3).
func (a *AFCS) setLVL() {
	a.lat, a.vert, a.latArm, a.vertArm, a.apr = LVL, LVL, "", "", false
	a.altsArm, a.altArm = false, false
	a.pitBase = a.in.Pitch
	a.latFlash, a.vertFlash = time.Time{}, time.Time{}
}

// resync takes new references after CWS: what the pilot flew (PG 1.4).
func (a *AFCS) resync(in Inputs) {
	switch a.lat {
	case ROL:
		a.rolRef = rolRef(in.Bank, a.cfg)
	}
	switch a.vert {
	case PIT:
		a.pitRef = in.Pitch
	case VS:
		a.vsRef = clamp(math.Round(in.VS/100)*100, a.cfg.MaxVS)
	case IAS:
		a.iasRef = math.Round(in.IAS)
	case ALT:
		a.altRef = math.Round(in.Alt/10) * 10
	}
	a.pitBase = in.Pitch
}

// Altitude and position changes no aircraft makes: more than moveJumpFt
// plus moveMaxFPS for each second since the last altitude, or more than
// moveJumpNM plus moveMaxNMPS for each second since the last position.
const (
	moveJumpFt  = 500
	moveMaxFPS  = 200 // 12,000 fpm
	moveJumpNM  = 1
	moveMaxNMPS = 0.3 // 1080 kt
)

// After a move, the AP engages in HDG and ALT within moveEngageFor, once
// the heading bug is within moveBugTol of the heading.
const (
	moveEngageFor = 20 * time.Second
	moveBugTol    = 3
)

// movedTo reports whether the aircraft was moved, not flown, since the last
// step: the instructor station put it somewhere else (SIM_POSITION). A real
// aircraft never jumps, so this is not in the guide.
func (a *AFCS) movedTo(in Inputs) bool {
	moved := false
	if in.AirOK {
		if !a.altPrevAt.IsZero() {
			dt := math.Max(0, in.Now.Sub(a.altPrevAt).Seconds())
			moved = math.Abs(in.Alt-a.altPrev) > moveJumpFt+moveMaxFPS*dt
		}
		a.altPrev, a.altPrevAt = in.Alt, in.Now
	}
	if in.PosOK {
		if !a.posPrevAt.IsZero() {
			dt := math.Max(0, in.Now.Sub(a.posPrevAt).Seconds())
			dLat := in.Lat - a.latPrev
			dLon := norm180(in.Lon-a.lonPrev) * math.Cos(in.Lat*math.Pi/180)
			moved = moved || 60*math.Hypot(dLat, dLon) > moveJumpNM+moveMaxNMPS*dt
		}
		a.latPrev, a.lonPrev, a.posPrevAt = in.Lat, in.Lon, in.Now
	}
	return moved
}

// afterMove gives the pilot time after a move: the AP flies on at the
// heading and altitude moved to, in HDG and ALT, until the pilot takes
// over. The modes held before the move would fly back to the old altitude
// (an ALT held from before a move made the AP dive 4000 ft, X-Plane,
// 2026-12-05), and with the AP off the aircraft falls into a spiral dive
// within a minute (same day).
//
// First the heading bug is set to the heading (Output.SyncBug), as the
// pilot does by pushing the HDG knob, so HDG does not turn to the bug set
// before the move. The AP engages once the bug shows the heading and the
// servos answer again: the simulator may send nothing while it loads the
// new place.
func (a *AFCS) afterMove(in Inputs) {
	a.syncBug = false
	if a.moveUntil.IsZero() {
		return
	}
	if in.Now.After(a.moveUntil) {
		a.moveUntil = time.Time{}
		return
	}
	if !in.AttOK || !in.AirOK {
		return
	}
	a.syncBug, a.bugTo = true, math.Mod(math.Round(in.Heading)+360, 360)
	if !in.BugOK || math.Abs(norm180(in.HeadingBug-in.Heading)) > moveBugTol || !a.servoReady(in) {
		return
	}
	if !a.ap {
		a.engage(in, false)
		if !a.ap {
			return // outside the engagement limits: try again next step
		}
	}
	a.setLat(HDG, in.Now, false)
	a.bugSeen = false
	a.setVert(ALT, in.Now, false)
	a.altRef = math.Round(in.Alt/10) * 10
	a.moveUntil, a.syncBug = time.Time{}, false
}

// Step runs the flight control system once.
func (a *AFCS) Step(in Inputs) Output {
	a.mu.Lock()
	defer a.mu.Unlock()
	dt := in.Now.Sub(a.last).Seconds()
	if a.last.IsZero() || dt <= 0 || dt > 0.5 {
		dt = 0.04
	}
	a.last = in.Now
	if in.AirOK {
		if a.iasPrev != 0 {
			a.iasRate += (((in.IAS - a.iasPrev) / dt) - a.iasRate) * math.Min(1, dt/1.0)
		}
		a.iasPrev = in.IAS
	}
	a.in = in
	moved := a.movedTo(in)
	if in.Standby {
		a.standby(in)
	} else {
		a.monitor(in)
		if moved {
			if a.fd {
				a.resync(in) // no mode flies back to where it was
			}
			a.moveUntil = in.Now.Add(moveEngageFor)
		}
		a.afterMove(in)
		if a.fd {
			a.transitions(in)
		}
	}
	var bank, pitch float64
	if a.fd {
		bank, pitch = a.lateral(in, dt), a.vertical(in, dt)
		a.fdBank = toward(a.fdBank, bank, a.cfg.MaxRollRate*dt)
		a.fdPitch = toward(a.fdPitch, pitch, a.cfg.MaxPitchRate*dt)
	} else {
		a.fdBank, a.fdPitch = in.Bank, in.Pitch
	}
	return Output{Servo: a.servoCmd(), State: a.state(in.Now), SyncBug: a.syncBug, BugTo: a.bugTo}
}

// monitor disconnects or reverts modes when what they need fails (PG 2.1).
func (a *AFCS) monitor(in Inputs) {
	// the servos must hold roll and pitch. They get servoGrace from the
	// engagement. A fault they report, or no servos at all, disconnects at
	// once after that. Servos that let go with no fault get servoGrace
	// again from the moment they stop: that is the gateway moving AP 1 to
	// another GFC of the system (panels/avsys), and the servos engage again
	// for it.
	servoFault := !in.Servo.OK || in.Servo.Fault != labels.ServoOK
	servosOut := a.ap && !a.cws &&
		(servoFault || in.Servo.Engaged&(labels.AxisRoll|labels.AxisPitch) != labels.AxisRoll|labels.AxisPitch)
	if !servosOut || servoFault {
		a.servoOut = time.Time{}
	} else if a.servoOut.IsZero() {
		a.servoOut = in.Now
	}
	if a.ap {
		since := a.servoOut
		if a.engAt.After(since) {
			since = a.engAt
		}
		switch {
		case !in.AttOK, math.Abs(in.Pitch) > a.cfg.EngagePitch, math.Abs(in.Bank) > a.cfg.EngageBank:
			a.disconnect(true)
		case servosOut && in.Now.Sub(since) > servoGrace:
			a.disconnect(true)
		}
	}
	if a.yd && a.cfg.YawDamper && in.Servo.OK && in.Servo.Fault != labels.ServoOK {
		a.yd = false
	}
	if a.fd && !in.AttOK {
		a.fdOff() // no attitude: no FD (PG 2.1)
		return
	}
	if !a.fd {
		return
	}
	if a.alert != "" && !a.alertUntil.IsZero() && in.Now.After(a.alertUntil) {
		a.clearAlert()
	}
	// air data lost: vertical modes that need it revert to PIT
	a.airFailed = !in.AirOK
	if !in.AirOK {
		switch a.vert {
		case ALT, ALTS, VS, IAS:
			a.setPIT(in, true)
		case LVL:
			a.lat = ROL
			a.setPIT(in, true)
		}
		a.altsArm, a.altArm = false, false
	}
	// nav source changed or lost: NAV reverts to ROL wings level (PG 2.5)
	if a.lat == NAV || a.latArm == NAV {
		if !in.Nav.Valid || in.Nav.ID != a.navID {
			a.latArm, a.vertArm = "", ""
			if a.lat == NAV {
				a.setROL(in, true)
			}
		}
	}
	// GS and GP need their approach mode and a valid deviation; without
	// them the vertical mode reverts to PIT (PG 2.3)
	if a.vert == GS || a.vert == GP {
		if a.lat != NAV || !a.apr || !in.Nav.VOK {
			a.setPIT(in, true)
		}
	}
	if a.vertArm != "" && a.lat != NAV && a.latArm != NAV {
		a.vertArm = ""
	}
	if a.lat == HDG && !in.BugOK {
		a.setROL(in, true)
	}
}

// transitions moves armed modes to active.
func (a *AFCS) transitions(in Inputs) {
	if a.latArm == NAV && in.Nav.Valid && math.Abs(in.Nav.Dev) < 0.5 && a.locCaptureOK(in) {
		a.setLat(NAV, in.Now, true)
	}
	// GS once LOC is active; GP with GPS active, valid deviation, the CDI
	// under full scale and no SUSP, on reaching the path (PG 2.3)
	if a.vertArm != "" && a.lat == NAV && in.Nav.VOK && in.Nav.VFullFt > 0 {
		ok := math.Abs(in.Nav.VDevFt) <= gpCapture*in.Nav.VFullFt
		if a.vertArm == GP {
			ok = ok && math.Abs(in.Nav.Dev) < 1 && !in.Nav.Susp
		}
		if ok {
			m := a.vertArm
			a.setVert(m, in.Now, true)
			a.vertArm = ""
		}
	}
	if a.vert == GS || a.vert == GP {
		return // the selected altitude is not captured on the glidepath
	}
	if !in.SelAltOK || !in.AirOK {
		if a.vert == ALTS {
			a.setPIT(in, true)
		}
		return
	}
	switch {
	case a.altsArm && (a.vert == PIT || a.vert == VS || a.vert == IAS):
		err := in.SelAlt - in.Alt
		toward := err*in.VS > 0
		if toward && math.Abs(err) <= captureDistance(in.VS) {
			a.setVert(ALTS, in.Now, true)
			a.altsTarget, a.altsVS = in.SelAlt, math.Max(math.Abs(in.VS), 200)
		}
	case a.vert == ALTS:
		if math.Abs(in.SelAlt-a.altsTarget) > 1 {
			// selected altitude changed during the capture: PIT, ALTS armed
			// for the new one (PG 2.3)
			a.setPIT(in, true)
			return
		}
		if math.Abs(in.SelAlt-in.Alt) < 50 {
			a.setVert(ALT, in.Now, true)
			a.altRef = in.SelAlt
		}
	}
}

// Vertical law gains.
const (
	// Altitude capture and hold (ALTS, ALT): the commanded vertical speed
	// falls at a steady rate as the altitude nears, VS = √(2·decel·h), the
	// way a pilot levels off, and in the last few feet in proportion to
	// the feet to go. A plain proportional law (VS = k·h) leaves an
	// exponential tail: in MSFS the last 50 ft took 20 s.
	levelDecel = 60.0  // fpm per second (about 0.03 g)
	levelLin   = 15.0  // fpm per foot in the last feet (a 4 s time constant)
	altMaxVS   = 700.0 // ALT: largest correction, fpm
	// captureLead adds to the distance the profile needs, for the time the
	// aircraft takes to start following it.
	captureLead = 1.25

	// VS: the pitch change that gives a VS change at this speed
	// (1° of flight path is TAS·1.77 fpm), and an integrator for the trim
	// pitch.
	vsP  = 0.8 // of the flight path change
	vsTi = 4.0 // integrator time constant, s

	// GS and GP: capture within this part of full scale, then fly the
	// path's vertical speed (ground speed × tan(angle)) corrected by
	// gpGain fpm per foot off the path, at most gpMaxCorr. The guide gives
	// no numbers.
	gpCapture = 0.25
	gpGain    = 3.0
	gpMaxCorr = 600.0

	iasP    = 0.4 // deg of pitch per kt of IAS error
	iasI    = 0.04
	iasD    = 2.0 // deg of pitch per kt/s of speed change
	hdgGain = 1.5 // deg of bank per degree of heading or track error
	// GPS roll steering: the steering course turns along a curved path, and
	// the bank that flies that turn is commanded at once: the navigator's
	// turn rate ahead, or else how fast the course turns (steerSmooth, s,
	// smooths that rate, which arrives in steps). A change of more than
	// steerJump in one step is a new leg, not a turn.
	steerSmooth  = 1.0
	steerJump    = 3.0
	navGain      = 45.0
	locGain      = 60.0
	interceptMax = 45.0
	// xtkDamping is the damping of the cross-track loop that xtkGain keeps.
	// Below 1, as the aircraft lags the bank it is given.
	xtkDamping = 0.9
)

// xtkGain is the cross-track gain, degrees of intercept per NM off the
// path, at ground speed gs for gain degrees per CDI full scale of scaleNM:
// at most what keeps the cross-track loop damped (xtkDamping).
//
// The bank, hdgGain times the track error, turns the track toward the
// course at a = hdgGain·1091/gs·π/180 per second. With k degrees of
// intercept per NM, the cross-track answers as a second-order system with
// natural frequency ω = √(hdgGain·k/10833) and damping a/(2ω). On an
// approach the CDI scale narrows to an angle, 0.108 NM 3 NM from the
// threshold, where 60° per full scale is 555°/NM and a damping of 0.4.
// There, 176 ft off the path after a turn asked for a 16° intercept. The
// aircraft went 14° past the final course and across it (X-Plane, YSBK
// RNAV 11C Z, 2026-12-06).
func xtkGain(gain, scaleNM, gs float64) float64 {
	a := hdgGain * 1091 * math.Pi / 180 / gs
	kMax := math.Pow(a/(2*xtkDamping), 2) * 10833 / hdgGain
	return math.Min(gain/scaleNM, kMax)
}

func (a *AFCS) vertical(in Inputs, dt float64) float64 {
	up, down := a.cfg.MaxPitchUp, -a.cfg.MaxPitchDown
	lim := func(v float64) float64 { return math.Max(down, math.Min(up, v)) }
	tas := in.TAS
	if tas < 40 {
		tas = math.Max(in.IAS, 60)
	}
	degPerFPM := 1 / (tas * 1.77) // pitch for a VS change, at this speed
	vsLaw := func(ref float64) float64 {
		err := (ref - in.VS) * degPerFPM
		a.pitBase = lim(a.pitBase + err/vsTi*dt)
		return lim(a.pitBase + vsP*err)
	}
	switch a.vert {
	case PIT:
		return a.pitRef
	case LVL:
		return vsLaw(0)
	case VS:
		return vsLaw(a.vsRef)
	case ALT:
		return vsLaw(levelVS(a.altRef-in.Alt, altMaxVS))
	case ALTS:
		return vsLaw(levelVS(a.altsTarget-in.Alt, a.altsVS))
	case GS, GP:
		return vsLaw(pathVS(in, tas, a.cfg.MaxVS))
	case IAS:
		err := a.iasRef - in.IAS // too slow: pitch down
		a.pitBase = lim(a.pitBase - iasI*err*dt)
		return lim(a.pitBase - iasP*err + iasD*a.iasRate)
	}
	return in.Pitch
}

func (a *AFCS) lateral(in Inputs, dt float64) float64 {
	tas := in.TAS
	if tas < 40 {
		tas = math.Max(in.IAS, 60)
	}
	// standard rate at most (PG 2.5: 3°/s)
	maxBank := math.Min(a.cfg.MaxBank, math.Atan(3*tas/1091)*180/math.Pi)
	if a.lat != NAV {
		a.steerSeen, a.steerRate = false, 0
	}
	switch a.lat {
	case ROL:
		return a.rolRef
	case LVL:
		return 0
	case HDG:
		return clamp(hdgGain*a.headingError(in), maxBank)
	case NAV:
		n := in.Nav
		crs, dev, lead := n.Course, n.Dev, 0.0
		gs := n.GSKt
		if gs < 40 {
			gs = tas
		}
		if n.SteerOK {
			// follow the navigator's path, not the needle: the deviation
			// from the path it steers, and the bank its turn needs now
			// (tan(bank) = ground speed × turn rate / 1091). The track
			// error alone flies a turn late and wide: it needs 11° of error
			// to hold a standard rate turn.
			crs, dev = n.Steer, n.SteerDev
			if d := norm180(n.Steer - a.steerPrev); a.steerSeen && math.Abs(d) < steerJump {
				a.steerRate += (d/dt - a.steerRate) * math.Min(1, dt/steerSmooth)
			}
			a.steerPrev, a.steerSeen = n.Steer, true
			rate := a.steerRate
			if n.TurnRateOK {
				// the navigator's rate ahead: banked where its arc starts,
				// level where it ends
				rate = n.TurnRate
			}
			lead = math.Atan(gs*rate/1091) * 180 / math.Pi
		} else {
			a.steerSeen, a.steerRate = false, 0
		}
		gain := navGain
		if n.Source == "LOC" || a.apr {
			// LOC, and the approach modes: VAPP is more sensitive than VOR
			// navigation (PG 2.5)
			gain = locGain
		}
		corr := dev * gain
		if n.ScaleNM > 0 {
			corr = dev * n.ScaleNM * xtkGain(gain, n.ScaleNM, gs)
		}
		want := crs + clamp(corr, interceptMax)
		track := in.Heading
		if n.TrackOK {
			track = n.Track
		}
		return clamp(lead+hdgGain*norm180(want-track), maxBank)
	}
	return 0
}

// levelVS is the vertical speed toward an altitude togo feet away: a
// steady deceleration (√(120·decel·h) in fpm), in proportion to the feet
// to go near it, at most max.
func levelVS(togo, max float64) float64 {
	h := math.Abs(togo)
	v := math.Min(math.Min(math.Sqrt(120*levelDecel*h), levelLin*h), max)
	return math.Copysign(v, togo)
}

// pathVS is the vertical speed that follows a glidepath or glideslope:
// down the path at the ground speed, plus a correction toward it.
func pathVS(in Inputs, tas, maxVS float64) float64 {
	gs := in.Nav.GSKt
	if gs < 40 {
		gs = tas
	}
	angle := in.Nav.VAngle
	if angle <= 0 || angle > 10 {
		angle = 3
	}
	down := gs * 101.27 * math.Tan(angle*math.Pi/180) // kt to fpm
	return clamp(-down-clamp(gpGain*in.Nav.VDevFt, gpMaxCorr), maxVS)
}

// captureDistance is how far from the selected altitude ALTS starts at a
// vertical speed: where the level-off profile asks for that speed, with a
// lead for the aircraft to follow (PG 2.3 gives no number). It is never
// under 100 ft: ALTS hands over to ALT at 50 ft, and at a slow climb a
// shorter distance showed ALTS for one step only. The profile allows more
// than the present VS there, so starting early does not slow the climb.
func captureDistance(vs float64) float64 {
	v := math.Abs(vs)
	return math.Max(100, captureLead*v*v/(120*levelDecel))
}

// headingError is how far to turn to the bug. With a Garmin PFD the turn
// goes the way the bug was turned, even past 180°, unless it was turned
// more than 330° (PG 2.5). The error is kept unwrapped: it starts as the
// shortest turn when HDG is selected and then follows every movement of
// the bug and of the heading, so a bug wound 270° right is a 270° right
// turn.
func (a *AFCS) headingError(in Inputs) float64 {
	if !a.bugSeen {
		a.hdgErr = norm180(in.HeadingBug - in.Heading)
	} else {
		a.hdgErr += norm180(in.HeadingBug-a.bugPrev) - norm180(in.Heading-a.hdgPrev)
	}
	a.bugPrev, a.hdgPrev, a.bugSeen = in.HeadingBug, in.Heading, true
	if math.Abs(a.hdgErr) > 330 {
		a.hdgErr -= math.Copysign(360, a.hdgErr)
	}
	return a.hdgErr
}

func (a *AFCS) servoCmd() labels.ServoCmdRec {
	var c labels.ServoCmdRec
	if a.ap && !a.cws {
		c.Engage = labels.AxisRoll | labels.AxisPitch | labels.AxisTrim
	}
	if a.yd {
		c.Engage |= labels.AxisYaw
	}
	c.BankDeg, c.PitchDeg = float32(a.fdBank), float32(a.fdPitch)
	c.MaxRollRate, c.MaxPitchRate = float32(a.cfg.MaxRollRate), float32(a.cfg.MaxPitchRate)
	return c
}

func (a *AFCS) state(now time.Time) labels.AFCSStateRec {
	s := labels.AFCSStateRec{AP: a.ap, YD: a.yd, FD: a.fd, Alert: a.alert, AlertLevel: a.alertLevel}
	s.Flash = a.alert != "" && (a.alertLevel == labels.AlertWarning || now.Before(a.alertUntil))
	if a.fd {
		s.LatActive, s.VertActive = a.latText(), a.vert
		if a.latArm == NAV {
			s.LatArmed = a.navSrcFor()
		}
		switch {
		case a.altsArm:
			s.VertArm1 = ALTS
		case a.altArm:
			s.VertArm1 = ALT
		}
		if a.vertArm != "" {
			if s.VertArm1 == "" {
				s.VertArm1 = a.vertArm
			} else {
				s.VertArm2 = a.vertArm
			}
		}
		s.FDBank, s.FDPitch = float32(a.fdBank), float32(a.fdPitch)
		s.LatFlash, s.VertFlash = now.Before(a.latFlash), now.Before(a.vertFlash)
	}
	s.VSRefFPM, s.IASRefKt, s.PitchRefDeg = int32(a.vsRef), float32(a.iasRef), float32(a.pitRef)
	switch a.vert {
	case ALT:
		s.SelAltFt = int32(math.Round(a.altRef))
	case ALTS:
		s.SelAltFt = int32(math.Round(a.altsTarget))
	default:
		if a.in.SelAltOK {
			s.SelAltFt = int32(math.Round(a.in.SelAlt))
		}
	}
	var msgs []string
	if !a.in.Servo.OK || !a.in.Servo.Supported {
		msgs = append(msgs, "AP FAIL")
	}
	if a.airFailed && a.fd {
		msgs = append(msgs, "AIRDATFAIL")
	}
	if a.cws {
		msgs = append(msgs, "CWS ON")
	}
	if a.ap && a.in.Servo.OK {
		switch {
		case a.in.Servo.Load > mistrim:
			msgs = append(msgs, "ELE TRM UP")
		case a.in.Servo.Load < -mistrim:
			msgs = append(msgs, "ELE TRM DN")
		}
	}
	if a.keyMsg != "" && now.Before(a.keyMsgUntil) && (len(msgs) == 0 || msgs[0] != a.keyMsg) {
		msgs = append(msgs, a.keyMsg)
	}
	if len(msgs) > 4 {
		msgs = msgs[:4]
	}
	s.Message = strings.Join(msgs, "\n")
	return s
}

// navSrcFor is the NAV annunciation: the source it was selected on, VAPP
// for a VOR approach (PG 2.5).
func (a *AFCS) navSrcFor() string {
	if a.apr && a.navSrc == "VOR" {
		return VAPP
	}
	return a.navSrc
}

// mistrim is the elevator load the trim has not taken that shows a trim
// message (PG 2.2 gives no number).
const mistrim = 0.15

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
