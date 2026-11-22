package link

import (
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// fakeSim records FSSet calls and optionally acts as an fs.GPSDriver.
type fakeSim struct {
	sets     []string
	bug, obs float32
	driver   bool
	outs     []fs.GPSOutput
	released int
}

func (f *fakeSim) FSSet(v fs.Variable, index uint32, value float32) error {
	f.sets = append(f.sets, v.Name)
	switch v {
	case fs.InstrumentHeadingBug:
		f.bug = value
	case fs.NavObs:
		f.obs = value
	}
	return nil
}

type driverSim struct{ *fakeSim }

func (d driverSim) SetGPSOutput(o fs.GPSOutput) error { d.outs = append(d.outs, o); return nil }
func (d driverSim) ReleaseGPS() error                 { d.released++; return nil }

func clock(c *Coupler) *time.Time {
	t := time.Unix(1000, 0)
	c.now = func() time.Time { return t }
	return &t
}

func TestGPSSHeading(t *testing.T) {
	sol := nav.Solution{SteerMag: 90, TRKMag: 90, GSKt: 120}
	// on course, no wind
	if h := GPSSHeading(sol, 90); h != 90 {
		t.Fatalf("on course: %v", h)
	}
	// 0.5 NM right of course: turn left 15°
	sol.SteerXTKNM = 0.5
	if h := GPSSHeading(sol, 90); math.Abs(h-75) > 1e-9 {
		t.Fatalf("right of course: %v", h)
	}
	// far left: capped 45° intercept
	sol.SteerXTKNM = -5
	if h := GPSSHeading(sol, 90); math.Abs(h-135) > 1e-9 {
		t.Fatalf("far left: %v", h)
	}
	// on course with a crosswind: heading 100 gives track 090 -> keep 10° crab
	sol.SteerXTKNM = 0
	if h := GPSSHeading(sol, 100); math.Abs(h-100) > 1e-9 {
		t.Fatalf("crosswind: %v", h)
	}
}

func TestGPSSFliesTheCourse(t *testing.T) {
	// a heading-hold autopilot with a 10 kt crosswind, coupled through the
	// heading bug, should track a direct-to course within 0.1 NM
	origin := geo.LatLon{Lat: -34, Lon: 151}
	dest := geo.Destination(origin, 90, 40)
	e := nav.New()
	pos := geo.Destination(origin, 0, 2) // start 2 NM left of the course
	hdg := 45.0
	sim := &fakeSim{}
	c := New(sim)
	tm := clock(c)
	e.Update(nav.State{Valid: true, Pos: origin, GSKt: 120, TrackTrue: 90})
	e.DirectTo(&navdb.Waypoint{Ident: "DEST", Kind: navdb.User, Pos: dest, MagVar: math.NaN()})
	maxLate := 0.0
	for i := 0; i < 900; i++ {
		// wind from the north at 10 kt: ground vector = air + wind
		ax, ay := 120*math.Sin(hdg*math.Pi/180), 120*math.Cos(hdg*math.Pi/180)
		gx, gy := ax, ay-10
		trk := geo.Norm360(math.Atan2(gx, gy) * 180 / math.Pi)
		gs := math.Hypot(gx, gy)
		sol := e.Update(nav.State{Valid: true, Pos: pos, GSKt: gs, TrackTrue: trk, Time: *tm})
		c.Update(Input{Sol: sol, Valid: true, HeadingMag: hdg, Mode: GPSS})
		// autopilot: turn toward the bug at standard rate
		d := math.Max(-3, math.Min(3, geo.Norm180(float64(sim.bug)-hdg)))
		hdg = geo.Norm360(hdg + d)
		pos = geo.Destination(pos, trk, gs/3600)
		*tm = tm.Add(time.Second)
		if i > 300 {
			maxLate = math.Max(maxLate, math.Abs(sol.XTKNM))
		}
	}
	t.Logf("max cross-track after intercept: %.3f NM", maxLate)
	if maxLate > 0.1 {
		t.Fatalf("cross-track %.2f NM after intercept with GPSS", maxLate)
	}
}

func TestCouplerThrottleAndDeadband(t *testing.T) {
	sim := &fakeSim{}
	c := New(sim)
	tm := clock(c)
	sol := nav.Solution{Active: true, SteerMag: 90, TRKMag: 90, GSKt: 120, DTKMag: 90}
	in := Input{Sol: sol, Valid: true, HeadingMag: 90, Mode: GPSS}
	c.Update(in)
	c.Update(in) // too soon
	*tm = tm.Add(time.Second)
	c.Update(in) // unchanged: deadband
	in.Sol.SteerMag = 90.4
	*tm = tm.Add(time.Second)
	c.Update(in) // still inside 1°
	if len(sim.sets) != 1 {
		t.Fatalf("sets %v", sim.sets)
	}
	in.Sol.SteerMag = 95
	*tm = tm.Add(time.Second)
	c.Update(in)
	if len(sim.sets) != 2 || sim.bug != 95 {
		t.Fatalf("sets %v bug %v", sim.sets, sim.bug)
	}
	// nothing sent with no destination, no fix, or on VLOC
	for _, bad := range []Input{{Sol: nav.Solution{}, Valid: true, Mode: GPSS}, {Sol: sol, Valid: false, Mode: GPSS}, {Sol: nav.Solution{Active: true, SteerMag: 200}, Valid: true, Mode: GPSS, VLOC: true}} {
		*tm = tm.Add(time.Second)
		c.Update(bad)
	}
	if len(sim.sets) != 2 {
		t.Fatalf("sent while inactive: %v", sim.sets)
	}
}

func TestHSICourseNotInOBS(t *testing.T) {
	sim := &fakeSim{}
	c := New(sim)
	tm := clock(c)
	sol := nav.Solution{Active: true, SteerMag: 90, TRKMag: 90, GSKt: 120, DTKMag: 233.4}
	c.Update(Input{Sol: sol, Valid: true, HeadingMag: 90, Mode: Off, HSICourse: true})
	if sim.obs != 233 {
		t.Fatalf("NAV1 OBS %v", sim.obs)
	}
	sol.OBSAnnun, sol.DTKMag = "OBS", 100
	*tm = tm.Add(time.Second)
	c.Update(Input{Sol: sol, Valid: true, Mode: Off, HSICourse: true})
	if sim.obs != 233 {
		t.Fatal("course written in OBS mode")
	}
}

func TestGPSOverrideAndRelease(t *testing.T) {
	ds := driverSim{&fakeSim{}}
	c := New(ds)
	tm := clock(c)
	sol := nav.Solution{Active: true, ToIdent: "YSCN", DTKMag: 233, BRGMag: 232, DISNM: 16.5, XTKNM: -0.2, SteerMag: 233, CDIScaleNM: 1}
	c.Update(Input{Sol: sol, Valid: true, Mode: GPSOverride})
	if len(ds.outs) != 1 || ds.outs[0].NextIdent != "YSCN" || ds.outs[0].CrossTrackNM != -0.2 {
		t.Fatalf("outputs %+v", ds.outs)
	}
	if len(ds.sets) != 0 {
		t.Fatalf("heading bug set in override mode: %v", ds.sets)
	}
	// switching to VLOC hands the GPS back
	*tm = tm.Add(time.Second)
	c.Update(Input{Sol: sol, Valid: true, Mode: GPSOverride, VLOC: true})
	if ds.released != 1 {
		t.Fatalf("released %d", ds.released)
	}
	// a simulator without GPSDriver ignores the mode
	plain := &fakeSim{}
	c2 := New(plain)
	clock(c2)
	c2.Update(Input{Sol: sol, Valid: true, Mode: GPSOverride})
	if len(plain.sets) != 0 {
		t.Fatalf("plain sim got %v", plain.sets)
	}
	if Mode(0).Next(-1) != GPSOverride || GPSS.String() != "GPSS (HDG bug)" {
		t.Fatal("mode cycling")
	}
}

// autoSim is a simulator for Auto: it either shows the GPS output it is
// given (accepting) or keeps its own GPS values, and reports flight starts.
type autoSim struct {
	*fakeSim
	accept   bool
	src      string // HSI source
	last     fs.GPSOutput
	override bool
	seq      uint64
	aircraft string
	srcSets  int
}

func (a *autoSim) SetGPSOutput(o fs.GPSOutput) error {
	a.last, a.override, a.src = o, true, "GPS"
	a.outs = append(a.outs, o)
	return nil
}
func (a *autoSim) ReleaseGPS() error               { a.override = false; a.released++; return nil }
func (a *autoSim) FlightSession() (uint64, string) { return a.seq, a.aircraft }
func (a *autoSim) GetNavigation() fs.Navigation {
	n := fs.Navigation{Source: a.src, DesiredTrackMag: 360}
	if a.accept && a.override {
		n.DesiredTrackMag = a.last.DesiredTrackMag
		n.CdiNeedle = int32(-a.last.CrossTrackNM / 2 * 127)
	}
	return n
}
func (a *autoSim) FSSet(v fs.Variable, index uint32, value float32) error {
	if v == fs.NavSource && value == 0 {
		a.src = "VOR1"
		a.srcSets++
	}
	return a.fakeSim.FSSet(v, index, value)
}

// runAuto steps the coupler every 200 ms for d.
func runAuto(c *Coupler, tm *time.Time, in Input, d time.Duration) {
	for end := tm.Add(d); tm.Before(end); *tm = tm.Add(200 * time.Millisecond) {
		c.Update(in)
	}
}

func TestAutoChoosesPerFlight(t *testing.T) {
	yscn := &navdb.Waypoint{Ident: "YSCN"}
	sol := nav.Solution{Active: true, ToIdent: "YSCN", ToWaypoint: yscn, DTKMag: 233, SteerMag: 233, TRKMag: 233, GSKt: 100}
	in := Input{Sol: sol, Valid: true, HeadingMag: 233, Mode: Auto}

	// an aircraft whose avionics ignore the sim GPS variables: GPSS, and
	// the HSI goes back to NAV1 after the test
	ign := &autoSim{fakeSim: &fakeSim{}, src: "VOR1", seq: 1, aircraft: "Dakota"}
	c := New(ign)
	tm := clock(c)
	runAuto(c, tm, in, 10*time.Second)
	if c.Status() != "GPSS: sim GPS ignored" || ign.override || ign.src != "VOR1" || ign.srcSets != 1 {
		t.Fatalf("ignoring sim: status %q override %v src %s", c.Status(), ign.override, ign.src)
	}
	if ign.bug != 233 {
		t.Fatalf("GPSS bug %v", ign.bug)
	}
	if o := ign.outs[0]; o.NextIdent != "TEST" || o.DesiredTrackMag != 323 || o.CrossTrackNM != testXTKNM {
		t.Fatalf("test output %+v", o)
	}

	// a new flight in an aircraft that takes the sim GPS: override
	ign.accept, ign.seq, ign.aircraft = true, 2, "Classic 172"
	runAuto(c, tm, in, 10*time.Second)
	if c.Status() != "Sim GPS accepted" || !ign.override || ign.last.NextIdent != "YSCN" {
		t.Fatalf("accepting sim: status %q override %v last %+v", c.Status(), ign.override, ign.last)
	}

	// leaving Auto releases the GPS; a sim without GPS input is plain GPSS
	in.Mode = Off
	runAuto(c, tm, in, time.Second)
	if ign.override || c.Status() != "" {
		t.Fatalf("Off: override %v status %q", ign.override, c.Status())
	}
	plain := New(&fakeSim{})
	clock(plain)
	plain.Update(Input{Sol: sol, Valid: true, HeadingMag: 233, Mode: Auto})
	if plain.Status() != "GPSS: no sim GPS input" {
		t.Fatalf("plain sim: %q", plain.Status())
	}
}
