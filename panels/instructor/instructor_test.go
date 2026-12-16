package instructor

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
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/failures"
	"github.com/irai/fshub/panels/instructor/coach"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
)

func waitFor(t *testing.T, what string, d time.Duration, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("timed out: " + what)
}

// tap presses and lets go of what has an id, the way a finger does. It
// fails when nothing with that id can be touched.
func tap(t *testing.T, p *Panel, id string) {
	t.Helper()
	pt, ok := where(p, id)
	if !ok {
		t.Fatalf("%s can't be touched", id)
	}
	p.Touch(pt.X, pt.Y)
	p.Release(pt.X, pt.Y)
}

// where is the middle of what has an id on the screen as it is now.
func where(p *Panel, id string) (image.Point, bool) {
	p.mu.Lock()
	p.mAt = time.Time{}
	p.mu.Unlock()
	p.Draw()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, h := range p.screen.hits {
		if h.id == id {
			return h.r.Min.Add(h.r.Size().Div(2)), true
		}
	}
	return image.Point{}, false
}

func message(p *Panel) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.msg
}

func typeIdent(t *testing.T, p *Panel, ident string) {
	t.Helper()
	tap(t, p, "wpt")
	for _, k := range ident {
		tap(t, p, "key:"+string(k))
	}
	tap(t, p, "key:Enter")
}

