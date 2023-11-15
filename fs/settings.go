package fs

type settings struct {
	AltitudeUnit      string
	AirspeedUnit      string
	VerticalSpeedUnit string
}

var defaults = settings{
	AltitudeUnit:      "feet",
	AirspeedUnit:      "knot",
	VerticalSpeedUnit: "feet/minute",
}

var Settings = defaults
