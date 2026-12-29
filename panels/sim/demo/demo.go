// Package demo is a simulated aircraft that stands in for MSFS or X-Plane,
// so the navigators can be tested with no simulator running. It is an
// fs.FlightSimulatorInterface: the sim panel publishes its state and
// carries out SIM_* commands on it, and the gateway's coupler drives its
// GPS, exactly as with a real simulator.
//
// The flight model is deliberately simple: standard-rate turns, a fixed
// wind, a climb or descent at 1000 fpm and speed changes of 5 kt/s.
//
// The aircraft has no autopilot of its own. fshub's autopilot (the GFC 600)
// is its autopilot: it flies through the servos (controls.go), and the
// aircraft reports its state in AP_STATE (fs.AutopilotDisplay). The heading
// bug, selected altitude, VS and speed are kept as the panels set them.
//
// With no flight control system, the AP_* mode variables steer a test
// pilot instead, like the control panel of a Garmin trainer: HDG flies the
// heading bug, NAV flies the GPS output written by the coupler, ALT holds
// the altitude it was engaged or captured at, VS climbs or descends at the
// selected rate and FLC at the selected airspeed, each capturing the
// selected altitude, and AP on with no mode holds the present altitude.
// With no mode the wings stay level.
//
// The selected altitude and airspeed are targets, as on a real autopilot:
// setting them changes nothing until a mode captures them. The speed comes
// from the power (THROTTLE), as the speed it flies level at; FLC flies the
// selected airspeed instead. The gateway sets these
// variables from the controls of AP 1 (panels/avsys), so those work on the
// demo aircraft as they do on a simulator's own autopilot. The Demo
// Aircraft window (panels/flightctl) flies it by hand instead, through the
// dynamic model (STICK). AP_STATE shows the test pilot's modes only while no flight control system is running, and the test pilot never
// counts as an autopilot that fights the servos. When the servos take the
// controls, the test pilot lets go.
package demo

import (
	"fmt"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
)

// Name is the simulator name the sim panel reports ("sim.DEMO").
const Name = "DEMO"

// Demo wind: 10 kt from 300° true, so drift correction shows.
const (
	WindFromTrue = 300.0
	WindKt       = 10.0
)

// Flight model limits.
const (
	turnRate  = 3.0    // degrees per second (standard rate)
	climbFPM  = 1000.0 // climb and descent rate
	accelKtS  = 5.0    // speed change, knots per second
	minIAS    = 40.0
	maxIAS    = 300.0
	maxAltFt  = 45000.0
	altStepFt = 100.0 // one AP_ALTITUDE detent
	vsStepFPM = 100.0 // one AP_VERTICAL_SPEED detent
	maxVSSel  = 9900.0
	// FullThrottleKt is the speed the demo aircraft flies level at full
	// throttle (THROTTLE 100 %). The Demo Aircraft window's speed
	// moves the throttle with the same scale (flightctl.fullThrottleKt).
	FullThrottleKt = maxIAS
	gainDegNM      = 30.0 // NAV mode: intercept angle per NM of cross-track
	maxIntcpt      = 45.0
)

// Options set the starting state.
type Options struct {
	Start      geo.LatLon
	HeadingMag float64
	IASKt      float64
	AltFt      float64
	// MagVar returns the magnetic variation at a position (nil = 0).
	MagVar func(geo.LatLon) float64
	// TrimPower is how strong the elevator trim is next to the elevator
	// (0 = 1, the same). In MSFS the trim of a light single measured about
	// 2.3 times the elevator (GFC 600 check record, 2026-12-04).
	TrimPower float64
	// RollPower is the roll rate full aileron gives at 120 kt, deg/s (0 =
	// 50), and RollTau the time the roll rate takes to follow the aileron, s
	// (0 = 0.4). In MSFS a light single rolled about 125 deg/s per unit of
	// aileron (GFC 600 check record, 2026-12-04).
	RollPower, RollTau float64
	// ControlDelay is how long a control input takes to reach the
	// surfaces. A real simulator takes a frame or two to send its data and
	// another to take the controls.
	ControlDelay time.Duration
}