// shot saves the screen as a PNG when FSHUB_SCREENSHOTS names a folder.
func saveShot(t *testing.T, p *Panel, name string) {
	dir := os.Getenv("FSHUB_SCREENSHOTS")
	if dir == "" {
		return
	}
	p.mu.Lock()
	p.mAt = time.Time{}
	p.mu.Unlock()
	f, err := os.Create(filepath.Join(dir, "instructor-"+name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, p.Draw()); err != nil {
		t.Fatal(err)
	}
}

// The panel on one host places the demo aircraft on the gateway, pauses it
// and fails its systems, through the sim panel and by touch. With no
// simulator connected none of it can be touched.
func TestPositionAndFailures(t *testing.T) {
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
	p := New(env, "")
	ins[1].AddPanel("instructor", p)
	waitFor(t, "the panel on the bus", 3*time.Second, func() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.port != nil })

	// no simulator: nothing to place or pause, and nothing to fail
	tap(t, p, "tab:Position")
	for _, id := range []string{"move", "pause", "item:sim:ENGINE:1"} {
		if _, ok := where(p, id); ok {
			t.Fatalf("%s with no simulator", id)
		}
	}

	demoOn.Store(true)
	waitFor(t, "the aircraft can be moved", 10*time.Second, func() bool { _, ok := where(p, "move"); return ok })
	plane := planeP.Load()
	at := func() (geo.LatLon, *fs.CoreInstruments) {
		ci := plane.GetCoreInstruments()
		return geo.LatLon{Lat: ci.Latitude, Lon: ci.Longitude}, &ci
	}

	// 5 NM final at Camden, by touch
	yscn := env.DB.Find("YSCN", start)[0]
	typeIdent(t, p, "YSCN")
	waitFor(t, "the page is at YSCN", 3*time.Second, func() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.place.wpt == yscn })
	tap(t, p, "pause-after") // keep flying after the move
	tap(t, p, "preset:"+onFinal5)
	p.mu.Lock()
	rw, _ := p.place.runwayNow()
	p.mu.Unlock()
	saveShot(t, p, "position")
	tap(t, p, "move")
	waitFor(t, "moved", 5*time.Second, func() bool { return strings.HasPrefix(message(p), "Aircraft moved: ") })
	pos, ci := at()
	if d := geo.Distance(pos, yscn.Pos); math.Abs(d-5) > 0.3 {
		t.Errorf("%.2f NM from YSCN, want 5", d)
	}
	if math.Abs(geo.Norm180(ci.HeadingIndicatorTrue-rw.course)) > 3 || math.Abs(geo.Norm180(geo.Bearing(pos, yscn.Pos)-rw.course)) > 3 {
		t.Errorf("heading %.0f true, bearing to the runway %.0f; want %.0f", ci.HeadingIndicatorTrue, geo.Bearing(pos, yscn.Pos), rw.course)
	}
	if want := float64(yscn.ElevFt) + 5*glideFtPerNM; math.Abs(ci.IndicatedAltitute-want) > 100 {
		t.Errorf("altitude %.0f ft, want %.0f", ci.IndicatedAltitute, want)
	}

	// by hand: 10 NM on the 090 bearing at 4500 ft. Holding is not needed:
	// each press is a step.
	p.mu.Lock()
	p.place.to.pos, p.place.to.altFt = geo.Destination(yscn.Pos, 85+p.place.magVar, 9), 4400
	p.mu.Unlock()
	tap(t, p, "brg+")
	tap(t, p, "dist+")
	tap(t, p, "alt+")
	tap(t, p, "move")
	waitFor(t, "moved by hand", 5*time.Second, func() bool { pos, _ := at(); return math.Abs(geo.Distance(pos, yscn.Pos)-10) < 0.3 })
	pos, ci = at()
	mv := navbus.MagVarAt(env.DB, yscn.Pos)
	if b := geo.Norm360(geo.Bearing(yscn.Pos, pos) - mv); math.Abs(geo.Norm180(b-90)) > 2 {
		t.Errorf("on the %.0f° bearing, want 90", b)
	}
	if math.Abs(ci.IndicatedAltitute-4500) > 50 {
		t.Errorf("altitude %.0f ft, want 4500", ci.IndicatedAltitute)
	}
	waitFor(t, "the move is done", 5*time.Second, func() bool { _, ok := where(p, "put-back"); return ok })
	tap(t, p, "put-back")
	waitFor(t, "put back", 5*time.Second, func() bool { pos, _ := at(); return math.Abs(geo.Distance(pos, yscn.Pos)-5) < 0.5 })
	waitFor(t, "put back is told", 5*time.Second, func() bool { return message(p) == "The aircraft is back where it was." })

	// an unknown waypoint changes nothing
	typeIdent(t, p, "QQQQQ")
	waitFor(t, "QQQQQ is not found", 5*time.Second, func() bool { return message(p) == "Waypoint QQQQQ not found." })
	if p.mu.Lock(); p.place.wpt != yscn {
		t.Error("the page left YSCN")
	}
	p.mu.Unlock()
	// the simulator's refusal is told
	waitFor(t, "nothing under way", 5*time.Second, func() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.busy == "" })
	p.mu.Lock()
	slow := p.place.to
	slow.iasKt = 20
	p.moveTo(slow, false, "")
	p.mu.Unlock()
	waitFor(t, "20 kt is refused", 5*time.Second, func() bool { return strings.HasPrefix(message(p), "Not moved: airspeed 20 kt is too slow to fly") })

	// fail the engine from the Fly page: the gateway publishes it, the
	// aircraft glides, and the same thing shows failed on the Failures page
	eng, _ := labels.SimFailureByName("ENGINE")
	failed := func() bool {
		s, ok := ins[1].Latest(labels.SimFailures, 0)
		return ok && labels.DecodeSimFailures(s.Rec).Has(eng, 1)
	}
	tap(t, p, "tab:Fly")
	tap(t, p, "item:sim:ENGINE:1")
	waitFor(t, "SIM_FAILURES has the engine", 3*time.Second, failed)
	waitFor(t, "the aircraft glides", 3*time.Second, func() bool { return plane.GetCoreInstruments().VSI < 0 })
	p.mu.Lock()
	p.fail.pending = map[string]pend{} // only what the bus says
	p.mu.Unlock()
	tap(t, p, "tab:Failures")
	p.mu.Lock()
	it, ok := p.m.item("ENGINE")
	if !ok || !it.Failed || p.m.active != 1 {
		t.Errorf("engine %+v, %d active", it, p.m.active)
	}
	p.mu.Unlock()
	saveShot(t, p, "failures")
	tap(t, p, "restore-all")
	waitFor(t, "engine restored", 3*time.Second, func() bool { return !failed() })
	waitFor(t, "nothing left to restore", 3*time.Second, func() bool { _, ok := where(p, "restore-all"); return !ok })

	// later: at an altitude the aircraft climbs through
	tap(t, p, "when:At an altitude")
	tap(t, p, "item:sim:ENGINE:1")
	p.mu.Lock()
	w, ok := p.fail.waits("sim:ENGINE:1")
	p.mu.Unlock()
	if !ok || !strings.HasPrefix(w.text(), "At ") || failed() {
		t.Fatalf("waiting %v, %q, failed %v", ok, w.text(), failed())
	}
	saveShot(t, p, "waiting")
	p.mu.Lock()
	up := p.place.to
	up.altFt, up.iasKt = w.alt+300, 110
	p.moveTo(up, false, "")
	p.mu.Unlock()
	waitFor(t, "the engine fails above the altitude", 8*time.Second, failed)
	tap(t, p, "restore-all")
	waitFor(t, "engine restored again", 3*time.Second, func() bool { return !failed() })

	// pause: SIM_INFO says so and the aircraft stops
	paused := func() bool {
		s, ok := ins[1].Latest(labels.SimInfo, 0)
		return ok && labels.DecodeSimInfo(s.Rec).Paused
	}
	tap(t, p, "pause")
	waitFor(t, "SIM_INFO paused", 3*time.Second, paused)
	ci0 := plane.GetCoreInstruments()
	time.Sleep(300 * time.Millisecond)
	if c2 := plane.GetCoreInstruments(); c2.Latitude != ci0.Latitude || c2.Longitude != ci0.Longitude {
		t.Error("the aircraft moved while paused")
	}
	tap(t, p, "pause")
	waitFor(t, "SIM_INFO resumed", 3*time.Second, func() bool { return !paused() })
}

