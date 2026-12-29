package flightctl

import (
	"context"
	"encoding/json"
	"math"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/navbus"
)

// The scale reads back what it shows, and its end is a clear sky.
func TestCloudScale(t *testing.T) {
	for _, ft := range []float64{0, 200, 420, 1000, 2000, 3000} {
		if got, clear := cloudFt(cloudX(ft)); clear || got != ft {
			t.Errorf("%.0f ft: reads %.0f, clear %v", ft, got, clear)
		}
	}
	if _, clear := cloudFt(cloudClear); !clear {
		t.Error("the end of the scale is not clear")
	}
}

func TestCloudSlider(t *testing.T) { synctest.Test(t, testCloudSlider) }

func testCloudSlider(t *testing.T) {
	p := startPanel(t, newRig(t))
	want := func(what string, ft float64, on, open bool) {
		t.Helper()
		if got, ok := p.Cloud(); ok != on || on && got != ft {
			t.Fatalf("%s: cloud base %.0f %v, want %.0f %v", what, got, ok, ft, on)
		}
		if got := p.cloudNow().open(p.now()); got != open {
			t.Fatalf("%s: slider open %v, want %v", what, got, open)
		}
	}
	at := func(ft float64) int { return round(cloudX(ft)) }
	button := func() { tap(p, cloudBtn.Min.X+5, cloudBtn.Min.Y+5) }

	want("at the start", 0, false, false)
	tap(p, at(600), cloudY)
	want("a touch where the slider would be", 0, false, false)
	button()
	want("the button", 0, false, true)
	button()
	want("the button again", 0, false, false)
	button()
	time.Sleep(cloudIdle)
	want("left alone", 0, false, false)

	button()
	p.Touch(at(600), cloudY)
	want("a touch", 600, true, true)
	p.Drag(at(400), cloudY+200, 0, 0) // off the slider: it still follows
	want("a drag", 400, true, true)
	if _, _, held := p.Stick(); held {
		t.Fatal("the slider moved the stick")
	}
	time.Sleep(time.Minute) // however long it is held, letting go shows it a moment
	p.Release(at(400), cloudY)
	want("letting go", 400, true, true)
	p.Drag(at(800), cloudY, 0, 0)
	want("moving after letting go", 400, true, true)
	time.Sleep(cloudLinger)
	want("after the choice", 400, true, false)

	button()
	tap(p, 100, 200)
	want("a touch in the view", 400, true, false)
	button()
	h := p.HeadingBug()
	x, y := plus(hdgBox)
	tap(p, x, y)
	want("another control", 400, true, false)
	if p.HeadingBug() == h {
		t.Fatal("the control did nothing while the slider was open")
	}

	p.Wheel(cloudBtn.Min.X+5, cloudBtn.Min.Y+5, 1, false)
	want("the wheel on the button", 410, true, false)
	p.Wheel(at(400), cloudY, 1, false)
	want("the wheel in the view", 410, true, false)
	button()
	p.Wheel(at(400), cloudY, -5, true)
	want("the wheel at the foot", 0, true, true)
	tap(p, cloudClear, cloudY)
	want("the end", 0, false, true)
	time.Sleep(cloudLinger)
	p.Knob("CLOUD", 1)
	want("up from clear", 0, false, false)
	p.Knob("CLOUD", -10)
	want("down from clear", 3000, true, false)
	p.Knob("CLOUD", 1)
	want("past the highest base", 0, false, false)
}

// The cloud is above the airport of the approach that is loaded, else above
// the nearest, and passing other airports does not move it.
func TestCloudIsAboveTheAirport(t *testing.T) {
	p := New()
	db := navdb.New()
	here := geo.LatLon{Lat: 10, Lon: 10}
	for _, a := range []struct {
		id string
		nm float64 // east of here
		ft float64
	}{{"XMPA", 0, 5440}, {"XMPB", 6, 300}, {"XMPC", 30, 1200}} {
		db.Add(&navdb.Waypoint{Ident: a.id, Kind: navdb.Airport, Pos: geo.Destination(here, 90, a.nm), ElevFt: a.ft})
	}
	p.SetCloud(400)
	now := time.Unix(100, 0)
	at := func(what string, nm float64, field string, base float64) {
		t.Helper()
		now = now.Add(2 * time.Second)
		p.lookField(now, db, geo.Destination(here, 90, nm))
		if k := p.cloudNow(); k.field != field || k.baseFt() != base || k.heightFt != 400 {
			t.Fatalf("%s: %.0f ft above %s, at %.0f ft; want %s, %.0f ft", what, k.heightFt, k.field, k.baseFt(), field, base)
		}
	}
	approach := func(apt string) nav.SharedPlan {
		return nav.SharedPlan{Procs: []nav.SharedProc{{Kind: int(navdb.Departure), Airport: "XMPA"}, {Kind: int(navdb.Approach), Airport: apt}}}
	}
	at("at the start", 1, "XMPA", 5840)
	at("passing another airport", 6, "XMPA", 5840)
	at("away from the first", 12, "XMPB", 700)
	p.setPlan(approach("XMPC"))
	at("with an approach loaded", 7, "XMPC", 1600)
	p.setPlan(approach("XMPX"))
	at("an approach at an airport not in the data", 29, "XMPC", 1600)
	p.setPlan(nav.SharedPlan{})
	at("the approach removed", 1, "XMPA", 5840)
}