// Sim is the demo aircraft. Its methods are safe for concurrent use.
type Sim struct {
	fs.FSEmpty
	magVarAt func(geo.LatLon) float64

	mu        sync.Mutex
	pos       geo.LatLon
	hdg       float64 // true heading
	trk, gs   float64 // true track, ground speed
	ias, iasT float64 // indicated airspeed and the power: the speed it flies level at (THROTTLE)
	iasSel    float64 // the selected airspeed (AP_AIRSPEED): flown in FLC only
	alt, altT float64 // altitude and the selected altitude (AP_ALTITUDE): armed, captured from VS and FLC
	altRef    float64 // the altitude ALT holds
	vs        float64 // fpm
	roll      float64
	magVar    float64
	mvAt      time.Time
	bug, obs  float64 // magnetic
	vsSel     float64 // selected vertical speed, fpm
	// the test pilot's modes (AP_* variables)
	hdgHold bool
	navHold bool
	altHold bool
	vsHold  bool // climbs or descends at the selected VS, then captures the selected altitude
	flcHold bool // flies the selected airspeed to the selected altitude, then captures it
	// fshub's autopilot, shown in AP_STATE while afcsOK
	afcs      fs.Autopilot
	afcsOK    bool
	navGPS    bool // the GPS drives the HSI (NAV_SOURCE)
	override  bool // the coupler is driving the GPS
	gpsOut    fs.GPSOutput
	xpdr      string
	xpdrState string
	idents    int           // transponder idents asked for
	com, nav  [2]demoRadio  // COM 1, COM 2, NAV 1, NAV 2
	audio     fs.AudioState // audio panel (audio.go)
	ai        []*aiPlane    // demo traffic (traffic.go)
	fuel      [2]float64    // main tanks, gallons
	baro      float64       // altimeter setting, hPa
	fail      failures      // instructor failures (instructor.go)
	paused    bool          // the clock stands still (instructor.go)
	last      time.Time
	sampled   time.Time // when it was where it is (CoreSampleTime)

	// flight controls (controls.go)
	ctl            fs.ControlInput
	ctlAt          time.Time
	dynLat, dynLon bool              // the dynamic model flies the axis
	p, yawRate     float64           // roll and yaw rate, deg/s
	beta, betaRate float64           // sideslip, deg, and its rate
	ball           float64           // slip ball, -1..1, right positive
	theta, gamma   float64           // pitch and flight path angle, deg
	pitch          float64           // pitch of the scripted aircraft, deg: it follows the climb
	q              float64           // pitch rate, deg/s
	trim           float64           // elevator trim, -1..1
	trimPower      float64           // the trim's strength next to the elevator's
	rollPower      float64           // roll rate at full aileron and 120 kt, deg/s
	rollTau        float64           // roll mode time constant, s
	act            fs.ControlInput   // the controls at the surfaces: ctl, ctlDelay ago
	ctlHist        []fs.ControlInput // ctl over the last ctlDelay, one per subStep
	ctlIdx         int
	turb           turbulence

	stop chan struct{}
	once sync.Once
}

// New returns a demo aircraft in level flight.
func New(o Options) *Sim {
	if o.IASKt <= 0 {
		o.IASKt = 120
	}
	if o.TrimPower <= 0 {
		o.TrimPower = 1
	}
	if o.RollPower <= 0 {
		o.RollPower = maxRollAt1
	}
	if o.RollTau <= 0 {
		o.RollTau = rollTau
	}
	s := &Sim{magVarAt: o.MagVar, trimPower: o.TrimPower, rollPower: o.RollPower, rollTau: o.RollTau,
		ctlHist: make([]fs.ControlInput, int(o.ControlDelay.Seconds()/subStep+0.5)), pos: o.Start, ias: o.IASKt, iasT: o.IASKt, iasSel: o.IASKt, alt: o.AltFt, altT: o.AltFt,
		altRef: o.AltFt, altHold: true, navGPS: true, xpdr: "1200", xpdrState: fs.TransponderStateStby, audio: demoAudio, stop: make(chan struct{})}
	s.com = [2]demoRadio{{118100, 121500}, {124000, 121500}}
	s.nav = [2]demoRadio{{110000, 113000}, {112100, 114700}}
	s.ai = newAI(o.Start, o.AltFt)
	s.fuel = [2]float64{demoFuelGal, demoFuelGal}
	s.baro = 1013
	s.updateMagVar(time.Now())
	s.hdg = geo.Norm360(o.HeadingMag + s.magVar)
	s.bug = geo.Norm360(o.HeadingMag)
	s.obs = s.bug
	s.trk, s.gs = s.velocity()
	return s
}

