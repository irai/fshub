package navdb

import "testing"

func TestFrequencyKHz(t *testing.T) {
	tests := []struct {
		mhz       float64
		khz, com  int
		formatted string
	}{
		{118.7, 118700, 118700, "118.70"},
		{118.0249999, 118025, 118025, "118.025"},
		{122.75, 122750, 122750, "122.75"},
		{136.99, 136990, 136990, "136.99"},
		{110.3, 110300, 0, "110.30"}, // a VOR, not COM
		{137.0, 137000, 0, "137.00"},
	}
	for _, tt := range tests {
		f := Frequency{MHz: tt.mhz}
		if got := f.KHz(); got != tt.khz {
			t.Errorf("KHz(%v) = %d, want %d", tt.mhz, got, tt.khz)
		}
		if got := f.COMKHz(); got != tt.com {
			t.Errorf("COMKHz(%v) = %d, want %d", tt.mhz, got, tt.com)
		}
		if got := FormatMHz(f.KHz()); got != tt.formatted {
			t.Errorf("FormatMHz(%d) = %q, want %q", f.KHz(), got, tt.formatted)
		}
	}
	if got := FormatMHz(0); got != "___.__" {
		t.Errorf("FormatMHz(0) = %q", got)
	}
}
