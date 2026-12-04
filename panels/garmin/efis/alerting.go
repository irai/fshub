package efis

import (
	"github.com/irai/fshub/gns/geo"
	"math"
	"time"
)

// Selected altitude alerting, trend vectors and the standard rate turn
// bank, as the Garmin flight displays share them (GDU 1210 PG 3-40, GI
// 275 PG p. 60).

// AltAlert follows the selected altitude alerting sequence: approaching
// (within 1000 ft), close (within 200 ft), and deviating more than 200 ft
// after reaching it. Each alert lasts five seconds.
type AltAlert struct {
	Sel     float64
	Reached bool
	State   int // AlertNone...
	Since   time.Time
}

// Selected altitude alert states.
const (
	AlertNone = iota
	Alert1000
	Alert200
	AlertDeviate
)

// AlertSeconds is how long each alert shows.
const AlertSeconds = 5

// Update moves the alerting on for altitude alt and selection sel.
func (a *AltAlert) Update(now time.Time, alt, sel float64) {
	if sel != a.Sel { // a new selection resets the alerting
		*a = AltAlert{Sel: sel}
	}
	d := math.Abs(alt - sel)
	next := a.State
	switch {
	case a.Reached && d > 200:
		next = AlertDeviate
	case d <= 200:
		if !a.Reached && a.State != Alert200 {
			next = Alert200
		}
		if d <= 20 {
			a.Reached = true
		}
	case d <= 1000 && !a.Reached && a.State == AlertNone:
		next = Alert1000
	}
	if next != a.State {
		a.State, a.Since = next, now
	}
}

// Active is the alert showing now, or AlertNone once its five seconds are
// over.
func (a AltAlert) Active(now time.Time) int {
	if a.State == AlertNone || now.Sub(a.Since) > AlertSeconds*time.Second {
		return AlertNone
	}
	return a.State
}

// Trends keeps the previous sample of the values the trend vectors are
// computed from, and their smoothed rates.
type Trends struct {
	At               time.Time
	IAS, Hdg         float64
	IASRate, HdgRate float64 // kt/s, °/s
}

// TrendSeconds is the usual look-ahead of the trend vectors.
const TrendSeconds = 6

// Update folds a new sample into the smoothed rates. Samples closer than
// 100 ms are skipped so two pages drawing at once don't produce spikes.
func (t *Trends) Update(now time.Time, ias, hdg float64) {
	if t.At.IsZero() {
		t.At, t.IAS, t.Hdg = now, ias, hdg
		return
	}
	dt := now.Sub(t.At).Seconds()
	if dt < 0.1 {
		return
	}
	if dt > 3 { // a gap: start again
		t.At, t.IAS, t.Hdg, t.IASRate, t.HdgRate = now, ias, hdg, 0, 0
		return
	}
	const k = 0.3 // low-pass weight of the new sample
	t.IASRate += k * ((ias-t.IAS)/dt - t.IASRate)
	t.HdgRate += k * (geo.Norm180(hdg-t.Hdg)/dt - t.HdgRate)
	t.At, t.IAS, t.Hdg = now, ias, hdg
}

// StandardRateBank is the bank angle of a standard rate (3°/s) turn at
// true airspeed tasKt, at most 30°, and whether the indicators show: a
// valid TAS of 60 kt or more and the aircraft flying (40 kt indicated).
func StandardRateBank(airOK bool, tasKt, ias float64) (float64, bool) {
	if !airOK || tasKt < 60 || ias < 40 {
		return 0, false
	}
	b := math.Atan(tasKt*0.514444*(3*math.Pi/180)/9.80665) * 180 / math.Pi
	return math.Min(30, b), true
}
