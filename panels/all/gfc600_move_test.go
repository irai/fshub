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
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/gfc600"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
)

// moverPanel only sends commands, as the instructor station does.
type moverPanel struct{ ready chan bus.Port }

func (m *moverPanel) Descriptor() bus.Descriptor {
	return bus.NewDescriptor("fshub.instructor", bus.KindSoftware)
}

func (m *moverPanel) Run(ctx context.Context, port bus.Port) error {
	m.ready <- port
	<-ctx.Done()
	return nil
}

// After the instructor moves the aircraft, with the AP off and the bug
// somewhere else, the GFC sets the bug to the heading it was moved to and
// engages the AP in HDG and ALT there, so the pilot has time to take over.
func TestGFC600EngagesAfterAMove(t *testing.T) { synctest.Test(t, gfc600EngagesAfterAMove) }

func gfc600EngagesAfterAMove(t *testing.T) {
	env := &navbus.Env{DB: navdb.Demo()}
	start := geo.LatLon{Lat: -33.9244, Lon: 150.9883}
	var planeP atomic.Pointer[demo.Sim]
	plane := func() *demo.Sim { return planeP.Load() }
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var ins []*bus.Instance
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = sim.Hooks{NoReal: true, DemoOn: func() bool { return true }, NewDemo: func() fs.FlightSimulatorInterface {
				p := demo.New(demo.Options{Start: start, HeadingMag: 100, IASKt: 120, AltFt: 3500,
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
	gfc := gfc600.NewPanel(gfc600.DefaultConfig())
	ins[1].AddPanel("gfc", gfc)
	mover := &moverPanel{ready: make(chan bus.Port, 1)}
	ins[1].AddPanel("ios", mover)
	port := <-mover.ready

	waitFor(t, "the servos, the bug and the air data reach the GFC", 10*time.Second, func() bool {
		in := gfc.A.LastInputs()
		return plane() != nil && gfc.A.Ready() && in.BugOK && in.AirOK && in.PosOK
	})
	plane().FSSet(fs.InstrumentHeadingBug, 0, 300)
	time.Sleep(2 * time.Second)
	if s := gfc.State(); s.AP || s.FD {
		t.Fatalf("AP or FD on before the move: %+v", s)
	}

	// 30 NM south at 6000 ft, heading 200°T
	to := geo.LatLon{Lat: start.Lat - 0.5, Lon: start.Lon}
	var err error
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_, err = port.Command(ctx, bus.ToRole("sim"), labels.CmdSimPosition,
			labels.SimPositionCmd{Lat: to.Lat, Lon: to.Lon, AltFt: 6000, HeadingTrue: 200, IASKt: 120}.Append(nil))
		cancel()
		if err == nil {
			break
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	hdgMag := geo.Norm360(200 - navbus.MagVarAt(env.DB, to))
	waitFor(t, "AP in HDG and ALT at the new place, the bug on the heading", 10*time.Second, func() bool {
		s := gfc.State()
		ap := plane().GetAutopilot()
		return s.AP && s.LatActive == "HDG" && s.VertActive == "ALT" &&
			math.Abs(geo.Norm180(float64(ap.HeadingLock)-hdgMag)) <= 3
	})
	// it flies on there: no turn back to 300, no climb or descent back
	time.Sleep(20 * time.Second)
	ci := plane().GetCoreInstruments()
	if d := geo.Norm180(ci.HeadingIndicator - hdgMag); math.Abs(d) > 5 {
		t.Errorf("heading %.0f, want about %.0f", ci.HeadingIndicator, hdgMag)
	}
	if math.Abs(ci.IndicatedAltitute-6000) > 100 {
		t.Errorf("altitude %.0f, want about 6000", ci.IndicatedAltitute)
	}
}
