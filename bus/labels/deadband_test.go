package labels

import "testing"

func TestWithinDeadband(t *testing.T) {
	att := func(pitch, hdg float32) []byte { return AttitudeRec{Pitch: pitch, HeadingMag: hdg}.Append(nil) }
	pos := func(lat float64, fix bool) []byte { return GPSPositionRec{Lat: lat, Lon: 151, Fix: fix}.Append(nil) }
	tests := []struct {
		name string
		l    Label
		a, b []byte
		want bool
	}{
		{"pitch noise", Attitude, att(2.00, 90), att(2.03, 90), true},
		{"pitch step", Attitude, att(2.00, 90), att(2.2, 90), false},
		{"heading across north", Attitude, att(0, 359.98), att(0, 0.01), true},
		{"heading turn", Attitude, att(0, 359.9), att(0, 0.5), false},
		{"position 0.5 m", GPSPosition, pos(-33.9, true), pos(-33.9000045, true), true},
		{"position 5 m", GPSPosition, pos(-33.9, true), pos(-33.900045, true), false},
		{"fix lost", GPSPosition, pos(-33.9, true), pos(-33.9, false), false},
		{"altitude 0.5 ft", AirData, AirDataRec{AltIndFt: 3500}.Append(nil), AirDataRec{AltIndFt: 3500.5}.Append(nil), true},
		{"baro change", AirData, AirDataRec{BaroMB: 1013}.Append(nil), AirDataRec{BaroMB: 1012}.Append(nil), false},
		{"no deadband: bytes", ComNav, ComNavRec{Com1A: "118.100"}.Append(nil), ComNavRec{Com1A: "118.100"}.Append(nil), true},
		{"no deadband: change", ComNav, ComNavRec{Com1A: "118.100"}.Append(nil), ComNavRec{Com1A: "118.105"}.Append(nil), false},
		// a field a newer host appends does not count as a change
		{"appended field ignored", Attitude, att(1, 90), append(att(1, 90), 1, 2, 3, 4), true},
	}
	for _, tt := range tests {
		if got := WithinDeadband(tt.l, tt.a, tt.b); got != tt.want {
			t.Errorf("%s: WithinDeadband = %v, want %v", tt.name, got, tt.want)
		}
	}
}
