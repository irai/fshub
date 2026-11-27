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
	srv := httptest.NewServer(ios.Handler())
	t.Cleanup(srv.Close)
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	page := func() string {
		r, err := http.Get(srv.URL + "/")
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}
	post := func(path string, v url.Values) {
		r, err := noRedirect.PostForm(srv.URL+path, v)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusSeeOther {
			t.Fatalf("POST %s: %s", path, r.Status)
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
}
