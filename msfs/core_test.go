package msfs

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/irai/fshub/simconnect"
)

// PLANE ALTITUDE is the last of the core variables, at byte 116; a block
// without it falls back to the indicated altitude.
func TestCoreGPSAltitude(t *testing.T) {
	if n := len(coreInstrumentsVars); coreInstrumentsVars[n-1].Name != "PLANE ALTITUDE" {
		t.Fatalf("the last core variable is %s", coreInstrumentsVars[n-1].Name)
	}
	size := 0
	for _, v := range coreInstrumentsVars {
		if v.DataType == simconnect.INT32 {
			size += 4
		} else {
			size += 8
		}
	}
	if size != 124 {
		t.Fatalf("the core block is %d bytes, want 124", size)
	}
	b := make([]byte, 124)
	binary.LittleEndian.PutUint64(b[8:], math.Float64bits(2950))
	binary.LittleEndian.PutUint64(b[108:], math.Float64bits(270))
	binary.LittleEndian.PutUint64(b[116:], math.Float64bits(3280))
	s := &FS2020{}
	if ci := s.varsToCoreInstruments(b); ci.IndicatedAltitute != 2950 || ci.GPSAltitude != 3280 || ci.HeadingIndicatorTrue != 270 {
		t.Errorf("%+v", ci)
	}
	if ci := s.varsToCoreInstruments(b[:116]); ci.GPSAltitude != 2950 {
		t.Errorf("short block: GPS altitude %.0f, want the indicated 2950", ci.GPSAltitude)
	}
}