// A failure that waits comes at its moment, once, and not while the
// simulator is paused.
func TestArmed(t *testing.T) {
	here := geo.LatLon{Lat: -34, Lon: 150}
	st := func(alt, nm float64) aircraftNow {
		return aircraftNow{ok: true, altFt: alt, pos: geo.Destination(here, 90, nm)}
	}
	for _, c := range []struct {
		name string
		a    armed
		path []aircraftNow
		want int // the index in path it fails at, or -1
	}{
		{"climbing through", armed{when: whenAlt, alt: 2000}, []aircraftNow{st(1500, 0), st(1990, 0), st(2010, 0)}, 2},
		{"descending through", armed{when: whenAlt, alt: 2000, above: true}, []aircraftNow{st(2500, 0), st(2010, 0), st(1990, 0)}, 2},
		{"below it and staying", armed{when: whenAlt, alt: 2000}, []aircraftNow{st(1500, 0), st(1500, 0)}, -1},
		{"over the fix", armed{when: whenFix, pos: here, nearest: math.Inf(1)}, []aircraftNow{st(0, 3), st(0, 1), st(0, 0.2)}, 2},
		{"past it at a distance", armed{when: whenFix, pos: here, nearest: math.Inf(1)}, []aircraftNow{st(0, 3), st(0, 1.2), st(0, 1.3), st(0, 1.6)}, 3},
		{"flying away from it", armed{when: whenFix, pos: here, nearest: math.Inf(1)}, []aircraftNow{st(0, 5), st(0, 6), st(0, 7)}, -1},
		{"by surprise", armed{when: whenSurprise, left: 2500 * time.Millisecond}, []aircraftNow{st(0, 0), st(0, 0), st(0, 0)}, 2},
		{"not while paused", armed{when: whenSurprise, left: time.Second}, []aircraftNow{{ok: true, paused: true}, {ok: true, paused: true}}, -1},
	} {
		var f failState
		f.waiting = []armed{c.a}
		got := -1
		for i, s := range c.path {
			if len(f.due(s, time.Second)) > 0 {
				got = i
				break
			}
		}
		if got != c.want {
			t.Errorf("%s: failed at %d, want %d", c.name, got, c.want)
		}
		if left := len(f.waiting); (got < 0) != (left == 1) {
			t.Errorf("%s: %d still waiting", c.name, left)
		}
	}
}

// A tap shows at once, before the host says so, and is not believed for
// long.
func TestPending(t *testing.T) {
	var f failState
	f.init()
	now := time.Now()
	f.pending["fail:7:0"] = pend{bus.FailureWarning, now.Add(time.Second)}
	f.pending["fail:8:0"] = pend{bus.Normal, now.Add(time.Second)}
	set := failures.Set{{Addr: 8}: bus.FailureWarning}
	f.overlay(set, now)
	if !set.Has(failures.Target{Addr: 7}) || set.Has(failures.Target{Addr: 8}) {
		t.Fatalf("set = %v", set)
	}
	set = failures.Set{}
	if f.overlay(set, now.Add(2*time.Second)); len(set) != 0 {
		t.Fatalf("still believed: %v", set)
	}
}

