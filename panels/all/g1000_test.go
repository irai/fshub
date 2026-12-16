package all

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/garmin/g1000"
	"github.com/irai/fshub/panels/garmin/gfc600"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
)

// The G1000's PFD and MFD on the bus with the demo aircraft: a direct-to
// entered on the PFD is the MFD's too (crossfill on GPS 1); the
// transponder code, the COM standby and the autopilot keys reach the
// simulator through the systems; GTN_SCREENSHOTS saves both displays.
func TestG1000OnTheBus(t *testing.T) {
	env := &navbus.Env{DB: navdb.Demo(), Terrain: hills(t)}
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

	// synthetic vision with every option (PG 8), from the XPDR level
	for _, k := range []string{"BACK", "PFD", "SYN VIS", "SYN TERR", "PATHWAY", "HRZN HDG", "APTSIGNS"} {
		pressSoftkey(t, pfd.U, k)
	}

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

// pressSoftkey presses the softkey labelled label.
func pressSoftkey(t *testing.T, u *g1000.Unit, label string) {
	t.Helper()
	k := u.Softkeys()
	for i, l := range k {
		if l == label {
			u.Key("SK"+strconv.Itoa(i+1), false)
			return
		}
	}
	t.Fatalf("no %s softkey in %q", label, k)
}

// hills is a synthetic terrain tile around Bankstown: rolling hills from
// 100 to 900 m, for synthetic vision.
func hills(t *testing.T) *terrain.DB {
	t.Helper()
	dir := t.TempDir()
	err := terrain.WriteHGT(filepath.Join(dir, "S34E150.hgt"), 121, func(r, c int) int16 {
		return int16(500 + 400*math.Sin(float64(r)/7)*math.Cos(float64(c)/9))
	})
	if err != nil {
		t.Fatal(err)
	}
	d, err := terrain.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// The ALT knob with fshub's autopilot holding an altitude (PG 1.3, 2.3).
// The selected altitude is AP 1's shared state: turned on the MFD, it shows
// on the PFD, reaches the aircraft, and reaches the GFC 600. The altitude
// the GFC holds is another number, and stays: the PFD used to show that one
// as the selected altitude, so the knob looked dead.
func TestG1000AltKnobWithAltitudeHeld(t *testing.T) {
	synctest.Test(t, testG1000AltKnobWithAltitudeHeld)
}

func testG1000AltKnobWithAltitudeHeld(t *testing.T) {
	ins, _, plane := demoRig(t, 3)
	env := &navbus.Env{DB: navdb.Demo()}
	pfd, mfd := g1000.New(env, "pfd", g1000.PFD), g1000.New(env, "mfd", g1000.MFD)
	ins[1].AddPanel("pfd", pfd)
	ins[2].AddPanel("mfd", mfd)
	gfc := gfc600.NewPanel(gfc600.DefaultConfig())
	ins[1].AddPanel("gfc", gfc)
	alt := func(p *g1000.Panel) int { a, _ := p.Controls().APC(); return a.Altitude }
	waitFor(t, "both displays have the selected altitude and the GFC is ready", 10*time.Second, func() bool {
		return plane() != nil && gfc.A.Ready() && gfc.A.LastInputs().SelAltOK && alt(pfd) == 3500 && alt(mfd) == 3500
	})
	gfc.Key("AP", false)
	gfc.Key("ALT", false)
	waitFor(t, "the GFC holds the altitude", 5*time.Second, func() bool { s := gfc.State(); return s.AP && s.VertActive == "ALT" })
	held := gfc.State().SelAltFt

	// the selected altitude readout above the PFD's tape
	box := func() string {
		img, r := pfd.U.Draw(), image.Rect(754, 82, 840, 106)
		var b strings.Builder
		for y := r.Min.Y; y < r.Max.Y; y++ {
			b.Write(img.Pix[img.PixOffset(r.Min.X, y):img.PixOffset(r.Max.X, y)])
		}
		return b.String()
	}
	seen := map[string]int{}
	// well away from the altitude flown, so the altitude alerter leaves
	// the readout's colours alone
	for _, step := range []struct {
		p    *g1000.Panel
		knob string
		n    int
		want int
	}{{mfd, "ALT_OUTER", 3, 6500}, {mfd, "ALT_INNER", 2, 6700}, {pfd, "ALT_INNER", -4, 6300}, {pfd, "ALT_OUTER", 1, 7300}} {
		step.p.Knob(step.knob, step.n)
		waitFor(t, fmt.Sprintf("%s: %d ft on both displays, the aircraft and the GFC", step.knob, step.want), 5*time.Second, func() bool {
			return alt(pfd) == step.want && alt(mfd) == step.want && int(plane().GetAutopilot().AltitudeTarget) == step.want &&
				gfc.A.LastInputs().SelAlt == float64(step.want)
		})
		time.Sleep(avsys.SettleTime + time.Second)
		if alt(pfd) != step.want || alt(mfd) != step.want {
			t.Fatalf("%s: after settling the displays have %d and %d ft, want %d", step.knob, alt(pfd), alt(mfd), step.want)
		}
		b := box()
		if was, ok := seen[b]; ok {
			t.Fatalf("%s: the PFD's selected altitude reads the same at %d ft as at %d ft", step.knob, step.want, was)
		}
		seen[b] = step.want
	}
	if dir := os.Getenv("GTN_SCREENSHOTS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "g1000-alt-knob.png"))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, pfd.U.Draw())
		f.Close()
	}
	if s := gfc.State(); s.VertActive != "ALT" || s.SelAltFt != held {
		t.Fatalf("the GFC holds %s %d ft, want ALT %d: the knob must not move the altitude held", s.VertActive, s.SelAltFt, held)
	}
}
