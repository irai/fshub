package xplane

import (
	"math"
	"testing"

	"github.com/irai/fshub/fs"
)

func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

// The altimeter's reading and the true altitude are two values: with the
// altimeter set wrong, or on a cold day, they are hundreds of feet apart.
func TestCoreInstruments(t *testing.T) {
	h := newTestHandler()
	h.processRREF(rrefPacket(map[dataRef]float32{
		varPitch: 5, varRoll: -10, varHeadingTrue: 5, varHeadingMag: 355,
		varLatitude: -33.5, varLongitude: 151.25, varElevation: 1000,
		varIAS: 110, varAltitude: 2950, varVVI: 500, varSlipDeg: 2, varTurnRateDeg: 6,
		varGroundSpeed: 50, varGroundTrack: -10,
	}))
	ci := h.GetCoreInstruments()
	want := fs.CoreInstruments{PitchDegrees: 5, RollDegrees: -10, HeadingIndicatorTrue: 5, HeadingIndicator: 355, MagneticVariation: 10,
		Latitude: -33.5, Longitude: 151.25, GPSAltitude: 1000 * feetPerMetre, IAS: 110, IndicatedAltitute: 2950, VSI: 500,
		TurnCoordinator: -2, TurnRate: math.Pi / 180}
	if ci != want {
		t.Errorf("got  %+v\nwant %+v", ci, want)
	}
	if gs, trk, ok := h.GroundVelocity(); !ok || !near(gs, 97.19) || !near(trk, 350) {
		t.Errorf("ground velocity %.2f kt %.2f, %v", gs, trk, ok)
	}
	if h.CoreSampleTime().IsZero() {
		t.Error("no sample time")
	}
}

// One heading alone gives no variation: against a zero it would be the
// heading itself.
func TestMagVarNeedsBothHeadings(t *testing.T) {
	h := newTestHandler()
	h.processRREF(rrefPacket(map[dataRef]float32{varHeadingTrue: 124}))
	if v := h.GetCoreInstruments().MagneticVariation; v != 0 {
		t.Fatalf("variation %.1f from one heading", v)
	}
	h.processRREF(rrefPacket(map[dataRef]float32{varHeadingMag: 111}))
	if v := h.GetCoreInstruments().MagneticVariation; !near(v, 13) {
		t.Fatalf("variation %.1f, want 13", v)
	}
}

// The core datarefs have their own rate while a panel uses them, whatever
// X-Plane's data output settings, and are asked for once each.
func TestCoreRates(t *testing.T) {
	seen := map[int32]int{}
	for _, d := range aircraftDataRefs {
		seen[d.id]++
	}
	h := newTestHandler()
	for _, d := range coreDataRefs {
		if seen[d.id] != 1 {
			t.Errorf("%s requested %d times", d.name, seen[d.id])
		}
		if f := h.freqOf(d); f != coreHz {
			t.Errorf("%s at %d Hz, want %d", d.name, f, coreHz)
		}
	}
	h.SetDemand(fs.GroupCore, 1)
	if f := h.freqOf(varPitch); f != 1 {
		t.Errorf("pitch at %d Hz with nobody using it, want 1", f)
	}
}