// Runway ends come with the course to land on them: from the thresholds,
// the approach, or the runway's number.
func TestRunwaysOf(t *testing.T) {
	o := geo.LatLon{Lat: -34, Lon: 150}
	w := &navdb.Waypoint{Ident: "XMPA", Kind: navdb.Airport, Pos: o, Runways: []navdb.Runway{{Name: "16R/34L"}, {Name: "07/25"}, {Name: "H1"}}}
	thr := map[string]geo.LatLon{"RW16R": geo.Destination(o, 345, 1), "RW34L": geo.Destination(o, 165, 1)}
	got := map[string]runway{}
	for _, r := range runwaysOf(w, 12, thr, nil) {
		got[r.name] = r
	}
	if len(got) != 4 {
		t.Fatalf("runways = %v", got)
	}
	if r := got["16R"]; r.approx || math.Abs(geo.Norm180(r.course-165)) > 1 {
		t.Errorf("16R = %+v", r)
	}
	if r := got["07"]; !r.approx || r.course != 82 || r.thr != o {
		t.Errorf("07 = %+v", r)
	}
	ap := &coach.PlateData{Airport: "XMPA", Fixes: []coach.PlateFix{{Ident: "FF", Pos: geo.Destination(o, 260, 5), FAF: true}, {Ident: "RW07", Pos: o, MAP: true}}}
	for _, r := range runwaysOf(w, 12, nil, ap) {
		if r.name == "07" && (r.approx || math.Abs(geo.Norm180(r.course-80)) > 1) {
			t.Errorf("07 from the approach = %+v", r)
		}
	}
	for in, want := range map[string]string{"16R": "34L", "36": "18", "18": "36", "01C": "19C", "09": "27"} {
		if r := reciprocal(in); r != want {
			t.Errorf("reciprocal(%s) = %s, want %s", in, r, want)
		}
	}
}

func TestNext(t *testing.T) {
	for _, c := range []struct {
		v, step float64
		d       int
		want    float64
	}{{1500, 100, 1, 1600}, {1500, 100, -1, 1400}, {1537, 100, 1, 1600}, {1537, 100, -1, 1500}, {355, 5, 1, 360}, {9.99, 1, 1, 11}} {
		if got := next(c.v, c.step, c.d); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("next(%g, %g, %d) = %g, want %g", c.v, c.step, c.d, got, c.want)
		}
	}
}

// fakeSpeaker records what is said.
type fakeSpeaker struct {
	said []string
	as   []voice
}

func (f *fakeSpeaker) Say(t string, as voice) { f.said, f.as = append(f.said, t), append(f.as, as) }
func (f *fakeSpeaker) Hush()                  {}

// The voice says the instructor's and ATC's lines with their units in
// words, not the student's own calls, and nothing while it is off.
func TestVoice(t *testing.T) {
	p := New(nil, t.TempDir())
	sp := &fakeSpeaker{}
	p.speaker = sp
	v := coach.View{}
	hear := func(ev ...coach.Event) {
		v.Feed = append(v.Feed, ev...)
		v.Seq += len(ev)
		p.mu.Lock()
		p.speakNew(v)
		p.speakNew(v) // nothing new: nothing said
		p.mu.Unlock()
	}
	hear(coach.Event{Who: coach.WhoInstructor, Text: "Climb to 3000 ft."},
		coach.Event{Who: coach.WhoYou, Text: "Request climb."},
		coach.Event{Who: coach.WhoInstructor, Text: coach.AskPlan},
		coach.Event{Who: coach.WhoATC, Text: "Climb 3000 ft."},
		coach.Event{Who: coach.WhoInstructor, Kind: coach.KindMinimum, Text: "Too low. Climb."})
	if got := strings.Join(sp.said, "|"); got != "Climb to 3000 feet.|Climb 3000 feet.|Too low. Climb." {
		t.Fatalf("said %q", got)
	}
	if !sp.as[1].atc || sp.as[0].atc || !sp.as[2].now || sp.as[0].now {
		t.Errorf("spoken as %+v", sp.as)
	}
	if n, msgs := p.Sounds(0); n != 3 || len(msgs) != 3 {
		t.Errorf("a browser gets %d of %d", len(msgs), n)
	}
	tap(t, p, "voice")
	hear(coach.Event{Who: coach.WhoInstructor, Text: "Good."})
	tap(t, p, "voice")
	if len(sp.said) != 3 {
		t.Errorf("spoke while off: %q", sp.said[3:])
	}
	if hear(coach.Event{Who: coach.WhoInstructor, Text: "Well done."}); len(sp.said) != 4 {
		t.Errorf("on again: %q", sp.said)
	}
}

