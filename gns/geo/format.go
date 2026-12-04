package geo

import (
	"fmt"
	"math"
)

// DegMin splits |v| into whole degrees and minutes rounded to 0.01'. A
// value that rounds to 60' carries into the degrees, so 33.99999 is 34°00.00'
// and never 33°60.00'.
func DegMin(v float64) (int, float64) {
	v = math.Abs(v)
	d := math.Floor(v)
	m := math.Round((v-d)*6000) / 100
	if m >= 60 {
		d, m = d+1, 0
	}
	return int(d), m
}

// FormatLat formats a latitude the way the Garmin navigators show it, for
// example "S 34°02.42'".
func FormatLat(v float64) string {
	h := "N"
	if v < 0 {
		h = "S"
	}
	d, m := DegMin(v)
	return fmt.Sprintf("%s %02d°%05.2f'", h, d, m)
}

// FormatLon formats a longitude the way the Garmin navigators show it, for
// example "E150°41.23'".
func FormatLon(v float64) string {
	h := "E"
	if v < 0 {
		h = "W"
	}
	d, m := DegMin(v)
	return fmt.Sprintf("%s%03d°%05.2f'", h, d, m)
}
