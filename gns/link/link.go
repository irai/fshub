// Package link drives the flight simulator from the navigator: the
// simulator's own GPS (MSFS: GPS OVERRIDDEN, so the HSI and the autopilot's
// GPS/NAV mode follow the navigator) and the CDI course (NAV1 OBS).
//
// The navigator never writes the heading bug. The heading bug belongs to the
// pilot and the autopilot's HDG mode; a real GPS couples to the autopilot
// through the NAV/GPS mode, not by turning the bug.
package link

import (
	"math"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
)

// Mode is how the navigator drives the simulator. The values go on the bus
// (GPS_STEERING), so a value never changes meaning and is never reused.
type Mode int

const (
	Off Mode = iota
	// Auto tests the simulator GPS at the start of each flight (and when the
	// aircraft changes): GPSOverride if the aircraft takes the navigator's
	// course and cross-track, else CourseOnly. Many MSFS aircraft run their
	// own avionics and ignore the legacy GPS variables, so this is per
	// aircraft.
	Auto
	// CourseOnly sets the CDI course and nothing else. Value 2 was GPSS
	// (heading bug steering), which is gone: a panel still sending 2 gets
	// the CDI course only.
	CourseOnly
	GPSOverride // MSFS: the navigator replaces the sim GPS (HSI + autopilot NAV/GPS mode)
	modeCount
)

func (m Mode) String() string {
	return [...]string{"Off", "Auto", "Course only", "GPS override"}[m]
}

// Next cycles the modes (for a settings knob).
func (m Mode) Next(n int) Mode {
	return Mode(((int(m)+n)%int(modeCount) + int(modeCount)) % int(modeCount))
}

// Settings are a navigator's simulator output settings. The navigators of
// one GPS system share them (panels/navbus), so the simulator gets the same
// whichever unit the gateway couples to.
type Settings struct {
	Mode      Mode `json:"mode"`
	HSICourse bool `json:"hsiCourse"`
}

// Valid reports whether s holds only values this version knows.
func (s Settings) Valid() bool { return s.Mode >= Off && s.Mode < modeCount }

// Sim is what the coupler needs from a simulator connection
// (fs.FlightSimulatorInterface satisfies it).
type Sim interface {
	FSSet(variable fs.Variable, index uint32, value float32) error
}

// Input is one navigator update.
type Input struct {
	Sol        nav.Solution
	Valid      bool    // position fix
	HeadingMag float64 // simulator heading indicator (sets the Auto test course)
	Mode       Mode
	HSICourse  bool // set the CDI course (NAV1 OBS) to the GPS desired track
	VLOC       bool // CDI key on VLOC: the radio drives the HSI, the GPS does not
}

// navReader reads back what the simulator shows (fs.FlightSimulatorInterface).
type navReader interface {
	GetNavigation() fs.Navigation
}

// Coupler sends navigator output to a simulator, only when it changes.
type Coupler struct {
	sim      Sim
	lastCrs  float64
	crsSet   bool
	lastSent time.Time
	override bool // GPS override active (needs release)
	now      func() time.Time

	// Auto: the sim GPS check, redone when the flight or aircraft changes
	chk         check
	chkSeq      uint64
	chkAircraft string
	chkSince    time.Time // flight/aircraft first seen
	chkStart    time.Time // test output started
	chkDTK      float64   // test course written
	chkSrc      string    // HSI source before the test
	simGPSOK    bool
	status      string
}

type check int

const (
	checkNone check = iota
	checkWait       // new flight: let the simulator settle
	checkRun        // test output being written
	checkDone
)

// Auto check parameters: a test course 90° off the heading with 1 NM of
// cross-track; the simulator passes if it reports that course on the GPS
// and the HSI needle moves.
const (
	settleTime = 5 * time.Second
	testTime   = 2 * time.Second
	testXTKNM  = 1.0
	testDTKTol = 2.0
	testNeedle = 20 // of +/-127
)

// New returns a coupler for sim.
func New(sim Sim) *Coupler { return &Coupler{sim: sim, now: time.Now} }

const (
	minInterval = 250 * time.Millisecond
	deadbandDeg = 1.0
)

// Output builds the simulator GPS output from a solution.
//
// A simulator has one cross-track for its HSI needle and its autopilot
// (MSFS: GPS WP CROSS TRK). While the steering follows a path other than the
// desired track (round a hold, a procedure turn, the turn onto a direct-to)
// it is the path's, or the autopilot would turn back to the inbound course on
// the outbound side. The simulator's needle then shows the path too; fshub's
// own displays keep theirs on the course (NAV_SOLUTION).
func Output(sol nav.Solution) fs.GPSOutput {
	xtk, tke := sol.XTKNM, sol.TKE
	if sol.SteerXTKNM != sol.XTKNM {
		xtk, tke = sol.SteerXTKNM, geo.Norm180(sol.TRKMag-sol.SteerMag)
	}
	return fs.GPSOutput{
		Active:           sol.Active,
		NextIdent:        sol.ToIdent,
		DesiredTrackMag:  sol.DTKMag,
		BearingMag:       sol.BRGMag,
		DistanceNM:       sol.DISNM,
		CrossTrackNM:     xtk,
		CourseToSteerMag: sol.SteerMag,
		TrackErrorDeg:    tke,
		CDIScaleNM:       sol.CDIScaleNM,
		ToFrom:           sol.ToFrom,
	}
}

// Status says what Auto is doing or decided ("" outside Auto).
func (c *Coupler) Status() string { return c.status }

