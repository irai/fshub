package all

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/instructor"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
)

// The instructor station on one instance moves the demo aircraft on the
// gateway and fails and restores its systems, through the sim panel. With
// no simulator connected the controls are not offered.
func TestInstructorPositionAndFailures(t *testing.T) {
	env := &navbus.Env{DB: navdb.Demo()}
	start := geo.LatLon{Lat: -33.9244, Lon: 150.9883}
	var planeP atomic.Pointer[demo.Sim]
	var demoOn atomic.Bool
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var ins []*bus.Instance
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = sim.Hooks{NoReal: true, DemoOn: demoOn.Load, NewDemo: func() fs.FlightSimulatorInterface {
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
	ios := instructor.New(env)
	ins[1].AddPanel("ios", ios)
	// served as the app serves it, under /panel/<key>/ with the prefix
	// stripped, so a form that sends the browser to the list of panels
	// instead of back here shows
	const base = "/panel/instructor-1"
	mux := http.NewServeMux()
	mux.Handle(base+"/", http.StripPrefix(base, ios.Handler()))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	page := func() string {
		r, err := http.Get(srv.URL + base + "/")
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}
	post := func(path string, v url.Values) {
		r, err := noRedirect.PostForm(srv.URL+base+path, v)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusSeeOther {
			t.Fatalf("POST %s: %s", path, r.Status)
		}
		// the browser comes back to the station's page, not the list of panels
		loc, err := r.Request.URL.Parse(r.Header.Get("Location"))
		if err != nil || loc.Path != base+"/" {
			t.Fatalf("POST %s: sent back to %q, want %s/", path, r.Header.Get("Location"), base)
		}
	}

	// no simulator: no controls
	waitFor(t, "instructor page up", 3*time.Second, func() bool { return strings.Contains(page(), "Panel failures") })
	if p := page(); !strings.Contains(p, "available when a simulator is connected") || strings.Contains(p, `action="position"`) {
		t.Fatalf("controls offered with no simulator:\n%s", p)
	}

	demoOn.Store(true)
	waitFor(t, "position and failure controls offered", 10*time.Second, func() bool {
		p := page()
		return strings.Contains(p, `action="position"`) && strings.Contains(p, "Static port blocked")
	})
	plane := planeP.Load()

	// place the aircraft 10 NM east of YSCN at 4500 ft: it flies inbound
	yscn := env.DB.Find("YSCN", start)[0]
	post("/position", url.Values{"ident": {"yscn"}, "brg": {"90"}, "dist": {"10"}, "alt": {"4500"}, "ias": {"100"}})
	if p := page(); !strings.Contains(p, "Aircraft moved") {
		t.Fatalf("no confirmation:\n%s", p)
	}
	// the form keeps what was sent, not the aircraft's new state
	sent := []string{`name=ident size=7 placeholder="YSBK" value="yscn"`, `name=brg size=4 value="90"`,
		`name=dist size=4 value="10"`, `name=alt size=6 value="4500"`, `name=ias size=4 value="100"`}
	keeps := func(when string) {
		t.Helper()
		p := page()
		for _, s := range sent {
			if !strings.Contains(p, s) {
				t.Fatalf("%s: the form lost %s:\n%s", when, s, p)
			}
		}
	}
	keeps("after the move")
	ci := plane.GetCoreInstruments()
	pos := geo.LatLon{Lat: ci.Latitude, Lon: ci.Longitude}
	if d := geo.Distance(pos, yscn.Pos); math.Abs(d-10) > 0.3 {
		t.Errorf("%.2f NM from YSCN, want 10", d)
	}
	mv := navbus.MagVarAt(env.DB, yscn.Pos)
	if b := geo.Norm360(geo.Bearing(yscn.Pos, pos) - mv); math.Abs(geo.Norm180(b-90)) > 2 {
		t.Errorf("on the %.0f° radial, want 90", b)
	}
	if math.Abs(ci.IndicatedAltitute-4500) > 50 || math.Abs(ci.IAS-100) > 5 {
		t.Errorf("altitude %.0f ft, IAS %.0f kt; want 4500, 100", ci.IndicatedAltitute, ci.IAS)
	}
	if inbound := geo.Bearing(pos, yscn.Pos); math.Abs(geo.Norm180(ci.HeadingIndicatorTrue-inbound)) > 3 {
		t.Errorf("heading %.0f° true, want inbound %.0f°", ci.HeadingIndicatorTrue, inbound)
	}

	// an unknown waypoint does not move it
	post("/position", url.Values{"ident": {"QQQQQ"}, "alt": {"4500"}})
	if p := page(); !strings.Contains(p, "QQQQQ not found") {
		t.Fatalf("no error for an unknown waypoint:\n%s", p)
	}

	// too slow to fly: refused, with the reason, and the aircraft stays
	before := plane.GetCoreInstruments()
	post("/position", url.Values{"lat": {"-33.5"}, "lon": {"151.0"}, "alt": {"4500"}, "ias": {"20"}})
	if p := page(); !strings.Contains(p, "Not moved: airspeed 20 kt is too slow to fly") {
		t.Fatalf("no refusal for 20 kt:\n%s", p)
	}
	if ci := plane.GetCoreInstruments(); geo.Distance(geo.LatLon{Lat: ci.Latitude, Lon: ci.Longitude}, geo.LatLon{Lat: before.Latitude, Lon: before.Longitude}) > 1 {
		t.Errorf("moved at 20 kt")
	}

	// fail the engine: the gateway publishes it, the page shows it, the
	// demo glides
	eng, _ := labels.SimFailureByName("ENGINE")
	post("/simfail", url.Values{"failure": {fmt.Sprint(eng)}, "index": {"1"}, "failed": {"true"}})
	waitFor(t, "SIM_FAILURES has the engine", 3*time.Second, func() bool {
		s, ok := ins[1].Latest(labels.SimFailures, 0)
		return ok && labels.DecodeSimFailures(s.Rec).Has(eng, 1)
	})
	waitFor(t, "page shows the engine failed", 3*time.Second, func() bool {
		return strings.Contains(page(), `<td class=fail>FAILED</td><td><form method=post action="simfail"><input type=hidden name=failure value=1><input type=hidden name=index value=1>`)
	})
	waitFor(t, "the aircraft glides", 3*time.Second, func() bool { return plane.GetCoreInstruments().VSI < 0 })
	post("/simfail", url.Values{"failure": {fmt.Sprint(eng)}, "index": {"1"}, "failed": {"false"}})
	waitFor(t, "engine restored", 3*time.Second, func() bool {
		s, ok := ins[1].Latest(labels.SimFailures, 0)
		return ok && !labels.DecodeSimFailures(s.Rec).Has(eng, 1)
	})

	// an engine the demo lacks is refused, with the reason on the page
	post("/simfail", url.Values{"failure": {fmt.Sprint(eng)}, "index": {"2"}, "failed": {"true"}})
	if p := page(); !strings.Contains(p, "no engine 2") {
		t.Fatalf("no error for engine 2:\n%s", p)
	}

	// pause: SIM_INFO says so, the page offers Resume, the aircraft stops
	if p := page(); !strings.Contains(p, `formaction="pause" name=paused value=true`) {
		t.Fatalf("no pause button beside Move aircraft:\n%s", p)
	}
	// the pause button is in the position form, so it sends the fields too
	post("/position", url.Values{"ident": {"yscn"}, "brg": {"90"}, "dist": {"10"}, "alt": {"4500"}, "ias": {"100"}})
	post("/pause", url.Values{"paused": {"true"}, "ident": {"yscn"}, "brg": {"90"}, "dist": {"10"}, "lat": {""}, "lon": {""},
		"alt": {"4500"}, "hdg": {""}, "ias": {"100"}})
	waitFor(t, "SIM_INFO paused", 3*time.Second, func() bool {
		s, ok := ins[1].Latest(labels.SimInfo, 0)
		return ok && labels.DecodeSimInfo(s.Rec).Paused
	})
	if p := page(); !strings.Contains(p, "Resume simulator") || !strings.Contains(p, "Simulator paused.") {
		t.Fatalf("page does not show the pause:\n%s", p)
	}
	keeps("after pausing")
	ci = plane.GetCoreInstruments()
	time.Sleep(300 * time.Millisecond)
	if c2 := plane.GetCoreInstruments(); c2.Latitude != ci.Latitude || c2.Longitude != ci.Longitude {
		t.Errorf("the aircraft moved while paused")
	}
	post("/pause", url.Values{"paused": {"false"}})
	waitFor(t, "SIM_INFO resumed", 3*time.Second, func() bool {
		s, ok := ins[1].Latest(labels.SimInfo, 0)
		return ok && !labels.DecodeSimInfo(s.Rec).Paused
	})
	waitFor(t, "the aircraft flies again", 3*time.Second, func() bool {
		return plane.GetCoreInstruments().Latitude != ci.Latitude
	})
}