// demoDebrief is an approach flown on a fictional plate, high after its
// final approach fix.
func demoDebrief() *coach.Debrief {
	pr := coach.Profile{Plate: "KXMP RNAV 36", Kind: coach.PlateApproach, End: "RW36", Fixes: []coach.ProfileFix{
		{Ident: "XMPIF", X: -4.2, Y: -7.7, Dist: 10, MinFt: 3000}, {Ident: "XMPFF", Y: -5, Dist: 5, MinFt: 2400, FAF: true}, {Ident: "RW36", MinFt: 800, MAP: true}},
		Path: [][][2]float64{{{5, 2400}, {0, 810}}}}
	for i := 0; i <= 300; i++ {
		d := 10 - float64(i)/30
		q := coach.ProfilePoint{T: float64(i), Run: 1, Dist: d, AltFt: 3000 - 120*(10-d), X: 0.1 * math.Sin(d), Y: -d, Xtk: 0.2 * math.Sin(d), XtkLim: 0.3, FloorFt: 2400}
		if d > 5 {
			q.X, q.Y = -4.2*(d-5)/5, -5-2.7*(d-5)/5
		} else {
			q.PathFt, q.PathLim, q.FloorFt = 810+318*d, 100, 800
			q.AltFt = q.PathFt + 40
			if d < 4 && d > 2.5 {
				q.AltFt += 110
				q.Off = []string{coach.KindPath}
			}
		}
		pr.Points = append(pr.Points, q)
	}
	pr.Notes = []coach.ProfileNote{{I: 190, Kind: coach.KindPath, Text: "You are 150 ft above the descent path. You should be at 1990 ft."}}
	return &coach.Debrief{LessonID: "plan", Lesson: "Fly your plan", Seconds: 900, OutSeconds: 63, Score: 93, Summary: "You were within the limits 93% of the time. Corrections: descent path 1. Work on your descent path.",
		Steps:    []coach.StepScore{{Part: "Departure", Checked: true, Seconds: 260, MaxTrackNM: 0.2}, {Part: "Approach", Checked: true, Seconds: 640, OutSeconds: 63, MaxPathFt: 150, MaxTrackNM: 0.2}},
		Profiles: []coach.Profile{pr, pr}}
}

// demoFlight is a plan flown to its final approach.
func demoFlight() coach.View {
	return coach.View{Bus: true, Plan: coach.PlanView{Ready: true, Route: "KXMP, XMPWA, XMPWB, RNAV 36", Approach: true, Min: 1010},
		Acft: coach.AcftView{Valid: true, AltFt: 1925, IASKt: 118, VSFPM: -600, HdgMag: 0, Baro: 1013, Com1: "118.400", Squawk: "3241"},
		Run: &coach.RunView{Lesson: "Fly your plan", Part: "Approach", Titles: []string{"En route", "Approach"}, PartN: 2, Parts: 2,
			Findings: []coach.Finding{{Kind: coach.KindPath, Text: "You are 130 ft above the descent path. You should be at 1795 ft."}},
			Gauges:   []coach.Gauge{{Kind: coach.KindPath, Label: "Descent path", Value: 130, Limit: 100, Unit: "ft"}, {Kind: coach.KindTrack, Label: "Track", Value: -0.1, Limit: 0.3, Unit: "NM"}}},
		Flight: &coach.FlightView{Phases: []coach.PhaseView{{Name: "Taxi", State: "done"}, {Name: "Takeoff", State: "done"}, {Name: "En route", State: "done"}, {Name: "Approach", State: "now"}, {Name: "Landing", State: "next"}},
			Groups: []coach.GroupView{{Title: "En route", State: "done", Legs: []coach.LegView{{Ident: "XMPWA", State: "done", Good: true}, {Ident: "XMPWB", State: "done", Result: "2 corrections"}}},
				{Title: "Approach: KXMP RNAV 36", State: "now", Legs: []coach.LegView{{Ident: "XMPIF", State: "done", Result: "3000 ft. Good.", Good: true}, {Ident: "XMPFF", State: "done", Result: "2460 ft, 1 correction"},
					{Ident: "RW36", State: "now", Course: 360, Constraint: "3.0° descent", Progress: 0.4, ToGoNM: 3.1, ToGoSec: 93}}},
				{Title: "Missed approach", State: "next", Legs: []coach.LegView{{Ident: "XMPWA", State: "next", Course: 360, DistNM: 8.4, Constraint: "climb to 3000 ft"}}}},
			Next: &coach.NextView{Ident: "RW36", Title: "Missed approach point", ToGoNM: 3.1, ToGoSec: 93, Ts: []coach.T{{Name: "Turn", On: true, Text: "If you go around: straight ahead, 360°"}, {Name: "Time", Text: "Not needed, there is a descent path"},
				{Name: "Twist", On: true, Text: "Start the missed approach"}, {Name: "Throttle", On: true, Text: "635 ft/min at 120 kt. Going around, climb to 3000 ft"}, {Name: "Talk", On: true, Text: "“Going around”"}}}},
		Feed: []coach.Event{{Who: coach.WhoInstructor, Text: "XMPFF coming up. Approach mode, then start down."}, {Who: coach.WhoInstructor, Kind: coach.KindPath, Text: "You are 130 ft above the descent path. You should be at 1795 ft."}}}
}

