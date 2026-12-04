package unit

import (
	"fmt"
	"math"

	"github.com/irai/fshub/gns/geo"
)

// ---- display units (GNC 355 System > Units, PG 2-58) ----
//
// The zero value is the factory setting: nautical miles and knots, Celsius,
// gallons and magnetic courses, so the GTN, which has no Units page here,
// shows what it always did. The traffic display ignores these (PG 5-27:
// traffic units are always uniform).

type unitSettings struct {
	dist    int     // distDistNM, distSM
	temp    int     // tempC, tempF
	fuel    int     // fuelGal, fuelImpGal, fuelKg, fuelLt, fuelLb
	nav     int     // navMag, navTrue, navUser
	userVar float64 // user magnetic variation, degrees, + east
}

const (
	distNM = iota
	distSM
)

const (
	tempC = iota
	tempF
)

const (
	fuelGal = iota
	fuelImpGal
	fuelKg
	fuelLt
	fuelLb
)

const (
	navMag = iota
	navTrue
	navUser
)

// Choice names on the Units page (PG 2-58).
var (
	distNames = []string{"Nautical Miles (NM/KT)", "Statute Miles (SM/MPH)"}
	tempNames = []string{"Celsius (°C)", "Fahrenheit (°F)"}
	fuelNames = []string{"Gallons (GAL)", "Imperial Gallons (IG)", "Kilograms (KG)", "Liters (LT)", "Pounds (LB)"}
	navNames  = []string{"Magnetic (°)", "True (°T)", "User (°U)"}
)

// nmToSM is statute miles per nautical mile.
const nmToSM = 1.150779

// distK converts NM (or knots) to the distance unit (or its speed).
func (u *Unit) distK() float64 {
	if u.units.dist == distSM {
		return nmToSM
	}
	return 1
}

// distU is the distance unit label.
func (u *Unit) distU() string {
	if u.units.dist == distSM {
		return "SM"
	}
	return "NM"
}

// spdU is the speed unit label.
func (u *Unit) spdU() string {
	if u.units.dist == distSM {
		return "MPH"
	}
	return "KT"
}

// fmtDist formats a distance given in NM.
func (u *Unit) fmtDist(nm float64) string { return geo.FormatNM(nm * u.distK()) }

// fmtSpd formats a speed given in knots.
func (u *Unit) fmtSpd(kt float64) string { return fmt.Sprintf("%.0f", kt*u.distK()) }

// angleU is the course unit: "°" magnetic, "°T" true, "°U" user.
func (u *Unit) angleU() string {
	switch u.units.nav {
	case navTrue:
		return "°T"
	case navUser:
		return "°U"
	}
	return "°"
}

// fmtAngle formats a course given true, with magVar the variation used for
// magnetic courses there.
func (u *Unit) fmtAngle(trueDeg, magVar float64) string {
	switch u.units.nav {
	case navTrue:
		return geo.FormatBearing(trueDeg)
	case navUser:
		return geo.FormatBearing(trueDeg - u.units.userVar)
	}
	return geo.FormatBearing(trueDeg - magVar)
}

// fmtMagAngle formats a course the navigation engine gives as magnetic.
func (u *Unit) fmtMagAngle(mag float64) string {
	return u.fmtAngle(mag+u.state.MagVar, u.state.MagVar)
}

// tempU is the temperature unit label.
func (u *Unit) tempU() string {
	if u.units.temp == tempF {
		return "°F"
	}
	return "°C"
}

// toTemp converts °C to the shown unit; fromTemp back.
func (u *Unit) toTemp(c float64) float64 {
	if u.units.temp == tempF {
		return c*9/5 + 32
	}
	return c
}

func (u *Unit) fromTemp(v float64) float64 {
	if u.units.temp == tempF {
		return (v - 32) * 5 / 9
	}
	return v
}

// fuelU and fuelFlowU are the fuel labels. Fuel is entered in the chosen
// unit, so only the label changes.
func (u *Unit) fuelU() string {
	return [...]string{"GL", "IG", "KG", "LT", "LB"}[u.units.fuel]
}

func (u *Unit) fuelFlowU() string {
	return [...]string{"GPH", "IG/HR", "KG/HR", "LT/HR", "LB/HR"}[u.units.fuel]
}

// mapRangeLabel is a map range ring label in the distance unit: as
// fmtRange for NM, else the range in SM to one decimal ("5.8SM"). Feet
// labels stay feet.
func (u *Unit) mapRangeLabel(nm float64) (string, string) {
	if u.units.dist != distSM || nm < 0.45 {
		return fmtRange(nm)
	}
	sm := nm * nmToSM
	if sm >= 10 {
		return fmt.Sprintf("%.0f", sm), "SM"
	}
	return fmt.Sprintf("%.1f", sm), "SM"
}

// fmtVar formats a magnetic variation: "15°E".
func fmtVar(v float64) string {
	h := "E"
	if v < 0 {
		h, v = "W", -v
	}
	return fmt.Sprintf("%.0f°%s", math.Round(v), h)
}
