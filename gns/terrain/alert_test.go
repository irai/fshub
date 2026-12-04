package terrain

import (
	"math"
	"testing"

	"github.com/irai/fshub/gns/geo"
)

func TestRelativeTo(t *testing.T) {
	tests := []struct {
		elev, alt float64
		want      Relative
	}{
		{5000, 4000, Hazard}, // above the aircraft
		{3950, 4000, Hazard}, // within 100 ft below
		{3500, 4000, Near},
		{3000, 4000, Near},
		{2999, 4000, Clear},
	}
	for _, tt := range tests {
		if got := RelativeTo(tt.elev, tt.alt); got != tt.want {
			t.Errorf("RelativeTo(%v, %v) = %v, want %v", tt.elev, tt.alt, got, tt.want)
		}
	}
}

func TestForwardAlert(t *testing.T) {
	d := synthetic(t)
	ground := 100 / 0.3048 // the synthetic tile is 100 m outside its peak
	at := geo.LatLon{Lat: -33.8, Lon: 151.8}
	air := func(altAGL, gs, clearance, airportNM float64) Aircraft {
		return Aircraft{Pos: at, AltFt: ground + altAGL, TrackTrue: 90, GSKt: gs, ClearanceFt: clearance, AirportNM: airportNM}
	}
	far := math.Inf(1)
	tests := []struct {
		name string
		a    Aircraft
		want Alert
	}{
		{"within 100 ft", air(80, 120, 700, far), Warning},
		{"inside the en route clearance", air(600, 120, 700, far), Caution},
		{"outside the approach clearance", air(600, 120, 150, far), NoAlert},
		{"high", air(1500, 120, 700, far), NoAlert},
		{"on the ground", air(80, 20, 700, far), NoAlert},
		{"low near an airport", air(80, 120, 150, 1), NoAlert},
		{"low, airport 3 NM away", air(80, 120, 150, 3), Warning},
	}
	for _, tt := range tests {
		if got := d.ForwardAlert(tt.a); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
	var none *DB
	if none.ForwardAlert(air(0, 120, 700, far)) != NoAlert {
		t.Error("no terrain data gave an alert")
	}
}
