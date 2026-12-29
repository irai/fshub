package all

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/flightctl"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
)

// With no simulator, the demo aircraft is the gateway's simulator. A tester
// flies it from the Demo Aircraft window, by hand and to a heading, onto the
// course of a GTN on another host.
func TestDemoAircraftWindowWithTheGTN(t *testing.T) {
	// In a synctest bubble the demo aircraft and every timer run on a fake
	// clock that jumps ahead whenever all goroutines wait, so the flight
	// takes no real time.
	synctest.Test(t, demoAircraftWindowWithTheGTN)
}

func demoAircraftWindowWithTheGTN(t *testing.T) {
	env := &navbus.Env{DB: navdb.Demo()}
	start := geo.LatLon{Lat: -33.9244, Lon: 150.9883}
	dest := env.DB.Find("YSCN", start)
	if len(dest) == 0 {
		t.Fatal("demo data has no YSCN")
	}
	mv := navbus.MagVarAt(env.DB, start)
	dtk := geo.Norm360(geo.Bearing(start, dest[0].Pos) - mv)
	var planeP atomic.Pointer[demo.Sim]
	plane := func() *demo.Sim { return planeP.Load() }
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var ins []*bus.Instance
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = sim.Hooks{NoReal: true, Extensions: sim.DefaultExtensions(), DemoOn: func() bool { return true }, NewDemo: func() fs.FlightSimulatorInterface {
				// 30° right of the course
				p := demo.New(demo.Options{Start: start, HeadingMag: geo.Norm360(dtk + 30), IASKt: 120, AltFt: 3500,
					MagVar: func(p geo.LatLon) float64 { return navbus.MagVarAt(env.DB, p) }})
				planeP.Store(p)
				return p
			}}
		}
		in, _ := bus.New(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		ins = append(ins, in)
	}
	gtn := gtn625.New(env, "screen")
	gtn.U.Nav.DirectTo(dest[0])
	ins[1].AddPanel("gtn", gtn)
	flt := flightctl.NewWithEnv(env)
	ins[1].AddPanel("flt", flt)
	ci := func() fs.CoreInstruments { return plane().GetCoreInstruments() }
	flownBy := func(who, how string) {
		t.Helper()
		waitFor(t, "flown by "+who+" "+how, 5*time.Second, func() bool { w, h := flt.Pilot(); return w == who && h == how })
	}
	heading := func(want float64) {
		t.Helper()
		waitFor(t, "the heading", 60*time.Second, func() bool { return math.Abs(geo.Norm180(ci().HeadingIndicator-want)) < 1 })
	}

	// the demo's own pilot has it at the start; the stick takes it: three
	// steps left, and the servos hold a 15° bank
	flownBy("Demo pilot", "holding altitude")
	flt.Roll(-3)
	waitFor(t, "15° left bank", 10*time.Second, func() bool { return math.Abs(ci().RollDegrees+15) < 1 })
	flownBy("You", "with the stick")
	time.Sleep(3 * time.Second)
	if b := ci().RollDegrees; math.Abs(b+15) > 1.5 {
		t.Fatalf("bank %.1f, want 15 left held", b)
	}
	waitFor(t, "the aircraft turns onto the GTN's course", 30*time.Second, func() bool {
		return math.Abs(geo.Norm180(ci().HeadingIndicator-dtk)) < 10
	})
	flt.Key("LEVEL", false)
	waitFor(t, "wings level", 5*time.Second, func() bool { return ci().RollDegrees == 0 })
	flownBy("Demo pilot", "straight and level")
	if a := ci().IndicatedAltitute; math.Abs(a-3500) > 100 {
		t.Fatalf("altitude %.0f after a turn with the stick, want 3500", a)
	}

	// FLY HDG: the aircraft turns to the heading set, and follows it
	flt.Knob("HDG", 40)
	want := flt.HeadingBug()
	flt.Key("FLY_HDG", false)
	heading(want)
	flownBy("Demo pilot", "to the heading")
	flt.Knob("HDG", -60)
	want = flt.HeadingBug()
	heading(want)
	// the course is NAV 1's OBS
	flt.Knob("CRS", 7)
	crs := flt.Course()
	waitFor(t, "the OBS", 3*time.Second, func() bool { return math.Abs(plane().GetNavigation().ObsCourseMag-crs) < 0.5 })

	// nose up by hand and a faster speed: it climbs, away from the heading
	// mode; LEVEL, and it holds the altitude it reached
	flt.Knob("SPD", 30)
	waitFor(t, "faster", 15*time.Second, func() bool { return ci().IAS > 140 })
	flt.Pitch(5)
	waitFor(t, "climbing", 15*time.Second, func() bool { return ci().VSI > 200 })
	flownBy("You", "with the stick")
	// the pitch and a bank stay where they are put, while the speed changes
	flt.Roll(3)
	time.Sleep(8 * time.Second)
	pitch := ci().PitchDegrees
	if pitch < 4 || pitch > 8 {
		t.Fatalf("pitch %.1f with 5 up from level selected", pitch)
	}
	for i := range 60 {
		if i == 20 {
			flt.Knob("SPD", -50)
		}
		time.Sleep(time.Second)
		c := ci()
		if math.Abs(c.RollDegrees-15) > 1 || math.Abs(c.PitchDegrees-pitch) > 1.5 {
			t.Fatalf("after %d s: bank %.1f pitch %.1f, want 15 and %.1f held", i, c.RollDegrees, c.PitchDegrees, pitch)
		}
	}
	waitFor(t, "above 3600 ft", 30*time.Second, func() bool { return ci().IndicatedAltitute > 3600 })
	savePNG(t, "demo-aircraft.png", flt.DrawScaled(2))
	flt.Key("LEVEL", false)
	waitFor(t, "level again", 5*time.Second, func() bool { return ci().VSI == 0 })
	held := ci().IndicatedAltitute
	time.Sleep(10 * time.Second)
	if a := ci().IndicatedAltitute; math.Abs(a-held) > 100 || a < 3600 {
		t.Fatalf("altitude %.0f after LEVEL at %.0f", a, held)
	}

	// PAUSE stops it where it is, and RESUME goes on
	flt.Key("PAUSE", false)
	waitFor(t, "paused", 5*time.Second, plane().Paused)
	at := ci()
	time.Sleep(5 * time.Second)
	if b := ci(); b.Latitude != at.Latitude || b.Longitude != at.Longitude {
		t.Fatal("it moved while paused")
	}
	flt.Key("PAUSE", false)
	waitFor(t, "resumed", 5*time.Second, func() bool { return !plane().Paused() })

	// the instructor puts it somewhere else, slower: the window follows
	plane().SetPosition(fs.Position{Lat: -35, Lon: 149, AltFt: 5000, HeadingTrue: 90, IASKt: 90})
	waitFor(t, "the new speed", 5*time.Second, func() bool { return math.Abs(flt.Speed()-90) < 1 })
}