// Name implements fs.FlightSimulatorInterface.
func (s *Sim) Name() string { return Name }

// ListenAndServe flies the aircraft in real time until Close.
func (s *Sim) ListenAndServe() error {
	tk := time.NewTicker(50 * time.Millisecond)
	defer tk.Stop()
	for {
		select {
		case <-s.stop:
			return nil
		case now := <-tk.C:
			s.tick(now)
		}
	}
}

// Close implements fs.FlightSimulatorInterface.
func (s *Sim) Close() error {
	s.once.Do(func() { close(s.stop) })
	return nil
}

func (s *Sim) tick(now time.Time) {
	s.mu.Lock()
	last := s.last
	s.last = now
	paused := s.paused
	s.mu.Unlock()
	if !last.IsZero() && !paused {
		s.Step(now.Sub(last))
	}
	s.mu.Lock()
	s.sampled = now
	s.mu.Unlock()
}

// CoreSampleTime implements fs.SampleTimer: the time of the last step. The
// position moves in steps, so a label sent between two of them says when
// the aircraft was there, and a display that interpolates moves evenly.
func (s *Sim) CoreSampleTime() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sampled
}

var _ fs.SampleTimer = (*Sim)(nil)

// Step advances the flight by dt (tests call it directly).
func (s *Sim) Step(dt time.Duration) {
	sec := dt.Seconds()
	if sec <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updateMagVar(time.Now())
	dynLat, dynLon := s.stepControls(sec)

	// lateral
	want, steer := s.hdg, false
	switch {
	case dynLat:
	case s.navHold && s.override && s.gpsOut.Active:
		// fly the GPS course to steer plus an intercept angle, corrected
		// for drift, as an autopilot in NAV/GPS mode does
		o := s.gpsOut
		intercept := math.Max(-maxIntcpt, math.Min(maxIntcpt, -o.CrossTrackNM*gainDegNM))
		want, steer = geo.Norm360(o.CourseToSteerMag+s.magVar+intercept+geo.Norm180(s.hdg-s.trk)), true
	case s.hdgHold:
		want, steer = geo.Norm360(s.bug+s.magVar), true
	}
	if !dynLat && !steer {
		s.roll = toward(s.roll, 0, easeRollRate*sec)
	}
	if steer {
		delta := geo.Norm180(want - s.hdg)
		max := turnRate * sec
		s.hdg = geo.Norm360(s.hdg + math.Max(-max, math.Min(max, delta)))
		// bank: about 20° in a standard-rate turn, less as the turn ends;
		// a stopped aircraft turns on the spot, wings level
		bank := 0.0
		if s.ias > 0 {
			bank = math.Max(-20, math.Min(20, delta*2))
		}
		s.roll = toward(s.roll, bank, easeRollRate*sec)
	}

	// vertical (the dynamic model flew the altitude and the speed)
	if !dynLon {
		s.vs = 0
	}
	switch {
	case dynLon:
	case s.ias <= 0:
		// stopped: it holds its altitude
		s.vs = 0
	case s.fail.engine:
		// no power: glide, whatever the autopilot selects
		s.vs = glideFPM
		s.alt = math.Max(0, s.alt+glideFPM/60*sec)
		if s.alt == 0 {
			s.vs = 0
		}
	case s.vsHold || s.flcHold:
		// VS climbs or descends at the selected rate, FLC at the climb rate
		// towards the selected altitude; either captures the selected
		// altitude when it gets there, and ALT holds it
		rate := s.vsSel
		if s.flcHold {
			rate = math.Copysign(climbFPM, s.altT-s.alt)
		}
		step := rate / 60 * sec
		if d := s.altT - s.alt; d != 0 && d*rate > 0 && math.Abs(d) <= math.Abs(step) {
			s.alt, s.altRef = s.altT, s.altT
			s.vsHold, s.flcHold, s.altHold = false, false, true
		} else {
			s.alt = math.Max(0, s.alt+step)
			s.vs = rate
		}
	case s.altHold:
		// the altitude ALT captured, not the selected altitude: a new
		// selection is armed until a VS or FLC climb captures it
		d := s.altRef - s.alt
		step := climbFPM / 60 * sec
		switch {
		case d > step:
			s.alt += step
			s.vs = climbFPM
		case d < -step:
			s.alt -= step
			s.vs = -climbFPM
		default:
			s.alt = s.altRef
		}
	}

	if !dynLon {
		s.pitch = toward(s.pitch, s.vs/200, easePitchRate*sec)
	}

	// speed: the power's, or in FLC the selected airspeed
	iasT := s.iasT
	if s.flcHold && s.iasSel > 0 && s.iasT > 0 {
		iasT = s.iasSel
	}
	if s.fail.engine {
		iasT = glideIAS
	}
	if dynLon {
		// set by the dynamic model
	} else if d, step := iasT-s.ias, accelKtS*sec; math.Abs(d) > step {
		s.ias += math.Copysign(step, d)
	} else {
		s.ias = iasT
	}

	s.trk, s.gs = s.velocity()
	s.pos = geo.Destination(s.pos, s.trk, s.gs*sec/3600)
	burn := 0.0
	if !s.fail.engine {
		burn = fuelFlow(s.ias, s.vs) * sec / 3600 / 2 // from both tanks
	}
	for i := range s.fuel {
		s.fuel[i] = math.Max(0, s.fuel[i]-burn)
	}
	for _, a := range s.ai {
		a.step(sec)
	}
}

