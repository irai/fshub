package link

import (
	"testing"
	"time"

	"github.com/irai/fshub/fs"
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

func TestNeverWritesHeadingBug(t *testing.T) {
	sol := nav.Solution{Active: true, ToIdent: "YSCN", SteerMag: 90, SteerXTKNM: 0.5, TRKMag: 90, GSKt: 120, DTKMag: 90}
	for m := Off; m < modeCount; m++ {
		sim := &fakeSim{}
		c := New(sim)
		tm := clock(c)
		for i := 0; i < 50; i++ {
			c.Update(Input{Sol: sol, Valid: true, HeadingMag: 80, Mode: m, HSICourse: true})
			*tm = tm.Add(200 * time.Millisecond)
		}
		for _, s := range sim.sets {
			if s == fs.InstrumentHeadingBug.Name {
				t.Fatalf("mode %v wrote the heading bug", m)
			}
		}
		if sim.obs != 90 {
			t.Fatalf("mode %v: CDI course %v", m, sim.obs)
		}
	}
}

// TestOutputInHold: on the outbound side the simulator gets the racetrack's
// cross-track and track error, not the inbound course's.
func TestOutputInHold(t *testing.T) {
	o := Output(nav.Solution{Active: true, DTKMag: 232, XTKNM: 1.4, TKE: 178, SteerMag: 52, SteerXTKNM: -0.1, TRKMag: 50})
	if o.CrossTrackNM != -0.1 || o.TrackErrorDeg != -2 || o.DesiredTrackMag != 232 || o.CourseToSteerMag != 52 {
		t.Errorf("in a hold: %+v", o)
	}
	o = Output(nav.Solution{Active: true, DTKMag: 232, XTKNM: 0.3, SteerXTKNM: 0.3, TKE: 4, SteerMag: 240, TRKMag: 236})
	if o.CrossTrackNM != 0.3 || o.TrackErrorDeg != 4 {
		t.Errorf("on a leg: %+v", o)
	}
}

func TestCourseThrottleAndDeadband(t *testing.T) {
	sim := &fakeSim{}
	c := New(sim)
	tm := clock(c)
	sol := nav.Solution{Active: true, SteerMag: 90, TRKMag: 90, GSKt: 120, DTKMag: 90}
	in := Input{Sol: sol, Valid: true, HeadingMag: 90, Mode: CourseOnly, HSICourse: true}
	c.Update(in)
	c.Update(in) // too soon
	*tm = tm.Add(time.Second)
	c.Update(in) // unchanged: deadband
	in.Sol.DTKMag = 90.4
	*tm = tm.Add(time.Second)
	c.Update(in) // still inside 1°
	if len(sim.sets) != 1 {
		t.Fatalf("sets %v", sim.sets)
	}
	in.Sol.DTKMag = 95
	*tm = tm.Add(time.Second)
	c.Update(in)
	if len(sim.sets) != 2 || sim.obs != 95 {
		t.Fatalf("sets %v course %v", sim.sets, sim.obs)
	}
	// nothing sent with no destination, no fix, or on VLOC
	for _, bad := range []Input{{Sol: nav.Solution{}, Valid: true, HSICourse: true}, {Sol: sol, Valid: false, HSICourse: true}, {Sol: nav.Solution{Active: true, DTKMag: 200}, Valid: true, HSICourse: true, VLOC: true}} {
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
	sol := nav.Solution{Active: true, ToIdent: "YSCN", DTKMag: 233, BRGMag: 232, DISNM: 16.5, XTKNM: -0.2, SteerXTKNM: -0.2, SteerMag: 233, CDIScaleNM: 1}
	c.Update(Input{Sol: sol, Valid: true, Mode: GPSOverride})
	if len(ds.outs) != 1 || ds.outs[0].NextIdent != "YSCN" || ds.outs[0].CrossTrackNM != -0.2 {
		t.Fatalf("outputs %+v", ds.outs)
	}
	if len(ds.sets) != 0 {
		t.Fatalf("sim variables set in override mode without HSI course: %v", ds.sets)
	}
	// with HSI course on, the CDI course follows the leg in override too
	*tm = tm.Add(time.Second)
	c.Update(Input{Sol: sol, Valid: true, Mode: GPSOverride, HSICourse: true})
	if ds.obs != 233 || ds.bug != 0 {
		t.Fatalf("override: CDI course %v heading bug %v", ds.obs, ds.bug)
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
	if Mode(0).Next(-1) != GPSOverride || CourseOnly.String() != "Course only" {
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
	in := Input{Sol: sol, Valid: true, HeadingMag: 233, Mode: Auto, HSICourse: true}

	// an aircraft whose avionics ignore the sim GPS variables: the CDI course only, and
	// the HSI goes back to NAV1 after the test
	ign := &autoSim{fakeSim: &fakeSim{}, src: "VOR1", seq: 1, aircraft: "Dakota"}
	c := New(ign)
	tm := clock(c)
	runAuto(c, tm, in, 10*time.Second)
	if c.Status() != "Course only: sim GPS ignored" || ign.override || ign.src != "VOR1" || ign.srcSets != 1 {
		t.Fatalf("ignoring sim: status %q override %v src %s", c.Status(), ign.override, ign.src)
	}
	if ign.obs != 233 || ign.bug != 0 {
		t.Fatalf("CDI course %v heading bug %v", ign.obs, ign.bug)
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

	// leaving Auto releases the GPS; a sim without GPS input gets the CDI course only
	in.Mode = Off
	runAuto(c, tm, in, time.Second)
	if ign.override || c.Status() != "" {
		t.Fatalf("Off: override %v status %q", ign.override, c.Status())
	}
	plain := New(&fakeSim{})
	clock(plain)
	plain.Update(Input{Sol: sol, Valid: true, HeadingMag: 233, Mode: Auto})
	if plain.Status() != "Course only: no sim GPS input" {
		t.Fatalf("plain sim: %q", plain.Status())
	}
}
