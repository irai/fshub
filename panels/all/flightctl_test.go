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
	flt.Key("NAV", false)
	waitFor(t, "NAV engaged", 3*time.Second, func() bool { return flt.ModeText() == "NAV  ALT" })

	// the coupler's Auto check (about 7 s) finds the demo takes the GPS,
	// then NAV turns the aircraft onto the course
	waitFor(t, "the aircraft turns onto the GTN's course", 30*time.Second, func() bool {
		hdg := plane().GetCoreInstruments().HeadingIndicator
		return math.Abs(geo.Norm180(hdg-dtk)) < 8
	})
	sol := gtn.U.Solution()
	if math.Abs(sol.XTKNM) > 0.3 {
		t.Fatalf("cross-track %.2f NM after the turn", sol.XTKNM)
	}
	// the panel's HSI shows the GTN's course and deviation
	waitFor(t, "HSI matches the GTN", 3*time.Second, func() bool {
		s, d := gtn.U.Solution(), flt.CDI()
		return math.Abs(geo.Norm180(d.CourseMag-s.DTKMag)) < 1 && s.CDIScaleNM > 0 && math.Abs(d.Dev+s.XTKNM/s.CDIScaleNM) < 0.1
	})

	// HDG: the aircraft leaves the course for the bug
	flt.Key("HDG", false)
	flt.Knob("HDG", 0)
	for i := 0; i < 4; i++ {
		flt.Knob("HDG", -10)
	}
	bug := flt.HeadingBug()
	waitFor(t, "the aircraft turns to the bug", 25*time.Second, func() bool {
		return math.Abs(geo.Norm180(plane().GetCoreInstruments().HeadingIndicator-bug)) < 3
	})
	// speed and altitude from the panel
	flt.Knob("SPD", 30)
	flt.Key("UP", false)
	waitFor(t, "faster and climbing", 10*time.Second, func() bool {
		ci := plane().GetCoreInstruments()
		return ci.IAS > 140 && ci.VSI > 0
	})
	savePNG(t, "flightctl-demo.png", flt.DrawScaled(2))
}