// Each engine has its own readings; the oil temperature is in the unit of
// the aircraft's gauge (the Cessna 172 has Fahrenheit, the Baron Celsius),
// whichever of the value and the unit comes first.
func TestAllEngines(t *testing.T) {
	h := newTestHandler()
	vals := map[dataRef]float32{varNumEngines: 2}
	for i := range 2 {
		r, e := varEngine[i], float32(i)
		vals[r[efRPM]], vals[r[efOilPress]], vals[r[efOilTemp]] = 2400+100*e, 0.5+e/10, 0.4+e/10
		vals[r[efMAP]], vals[r[efOilPSI]], vals[r[efOilDeg]] = 23+e, 60+e, 80+e
		vals[r[efEGTC]], vals[r[efCHTC]], vals[r[efFuelPSI]] = 700+e, 180+e, 20+e
		vals[r[efEGT]], vals[r[efFuelFlow]] = 0.6+e/10, avgasKgPerGal*(10+e)/3600
	}
	h.processRREF(rrefPacket(vals))
	es := h.GetEngines()
	if len(es) != 2 {
		t.Fatalf("%d engines", len(es))
	}
	for i, e := range es {
		n := float64(i)
		if e.RPM != uint32(2400+100*i) || !e.Units || !near(e.OilPressure, 0.5+n/10) || !near(e.OilTemperature, 0.4+n/10) || !near(e.EGT, 0.6+n/10) ||
			!near(e.ManifoldInHg, 23+n) || !near(e.OilPSI, 60+n) || !near(e.FuelPSI, 20+n) || !near(e.FuelFlowGPH, 10+n) || !near(e.FuelFlow, (10+n)/20) ||
			!near(e.EGTF, (700+n)*1.8+32) || !near(e.CHTF, (180+n)*1.8+32) || !near(e.OilF, (80+n)*1.8+32) {
			t.Errorf("engine %d: %+v", i+1, e)
		}
	}
	h.processRREF(rrefPacket(map[dataRef]float32{varOilInC: 0})) // a Fahrenheit gauge
	if f := h.GetEngines()[1].OilF; !near(f, 81) {
		t.Errorf("oil %.1f F, want the 81 X-Plane sent", f)
	}
}

func TestLandingGear(t *testing.T) {
	type leg struct{ typ, x, deploy float32 }
	nose := func(d float32) leg { return leg{2, 0, d} }
	left := func(d float32) leg { return leg{2, -1.3, d} }
	right := func(d float32) leg { return leg{2, 1.3, d} }
	const up, down, moving = gearUp, gearDown, gearMoving
	tests := []struct {
		name     string
		retracts float32
		legs     []leg
		want     fs.LandingGear
	}{
		{"down", 1, []leg{nose(1), left(1), right(1)}, fs.LandingGear{Left: down, Right: down, Nose: down}},
		{"up", 1, []leg{nose(0), left(0), right(0)}, fs.LandingGear{}},
		{"moving", 1, []leg{nose(0.5), left(0.5), right(0.5)}, fs.LandingGear{Left: moving, Right: moving, Nose: moving}},
		{"left stuck up", 1, []leg{nose(1), left(0), right(1)}, fs.LandingGear{Left: up, Right: down, Nose: down}},
		{"fixed", 0, []leg{nose(0), left(0), right(0)}, fs.LandingGear{Left: down, Right: down, Nose: down}},
		{"tail wheel last, still coming up", 1, []leg{left(0), right(0), nose(0.5)}, fs.LandingGear{Nose: moving}},
		{"body gear late", 1, []leg{nose(1), left(1), right(1), left(0.7), right(1)}, fs.LandingGear{Left: moving, Right: down, Nose: down}},
		{"fixed tail skid", 1, []leg{nose(0), left(0), right(0), {1, 0, 1}}, fs.LandingGear{}},
		{"glider", 1, []leg{nose(1)}, fs.LandingGear{Left: down, Right: down, Nose: down}},
		{"no nose leg", 1, []leg{left(1), right(1), left(1), right(1)}, fs.LandingGear{Left: down, Right: down, Nose: down}},
	}
	for _, tt := range tests {
		h := newTestHandler()
		if got := h.GetLandingGear().ToMsg()[0]; got != "unknown" {
			t.Errorf("before any data the gear is %q, want unknown", got)
		}
		vals := map[dataRef]float32{varGearRetract: tt.retracts}
		for i, l := range tt.legs {
			vals[varGearType[i]], vals[varGearX[i]], vals[varGearDeploy[i]] = l.typ, l.x, l.deploy
		}
		h.processRREF(rrefPacket(vals))
		if got := h.GetLandingGear(); got != tt.want {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
}
