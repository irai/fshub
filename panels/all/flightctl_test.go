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
// flies it from the flight test panel: NAV follows the GTN's direct-to
// through the gateway's coupler, and the panel's HSI shows the GTN's
// deviation.
func TestFlightPanelFliesTheDemoWithTheGTN(t *testing.T) {
	// In a synctest bubble the demo aircraft and every timer run on a fake
	// clock that jumps ahead whenever all goroutines wait, so the flight
	// takes no real time.
	synctest.Test(t, flightPanelFliesTheDemoWithTheGTN)
}

func flightPanelFliesTheDemoWithTheGTN(t *testing.T) {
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
			cfg.Sim = sim.Hooks{NoReal: true, DemoOn: func() bool { return true }, NewDemo: func() fs.FlightSimulatorInterface {
				// 30° off the course, so NAV has to turn the aircraft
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
	flt := flightctl.New()
	ins[1].AddPanel("flt", flt)

	waitFor(t, "the GTN is the coupled nav source", 5*time.Second, func() bool { return flt.CDI().Source == "GPS" && flt.CDI().Valid })
	ci := func() fs.CoreInstruments { return plane().GetCoreInstruments() }

	// the demo starts holding its altitude, which is an autopilot: the
	// stick is off until AP DISENGAGE
	waitFor(t, "the autopilot seen", 3*time.Second, flt.APEngaged)
	flt.Roll(-3)
	if _, _, held := flt.Stick(); held {
		t.Fatal("the stick moved while the autopilot flies")
	}
	flt.Key("AP_DISC", false)
	waitFor(t, "the autopilot off", 3*time.Second, func() bool { return !flt.APEngaged() })

	// three clicks of ROLL L: the servos bank the aircraft 15° left and it
	// turns toward the course (its heading is 30° right of it)
	flt.Roll(-3)
	waitFor(t, "15° left bank", 10*time.Second, func() bool { return math.Abs(ci().RollDegrees+15) < 1 })
	time.Sleep(3 * time.Second)
	if b := ci().RollDegrees; math.Abs(b+15) > 1.5 {
		t.Fatalf("bank %.1f, want 15 left held", b)
	}
	waitFor(t, "the aircraft turns onto the GTN's course", 30*time.Second, func() bool {
		return math.Abs(geo.Norm180(ci().HeadingIndicator-dtk)) < 10
	})
	// LEVEL lets go: the demo's test pilot rolls the wings level
	flt.Level()
	waitFor(t, "wings level", 5*time.Second, func() bool { return math.Abs(ci().RollDegrees) < 1 })

	// the panel's HSI shows the GTN's course and deviation
	waitFor(t, "HSI matches the GTN", 3*time.Second, func() bool {
		s, d := gtn.U.Solution(), flt.CDI()
		return math.Abs(geo.Norm180(d.CourseMag-s.DTKMag)) < 1 && s.CDIScaleNM > 0 && math.Abs(d.Dev+s.XTKNM/s.CDIScaleNM) < 0.1
	})

	// pitch up by hand and a faster speed: the aircraft climbs; LEVEL and
	// it holds the altitude it reached
	flt.Knob("SPD", 30)
	waitFor(t, "faster", 15*time.Second, func() bool { return ci().IAS > 140 })
	flt.Pitch(5)
	waitFor(t, "climbing", 15*time.Second, func() bool { return ci().VSI > 200 })
	waitFor(t, "above 3600 ft", 30*time.Second, func() bool { return ci().IndicatedAltitute > 3600 })
	savePNG(t, "flightctl-demo.png", flt.DrawScaled(2))
	flt.Level()
	waitFor(t, "level again", 5*time.Second, func() bool { return ci().VSI == 0 })
	held := ci().IndicatedAltitute
	time.Sleep(10 * time.Second)
	if a := ci().IndicatedAltitute; math.Abs(a-held) > 100 || a < 3600 {
		t.Fatalf("altitude %.0f after LEVEL at %.0f", a, held)
	}
}
