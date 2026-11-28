//go:build integration

package all

// The GFC 600 flies approaches in a running X-Plane, coupled to fshub's own
// navigators, through a private in-process cockpit: a gateway (sim panel,
// servos, coupler) on the simulator and, on a second instance, the GFC, a
// GTN 625 and a GNS 530 with X-Plane's own procedures (navdb.XPlaneCIFPDir).
// It moves the aircraft, so it runs only with FSHUB_LIVE_FLY=1, and the
// fshub app must not be running (the gateway takes X-Plane's UDP port):
//
//	$env:FSHUB_LIVE_FLY=1; install\test.ps1 -Only panels/all -Tags integration -Run LiveGFCApproach
//
// FSHUB_XP_RUNS picks the approaches (default "gtn,gns,ils"): RNAV 16R at
// YSSY on the GTN, the same on the GNS, and the ILS 16R on VLOC. Each run
// starts 1.5 NM right of the final course, 4 NM before the IF, at 3000 ft,
// heading 30Â° toward the course: HDG and ALT, then APR arms the approach,
// the lateral mode captures, then GS or GP captures and the GFC flies down
// the path to 700 ft. A watchdog puts the aircraft back at 5000 ft and
// gives it to the simulator's autopilot past 35Â° of bank, 15Â° of pitch,
// under 75 kt or under 500 ft.

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/gfc600"
	"github.com/irai/fshub/panels/garmin/gns530"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
)

// xpDREF writes a dataref straight to X-Plane (UDP port 49000): the test
// tunes NAV 1, which fshub has no variable for.
func xpDREF(t *testing.T, name string, v float32) {
	t.Helper()
	c, err := net.Dial("udp", "127.0.0.1:49000")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	b := make([]byte, 5+4+500)
	copy(b, "DREF\x00")
	binary.LittleEndian.PutUint32(b[5:], math.Float32bits(v))
	copy(b[9:], name)
	if _, err := c.Write(b); err != nil {
		t.Fatal(err)
	}
}

// xpILSFreq finds a localizer's frequency (10 kHz units) in the local
// X-Plane's earth_nav.dat, read at run time.
func xpILSFreq(ident, apt string) (int, error) {
	fix := navdb.XPlaneFixFile()
	if fix == "" {
		return 0, fmt.Errorf("no X-Plane install")
	}
	f, err := os.Open(strings.TrimSuffix(fix, "earth_fix.dat") + "earth_nav.dat")
	if err != nil {
		return 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		x := strings.Fields(sc.Text())
		if len(x) > 9 && (x[0] == "4" || x[0] == "5") && x[7] == ident && x[8] == apt {
			return strconv.Atoi(x[4])
		}
	}
	return 0, fmt.Errorf("%s at %s not in earth_nav.dat", ident, apt)
}

func TestLiveGFCApproachXPlane(t *testing.T) {
	if os.Getenv("FSHUB_LIVE_FLY") != "1" {
		t.Skip("flies the aircraft: set FSHUB_LIVE_FLY=1")
	}
	if !sim.RealSimRunning() {
		t.Skip("no simulator running")
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	env, err := navbus.LoadEnv(navbus.EnvOptions{FixFile: navdb.XPlaneFixFile(), XPlaneCIFP: navdb.XPlaneCIFPDir(), PlansDir: t.TempDir()}, quiet)
	if err != nil {
		t.Fatal(err)
	}
	net := bus.NewMemNet()
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(200 + i), Transport: net.Endpoint(fmt.Sprint(i)), Logger: quiet}
		if i == 0 {
			cfg.Sim = sim.Hooks{}
		}
		in, _ := bus.New(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		if i == 1 {
			gtnP := gtn625.New(env, "screen")
			gnsP := gns530.New(env, "screen")
			gfc := gfc600.NewPanel(gfc600.DefaultConfig())
			lp := &livePort{ready: make(chan bus.Port, 1)}
			in.AddPanel("gtn", gtnP)
			in.AddPanel("gns", gnsP)
			in.AddPanel("gfc", gfc)
			in.AddPanel("probe", lp)
			flyApproaches(t, env, <-lp.ready, gfc, gtnP, gnsP)
		}
	}
}

