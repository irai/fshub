// Package link drives the flight simulator from the navigator: GPS steering
// through the heading bug (GPSS, any simulator), the simulator's own GPS
// (MSFS: GPS OVERRIDDEN, so the HSI and the autopilot's GPS/NAV mode follow
// the navigator), and the HSI course pointer.
package link

import (
	"math"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
)

// Mode is how the navigator drives the simulator.
type Mode int

const (
	Off         Mode = iota
	GPSS             // heading bug follows GPS roll steering; fly the autopilot in HDG mode
	GPSOverride      // MSFS: the navigator replaces the sim GPS (HSI + autopilot NAV/GPS mode)
	modeCount
)

func (m Mode) String() string {
	return [...]string{"Off", "GPSS (HDG bug)", "GPS override"}[m]
}

// Next cycles the modes (for a settings knob).
func (m Mode) Next(n int) Mode {
	return Mode(((int(m)+n)%int(modeCount) + int(modeCount)) % int(modeCount))
}

// Sim is what the coupler needs from a simulator connection
// (fs.FlightSimulatorInterface satisfies it).
type Sim interface {
	FSSet(variable fs.Variable, index uint32, value float32) error
}

// Input is one navigator update.
type Input struct {
	Sol        nav.Solution
	Valid      bool    // position fix
	HeadingMag float64 // simulator heading indicator, for wind correction
	Mode       Mode
	HSICourse  bool // also set the NAV1 course pointer to the GPS desired track
	VLOC       bool // CDI key on VLOC: the radio drives the HSI, the GPS does not
}

// Coupler sends navigator output to a simulator, only when it changes.
type Coupler struct {
	sim      Sim
	lastBug  float64
	bugSet   bool
	lastCrs  float64
	crsSet   bool
	lastSent time.Time
	override bool // GPS override active (needs release)
	now      func() time.Time
}

// New returns a coupler for sim.
func New(sim Sim) *Coupler { return &Coupler{sim: sim, now: time.Now} }

const (
	gainDegPerNM = 30.0 // intercept angle per NM of cross-track
	maxIntercept = 45.0
	minInterval  = 250 * time.Millisecond
	deadbandDeg  = 1.0
)

// GPSSHeading returns the heading bug (degrees magnetic) that makes an
// autopilot in HDG mode fly the GPS steering path: the steering course plus
// an intercept angle for the cross-track error, corrected for drift (the
// difference between the aircraft's heading and its track).
func GPSSHeading(sol nav.Solution, headingMag float64) float64 {
	intercept := math.Max(-maxIntercept, math.Min(maxIntercept, -sol.SteerXTKNM*gainDegPerNM))
	track := sol.SteerMag + intercept
	drift := geo.Norm180(headingMag - sol.TRKMag)
	if sol.GSKt < 30 {
		drift = 0 // no reliable track on the ground
	}
	return geo.Norm360(track + drift)
}

// Output builds the simulator GPS output from a solution.
func Output(sol nav.Solution) fs.GPSOutput {
	return fs.GPSOutput{
		Active:           sol.Active,
		NextIdent:        sol.ToIdent,
		DesiredTrackMag:  sol.DTKMag,
		BearingMag:       sol.BRGMag,
		DistanceNM:       sol.DISNM,
		CrossTrackNM:     sol.XTKNM,
		CourseToSteerMag: sol.SteerMag,
		TrackErrorDeg:    sol.TKE,
		CDIScaleNM:       sol.CDIScaleNM,
		ToFrom:           sol.ToFrom,
	}
}

// Update sends whatever in changed. Errors from the simulator are returned
// but do not stop later updates.
func (c *Coupler) Update(in Input) error {
	now := c.now()
	driver, canDrive := c.sim.(fs.GPSDriver)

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
	switch {
	case wantOverride:
		keep(driver.SetGPSOutput(Output(in.Sol)))
		c.override = true
		c.lastSent = now
	case in.Mode == GPSS:
		bug := math.Round(GPSSHeading(in.Sol, in.HeadingMag))
		if !c.bugSet || math.Abs(geo.Norm180(bug-c.lastBug)) >= deadbandDeg {
			keep(c.sim.FSSet(fs.InstrumentHeadingBug, 0, float32(bug)))
			c.lastBug, c.bugSet, c.lastSent = bug, true, now
		}
	}
	// HSI course pointer: the GPS desired track on NAV1 (not in OBS mode,
	// where the pilot sets the course on the HSI and the navigator reads it).
	if in.HSICourse && in.Mode != GPSOverride && in.Sol.OBSAnnun != "OBS" {
		crs := math.Round(in.Sol.DTKMag)
		if !c.crsSet || math.Abs(geo.Norm180(crs-c.lastCrs)) >= deadbandDeg {
			keep(c.sim.FSSet(fs.NavObs, 1, float32(geo.Norm360(crs))))
			c.lastCrs, c.crsSet, c.lastSent = crs, true, now
		}
	}
	return firstErr
}

// Release hands any overridden simulator state back (call on exit).
func (c *Coupler) Release() error {
	if !c.override {
		return nil
	}
	c.override = false
	if d, ok := c.sim.(fs.GPSDriver); ok {
		return d.ReleaseGPS()
	}
	return nil
}
