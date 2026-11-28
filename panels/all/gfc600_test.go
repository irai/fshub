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
	"github.com/irai/fshub/panels/garmin/gfc600"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
)

// The GFC 600 flies the demo aircraft through its controls, with the
// simulator's own autopilot off: the GFC on one instance works out the
// modes and the flight director, the servos on the gateway move the
// aileron, elevator, rudder and trim. HDG turns to the bug, VS climbs and
// ALTS captures the selected altitude, then NAV couples to the GTN's
// direct-to.
func TestGFC600FliesTheDemo(t *testing.T) {
	// fake clock: the flight takes no real time (see flightctl_test.go)
	synctest.Test(t, gfc600FliesTheDemo)
}

func gfc600FliesTheDemo(t *testing.T) {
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
				p := demo.New(demo.Options{Start: start, HeadingMag: geo.Norm360(dtk + 40), IASKt: 120, AltFt: 3500,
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
	ins[1].AddPanel("gtn", gtn)
	gfc := gfc600.NewPanel(gfc600.DefaultConfig())
	ins[1].AddPanel("gfc", gfc)

	waitFor(t, "the servos, the bug and the selected altitude reach the GFC", 10*time.Second, func() bool {
		in := gfc.A.LastInputs()
		return plane() != nil && gfc.A.Ready() && in.BugOK && in.SelAltOK && in.AirOK
	})
	// the aircraft heads 40° right of the destination; the bug is 20° left
	// of it, a 60° turn
	bug := geo.Norm360(math.Round(dtk) - 20)
	plane().FSSet(fs.InstrumentHeadingBug, 0, float32(bug))

	gfc.Key("AP", false)
	waitFor(t, "AP engaged in ROL and PIT", 3*time.Second, func() bool {
		s := gfc.State()
		return s.AP && s.LatActive == "ROL" && s.VertActive == "PIT"
	})
	// the demo has no autopilot of its own: AP_STATE shows the GFC's
	waitFor(t, "the servos fly, and the aircraft shows the GFC's AP on", 3*time.Second, func() bool {
		ap := plane().GetAutopilot()
		return ap.Master && !ap.HeadingHold && ap.AttitudeHold && gfc.A.LastInputs().Servo.Engaged != 0
	})
	// selected once the servos fly: before, the simulator's own autopilot
	// would have started the climb
	plane().FSSet(fs.AutopilotAltitude, 0, 3900)
	waitFor(t, "the GFC sees the selected altitude", 3*time.Second, func() bool { return gfc.A.LastInputs().SelAlt == 3900 })
	gfc.Key("HDG", false)
	gfc.Key("VS", false)
	gfc.Knob("WHEEL", 7)
	waitFor(t, "HDG and VS 700 fpm", 3*time.Second, func() bool {
		s := gfc.State()
		return s.LatActive == "HDG" && s.VertActive == "VS" && s.VSRefFPM >= 600 && s.VertArm1 == "ALTS"
	})
	waitFor(t, "the aircraft shows HDG and VS, with its own bug and selected altitude", time.Second, func() bool {
		ap := plane().GetAutopilot()
		return ap.Master && ap.HeadingHold && ap.VsHold && ap.AltitudeArm && ap.VerticalHoldLock >= 600 &&
			ap.HeadingLock == uint32(bug)%360 && ap.AltitudeTarget == 3900
	})

	waitFor(t, "on the bug, level at the selected altitude", 70*time.Second, func() bool {
		ci := plane().GetCoreInstruments()
		s := gfc.State()
		return math.Abs(geo.Norm180(ci.HeadingIndicator-bug)) < 3 && s.VertActive == "ALT" &&
			math.Abs(ci.IndicatedAltitute-3900) < 60 && math.Abs(ci.RollDegrees) < 5
	})

	// NAV: a direct-to on the GTN, about 20° right of the heading
	gtn.U.Nav.DirectTo(dest[0])
	waitFor(t, "the GFC sees the GTN's course", 5*time.Second, func() bool { return gfc.A.LastInputs().Nav.Valid })
	gfc.Key("NAV", false)
	waitFor(t, "NAV GPS active, on the GFC and the aircraft", 5*time.Second, func() bool {
		return gfc.State().LatActive == "GPS" && plane().GetAutopilot().NavHold
	})
	waitFor(t, "the aircraft turns onto the GTN's course", 50*time.Second, func() bool {
		s := gtn.U.Solution()
		return math.Abs(geo.Norm180(s.TRKMag-s.DTKMag)) < 5 && math.Abs(s.XTKNM) < 0.2
	})
	ci := plane().GetCoreInstruments()
	if math.Abs(ci.IndicatedAltitute-3900) > 60 {
		t.Fatalf("altitude %.0f, want 3900 held through the turn", ci.IndicatedAltitute)
	}

	// AP off: the servos let go and the simulator flies on by itself
	gfc.Key("DISC", false)
	waitFor(t, "AP off, on the GFC and the aircraft", 2*time.Second, func() bool {
		return !gfc.State().AP && !plane().GetAutopilot().Master
	})
}