func flyApproaches(t *testing.T, env *navbus.Env, port bus.Port, gfc *gfc600.Panel, gtnP *gtn625.Panel, gnsP *gns530.Panel) {
	cmd := func(to bus.Selector, c labels.Cmd, rec []byte) error {
		var err error
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_, err = port.Command(ctx, to, c, rec)
			cancel()
			if err == nil {
				return nil
			}
		}
		return err
	}
	simSet := func(name string, v float64) {
		num, _ := labels.SimVarByName(name)
		if err := cmd(bus.ToRole("sim"), labels.CmdSimSet, labels.SimSetCmd{Var: num, Value: float32(v)}.Append(nil)); err != nil {
			t.Logf("SIM_SET %s: %v", name, err)
		}
	}
	position := func(p geo.LatLon, alt, hdgTrue, kt float64) {
		rec := labels.SimPositionCmd{Lat: p.Lat, Lon: p.Lon, AltFt: float32(alt), HeadingTrue: float32(hdgTrue), IASKt: float32(kt)}
		if err := cmd(bus.ToRole("sim"), labels.CmdSimPosition, rec.Append(nil)); err != nil {
			t.Fatalf("reposition: %v", err)
		}
	}

	waitFor(t, "the GFC has attitude, air data, servos, bug and selected altitude", 30*time.Second, func() bool {
		in := gfc.A.LastInputs()
		return gfc.A.Ready() && in.AirOK && in.BugOK && in.SelAltOK
	})

	apt := env.DB.FindKind("YSSY", navdb.Airport, geo.LatLon{})
	if len(apt) == 0 {
		t.Fatal("no YSSY")
	}
	procs := env.CIFP.Airport("YSSY")
	if procs == nil {
		t.Fatal("no X-Plane procedures for YSSY")
	}
	find := func(name string) *navdb.Procedure {
		for _, p := range procs.Approaches {
			if p.Name == name {
				return p
			}
		}
		t.Fatalf("no %s", name)
		return nil
	}
	rnav, ils := find("RNAV 16R"), find("ILS 16R")
	legs := rnav.Legs(navdb.VectorsOption, "")
	var ifFix *navdb.Waypoint
	for _, l := range legs {
		if l.Type == "IF" {
			ifFix = l.Fix
		}
	}
	thr := procs.Runways["RW16R"]
	crsMag := 155.0
	crsTrue := geo.Norm360(crsMag + procs.MagVar)
	elev := apt[0].ElevFt

	// the aircraft back to safety: 5000 ft over the start, the simulator's
	// autopilot holding heading and altitude
	var tripped atomic.Bool
	safe := func(why string) {
		t.Logf("to safety: %s", why)
		gfc.Key("DISC", false)
		time.Sleep(300 * time.Millisecond)
		position(geo.Destination(ifFix.Pos, crsTrue+180, 8), 5000, crsTrue, 140)
		time.Sleep(time.Second)
		simSet("AP_ALTITUDE", 5000)
		simSet("HEADING_BUG", crsMag)
		simSet("AP_MASTER", 1)
		simSet("AP_HEADING_HOLD", 1)
		simSet("AP_ALTITUDE_HOLD", 1)
	}
	t.Cleanup(func() { safe("end of test") })
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		tk := time.NewTicker(100 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tk.C:
			}
			in := gfc.A.LastInputs()
			if !in.AttOK || !gfc.A.Engaged() {
				continue
			}
			if math.Abs(in.Bank) > 35 || math.Abs(in.Pitch) > 15 || (in.AirOK && in.IAS < 75) || (in.AirOK && in.Alt < elev+500) {
				tripped.Store(true)
				safe(fmt.Sprintf("limits: bank %.1f pitch %.1f ias %.0f alt %.0f", in.Bank, in.Pitch, in.IAS, in.Alt))
			}
		}
	}()

	runs := os.Getenv("FSHUB_XP_RUNS")
	if runs == "" {
		runs = "gtn,gns,ils"
	}
	for _, run := range strings.Split(runs, ",") {
		t.Run(run, func(t *testing.T) {
			tripped.Store(false)
			gfc.Key("DISC", false)
			time.Sleep(500 * time.Millisecond)
			gfc.Key("DISC", false) // and the FD's modes off with the alert acknowledged
			// 4 NM before the IF, 1.5 NM right of the course, 30Â° toward it
			start := geo.Destination(geo.Destination(ifFix.Pos, crsTrue+180, 4), crsTrue+90, 1.5)
			// right of the course is west for a southerly course: turn left
			if geo.Norm180(geo.Bearing(ifFix.Pos, start)-crsTrue) < 0 {
				start = geo.Destination(geo.Destination(ifFix.Pos, crsTrue+180, 4), crsTrue-90, 1.5)
			}
			side := geo.Norm180(geo.Bearing(start, thr) - crsTrue) // + : course is right of us
			hdgTrue := geo.Norm360(crsTrue + math.Copysign(30, side))
			position(start, 3000, hdgTrue, 140)
			time.Sleep(2 * time.Second)
			in0 := gfc.A.LastInputs()
			time.Sleep(2 * time.Second)
			if in1 := gfc.A.LastInputs(); in1.Alt == in0.Alt && in1.Pitch == in0.Pitch && in1.Bank == in0.Bank {
				t.Fatalf("the aircraft is not moving after the reposition (X-Plane frozen?)")
			}
			simSet("AP_MASTER", 0)
			simSet("HEADING_BUG", geo.Norm360(hdgTrue-procs.MagVar))
			simSet("AP_ALTITUDE", 3000) // the missed approach altitude
			time.Sleep(500 * time.Millisecond)

			var src bus.Addr
			vloc := false
			switch run {
			case "gtn":
				src = addrOf(port, "garmin.gtn625")
				gtnP.U.Do(func(e *nav.Engine) { loadVTF(t, e, apt[0], rnav) })
			case "gns":
				src = addrOf(port, "garmin.gns530")
				gnsP.U.Do(func(e *nav.Engine) { loadVTF(t, e, apt[0], rnav) })
			case "ils":
				src = addrOf(port, "garmin.gns530")
				gnsP.U.Do(func(e *nav.Engine) { loadVTF(t, e, apt[0], ils) })
				freq, err := xpILSFreq(ils.LocIdent, "YSSY")
				if err != nil {
					t.Fatal(err)
				}
				xpDREF(t, "sim/cockpit2/radios/actuators/nav1_frequency_hz", float32(freq))
				simSet("NAV_OBS", crsMag)
				vloc = true
				t.Logf("NAV 1 %s %.2f, course %.0f", ils.LocIdent, float64(freq)/100, crsMag)
			default:
				t.Fatalf("unknown run %q", run)
			}
			if err := cmd(bus.ToRole("sim"), labels.CmdNavSourceSelect, labels.NavSourceSelectCmd{HSI: 1, Src: uint8(src), VLOC: vloc}.Append(nil)); err != nil {
				t.Fatal(err)
			}
			want := "GPS"
			if vloc {
				want = "LOC"
			}
			waitFor(t, "the GFC sees the "+want+" course", 15*time.Second, func() bool {
				n := gfc.A.LastInputs().Nav
				return n.Valid && n.Source == want
			})

			gfc.Key("AP", false)
			waitFor(t, "AP engaged", 3*time.Second, func() bool { return gfc.State().AP })
			gfc.Key("ALT", false)
			gfc.Key("HDG", false)
			gfc.Key("APR", false)
			time.Sleep(300 * time.Millisecond)
			if s := gfc.State(); s.LatArmed != want || (s.VertArm1 != "GS" && s.VertArm1 != "GP") {
				t.Fatalf("after APR: %s/%s armed %q %q %q", s.LatActive, s.VertActive, s.LatArmed, s.VertArm1, s.VertArm2)
			}

			var latAt, vertAt time.Time
			maxXTK, maxVDev, maxBank := 0.0, 0.0, 0.0
			lastLog := time.Time{}
			for end := time.Now().Add(8 * time.Minute); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
				if tripped.Load() {
					t.Fatal("the watchdog took the aircraft")
				}
				s, in := gfc.State(), gfc.A.LastInputs()
				if !s.AP {
					t.Fatalf("the autopilot disconnected: %+v", s)
				}
				n := in.Nav
				if latAt.IsZero() && s.LatActive == want {
					latAt = time.Now()
					t.Logf("%s captured at %.0f ft, dev %.2f", want, in.Alt, n.Dev)
				}
				if vertAt.IsZero() && (s.VertActive == "GS" || s.VertActive == "GP") {
					vertAt = time.Now()
					t.Logf("%s captured at %.0f ft, %.0f ft off the path (full scale %.0f)", s.VertActive, in.Alt, n.VDevFt, n.VFullFt)
				}
				if !latAt.IsZero() && time.Since(latAt) > 40*time.Second {
					maxXTK = math.Max(maxXTK, math.Abs(n.Dev))
					maxBank = math.Max(maxBank, math.Abs(in.Bank))
				}
				if !vertAt.IsZero() && time.Since(vertAt) > 20*time.Second && n.VOK {
					maxVDev = math.Max(maxVDev, math.Abs(n.VDevFt))
				}
				if time.Since(lastLog) > 2*time.Second {
					lastLog = time.Now()
					t.Logf("%-4s %-4s arm %-4s %-4s %-4s | hdg %5.1f bank %5.1f (fd %5.1f) pitch %5.1f (fd %5.1f) | ias %5.1f alt %6.0f vs %5.0f | cdi %+5.2f vdev %+6.0f/%3.0f ok %v %s",
						s.LatActive, s.VertActive, s.LatArmed, s.VertArm1, s.VertArm2, in.Heading, in.Bank, s.FDBank, in.Pitch, s.FDPitch,
						in.IAS, in.Alt, in.VS, n.Dev, n.VDevFt, n.VFullFt, n.VOK, s.Message)
				}
				if !vertAt.IsZero() && in.Alt < elev+700 {
					t.Logf("%s: at %.0f ft. After capture (+40 s lateral, +20 s vertical): largest CDI %.2f of full scale, largest path error %.0f ft, largest bank %.1fÂ°",
						run, in.Alt, maxXTK, maxVDev, maxBank)
					if maxXTK > 0.5 {
						t.Errorf("CDI reached %.2f of full scale on final", maxXTK)
					}
					if maxVDev > 75 {
						t.Errorf("%.0f ft off the path on final", maxVDev)
					}
					safe("approach done")
					tripped.Store(false)
					return
				}
			}
			t.Fatalf("not down the path in 8 minutes (lateral at %v, vertical at %v)", latAt, vertAt)
		})
	}
}

// loadVTF loads an approach with vectors to final and activates it.
func loadVTF(t *testing.T, e *nav.Engine, apt *navdb.Waypoint, p *navdb.Procedure) {
	e.DirectTo(apt)
	if err := e.LoadProcedure(nav.ProcRef{Proc: p, Trans: navdb.VectorsOption}); err != nil {
		t.Errorf("load %s: %v", p.Name, err)
		return
	}
	if !e.ActivateVTF() {
		t.Errorf("activate %s", p.Name)
	}
}

// addrOf is the bus address of the first panel of a type.
func addrOf(port bus.Port, typ string) bus.Addr {
	for _, p := range port.Directory().List() {
		if p.Desc != nil && p.Desc.Type == typ {
			return p.Addr
		}
	}
	return 0
}
