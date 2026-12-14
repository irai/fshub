package all

import (
	"context"
	"fmt"
	"image/png"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/g1000"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
)

// The G1000's PFD and MFD on the bus with the demo aircraft: a direct-to
// entered on the PFD is the MFD's too (crossfill on GPS 1); the
// transponder code, the COM standby and the autopilot keys reach the
// simulator through the systems; GTN_SCREENSHOTS saves both displays.
func TestG1000OnTheBus(t *testing.T) {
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
				p := demo.New(demo.Options{Start: start, HeadingMag: 200, IASKt: 110, AltFt: 3500,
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
	pfd := g1000.New(env, "pfd", g1000.PFD)
	mfd := g1000.New(env, "mfd", g1000.MFD)
	ins[1].AddPanel("pfd", pfd)
	ins[1].AddPanel("mfd", mfd)

	waitFor(t, "the demo aircraft reaches both displays", 10*time.Second, func() bool {
		return plane() != nil && pfd.U.Solution().GSKt > 50 && mfd.U.Solution().GSKt > 50
	})
	// Direct-To YSCN on the PFD (PG 5.5)
	pfd.Key("DCT", false)
	for i, c := range "YSCN" {
		if i > 0 {
			pfd.Knob("FMS_OUTER", 1)
		}
		pfd.Knob("FMS_INNER", strings.IndexRune("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", c)+1)
	}
	pfd.Key("ENT", false)
	pfd.Key("ENT", false)
	waitFor(t, "the MFD's FMS goes direct to YSCN too", 5*time.Second, func() bool {
		s := mfd.U.Solution()
		return s.Active && s.DirectTo && s.ToIdent == "YSCN"
	})

	// transponder code 4521 with the PFD softkeys (PG 4.4)
	pfd.Key("SK8", false)
	pfd.Key("SK8", false)
	for _, d := range "4521" {
		pfd.Key("SK"+string(rune(d+1)), false)
	}
	waitFor(t, "the simulator squawks 4521", 10*time.Second, func() bool {
		return plane().GetRadio().Transponder == "4521"
	})

	// COM 1 standby from the MFD's knobs, then the transfer key (PG 4.2)
	before := plane().GetRadio().Com1StandbyFreq
	mfd.Knob("COM_OUTER", 2)
	waitFor(t, "the COM 1 standby moves 2 MHz", 5*time.Second, func() bool {
		return plane().GetRadio().Com1StandbyFreq != before
	})
	sb := plane().GetRadio().Com1StandbyFreq
	mfd.Key("COM_FF", false)
	waitFor(t, "the transfer key swaps COM 1", 5*time.Second, func() bool {
		return plane().GetRadio().Com1ActiveFreq == sb
	})

	// HDG sync and the autopilot keys (PG 1.3, 7.1)
	pfd.Key("HDG_PUSH", false)
	pfd.Key("AP_AP", false)
	pfd.Key("AP_HDG", false)
	waitFor(t, "AP and HDG on in the simulator", 5*time.Second, func() bool {
		ap := plane().GetAutopilot()
		return ap.Master && ap.HeadingHold
	})

	if dir := os.Getenv("GTN_SCREENSHOTS"); dir != "" {
		time.Sleep(time.Second) // a few frames of trends
		for name, u := range map[string]*g1000.Unit{"bus-pfd": pfd.U, "bus-mfd": mfd.U} {
			f, err := os.Create(filepath.Join(dir, "g1000-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, u.Draw())
			f.Close()
		}
		mfd.Key("FPL", false)
		f, _ := os.Create(filepath.Join(dir, "g1000-bus-mfd-fpl.png"))
		png.Encode(f, mfd.U.Draw())
		f.Close()
	}
}