// velocity returns the true track and ground speed from heading, true
// airspeed and the wind. A stopped aircraft (no airspeed, selected with a
// speed of 0) stays where it is: the demo has no ground, so it would
// otherwise drift with the wind.
func (s *Sim) velocity() (trk, gs float64) {
	if s.ias <= 0 {
		return s.hdg, 0
	}
	tas := s.ias * (1 + 0.02*s.alt/1000) // about 2% per 1000 ft
	r := s.hdg * math.Pi / 180
	ax, ay := tas*math.Sin(r), tas*math.Cos(r)
	wto := (WindFromTrue + 180) * math.Pi / 180
	gx, gy := ax+WindKt*math.Sin(wto), ay+WindKt*math.Cos(wto)
	return geo.Norm360(math.Atan2(gx, gy) * 180 / math.Pi), math.Hypot(gx, gy)
}

func (s *Sim) updateMagVar(now time.Time) {
	if s.magVarAt == nil || now.Sub(s.mvAt) < time.Minute {
		return
	}
	s.magVar, s.mvAt = s.magVarAt(s.pos), now
}

// GetCoreInstruments implements fs.FlightSimulatorInterface.
func (s *Sim) GetCoreInstruments() fs.CoreInstruments {
	s.mu.Lock()
	defer s.mu.Unlock()
	pitch := s.pitchDeg()
	ias, alt, vsi := s.ias, s.alt, s.vs
	if s.dynLon {
		ias += s.turb.ug
	}
	if s.fail.pitot {
		ias = s.fail.pitotIAS
	}
	if s.fail.static {
		alt, vsi = s.fail.staticAlt, 0
	}
	return fs.CoreInstruments{IAS: ias, IndicatedAltitute: alt, PitchDegrees: pitch,
		HeadingIndicator: geo.Norm360(s.hdg - s.magVar), HeadingIndicatorTrue: s.hdg, MagneticVariation: s.magVar,
		VSI: vsi, RollDegrees: s.roll, Latitude: s.pos.Lat, Longitude: s.pos.Lon, TurnCoordinator: s.roll / 20,
		TurnRate: s.roll / 20 * turnRate, BaroSettingMB: uint32(math.Round(s.baro)),
		GPSAltitude: s.alt} // a blocked static port doesn't change it
}