// Where a flight plan goes to.
func TestDestination(t *testing.T) {
	apt := func(id string) nav.SharedWaypoint {
		return nav.SharedWaypoint{Ident: id, Kind: navdb.Airport.String(), Lat: 1}
	}
	fix := nav.SharedWaypoint{Ident: "XMPFX", Kind: navdb.Intersection.String()}
	proc := func(k navdb.ProcKind, id string) nav.SharedProc { return nav.SharedProc{Kind: int(k), Airport: id} }
	direct, plan := apt("XMPD"), []nav.SharedWaypoint{apt("XMPA"), fix, apt("XMPB"), fix}
	for _, c := range []struct {
		name string
		sp   nav.SharedPlan
		want string
	}{
		{"no plan", nav.SharedPlan{}, ""},
		{"the last airport", nav.SharedPlan{Waypoints: plan}, "XMPB"},
		{"only the start is an airport", nav.SharedPlan{Waypoints: plan[:2]}, ""},
		{"only an airport", nav.SharedPlan{Waypoints: plan[:1]}, "XMPA"},
		{"a direct-to an airport", nav.SharedPlan{Direct: &direct}, "XMPD"},
		{"a direct-to off the plan", nav.SharedPlan{Waypoints: plan, Direct: &direct}, "XMPD"},
		{"a direct-to a plan waypoint", nav.SharedPlan{Waypoints: plan, Direct: &plan[0], DirectAt: 1}, "XMPB"},
		{"a direct-to a fix", nav.SharedPlan{Waypoints: plan, Direct: &fix}, "XMPB"},
		{"an arrival", nav.SharedPlan{Waypoints: plan, Procs: []nav.SharedProc{proc(navdb.Departure, "XMPA"), proc(navdb.Arrival, "XMPE")}}, "XMPE"},
		{"an approach", nav.SharedPlan{Waypoints: plan, Direct: &direct, Procs: []nav.SharedProc{proc(navdb.Arrival, "XMPE"), proc(navdb.Approach, "XMPF")}}, "XMPF"},
	} {
		if got, _ := destination(c.sp); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// planner is a navigator that shows a plan with an approach.
type planner struct{}

func (planner) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor("test.planner", bus.KindSoftware)
	d.Owns = navbus.Owns
	return d
}

func (planner) Run(ctx context.Context, port bus.Port) error {
	b, _ := json.Marshal(nav.SharedPlan{Procs: []nav.SharedProc{{Kind: int(navdb.Approach), Airport: "XMPC", Ident: "R17"}}})
	port.Objects().Put(navbus.ObjFPLView, navbus.FPLSchema2, b)
	<-ctx.Done()
	return nil
}

// The approach comes from a navigator on another host.
func TestCloudFollowsTheNavigator(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		p := startPanel(t, r)
		r.ins[0].AddPanel("nav", planner{})
		waitFor(t, "the approach", 10*time.Second, func() bool { return p.cloudNow().dest == "XMPC" })
	})
}

// At the base the aircraft is out of the cloud, and on a 3° path it then sees
// the runway, but not much further.
func TestFog(t *testing.T) {
	k := cloud{on: true, heightFt: 500, fieldFt: 20}
	if in := k.fogAt(520).in; in != 0 {
		t.Errorf("%.2f in the cloud at its base", in)
	}
	if in := k.fogAt(520 + cloudEdgeFt).in; in != 1 {
		t.Errorf("%.2f in the cloud above its edge", in)
	}
	f := k.fogAt(520)
	if h := f.hides(500.0 / 318); h > 0.6 {
		t.Errorf("the haze hides %.2f of the runway", h)
	}
	if h := f.hides(5); h < 0.95 {
		t.Errorf("the haze hides only %.2f 5 NM away", h)
	}
	if h := (cloud{}).fogAt(5000).hides(10); h != 0 {
		t.Errorf("a clear sky hides %.2f", h)
	}
}

