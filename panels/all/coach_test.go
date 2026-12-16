package all

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/instructor"
	"github.com/irai/fshub/panels/instructor/coach"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
	"github.com/irai/fshub/panels/sim/navcache"
)

// busLesson is flown by the demo aircraft, which leaves Bankstown heading
// east at 3500 ft: the student is to enter a plan to Camden, hold 3500 ft
// (it does) and track to Camden, which is to the south-west (it does not).
const busLesson = `{"id":"bus","title":"Bankstown to Camden","callsign":"Victor India Quebec","parts":[{"id":"p","title":"Outbound","steps":[
 {"id":"plan","title":"Enter the plan","do":"Enter direct YSCN.","until":{"plan_has":["YSCN"]}},
 {"id":"track","title":"Track to Camden","alt_ft":3500,"from":"YSBK","to":"YSCN",
  "calls":[{"who":"atc","text":"{callsign}, cleared direct Camden."}],"until":{"alt_above":9000}},
 {"id":"end","title":"Done"}]}]}`

// The flight instructor on one instance follows the demo aircraft on the
// gateway. It waits for the student's flight plan (a GTN's direct-to),
// then holds the aircraft to the lesson: no altitude finding while the
// altitude is held, a track finding with a heading when it flies away from
// the leg. It reads the bus only: the test would fail to compile if the
// panel needed the GTN's type.
func TestFlightInstructorFollowsTheDemo(t *testing.T) {
	synctest.Test(t, flightInstructorFollowsTheDemo)
}

func flightInstructorFollowsTheDemo(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "lessons")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bus.json"), []byte(busLesson), 0o644); err != nil {
		t.Fatal(err)
	}
	env := &navbus.Env{DB: navdb.Demo()}
	start := geo.LatLon{Lat: -33.9244, Lon: 150.9883}
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var ins []*bus.Instance
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = sim.Hooks{NoReal: true, DemoOn: func() bool { return true }, NewDemo: func() fs.FlightSimulatorInterface {
				return demo.New(demo.Options{Start: start, HeadingMag: 100, IASKt: 120, AltFt: 3500,
					MagVar: func(p geo.LatLon) float64 { return navbus.MagVarAt(env.DB, p) }})
			}}
		}
		in, _ := bus.New(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		ins = append(ins, in)
	}
	panel := instructor.New(env, root)
	ins[1].AddPanel("instructor", panel)
	cfi := panel.Coach()
	feed := func() string {
		var b strings.Builder
		for _, e := range cfi.Snapshot().Feed {
			b.WriteString(e.Who + ": " + e.Text + "\n")
		}
		return b.String()
	}

	waitFor(t, "the instructor sees the aircraft", 10*time.Second, func() bool { return cfi.Snapshot().Acft.Valid })
	if err := cfi.Start("bus", ""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the briefing", 5*time.Second, func() bool { return strings.Contains(feed(), "instructor: Enter direct YSCN.") })
	time.Sleep(5 * time.Second)
	if v := cfi.Snapshot(); v.Run.StepN != 1 || v.Run.Ends != "your flight plan has YSCN" {
		t.Fatalf("moved on with no flight plan: %+v", v.Run)
	}

	// the student enters the plan on a navigator
	gtn := gtn625.New(env, "screen")
	gtn.U.Nav.DirectTo(env.DB.Find("YSCN", start)[0])
	ins[1].AddPanel("gtn", gtn)
	waitFor(t, "the plan is seen and the next step begins", 15*time.Second, func() bool {
		return strings.Contains(feed(), "atc: Victor India Quebec, cleared direct Camden.")
	})

	// heading east, away from a leg to the south-west
	waitFor(t, "a track finding", 3*time.Minute, func() bool { return strings.Contains(feed(), "of your planned track. Turn ") })
	v := cfi.Snapshot()
	if len(v.Run.Findings) != 1 || v.Run.Findings[0].Kind != coach.KindTrack || v.Run.Raised[coach.KindAltitude] != 0 {
		t.Fatalf("findings %+v, raised %v\n%s", v.Run.Findings, v.Run.Raised, feed())
	}
	if !strings.Contains(v.Run.Findings[0].Text, "to intercept") {
		t.Fatalf("finding = %q", v.Run.Findings[0].Text)
	}
	// the heading comes over the bus, the page has the deviations, and the
	// debrief has the time off track
	if v.Acft.HdgMag < 95 || v.Acft.HdgMag > 105 {
		t.Fatalf("heading %v, want the demo's 100", v.Acft.HdgMag)
	}
	if g := v.Run.Gauges; len(g) != 2 || g[0].Kind != coach.KindAltitude || g[1].Kind != coach.KindTrack || g[1].Value >= -g[1].Limit { // left of track is negative
		t.Fatalf("gauges = %+v", g)
	}
	if d := v.Debrief; d == nil || d.Raised[coach.KindTrack] != 1 || d.Seconds == 0 {
		t.Fatalf("debrief = %+v", d)
	}

	cfi.Next()
	cfi.Next()
	if v = cfi.Snapshot(); !v.Run.Done {
		t.Fatalf("not done: %+v", v.Run)
	}
}