// Every page draws whatever is and is not there, at every render scale, and
// what can be touched stays inside the screen.
func TestPagesDraw(t *testing.T) {
	step := coach.View{Bus: true, Run: &coach.RunView{ID: "x", Lesson: "A lesson", Part: "Two", Titles: []string{"One", "Two"}, PartN: 2, Parts: 2, Step: "Join the final", StepN: 1, Steps: 3,
		Do: "Turn onto the final approach course.", Calls: []coach.Call{{Who: coach.WhoYou, Text: "Established."}, {Who: coach.WhoATC, Text: "Roger."}}, Targets: []string{"Not below 2400 ft", "Speed 70 to 100 kt"}, Ends: "you press Next",
		Plate: &coach.PlateView{Title: "KXMP RNAV 36", Fixes: []coach.PlateFixView{{Ident: "XMPFF", Role: "FAF", Alt: "2400 ft", Active: true}, {Ident: "RW36", Role: "MAP", Angle: 3}}}, Missing: []string{"NOWHR"}},
		Lessons: []coach.LessonView{{ID: "x", Title: "A lesson", Parts: []coach.PartView{{ID: "1", Title: "One"}, {ID: "2", Title: "Two"}}}}, Notes: []string{"bad.json: bad lesson"}}
	done := step
	r := *step.Run
	r.Done = true
	done.Run, done.Debrief = &r, demoDebrief()
	for name, v := range map[string]coach.View{"empty": {}, "flight": demoFlight(), "step": step, "done": done} {
		p := New(&navbus.Env{DB: navdb.Demo()}, t.TempDir())
		for tb := tabFly; tb < tabCount; tb++ {
			for k := graphVertical; k <= graphPlan; k++ {
				p.screen.tab, p.graph, p.m = tb, k, model{v: v}
				p.mAt = time.Now().Add(time.Hour) // keep this model
				p.changed()
				p.Draw()
				for _, h := range p.screen.hits {
					if !h.r.In(image.Rect(0, 0, W, H)) {
						t.Errorf("%s, %s: %s is off the screen: %v", name, tabNames[tb], h.id, h.r)
					}
				}
				if dir := os.Getenv("FSHUB_SCREENSHOTS"); dir != "" && (tb == tabDebrief || k == 0) {
					f, err := os.Create(filepath.Join(dir, fmt.Sprintf("instructor-%s-%s-%d.png", name, tabNames[tb], k)))
					if err != nil {
						t.Fatal(err)
					}
					png.Encode(f, p.Draw())
					f.Close()
				}
			}
			if b := p.DrawScaled(2).Bounds(); b.Dx() != 2*W || b.Dy() != 2*H {
				t.Fatalf("at scale 2: %v", b)
			}
		}
	}
}

// A drag scrolls what is taller than its place and does not press what it
// started on; a page that has nothing more does not move.
func TestScroll(t *testing.T) {
	p := New(nil, t.TempDir())
	v := coach.View{}
	for i := 0; i < 12; i++ {
		v.Lessons = append(v.Lessons, coach.LessonView{ID: fmt.Sprint(i), Title: "Lesson", Parts: []coach.PartView{{ID: "a", Title: "All"}}})
	}
	p.screen.tab, p.m, p.mAt = tabLessons, model{v: v}, time.Now().Add(time.Hour)
	p.Draw()
	p.Touch(500, 500)
	p.Drag(500, 400, 0, -100)
	p.Release(500, 400)
	if at := p.screen.scroll["lessons"]; at != 100 {
		t.Fatalf("scrolled %d, want 100", at)
	}
	p.Wheel(500, 400, 10, false)
	if at := p.screen.scroll["lessons"]; at != 0 {
		t.Fatalf("scrolled to %d, want the top", at)
	}
}