// GroundVelocity implements fs.GroundVelocityReporter.
func (s *Sim) GroundVelocity() (gsKt, trackTrue float64, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gs, s.trk, true
}

// FlightSession implements fs.FlightSessioner: one flight for the life of
// the demo, so the coupler's Auto check runs once.
func (s *Sim) FlightSession() (uint64, string) { return 1, "Demo aircraft" }

// IsFlying implements fs.FlightSimulatorInterface.
func (s *Sim) IsFlying() bool { return true }

// GetWeather implements fs.FlightSimulatorInterface.
func (s *Sim) GetWeather() fs.Weather {
	s.mu.Lock()
	alt := s.alt
	s.mu.Unlock()
	to := (WindFromTrue + 180) * math.Pi / 180
	return fs.Weather{OutsideAirTemperature: int32(math.Round(15 - 2*alt/1000)), WindDirection: WindFromTrue, WindSpeed: WindKt,
		WindNorthSouthSpeed: int32(math.Round(WindKt * math.Cos(to))), WindEastWestSpeed: int32(math.Round(WindKt * math.Sin(to))),
		ZuluTimeSec: int32(time.Now().UTC().Sub(time.Now().UTC().Truncate(24*time.Hour)) / time.Second)}
}

// demoFuelGal is the fuel in each main tank at the start, US gallons.
const demoFuelGal = 30.0

// fuelFlow is the demo engine's fuel flow in GPH: it follows the speed
// and the climb.
func fuelFlow(ias, vs float64) float64 { return math.Max(6, math.Min(18, 4+ias*0.06+vs*0.004)) }

// GetEngines implements fs.FlightSimulatorInterface: one piston engine at
// cruise power, so engine displays have something to show. Power follows
// the speed and the climb. Both the gauge positions and the real units
// are set.
func (s *Sim) GetEngines() []fs.Engine {
	s.mu.Lock()
	ias, vs, f := s.ias, s.vs, s.fail
	s.mu.Unlock()
	vacuum := 5.0 / 8
	if f.vacuum {
		vacuum = 0
	}
	if f.engine {
		// windmilling, no power: the gauges show a dead engine
		return []fs.Engine{{FuelPump: true, FuelValve: true, RPM: uint32(math.Round(ias * 8)),
			OilPressure: 5.0 / 120, OilTemperature: (70.0 - 40) / 80, EGT: (600 + 459.67) / 2000, Vacuum: vacuum,
			Units: true, ManifoldInHg: 0, FuelFlowGPH: 0, EGTF: 600, CHTF: 250, OilPSI: 5, OilF: 70.0*9/5 + 32, FuelPSI: 24}}
	}
	rpm := math.Max(1800, math.Min(2700, 1500+ias*7+vs*0.3))
	ff := fuelFlow(ias, vs)
	mp := math.Max(15, math.Min(29, 12+ias*0.1+vs*0.002))
	egt := 1320 + (ff-6)*8
	cht := 330 + vs*0.02
	return []fs.Engine{{FuelPump: true, FuelValve: true, RPM: uint32(math.Round(rpm)),
		OilPressure:    62.0 / 120,            // psi, of the 0..120 gauge
		OilTemperature: (88.0 - 40) / 80,      // °C, of the 40..120 °C gauge
		FuelFlow:       ff / 20,               // of the 0..20 GPH gauge
		EGT:            (egt + 459.67) / 2000, // °F as °R, of the 0..2000 °R gauge
		Vacuum:         vacuum,
		Units:          true, ManifoldInHg: mp, FuelFlowGPH: ff, EGTF: egt, CHTF: cht,
		OilPSI: 62, OilF: 88.0*9/5 + 32, FuelPSI: 24}}
}

