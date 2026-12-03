package all

import (
	"context"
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
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/aiinstructor"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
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
	dir := t.TempDir()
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
	cfi := aiinstructor.New(env, dir)
	ins[1].AddPanel("cfi", cfi)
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
	if len(v.Run.Findings) != 1 || v.Run.Findings[0].Kind != aiinstructor.KindTrack || v.Run.Raised[aiinstructor.KindAltitude] != 0 {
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
	if g := v.Run.Gauges; len(g) != 2 || g[0].Kind != aiinstructor.KindAltitude || g[1].Kind != aiinstructor.KindTrack || g[1].Value >= -g[1].Limit { // left of track is negative
		t.Fatalf("gauges = %+v", g)
	}
	if d := v.Debrief; d == nil || d.Raised[aiinstructor.KindTrack] != 1 || d.Seconds == 0 {
		t.Fatalf("debrief = %+v", d)
	}

	cfi.Next()
	cfi.Next()
	if v = cfi.Snapshot(); !v.Run.Done {
		t.Fatalf("not done: %+v", v.Run)
	}
}
