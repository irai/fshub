package gdu1210

import (
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/panels/garmin/efis"
)

func TestClassifyTraffic(t *testing.T) {
	o := efis.Own{Pos: geo.LatLon{Lat: -34, Lon: 151}, AltFt: 3000, GSKt: 120, TrkTrue: 0, Airborne: true}
	ahead := func(nm float64) (float64, float64) { p := geo.Destination(o.Pos, 0, nm); return p.Lat, p.Lon }
	tests := []struct {
		name string
		t    func() labels.TrafficRec
		want efis.Threat
	}{
		{"head-on 2 NM, same level: 30 s at 240 kt closure", func() labels.TrafficRec {
			lat, lon := ahead(1.9)
			return labels.TrafficRec{Lat: lat, Lon: lon, AltFt: 3000, GSKt: 120, TrackTrue: 180}
		}, efis.ThreatTA},
		{"head-on 2 NM, 1500 ft above", func() labels.TrafficRec {
			lat, lon := ahead(1.9)
			return labels.TrafficRec{Lat: lat, Lon: lon, AltFt: 4500, GSKt: 120, TrackTrue: 180}
		}, efis.ThreatOther},
		{"same track and speed 1 NM ahead, 500 ft below: no closure", func() labels.TrafficRec {
			lat, lon := ahead(1)
			return labels.TrafficRec{Lat: lat, Lon: lon, AltFt: 2500, GSKt: 120, TrackTrue: 0}
		}, efis.ThreatProximate},
		{"inside the protected range", func() labels.TrafficRec {
			lat, lon := ahead(0.4)
			return labels.TrafficRec{Lat: lat, Lon: lon, AltFt: 3300, GSKt: 120, TrackTrue: 0}
		}, efis.ThreatTA},
		{"on the ground", func() labels.TrafficRec {
			lat, lon := ahead(0.4)
			return labels.TrafficRec{Lat: lat, Lon: lon, AltFt: 3000, OnGround: true}
		}, efis.ThreatOther},
		{"diverging 5 NM", func() labels.TrafficRec {
			lat, lon := ahead(5)
			return labels.TrafficRec{Lat: lat, Lon: lon, AltFt: 3000, GSKt: 200, TrackTrue: 0}
		}, efis.ThreatProximate},
	}
	for _, tt := range tests {
		if got := efis.Classify(o, tt.t()); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestTerrainAlert flies level at 3000 ft towards a ridge. The altimeter
// is set wrong and reads 500 ft high: the alerts go by the GPS altitude.
func TestTerrainAlert(t *testing.T) {
	st := cruise()
	st.db = nil
	here := geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}
	st.air.AltIndFt, st.air.VSFPM, st.air.IAS = 3500, 0, 140
	st.gps.AltFt, st.gps.GSKt, st.gps.TrackTrue = 3000, 140, 0
	ridge := func(atNM, ft float64) func(geo.LatLon) (float64, bool) {
		return func(p geo.LatLon) (float64, bool) {
			if geo.Distance(here, p) >= atNM {
				return ft, true
			}
			return 500, true
		}
	}
	for _, tc := range []struct {
		name    string
		terrain func(geo.LatLon) (float64, bool)
		want    int
	}{
		{"flat", ridge(100, 500), efis.TerrainNone},
		{"ridge 2 NM ahead above us: within 30 s", ridge(0.9, 3100), efis.TerrainWarning},
		{"ridge 2 NM ahead, 200 ft below", ridge(2, 2800), efis.TerrainCaution},
		{"ridge beyond a minute", ridge(3, 3500), efis.TerrainNone},
	} {
		st.terrain = tc.terrain
		if got := terrainAlert(st); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
}

// TestFPM: in a level turn-free cruise with no wind the flight path
// marker sits on the horizon, straight ahead.
func TestFPM(t *testing.T) {
	st := cruise()
	st.svt, st.terrain = true, nil
	st.att.Pitch, st.att.Roll, st.air.VSFPM = 3, 0, 0
	st.att.HeadingTrue, st.gps.TrackTrue = 100, 100
	img := draw(st)
	x, y := svtPoint(3, 0, 0, 0)
	g := false
	for dy := -10; dy <= 10; dy++ {
		for dx := -10; dx <= 10; dx++ {
			r, gg, b, _ := img.At(int(x)+dx, int(y)+dy).RGBA()
			if gg>>8 > 0xc0 && r>>8 < 0x60 && b>>8 < 0x60 {
				g = true
			}
		}
	}
	if !g {
		t.Errorf("no green flight path marker near (%.0f, %.0f)", x, y)
	}
}

func TestStallSpeed(t *testing.T) {
	afr := labels.AirframeRec{StallAOADeg: 15, ZeroLiftAOADeg: -2}
	for _, tc := range []struct {
		ias, aoa, want float64
	}{
		{110, -2 + 17*0.25, 55}, // a quarter of the stall angle: stall at half the speed
		{55, 15, 55},            // at the stall
		{110, -1.8, 0},          // too little lift to tell
		{30, 10, 0},             // on the ground
	} {
		afr.AOADeg = float32(tc.aoa)
		if got := efis.StallSpeed(tc.ias, afr); math.Abs(got-tc.want) > 0.5 {
			t.Errorf("ias %v aoa %v: %v, want %v", tc.ias, tc.aoa, got, tc.want)
		}
	}
	if got := efis.StallSpeed(110, labels.AirframeRec{AOADeg: 4}); got != 0 {
		t.Errorf("no stall angle: %v", got)
	}
}

func TestAuralSequence(t *testing.T) {
	var a auralState
	st := cruise()
	st.minsOn, st.minsFt = true, 1000
	step := func(alt float64, vs float32, alert, tas, terrain int) {
		st.now = st.now.Add(time.Second)
		st.air.AltIndFt, st.air.VSFPM, st.altAlert = float32(alt), vs, alert
		a.observe(st, tas, terrain)
	}
	step(1200, -500, efis.AlertNone, 0, efis.TerrainNone)
	step(1100, -500, efis.Alert1000, 0, efis.TerrainNone) // tone
	step(1050, -500, efis.Alert1000, 0, efis.TerrainNone) // no repeat
	step(990, -500, efis.AlertNone, 1, efis.TerrainNone)  // minimums, traffic
	step(980, -500, efis.AlertNone, 1, efis.TerrainCaution)
	step(970, -500, efis.AlertNone, 1, efis.TerrainWarning)
	var got []string
	for _, m := range a.since(0) {
		if m.Tone {
			got = append(got, "tone")
		} else {
			got = append(got, m.Text)
		}
	}
	want := []string{"tone", "Minimums, minimums", "Traffic", "Caution, Terrain, Terrain", "Warning, Terrain, Terrain"}
	if len(got) != len(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	if n := len(a.since(a.seq)); n != 0 {
		t.Errorf("%d messages after the last", n)
	}
}

// TestLeanAssist leans through the peak: the peak is found once the EGT
// has come down 5 °F from it.
func TestLeanAssist(t *testing.T) {
	var l leanState
	for _, egt := range []float64{1300, 1350, 1400, 1420, 1418} {
		l.update(egt)
	}
	if l.peak != 1420 || l.peaked {
		t.Fatalf("before the drop: %+v", l)
	}
	l.update(1410)
	if !l.peaked || l.peak != 1420 {
		t.Fatalf("after the drop: %+v", l)
	}
	l.update(1425) // richer again, or a new peak: search again
	if l.peaked || l.peak != 1425 {
		t.Fatalf("new peak: %+v", l)
	}
}

// TestNewPages draws the CHRT, SXM and lean assist pages and checks the
// lean assist key.
func TestNewPages(t *testing.T) {
	st := cruise()
	for _, pg := range []string{pageChrt, pageSxm} {
		st.mfdPage = pg
		savePNG(t, "gdu1210-page-"+pg+".png", draw(st))
	}
	if w := chartAirport(st); w == nil {
		t.Error("no airport for the CHRT page")
	}
	st.mfdPage, st.leanOn = pageEng, true
	st.lean = leanState{peak: 1420, peaked: true}
	st.eng[0].EGTF = 1395
	st.eng[0].OilPSI = 200 // beyond the red line: flashes
	savePNG(t, "gdu1210-page-ENG-lean.png", draw(st))

	p := New()
	p.set.mfdPage = pageEng
	p.Touch(leanKey.Min.X+5, leanKey.Min.Y+5)
	if !p.set.leanOn {
		t.Error("lean assist key did not turn it on")
	}
}

// TestStandardRateBank: the indicators move with TAS, stop at 30° and are
// removed slow or on the ground (PG 3-17).
func TestStandardRateBank(t *testing.T) {
	st := cruise()
	for _, tc := range []struct {
		tas, ias float64
		want     float64
		show     bool
	}{
		{140, 132, 21.0, true}, // TAS/10 + 7
		{250, 200, 30, true},
		{55, 55, 0, false},
		{70, 30, 0, false}, // on the ground in a strong wind
	} {
		st.tasKt, st.air.IAS = tc.tas, float32(tc.ias)
		b, ok := efis.StandardRateBank(st.airOK, st.tasKt, float64(st.air.IAS))
		if ok != tc.show || (ok && math.Abs(b-tc.want) > 0.3) {
			t.Errorf("TAS %v: %.1f %v, want %.1f %v", tc.tas, b, ok, tc.want, tc.show)
		}
	}
}