// Airframe implements fs.AirframeReporter: two main tanks burning the
// engine's fuel flow, a charging electrical system and the load factor of
// the bank.
func (s *Sim) Airframe() (fs.Airframe, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := 1 / math.Cos(s.roll*math.Pi/180)
	a := fs.Airframe{LeftMainGal: s.fuel[0], RightMainGal: s.fuel[1], BusVolts: 28.1, AltAmps: 14, BatAmps: 1.5, GLoad: g,
		StallAOADeg: demoStallAOA, ZeroLiftAOADeg: demoZeroLiftAOA}
	// lift goes with the angle above zero lift times the speed squared:
	// at the 1 g stall speed the wing is at its stall angle
	if s.ias > 1 {
		a.AOADeg = demoZeroLiftAOA + (demoStallAOA-demoZeroLiftAOA)*g*(demoStallKt/s.ias)*(demoStallKt/s.ias)
	}
	if s.fail.elec {
		a.BusVolts, a.AltAmps, a.BatAmps = 0, 0, 0
	}
	return a, true
}

// The demo aircraft's wing: stall speed (clean, 1 g) and angles of attack.
const (
	demoStallKt     = 55.0
	demoStallAOA    = 15.0
	demoZeroLiftAOA = -2.0
)

// GetAutopilot implements fs.FlightSimulatorInterface. While fshub's
// autopilot runs, it is that autopilot's state, with the aircraft's own
// heading bug, selected altitude and selections; otherwise the test
// pilot's modes.
func (s *Sim) GetAutopilot() fs.Autopilot {
	s.mu.Lock()
	defer s.mu.Unlock()
	bug, sel := uint32(math.Round(geo.Norm360(s.bug)))%360, uint32(math.Max(0, s.altT))
	if s.afcsOK {
		a := s.afcs
		a.HeadingLock, a.AltitudeTarget = bug, sel
		if !a.VsHold {
			a.VerticalHoldLock = int32(math.Round(s.vsSel))
		}
		if a.AirspeedTarget <= 0 {
			a.AirspeedTarget = s.iasSel
		}
		return a
	}
	a := fs.Autopilot{Master: s.hdgHold || s.navHold || s.altHold || s.vsHold || s.flcHold, HeadingHold: s.hdgHold,
		NavHold: s.navHold, AltitudeHold: s.altHold, VsHold: s.vsHold, FLC: s.flcHold, HeadingLock: bug,
		AltitudeTarget: sel, VerticalHoldLock: int32(math.Round(s.vsSel)), AirspeedTarget: s.iasSel,
		AltitudeArm: s.vsHold || s.flcHold}
	// the flight director commands what the autopilot flies, so its bars
	// stay centred on the aircraft symbol
	if a.Master {
		a.FDActive, a.FDPitch, a.FDBank = true, s.vs/200, s.roll
	}
	if s.altHold {
		a.AltitudeLock = uint32(math.Max(0, math.Round(s.altRef)))
	}
	return a
}

// ShowAutopilot implements fs.AutopilotDisplay.
func (s *Sim) ShowAutopilot(ap fs.Autopilot, ok bool) {
	s.mu.Lock()
	s.afcs, s.afcsOK = ap, ok
	s.mu.Unlock()
}

var _ fs.AutopilotDisplay = (*Sim)(nil)

// GetNavigation implements fs.FlightSimulatorInterface: the HSI. With the
// GPS as source it shows what the coupler wrote; there is no VOR or ILS
// receiver, so NAV1 has no signal.
func (s *Sim) GetNavigation() fs.Navigation {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := fs.Navigation{Source: "NAV1", ObsCourseMag: s.obs, GroundTrackMag: geo.Norm360(s.trk - s.magVar), FlightPhase: "ENR"}
	if s.navGPS {
		n.Source = "GPS"
		if s.override && s.gpsOut.Active {
			o := s.gpsOut
			n.CdiValid, n.DesiredTrackMag, n.BearingMag, n.BearingValid = true, o.DesiredTrackMag, o.BearingMag, true
			n.ToFrom, n.StationIdent, n.DistanceNM, n.CrossTrackM = o.ToFrom, o.NextIdent, o.DistanceNM, o.CrossTrackNM*1852
			scale := o.CDIScaleNM
			if scale <= 0 {
				scale = 1
			}
			// needle toward the course: right of course deflects it left
			n.CdiNeedle = int32(math.Max(-127, math.Min(127, -o.CrossTrackNM/scale*127)))
		}
	}
	return n
}