// "Fly your plan" needs no lesson: the instructor holds the demo aircraft
// to the flight plan a GTN on the bus has. A direct-to is a plan of one
// leg, and flying away from it is a track finding; loading an approach
// changes the lesson to the approach's plate, found by the plan's
// procedure in this host's data.
func TestFlightInstructorFliesYourPlan(t *testing.T) {
	synctest.Test(t, flightInstructorFliesYourPlan)
}

func flightInstructorFliesYourPlan(t *testing.T) {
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
	// 8 NM south of runway 36, heading east: away from a direct-to the
	// airport, and across the final approach course
	thr := procs.Runways["RW36"]
	start := geo.Destination(thr, 180, 8)
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var ins []*bus.Instance
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = sim.Hooks{NoReal: true, DemoOn: func() bool { return true }, NewDemo: func() fs.FlightSimulatorInterface {
				return demo.New(demo.Options{Start: start, HeadingMag: 90, IASKt: 110, AltFt: 3000, MagVar: func(geo.LatLon) float64 { return 3 }})
			}}
		}
		in, _ := bus.New(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		ins = append(ins, in)
	}
	panel := instructor.New(env, t.TempDir())
	ins[1].AddPanel("instructor", panel)
	cfi := panel.Coach()
	waitFor(t, "the instructor sees the aircraft", 10*time.Second, func() bool { return cfi.Snapshot().Acft.Valid })
	if err := cfi.StartPlan(0); !errors.Is(err, coach.ErrNoPlan) {
		t.Fatalf("no plan: %v", err)
	}

	gtn := gtn625.New(env, "screen")
	ins[1].AddPanel("gtn", gtn)
	// with no plan, the instructor asks for one
	if f := cfi.Snapshot().Feed; len(f) == 0 || !strings.HasPrefix(f[0].Text, "Load your flight plan in a navigator") {
		t.Fatalf("feed = %+v", f)
	}
	// the plan is flown on its own once it settles: no button
	gtn.U.Do(func(e *nav.Engine) { e.DirectTo(procs.Airport) })
	waitFor(t, "the plan on the page", 10*time.Second, func() bool { v := cfi.Snapshot(); return v.Plan.Ready && v.Plan.Starting })
	waitFor(t, "the plan flown on its own", 20*time.Second, func() bool { return cfi.Snapshot().Run != nil })
	var v coach.View
	waitFor(t, "a track finding against the direct-to", 3*time.Minute, func() bool {
		v = cfi.Snapshot()
		return len(v.Run.Findings) > 0
	})
	if fd := v.Run.Findings[0]; fd.Kind != coach.KindTrack || !strings.Contains(fd.Text, "right of the flight plan's track, present position to KXMP. Turn left") {
		t.Fatalf("finding = %+v", fd)
	}
	if v.Run.Lesson != "Fly your plan" || v.Run.Part != "En route" {
		t.Fatalf("run = %+v", v.Run)
	}

	// the student loads the approach, vectors to final
	gtn.U.Do(func(e *nav.Engine) {
		if err := e.LoadProcedure(nav.ProcRef{Proc: rnav, Trans: navdb.VectorsOption}); err != nil {
			t.Error(err)
		}
		e.ActivateVTF()
	})
	waitFor(t, "the lesson follows the plan to the approach", 30*time.Second, func() bool {
		v = cfi.Snapshot()
		return v.Run.Part == "Approach" && v.Run.Plate != nil && len(v.Run.Plate.Fixes) > 0
	})
	if !strings.Contains(v.Run.Plate.Title, "KXMP RNAV 36") || v.Run.Plate.Fixes[len(v.Run.Plate.Fixes)-1].Role != "MAP" {
		t.Fatalf("plate = %+v", v.Run.Plate)
	}
	feed := ""
	for _, e := range v.Feed {
		feed += e.Text + "\n"
	}
	if !strings.Contains(feed, "Your flight plan changed. Flying your plan: ") || !strings.Contains(feed, "Have these plates out: KXMP RNAV 36.") {
		t.Fatalf("feed:\n%s", feed)
	}
	// the page follows the flight leg by leg: the phase, the legs of the
	// approach, and the next fix with its 5Ts
	waitFor(t, "the flight's progress", 10*time.Second, func() bool {
		v = cfi.Snapshot()
		return v.Flight != nil && v.Flight.Next != nil && len(v.Flight.Next.Ts) == 5
	})
	fl := v.Flight
	now := ""
	for _, ph := range fl.Phases {
		if ph.State == "now" {
			now = ph.Name
		}
	}
	if now != coach.PhApproach || fl.Next.ToGoNM <= 0 {
		t.Fatalf("phase %q, next %+v", now, fl.Next)
	}
	found := false
	for _, g := range fl.Groups {
		found = found || strings.HasPrefix(g.Title, "Approach: KXMP RNAV 36")
	}
	if !found {
		t.Fatalf("groups = %+v", fl.Groups)
	}

	// the minimum is given in flight
	if err := cfi.SetMinimum(1100); err != nil {
		t.Fatal(err)
	}
	if v = cfi.Snapshot(); v.Plan.Min != 1100 || !strings.HasPrefix(v.Feed[len(v.Feed)-1].Text, "Minimum 1100 ft.") {
		t.Fatalf("minimum: %v, %+v", v.Plan.Min, v.Feed[len(v.Feed)-1])
	}
	// stopped, the same plan is not flown again on its own
	cfi.Stop()
	time.Sleep(20 * time.Second)
	if v = cfi.Snapshot(); v.Run != nil || !v.Plan.Stopped {
		t.Fatalf("after Stop: run %+v, plan %+v", v.Run, v.Plan)
	}
	// a changed plan is
	var other string
	for _, tr := range rnav.TransitionNames() {
		if tr != navdb.VectorsOption {
			other = tr
		}
	}
	gtn.U.Do(func(e *nav.Engine) {
		if err := e.LoadProcedure(nav.ProcRef{Proc: rnav, Trans: other}); err != nil {
			t.Error(err)
		}
	})
	waitFor(t, "the changed plan flown on its own", 30*time.Second, func() bool { return cfi.Snapshot().Run != nil })
	if v = cfi.Snapshot(); v.Plan.Min != 1100 {
		t.Fatalf("the minimum is kept: %v", v.Plan.Min)
	}
}