// Runways lie between the thresholds the gateway gives, parallel ones apart;
// one it has none for goes through the airport's reference point.
func TestStrips(t *testing.T) {
	o := geo.LatLon{Lat: 10, Lon: 10}
	e := geo.Destination(o, 90, 0.5)
	thr := map[string]geo.LatLon{
		"RW17L": geo.Destination(e, 353, 0.5), "RW35R": geo.Destination(e, 173, 0.5),
		"RW17R": geo.Destination(o, 353, 0.5), "RW35L": geo.Destination(o, 173, 0.5),
	}
	w := &navdb.Waypoint{Ident: "XMPA", Kind: navdb.Airport, Pos: o, MagVar: 3,
		Runways: []navdb.Runway{{Name: "17R/35L", LengthFt: 6000, WidthFt: 98}, {Name: "08/26", LengthFt: 3000}, {Name: "H1"}}}
	l := strips(w, thr)
	if len(l) != 3 {
		t.Fatalf("%d runways: %+v", len(l), l)
	}
	for i, c := range []struct {
		name string
		crs  float64
		half float64
	}{{"17R", 173, 49}, {"08", 83, 50}, {"17L", 173, 50}} {
		r := l[i]
		if r.ends[0].name != c.name || r.ends[1].name != otherEnd(c.name) || math.Abs(r.ends[0].crs-c.crs) > 0.1 || r.half != c.half {
			t.Errorf("runway %d: %+v, want %+v", i, r, c)
		}
	}
	if d := geo.Distance(l[0].ends[0].thr, l[2].ends[0].thr); math.Abs(d-0.5) > 0.01 {
		t.Errorf("the parallel runways are %.2f NM apart", d)
	}
	// the end the aircraft comes to
	if e, off := l[0].landing(geo.Destination(thr["RW35L"], 173, 3), 350); e.name != "35L" || off > 0.1 {
		t.Errorf("from the south: %s, %.1f° off", e.name, off)
	}
}

// The thresholds come from the gateway over the bus.
func TestThresholdsFromTheGateway(t *testing.T) { synctest.Test(t, testThresholdsFromTheGateway) }

func testThresholdsFromTheGateway(t *testing.T) {
	here := geo.LatLon{Lat: 10, Lon: 10}
	rwy := geo.Destination(here, 90, 0.4) // not at the reference point
	r := makeRig(t, "DEMO", &facility.Airport{Ident: "XMPA", Lat: here.Lat, Lon: here.Lon,
		Runways: []facility.Runway{{Lat: rwy.Lat, Lon: rwy.Lon, HeadingT: 173, LengthFt: 6000, Primary: "17", Secondary: "35"}}})
	db := navdb.New()
	db.Add(&navdb.Waypoint{Ident: "XMPA", Kind: navdb.Airport, Pos: here, MagVar: math.NaN(), Partial: true})
	p := NewWithEnv(&navbus.Env{DB: db, SimProcs: true})
	r.ins[1].AddPanel("flt", p)
	var l []strip
	waitFor(t, "the runway", 20*time.Second, func() bool { l = p.runwaysNear(here, db); return len(l) == 1 })
	if e := l[0].ends[0]; e.name != "17" || math.Abs(e.crs-173) > 0.1 || geo.Distance(e.at(3000, 0), rwy) > 0.01 {
		t.Fatalf("the runway is %+v", l[0])
	}
}

func TestOtherEnd(t *testing.T) {
	for n, want := range map[string]string{"16R": "34L", "34L": "16R", "11C": "29C", "36": "18", "18": "36", "09": "27", "27": "09", "H1": "", "": ""} {
		if got := otherEnd(n); got != want {
			t.Errorf("%q: %q, want %q", n, got, want)
		}
	}
}

// BenchmarkSceneUnderCloud is BenchmarkScene with haze, near a runway.
func BenchmarkSceneUnderCloud(b *testing.B) {
	benchScene(b, &navbus.Env{DB: navdb.Demo()}, 1500)
}
