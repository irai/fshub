package geo

import (
	"fmt"
	"math"
	"time"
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

// FormatBearing formats a bearing or course as three whole degrees, 0 to
// 359, for example "007". Callers add the degree sign where they show it.
func FormatBearing(d float64) string { return fmt.Sprintf("%03.0f", Norm360(math.Round(d))) }

// FormatNM formats a distance as both navigators show it: one decimal below
// 100 NM ("16.6", "0.0"), whole miles above ("123"). Callers add the unit.
func FormatNM(d float64) string {
	if d < 99.95 {
		return fmt.Sprintf("%.1f", d)
	}
	return fmt.Sprintf("%.0f", d)
}

// FormatDuration formats a time to go or en route as both navigators show
// it: mm:ss below an hour, hh:mm above, and "__:__" for no time.
func FormatDuration(d time.Duration) string {
	if d <= 0 {
		return "__:__"
	}
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h == 0 {
		return fmt.Sprintf("%02d:%02d", m, int(d.Seconds())%60)
	}
	return fmt.Sprintf("%02d:%02d", h, m)
}
