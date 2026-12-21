package msfs

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/simconnect"
)

// A control MSFS has no event for says so; it used to answer that all was
// well.
func TestUnsupportedControls(t *testing.T) {
	h := &FS2020{}
	for name, err := range map[string]error{
		"set an armed mode":    h.FSSet(fs.AutopilotNavArm, 0, 1),
		"set the trim":         h.FSSet(fs.ControlElevatorTrim, 0, 1),
		"step the lights":      h.FSInc(fs.LightsNavLights, 0, 1),
		"set text on a number": h.FSSetString(fs.EngineThrottle, 1, "full"),
		"magneto of engine 5":  h.FSSet(fs.EngineMagnetoBoth, 5, 1),
	} {
		if !errors.Is(err, fs.ErrUnsupported) {
			t.Errorf("%s: %v, want ErrUnsupported", name, err)
		}
	}
}

func TestMagnetoEvent(t *testing.T) {
	for _, tt := range []struct {
		n, position uint32
		on          bool
		event       string
		param       uint32
	}{
		{1, magnetoBoth, true, "MAGNETO1_BOTH", 0},
		{2, magnetoBoth, false, "MAGNETO2_OFF", 0},
		{1, magnetoLeft, true, "MAGNETO1_SET", 2},
		{4, magnetoRight, true, "MAGNETO4_SET", 1},
		{1, magnetoLeft, false, "MAGNETO1_OFF", 0},
	} {
		if ev, p := magnetoEvent(tt.n, tt.position, tt.on); ev != tt.event || p != tt.param {
			t.Errorf("engine %d position %d on %v: %s %d, want %s %d", tt.n, tt.position, tt.on, ev, p, tt.event, tt.param)
		}
	}
}

// Every event actions.go sends by name must be registered in setupEvents.
// XPNDR_IDENT_OFF was not, and sending it was a nil pointer.
func TestEventsRegistered(t *testing.T) {
	read := func(file string) string {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	registered := map[string]bool{}
	for _, m := range regexp.MustCompile(`Name: "(\w+)"`).FindAllStringSubmatch(read("events.go"), -1) {
		registered[m[1]] = true
	}
	n := 0
	for _, m := range regexp.MustCompile(`"([A-Z][A-Z0-9]*_[A-Z0-9_]+)"`).FindAllStringSubmatch(read("actions.go"), -1) {
		n++
		if !registered[m[1]] {
			t.Errorf("%s is sent but not registered in events.go", m[1])
		}
	}
	if n < 50 {
		t.Fatalf("only %d event names found in actions.go", n)
	}
	if err := (&FS2020{}).transmitClientEvent(nil, 0); err == nil {
		t.Error("an event that is not registered was sent")
	}
}

func block(size int, vals map[int]float64) []byte {
	b := make([]byte, size)
	for at, v := range vals {
		if at+8 <= size {
			binary.LittleEndian.PutUint64(b[at:], math.Float64bits(v))
		}
	}
	return b
}

// The legs come centre, left, right (SDK, Landing Gear Index), each as how
// far it is extended.
func TestLandingGearLegs(t *testing.T) {
	for i, leg := range []string{"0", "1", "2"} {
		if v := landingGearVars[i]; v.Name != "GEAR POSITION:"+leg || v.DataType != simconnect.FLOAT64 {
			t.Fatalf("gear variable %d is %s", i, v.Name)
		}
	}
	s := &FS2020{}
	got := s.varsToLandingGear(block(24, map[int]float64{0: 1, 8: 0.4, 16: 0}))
	if want := (fs.LandingGear{Nose: 1, Left: 2, Right: 0}); got != want {
		t.Errorf("%+v, want %+v", got, want)
	}
}

// Engines 2 to 4 have the same gauges as engine 1, read from the end of
// the block.
func TestEngineGauges(t *testing.T) {
	base := map[string]float64{"GENERAL ENG OIL PRESSURE": 60, "GENERAL ENG OIL TEMPERATURE": 80, "ENG FUEL FLOW GPH": 10,
		"ENG EXHAUST GAS TEMPERATURE": 1800, "ENG MANIFOLD PRESSURE": 20, "RECIP ENG CYLINDER HEAD TEMPERATURE": 150, "GENERAL ENG FUEL PRESSURE": 5}
	size, vals := 0, map[int]float64{}
	for _, v := range engineVars {
		if i := strings.LastIndexByte(v.Name, ':'); i > 0 {
			if x, ok := base[v.Name[:i]]; ok {
				vals[size] = x + float64(v.Name[i+1]-'1') // each engine one more than the last
			}
		}
		if v.DataType == simconnect.INT32 {
			size += 4
		} else {
			size += 8
		}
	}
	if len(vals) != maxEngines*len(base) {
		t.Fatalf("%d engine gauges asked for, want %d", len(vals), maxEngines*len(base))
	}
	s := &FS2020{}
	for i, e := range s.varsToEngines(block(size, vals)) {
		d := float64(i)
		if !e.Units || e.OilPSI != 60+d || e.FuelFlowGPH != 10+d || e.ManifoldInHg != 20+d || e.FuelPSI != 5+d ||
			math.Abs(e.OilF-celsiusToF(80+d)) > 1e-9 || math.Abs(e.EGTF-rankineToF(1800+d)) > 1e-9 || math.Abs(e.CHTF-celsiusToF(150+d)) > 1e-9 ||
			e.OilPressure != msfsOilPressureGauge(60+d) || e.EGT != msfsEGTGauge(1800+d) {
			t.Errorf("engine %d: %+v", i+1, e)
		}
	}
	// a shorter block still gives engine 1
	if e := s.varsToEngines(block(engineGaugesAt, vals)); !e[0].Units || e[1].Units {
		t.Errorf("short block: engine 1 %v, engine 2 %v", e[0].Units, e[1].Units)
	}
}

// An aircraft with more engines than fshub reads shows the first four.
func TestGetEnginesMany(t *testing.T) {
	h := &FS2020{}
	for n, want := range map[int]int{0: 0, 1: 1, 4: 4, 8: 4} {
		h.aircraft.NumberofEngines = n
		if got := len(h.GetEngines()); got != want {
			t.Errorf("%d engines: %d shown, want %d", n, got, want)
		}
	}
}