// plateLesson holds the student to an approach the lesson only names: the
// instructor has to get it from the gateway.
const plateLesson = `{"id":"plate","title":"An approach","plates":{"app":{"airport":"XMPA","kind":"approach","name":"RNAV 17"}},
 "parts":[{"id":"p","title":"Approach","steps":[{"id":"fly","title":"Fly the approach","plate":"app","until":{"alt_above":9000}}]}]}`

// The flight instructor on one host takes a lesson's plate from the
// gateway on another (PROC_FETCH, served from the gateway's navigation
// cache), shows its fixes, and holds the demo aircraft to its track: the
// aircraft flies south 1.5 NM east of the leg to the final approach fix.
func TestFlightInstructorPlateFromTheGateway(t *testing.T) {
	synctest.Test(t, flightInstructorPlateFromTheGateway)
}

func flightInstructorPlateFromTheGateway(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "lessons")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plate.json"), []byte(plateLesson), 0o644); err != nil {
		t.Fatal(err)
	}
	xmpa := geo.LatLon{Lat: -33.4, Lon: 149.6}
	cache, err := navcache.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()
	if err := cache.PutAirport(xmpAirport("XMPA", xmpa.Lat, xmpa.Lon, 1), 1, time.Now()); err != nil {
		t.Fatal(err)
	}
	// XMPIF is 0.2 degrees north of the airport and XMPFF 0.1: start
	// between them, 1.5 NM east of the leg, heading south
	start := geo.Destination(geo.LatLon{Lat: xmpa.Lat + 0.17, Lon: xmpa.Lon}, 90, 1.5)
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var ins []*bus.Instance
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = sim.Hooks{NoReal: true, DemoOn: func() bool { return true }, RealRunning: func() bool { return false },
				NavCache: func() *navcache.Store { return cache },
				NewDemo: func() fs.FlightSimulatorInterface {
					return demo.New(demo.Options{Start: start, HeadingMag: 180, IASKt: 120, AltFt: 3500})
				}}
		}
		in, _ := bus.New(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		ins = append(ins, in)
	}
	panel := instructor.New(&navbus.Env{DB: navdb.Demo(), SimProcs: true}, root)
	ins[1].AddPanel("instructor", panel)
	cfi := panel.Coach()
	waitFor(t, "the instructor sees the aircraft", 10*time.Second, func() bool { return cfi.Snapshot().Acft.Valid })
	if err := cfi.Start("plate", ""); err != nil {
		t.Fatal(err)
	}
	if f := cfi.Snapshot().Feed; len(f) != 2 || f[1].Text != "Have these plates out: XMPA RNAV 17." {
		t.Fatalf("feed = %+v", f)
	}
	var v coach.View
	waitFor(t, "the plate from the gateway", 30*time.Second, func() bool {
		v = cfi.Snapshot()
		return v.Run.Plate != nil && len(v.Run.Plate.Fixes) > 0
	})
	pl := v.Run.Plate
	if len(pl.Fixes) != 3 || pl.Fixes[0].Ident != "XMPIF" || pl.Fixes[1].Ident != "XMPFF" || pl.Fixes[1].Role != "FAF" || !pl.Fixes[1].Active ||
		pl.Fixes[2].Ident != "RW17" || pl.Fixes[2].Role != "MAP" || pl.Note != "" {
		t.Fatalf("plate = %+v", pl)
	}
	waitFor(t, "a finding against the plate's track", time.Minute, func() bool {
		v = cfi.Snapshot()
		return len(v.Run.Findings) == 1
	})
	if f := v.Run.Findings[0]; f.Kind != coach.KindTrack || !strings.Contains(f.Text, "miles left of the plate's track, XMPIF to XMPFF. Turn right heading ") {
		t.Fatalf("finding = %+v", f)
	}
}
