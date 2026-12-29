package efis

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/navbus"
)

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
	l := Strips(w, thr)
	if len(l) != 3 {
		t.Fatalf("%d runways: %+v", len(l), l)
	}
	for i, c := range []struct {
		name string
		crs  float64
		half float64
	}{{"17R", 173, 49}, {"08", 83, 50}, {"17L", 173, 50}} {
		r := l[i]
		if r.Ends[0].Name != c.name || r.Ends[1].Name != OtherEnd(c.name) || math.Abs(r.Ends[0].Course-c.crs) > 0.1 || r.HalfFt != c.half {
			t.Errorf("runway %d: %+v, want %+v", i, r, c)
		}
	}
	if d := geo.Distance(l[0].Ends[0].Threshold, l[2].Ends[0].Threshold); math.Abs(d-0.5) > 0.01 {
		t.Errorf("the parallel runways are %.2f NM apart", d)
	}
}

func TestOtherEnd(t *testing.T) {
	for n, want := range map[string]string{"16R": "34L", "34L": "16R", "11C": "29C", "36": "18", "18": "36", "09": "27", "27": "09", "H1": "", "": ""} {
		if got := OtherEnd(n); got != want {
			t.Errorf("%q: %q, want %q", n, got, want)
		}
	}
}

// Synthetic vision draws parallel runways side by side at their thresholds,
// not both through the airport's reference point, and outlines the one of the
// approach.
func TestSVTRunways(t *testing.T) {
	apt := geo.LatLon{Lat: 10, Lon: 20}
	// 36L goes through the reference point and 36R lies 0.6 NM east of it
	right := geo.Destination(apt, 90, 0.6)
	thr := map[string]geo.LatLon{
		"RW36L": geo.Destination(apt, 180, 0.7), "RW18R": geo.Destination(apt, 0, 0.7),
		"RW36R": geo.Destination(right, 180, 0.5), "RW18L": geo.Destination(right, 0, 0.5)}
	db := navdb.New()
	db.Add(&navdb.Waypoint{Ident: "XMPA", Kind: navdb.Airport, Pos: apt, ElevFt: 100, MagVar: 0,
		Runways: []navdb.Runway{{Name: "18R/36L", LengthFt: 8500}, {Name: "18L/36R", LengthFt: 6000}}})
	env := &navbus.Env{DB: db, CIFP: navdb.NewFetchProcDB(func(id string) (func() *navdb.AirportProcs, error) {
		return func() *navdb.AirportProcs { return navdb.NewAirportProcs(db.Find(id, apt)[0], 0, thr) }, nil
	}, time.Second, nil)}
	env.CIFP.Airport("XMPA") // wait for them

	here := geo.Destination(apt, 180, 3)
	rwys := StripsNear(nil, env, nil, here, SVTRunwayNM)
	if len(rwys) != 2 {
		t.Fatalf("%d runways", len(rwys))
	}
	s := SVT{OK: true, Here: here, AltFt: 1100, CX: 320, CY: 100, PxPerDeg: 20, DimRunways: true,
		Terrain: Level(func(geo.LatLon) (float64, bool) { return 100, true }, rwys)}
	c := gfx.New(640, 480)
	s.Runways(c, rwys, "", "")
	at := func(p geo.LatLon) color.RGBA {
		az, el, _ := s.Look(p, 100)
		x, y := s.Point(az, el)
		return c.Img.At(int(math.Round(x)), int(math.Round(y))).(color.RGBA)
	}
	for _, e := range []RunwayEnd{rwys[0].Ends[1], rwys[1].Ends[1]} {
		if got := at(e.At(1500, 0)); got != svtRunwayCol {
			t.Errorf("%s: %v on the runway, want %v", e.Name, got, svtRunwayCol)
		}
	}
	if got := at(geo.Destination(apt, 90, 0.3)); got == svtRunwayCol || got == svtRunwayDim {
		t.Error("a runway between the two")
	}
	s.Runways(c, rwys, "XMPA", "RW36R")
	white := func(e RunwayEnd) bool { // the outline, on the near end
		az, el, _ := s.Look(e.Threshold, 100)
		x, y := s.Point(az, el)
		for d := -3; d <= 3; d++ {
			if p := c.Img.At(int(x), int(y)+d).(color.RGBA); p.R > 0xf0 && p.B > 0xf0 {
				return true
			}
		}
		return false
	}
	if white(rwys[0].Ends[1]) || !white(rwys[1].Ends[1]) {
		t.Error("the outline is not on 36R alone")
	}

	// over the runway, the part ahead still shows
	s.Here = rwys[0].Ends[1].At(2000, 0)
	s.AltFt = 160
	c = gfx.New(640, 480)
	s.Runways(c, rwys, "", "")
	if got := at(rwys[0].Ends[1].At(5000, 0)); got != svtRunwayCol {
		t.Errorf("over the runway: %v ahead", got)
	}
}
