package unit

import (
	"math"
	"time"
)

// sunTimes returns sunrise and sunset (UTC) on the given UTC date at
// lat/lon, with the standard sunrise equation (zenith 90°50'). ok is false
// when the sun does not rise or set that day.
func sunTimes(date time.Time, lat, lon float64) (rise, set time.Time, ok bool) {
	day := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	n := float64(day.YearDay())
	lngHour := lon / 15
	rad := math.Pi / 180
	calc := func(rising bool) (time.Time, bool) {
		t := n + (18-lngHour)/24
		if rising {
			t = n + (6-lngHour)/24
		}
		m := 0.9856*t - 3.289 // mean anomaly
		l := m + 1.916*math.Sin(m*rad) + 0.020*math.Sin(2*m*rad) + 282.634
		l = math.Mod(l+360, 360)
		ra := math.Atan(0.91764*math.Tan(l*rad)) / rad
		ra = math.Mod(ra+360, 360)
		ra += math.Floor(l/90)*90 - math.Floor(ra/90)*90 // same quadrant as l
		ra /= 15
		sinDec := 0.39782 * math.Sin(l*rad)
		cosDec := math.Cos(math.Asin(sinDec))
		cosH := (math.Cos(90.833*rad) - sinDec*math.Sin(lat*rad)) / (cosDec * math.Cos(lat*rad))
		if cosH > 1 || cosH < -1 {
			return time.Time{}, false
		}
		h := math.Acos(cosH) / rad
		if rising {
			h = 360 - h
		}
		h /= 15
		local := h + ra - 0.06571*t - 6.622
		ut := math.Mod(local-lngHour+48, 24)
		return day.Add(time.Duration(ut * float64(time.Hour))), true
	}
	r, ok1 := calc(true)
	s, ok2 := calc(false)
	return r, s, ok1 && ok2
}