// Update sends whatever in changed. Errors from the simulator are returned
// but do not stop later updates.
func (c *Coupler) Update(in Input) error {
	now := c.now()
	driver, canDrive := c.sim.(fs.GPSDriver)

	if in.Mode != Auto {
		c.status = ""
		if c.chk == checkRun {
			c.endCheck(driver)
			c.chk = checkNone
		}
	} else {
		mode, busy, err := c.auto(in, now)
		if busy {
			return err
		}
		in.Mode = mode
	}

	// GPS override: hand back the sim GPS when not wanted any more.
	wantOverride := in.Mode == GPSOverride && canDrive && in.Valid && in.Sol.Active && !in.VLOC
	if c.override && !wantOverride {
		c.override = false
		if err := driver.ReleaseGPS(); err != nil {
			return err
		}
	}
	if now.Sub(c.lastSent) < minInterval {
		return nil
	}
	if !in.Valid || !in.Sol.Active || in.VLOC {
		return nil
	}
	var firstErr error
	keep := func(err error) {
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if wantOverride {
		keep(driver.SetGPSOutput(Output(in.Sol)))
		c.override = true
		c.lastSent = now
	}
	// CDI course: the GPS desired track on NAV1 OBS, in every mode, so the
	// course pointer shows the leg also on aircraft whose CDI course is the
	// NAV1 OBS. Not in OBS mode, where the pilot sets the course on the CDI
	// and the navigator reads it.
	if in.HSICourse && in.Sol.OBSAnnun != "OBS" {
		crs := math.Round(in.Sol.DTKMag)
		if !c.crsSet || math.Abs(geo.Norm180(crs-c.lastCrs)) >= deadbandDeg {
			keep(c.sim.FSSet(fs.NavObs, 1, float32(geo.Norm360(crs))))
			c.lastCrs, c.crsSet, c.lastSent = crs, true, now
		}
	}
	return firstErr
}

// auto runs the sim GPS check for the current flight and returns the mode
// to use; busy is true while the test output is on (send nothing else).
func (c *Coupler) auto(in Input, now time.Time) (mode Mode, busy bool, err error) {
	driver, ok := c.sim.(fs.GPSDriver)
	nr, ok2 := c.sim.(navReader)
	if !ok || !ok2 {
		c.status = "Course only: no sim GPS input"
		return CourseOnly, false, nil
	}
	var seq uint64
	var aircraft string
	if s, ok := c.sim.(fs.FlightSessioner); ok {
		seq, aircraft = s.FlightSession()
	}
	if c.chk == checkNone || seq != c.chkSeq || aircraft != c.chkAircraft {
		if c.chk == checkRun {
			c.endCheck(driver)
		}
		c.chk, c.chkSeq, c.chkAircraft, c.chkSince = checkWait, seq, aircraft, now
		c.status = "Testing sim GPS"
	}
	switch c.chk {
	case checkWait:
		if now.Sub(c.chkSince) < settleTime || !in.Valid {
			return CourseOnly, false, nil
		}
		if c.override {
			c.override = false
			if err := driver.ReleaseGPS(); err != nil {
				return CourseOnly, false, err
			}
		}
		c.chkSrc = nr.GetNavigation().Source
		c.chkDTK = math.Round(geo.Norm360(in.HeadingMag + 90))
		c.chkStart, c.chk = now, checkRun
		fallthrough
	case checkRun:
		if now.Sub(c.lastSent) >= minInterval {
			err = driver.SetGPSOutput(testOutput(c.chkDTK))
			c.lastSent = now
		}
		if now.Sub(c.chkStart) < testTime {
			return CourseOnly, true, err
		}
		c.simGPSOK = SimGPSAccepted(nr.GetNavigation(), c.chkDTK)
		if e := c.endCheck(driver); err == nil {
			err = e
		}
		c.chk = checkDone
		c.status = "Course only: sim GPS ignored"
		if c.simGPSOK {
			c.status = "Sim GPS accepted"
		}
		return c.autoMode(), true, err
	}
	return c.autoMode(), false, nil
}

func (c *Coupler) autoMode() Mode {
	if c.simGPSOK {
		return GPSOverride
	}
	return CourseOnly
}

// testOutput is the Auto check's GPS output: course dtk, 1 NM right of it.
func testOutput(dtk float64) fs.GPSOutput {
	return fs.GPSOutput{Active: true, NextIdent: "TEST", DesiredTrackMag: dtk, BearingMag: dtk, DistanceNM: 10,
		CrossTrackNM: testXTKNM, CourseToSteerMag: dtk, CDIScaleNM: 1, ToFrom: "TO"}
}

// SimGPSAccepted reports whether the simulator shows the test output: the
// GPS drives the HSI, its desired track is the test course and the CDI
// needle is deflected.
func SimGPSAccepted(n fs.Navigation, dtk float64) bool {
	needle := n.CdiNeedle
	if needle < 0 {
		needle = -needle
	}
	return n.Source == "GPS" && math.Abs(geo.Norm180(n.DesiredTrackMag-dtk)) <= testDTKTol && needle >= testNeedle
}

// endCheck removes the test output and puts the HSI source back.
func (c *Coupler) endCheck(driver fs.GPSDriver) error {
	err := driver.ReleaseGPS()
	if c.chkSrc != "" && c.chkSrc != "GPS" {
		if e := c.sim.FSSet(fs.NavSource, 1, 0); err == nil {
			err = e
		}
	}
	return err
}

// Release hands any overridden simulator state back (call on exit).
func (c *Coupler) Release() error {
	if c.chk == checkRun {
		c.chk = checkNone
		if d, ok := c.sim.(fs.GPSDriver); ok {
			return c.endCheck(d)
		}
	}
	if !c.override {
		return nil
	}
	c.override = false
	if d, ok := c.sim.(fs.GPSDriver); ok {
		return d.ReleaseGPS()
	}
	return nil
}
