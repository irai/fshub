package fsconv

import (
	"testing"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
)

// GPS_POSITION carries the true altitude and AIR_DATA the altimeter's.
func TestTwoAltitudes(t *testing.T) {
	ci := fs.CoreInstruments{IndicatedAltitute: 2950, GPSAltitude: 3280}
	pos, air := ToGPSPosition(ci, 0, 0, true), ToAirData(ci, fs.Weather{})
	if pos.AltFt != 3280 || air.AltIndFt != 2950 {
		t.Errorf("GPS %v ft, air data %v ft", pos.AltFt, air.AltIndFt)
	}
	back := CoreInstruments(pos, labels.AttitudeRec{}, air, labels.SimInfoRec{})
	if back.GPSAltitude != 3280 || back.IndicatedAltitute != 2950 {
		t.Errorf("rebuilt %+v", back)
	}
}
