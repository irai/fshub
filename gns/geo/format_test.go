package geo

import (
	"math"
	"testing"
	"time"
)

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

func TestFormatBearingNMDuration(t *testing.T) {
	for _, tt := range []struct {
		in   float64
		want string
	}{{7.4, "007"}, {359.6, "000"}, {-1, "359"}, {232, "232"}} {
		if got := FormatBearing(tt.in); got != tt.want {
			t.Errorf("FormatBearing(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
	for _, tt := range []struct {
		in   float64
		want string
	}{{0, "0.0"}, {16.64, "16.6"}, {99.94, "99.9"}, {99.95, "100"}, {1234.4, "1234"}} {
		if got := FormatNM(tt.in); got != tt.want {
			t.Errorf("FormatNM(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
	for _, tt := range []struct {
		in   time.Duration
		want string
	}{{0, "__:__"}, {-time.Second, "__:__"}, {83 * time.Second, "01:23"}, {(2*60 + 5) * time.Minute, "02:05"}} {
		if got := FormatDuration(tt.in); got != tt.want {
			t.Errorf("FormatDuration(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestRadDeg(t *testing.T) {
	if math.Abs(Rad(180)-math.Pi) > 1e-12 || math.Abs(Deg(math.Pi/2)-90) > 1e-12 {
		t.Fatal("Rad/Deg")
	}
}

func TestLonPerNM(t *testing.T) {
	if got := LonPerNM(0); math.Abs(got-1.0/60) > 1e-12 {
		t.Errorf("LonPerNM(0) = %v", got)
	}
	if got := LonPerNM(60); math.Abs(got-1.0/30) > 1e-9 {
		t.Errorf("LonPerNM(60) = %v", got)
	}
	if got := LonPerNM(90); math.IsInf(got, 0) || got > 1.0/0.6+1e-9 {
		t.Errorf("LonPerNM(90) = %v, want finite", got)
	}
}