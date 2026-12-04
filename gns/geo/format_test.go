package geo

import "testing"

func TestFormatLatLon(t *testing.T) {
	tests := []struct {
		lat, lon         float64
		wantLat, wantLon string
	}{
		{-34.04033, 150.68717, "S 34°02.42'", "E150°41.23'"},
		{0, 0, "N 00°00.00'", "E000°00.00'"},
		// Minutes that round to 60 carry into the degrees.
		{33.99999, -117.999999, "N 34°00.00'", "W118°00.00'"},
	}
	for _, tt := range tests {
		if got := FormatLat(tt.lat); got != tt.wantLat {
			t.Errorf("FormatLat(%v) = %q, want %q", tt.lat, got, tt.wantLat)
		}
		if got := FormatLon(tt.lon); got != tt.wantLon {
			t.Errorf("FormatLon(%v) = %q, want %q", tt.lon, got, tt.wantLon)
		}
	}
}