// GetRadio implements fs.FlightSimulatorInterface.
func (s *Sim) GetRadio() fs.Radio {
	s.mu.Lock()
	defer s.mu.Unlock()
	khz := func(k int) string { return fmt.Sprintf("%d.%03d", k/1000, k%1000) }
	return fs.Radio{ComName: fmt.Sprintf("COM%d", s.audio.Transmitter), Com1ActiveFreq: khz(s.com[0].a), Com1StandbyFreq: khz(s.com[0].s),
		Com2ActiveFreq: khz(s.com[1].a), Com2StandbyFreq: khz(s.com[1].s),
		NavName: "NAV1", Nav1ActiveFreq: khz(s.nav[0].a), Nav1StandbyFreq: khz(s.nav[0].s),
		Nav2ActiveFreq: khz(s.nav[1].a), Nav2StandbyFreq: khz(s.nav[1].s),
		Transponder: s.xpdr, TransponderState: s.xpdrState}
}

// demoRadio is a radio's active and standby frequency, kHz.
type demoRadio struct{ a, s int }

// radioAt picks radio 1 or 2 of a pair by a SIM_SET index (2 is the second;
// anything else the first).
func radioAt(r *[2]demoRadio, index uint32) *demoRadio {
	if index == 2 {
		return &r[1]
	}
	return &r[0]
}

// AircraftSystems implements fs.SystemsReporter: two COM and two NAV radios
// and one transponder.
func (s *Sim) AircraftSystems() fs.AircraftSystems {
	return fs.AircraftSystems{COM: 2, NAV: 2, XPDR: 1}
}

// SetGPSOutput implements fs.GPSDriver.
func (s *Sim) SetGPSOutput(o fs.GPSOutput) error {
	s.mu.Lock()
	s.override, s.gpsOut = true, o
	s.mu.Unlock()
	return nil
}

// ReleaseGPS implements fs.GPSDriver.
func (s *Sim) ReleaseGPS() error {
	s.mu.Lock()
	s.override, s.gpsOut = false, fs.GPSOutput{}
	s.mu.Unlock()
	return nil
}

// FSSet implements fs.FlightSimulatorInterface. A variable the demo has no
// use for changes nothing and answers fs.ErrUnsupported, as the other
// simulators do, so the panel knows that nothing happened.
func (s *Sim) FSSet(v fs.Variable, index uint32, value float32) error {
	val := float64(value)
	on := value > 0
	s.mu.Lock()
	defer s.mu.Unlock()
	switch v {
	case fs.InstrumentHeadingBug:
		s.bug = geo.Norm360(val)
	case fs.NavObs:
		s.obs = geo.Norm360(val)
	case fs.NavSource:
		s.navGPS = on
	case fs.AutopilotAltitude:
		s.altT = math.Max(0, math.Min(maxAltFt, val))
	case fs.AutopilotMaster:
		switch {
		case !on:
			s.hdgHold, s.navHold, s.altHold, s.vsHold, s.flcHold = false, false, false, false, false
		case !s.hdgHold && !s.navHold && !s.altHold && !s.vsHold && !s.flcHold:
			// engaged with no mode: it holds the present altitude, wings
			// level, as an autopilot that engages in its default modes
			s.altHold, s.altRef = true, math.Round(s.alt/altStepFt)*altStepFt
		}
	case fs.AutopilotHeadingHold:
		s.hdgHold = on
		if on {
			s.navHold = false
		}
	case fs.AutopilotNavHold:
		s.navHold = on
		if on {
			s.hdgHold = false
		}
	case fs.AutopilotAltitudeHold:
		// ALT holds the altitude it is at, not the selected one
		s.altHold = on
		if on {
			s.vsHold, s.flcHold = false, false
			s.altRef = math.Round(s.alt/10) * 10
		}
	case fs.AutopilotVerticalSpeedHold:
		s.vsHold = on
		if on {
			s.altHold, s.flcHold = false, false
		}
	case fs.AutopilotFLC:
		s.flcHold = on
		if on {
			s.altHold, s.vsHold = false, false
		}
	case fs.AutopilotAirspeed:
		// the selected airspeed: a target for FLC, never the power
		s.iasSel = 0
		if val > 0 {
			s.iasSel = math.Max(minIAS, math.Min(maxIAS, val))
		}
	case fs.EngineThrottle:
		// the power, as the speed it gives in level flight: 100 % is
		// FullThrottleKt; under the slowest flying speed it stops
		s.iasT = 0
		if kt := math.Max(0, math.Min(100, val)) / 100 * FullThrottleKt; kt > 0 {
			s.iasT = math.Max(minIAS, kt)
		}
	case fs.AutopilotVerticalSpeed:
		s.vsSel = math.Max(-maxVSSel, math.Min(maxVSSel, val))
	case fs.BaroSettingMB:
		s.baro = math.Max(900, math.Min(1100, val))
	case fs.ComRadioActiveToggle:
		s.audio.Transmitter = 3 - s.audio.Transmitter
	case fs.ComRadioStandbySwap:
		r := s.comAt(index)
		r.a, r.s = r.s, r.a
	case fs.ComRadioStandbySet:
		s.comAt(index).s = int(value + 0.5)
	case fs.NavRadioStandbySwap:
		r := radioAt(&s.nav, index)
		r.a, r.s = r.s, r.a
	case fs.NavRadioStandbySet:
		radioAt(&s.nav, index).s = int(value + 0.5)
	case fs.TransponderIdent:
		s.idents++
	case fs.Transponder:
		c := strconv.Itoa(int(value))
		for len(c) < 4 {
			c = "0" + c
		}
		s.xpdr = c
	default:
		return fs.Unsupported("set", v)
	}
	return nil
}

