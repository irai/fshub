package labels

// Deadbands: how far a label's value may move before it counts as a
// change. Inside the deadband a producer sends only at the label's minimum
// rate, so simulator noise (a few hundredths of a degree of pitch on a
// parked aircraft) does not keep fast labels at their maximum rate
// (docs/network-architecture.md, "Traffic budget", measure 2).
//
// Like the rest of this package it is TinyGo-safe: no maps, no reflection.

// Deadband limits, in the units of each record.
const (
	DeadbandAngleDeg = 0.05     // attitude, heading, track
	DeadbandLatLon   = 0.000009 // about 1 m of latitude
	DeadbandAltFt    = 1
	DeadbandSpeedKt  = 0.2
	DeadbandVSFPM    = 10
	DeadbandRate     = 0.05 // turn rate and turn coordinator
)

// WithinDeadband reports whether the records a and b of label l are the
// same value as far as the bus is concerned: every field within its
// deadband. Labels without a deadband compare byte for byte. Fields a
// newer record adds after the known ones (a sample time, say) are ignored,
// so they never make a value look changed on their own.
func WithinDeadband(l Label, a, b []byte) bool {
	switch l {
	case Attitude:
		x, y := DecodeAttitude(a), DecodeAttitude(b)
		return near(x.Pitch, y.Pitch, DeadbandAngleDeg) && near(x.Roll, y.Roll, DeadbandAngleDeg) &&
			nearAngle(x.HeadingMag, y.HeadingMag, DeadbandAngleDeg) && nearAngle(x.HeadingTrue, y.HeadingTrue, DeadbandAngleDeg) &&
			near(x.TurnRate, y.TurnRate, DeadbandRate) && near(x.TurnCoordinator, y.TurnCoordinator, DeadbandRate)
	case AirData:
		x, y := DecodeAirData(a), DecodeAirData(b)
		return near(x.IAS, y.IAS, DeadbandSpeedKt) && near(x.TAS, y.TAS, DeadbandSpeedKt) &&
			near(x.AltIndFt, y.AltIndFt, DeadbandAltFt) && near(x.VSFPM, y.VSFPM, DeadbandVSFPM) &&
			x.BaroMB == y.BaroMB && near(x.OATC, y.OATC, 0.5)
	case GPSPosition:
		x, y := DecodeGPSPosition(a), DecodeGPSPosition(b)
		return near64(x.Lat, y.Lat, DeadbandLatLon) && near64(x.Lon, y.Lon, DeadbandLatLon) &&
			near(x.AltFt, y.AltFt, DeadbandAltFt) && near(x.GSKt, y.GSKt, DeadbandSpeedKt) &&
			nearAngle(x.TrackTrue, y.TrackTrue, DeadbandAngleDeg*10) && x.Fix == y.Fix
	}
	return equalBytes(a, b)
}

func near(a, b, d float32) bool {
	if a > b {
		return a-b <= d
	}
	return b-a <= d
}

func near64(a, b, d float64) bool {
	if a > b {
		return a-b <= d
	}
	return b-a <= d
}

// nearAngle compares two angles in degrees across 360/0.
func nearAngle(a, b, d float32) bool {
	diff := a - b
	for diff > 180 {
		diff -= 360
	}
	for diff < -180 {
		diff += 360
	}
	return diff <= d && diff >= -d
}

func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
