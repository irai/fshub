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
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
	"github.com/irai/fshub/panels/stec/system50"
)

// The S-TEC System 50 flies the demo aircraft through the gateway's
// servos: nothing in STB, a turn to the bug in HDG with altitude hold,
// then the GNSS switch puts the GTN's GPS steering on HDG and the aircraft
// turns onto the GTN's direct-to.
func TestSTEC50FliesTheDemo(t *testing.T) {
	synctest.Test(t, stec50FliesTheDemo)
}

func stec50FliesTheDemo(t *testing.T) {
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
	ap := system50.NewPanel(system50.DefaultConfig())
	ins[1].AddPanel("stec", ap)

	waitFor(t, "RDY: the servos and the attitude reach the S-TEC", 10*time.Second, func() bool {
		in := ap.A.LastInputs()
		return plane() != nil && ap.Status().RDY && in.BugOK && in.AirOK
	})
	bug := geo.Norm360(math.Round(dtk) - 20) // 60° left of the heading
	plane().FSSet(fs.InstrumentHeadingBug, 0, float32(bug))

	ap.Key("ON/OFF", false)
	time.Sleep(3 * time.Second) // longer than the servos get to engage
	if s := ap.Status(); !s.AP || s.Mode != system50.STB || ap.A.LastInputs().Servo.Engaged != 0 || plane().GetAutopilot().Master {
		t.Fatalf("STB is not a standby: %+v, servos %b, aircraft shows AP %v", s, ap.A.LastInputs().Servo.Engaged, plane().GetAutopilot().Master)
	}
	ap.Key("PUSH", false) // HDG/STB
	waitFor(t, "the servos on the roll axis only, the aircraft shows AP on", 3*time.Second, func() bool {
		return ap.A.LastInputs().Servo.Engaged == 1 && plane().GetAutopilot().Master
	})
	ap.Key("ALT", false)
	waitFor(t, "HDG and ALT", 3*time.Second, func() bool {
		s := ap.Status()
		return s.Mode == system50.HDG && s.ALT && plane().GetAutopilot().HeadingHold && plane().GetAutopilot().AltitudeHold
	})
	alt := ap.Status().AltRef
	waitFor(t, "on the bug, altitude held", 60*time.Second, func() bool {
		ci := plane().GetCoreInstruments()
		return math.Abs(geo.Norm180(ci.HeadingIndicator-bug)) < 3 && math.Abs(ci.RollDegrees) < 3
	})
	if ci := plane().GetCoreInstruments(); math.Abs(ci.IndicatedAltitute-alt) > 80 {
		t.Fatalf("altitude %.0f after the turn, want %.0f held", ci.IndicatedAltitute, alt)
	}

	// GNSS: the GTN's direct-to, 20° right of the bug, flown in HD
	gtn.U.Nav.DirectTo(dest[0])
	waitFor(t, "the S-TEC sees the GTN's steering", 5*time.Second, func() bool { return ap.A.LastInputs().Steer.OK })
	ap.Key("GNSS", false)
	waitFor(t, "GPSS on the aircraft's display", 3*time.Second, func() bool {
		return ap.State().LatActive == "GPS" && plane().GetAutopilot().NavHold
	})
	waitFor(t, "the aircraft turns onto the GTN's course", 60*time.Second, func() bool {
		s := gtn.U.Solution()
		return math.Abs(geo.Norm180(s.TRKMag-s.DTKMag)) < 5 && math.Abs(s.XTKNM) < 0.2
	})
	if ci := plane().GetCoreInstruments(); math.Abs(ci.IndicatedAltitute-alt) > 80 {
		t.Fatalf("altitude %.0f, want %.0f held through the turn", ci.IndicatedAltitute, alt)
	}

	ap.Key("DISC", false)
	waitFor(t, "AP off, the servos let go", 2*time.Second, func() bool {
		return !ap.Status().AP && !plane().GetAutopilot().Master && ap.A.LastInputs().Servo.Engaged == 0
	})
}