// FSInc implements fs.FlightSimulatorInterface. value is the number of
// steps: degrees for the heading bug and OBS, 100 ft detents for the
// selected altitude, 100 fpm for the vertical speed, knots for the
// airspeed.
func (s *Sim) FSInc(v fs.Variable, index uint32, value float32) error {
	val := float64(value)
	s.mu.Lock()
	defer s.mu.Unlock()
	switch v {
	case fs.InstrumentHeadingBug:
		s.bug = geo.Norm360(s.bug + val)
	case fs.NavObs:
		s.obs = geo.Norm360(s.obs + val)
	case fs.AutopilotAltitude:
		s.altT = math.Max(0, math.Min(maxAltFt, s.altT+val*altStepFt))
	case fs.AutopilotAirspeed:
		s.iasSel = math.Max(minIAS, math.Min(maxIAS, s.iasSel+val))
	case fs.AutopilotVerticalSpeed:
		// kept and shown; the test pilot climbs and descends at a fixed
		// rate
		s.vsSel = math.Max(-maxVSSel, math.Min(maxVSSel, s.vsSel+val*vsStepFPM))
	case fs.PressureAltitude:
		s.baro = math.Max(900, math.Min(1100, s.baro+val))
	case fs.ComRadioFreqWhole:
		r := s.comAt(index)
		r.s = comStep(r.s, int(value), true)
	case fs.ComRadioFreqFract:
		r := s.comAt(index)
		r.s = comStep(r.s, int(value), false)
	default:
		return fs.Unsupported("step", v)
	}
	return nil
}

// comStep steps a COM frequency (kHz) n whole MHz or n 25 kHz channels.
// Like the simulators, each wraps on its own: MHz within 118-136, the
// channel within the MHz.
func comStep(khz, n int, whole bool) int {
	m, k := khz/1000, khz%1000
	if whole {
		m = 118 + ((m-118+n)%19+19)%19
	} else {
		k = (((k/25+n)%40 + 40) % 40) * 25
	}
	return m*1000 + k
}

// Idents returns how many times the transponder was told to ident.
func (s *Sim) Idents() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.idents
}

// FSSetString implements fs.FlightSimulatorInterface (the transponder mode).
func (s *Sim) FSSetString(v fs.Variable, index uint32, value string) error {
	if v != fs.TransponderState {
		return fs.Unsupported("set text", v)
	}
	s.mu.Lock()
	s.xpdrState = value
	s.mu.Unlock()
	return nil
}
