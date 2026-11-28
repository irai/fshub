package all

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/gfc600"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
)

// The GFC 600 flies the RNAV 36 (LPV) at the fictional KXMP on the demo
// aircraft, coupled to a GTN over the bus: HDG and ALT toward the final
// course, APR arms GPS and GP, GPS captures, GP captures from below and
// the GFC flies down the glidepath. The GTN's glidepath reaches the GFC in
// NAV_SOLUTION (PG 2.3, 2.5).
func TestGFC600FliesAnRNAVApproach(t *testing.T) {
	// fake clock: the flight takes no real time (see flightctl_test.go)
	synctest.Test(t, gfc600FliesAnRNAVApproach)
}

func gfc600FliesAnRNAVApproach(t *testing.T) {
	f, err := os.Open("../../gns/navdb/testdata/kxmp.cifp")
	if err != nil {
		t.Fatal(err)
	}
	pdb, err := navdb.LoadCIFP(f, nil)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	procs := pdb.Airport("KXMP")
	var rnav *navdb.Procedure
	for _, p := range procs.Approaches {
		if p.Name == "RNAV 36" {
			rnav = p
		}
	}
	env := &navbus.Env{DB: navdb.Demo(), CIFP: pdb}
	// 1 NM before the FAF (6 NM from RW36, path at about 3960 ft), 0.5 NM
	// east of the course, heading 20° toward it at 3500 ft: below the path
	thr := procs.Runways["RW36"]
	start := geo.Destination(geo.Destination(thr, 180, 6), 90, 0.5)
	var planeP atomic.Pointer[demo.Sim]
	plane := func() *demo.Sim { return planeP.Load() }
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var ins []*bus.Instance
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = sim.Hooks{NoReal: true, DemoOn: func() bool { return true }, NewDemo: func() fs.FlightSimulatorInterface {
				p := demo.New(demo.Options{Start: start, HeadingMag: 337, IASKt: 110, AltFt: 3500,
					MagVar: func(geo.LatLon) float64 { return 3 }})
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
	plane().FSSet(fs.InstrumentHeadingBug, 0, 337)
	gtn.U.Do(func(e *nav.Engine) {
		e.DirectTo(procs.Airport)
		if err := e.LoadProcedure(nav.ProcRef{Proc: rnav, Trans: navdb.VectorsOption}); err != nil {
			t.Error(err)
		}
		e.ActivateVTF()
	})
	waitFor(t, "the GFC sees the GTN's course and glidepath", 10*time.Second, func() bool {
		n := gfc.A.LastInputs().Nav
		return n.Valid && n.VOK
	})
	gfc.Key("AP", false)
	waitFor(t, "AP engaged", 3*time.Second, func() bool { return gfc.State().AP })
	plane().FSSet(fs.AutopilotAltitude, 0, 3000) // the missed approach altitude, below: ignored on GP
	gfc.Key("ALT", false)
	gfc.Key("HDG", false)
	gfc.Key("APR", false)
	waitFor(t, "HDG and ALT, GPS and GP armed", 3*time.Second, func() bool {
		s := gfc.State()
		return s.LatActive == "HDG" && s.VertActive == "ALT" && s.LatArmed == "GPS" && s.VertArm1 == "GP"
	})
	waitFor(t, "GPS captures", 60*time.Second, func() bool { return gfc.State().LatActive == "GPS" })
	waitFor(t, "GP captures from below", 90*time.Second, func() bool { return gfc.State().VertActive == "GP" })
	in := gfc.A.LastInputs()
	t.Logf("GP at %.0f ft, %.0f ft off the path", in.Alt, in.Nav.VDevFt)
	// down the path: 20 s to settle, then on it within 50 ft and on course
	time.Sleep(20 * time.Second)
	worst, worstDev := 0.0, 0.0
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		in := gfc.A.LastInputs()
		worst = math.Max(worst, math.Abs(in.Nav.VDevFt))
		worstDev = math.Max(worstDev, math.Abs(in.Nav.Dev))
		if s := gfc.State(); s.VertActive != "GP" || s.LatActive != "GPS" || !s.AP {
			t.Fatalf("left the approach: %+v", s)
		}
	}
	in = gfc.A.LastInputs()
	t.Logf("on final: %.0f ft, %.0f fpm; largest path error %.0f ft, largest CDI %.2f", in.Alt, in.VS, worst, worstDev)
	if worst > 50 || worstDev > 0.3 {
		t.Fatalf("path error %.0f ft, CDI %.2f", worst, worstDev)
	}
	if in.VS > -400 || in.Alt > 3300 {
		t.Fatalf("not descending on the path: %.0f ft at %.0f fpm", in.Alt, in.VS)
	}
	gfc.Key("DISC", false)
}
