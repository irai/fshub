package efis

import (
	"math"

	"github.com/irai/fshub/bus/labels"
)

// TrueAirspeed is TAS from IAS (taken as CAS), indicated altitude, the
// altimeter setting and the outside air temperature: IAS / sqrt(σ), with
// the density ratio σ from the ISA pressure at the pressure altitude.
func TrueAirspeed(ias, altFt, baroMB, oatC float64) float64 {
	if ias <= 0 {
		return 0
	}
	if baroMB <= 0 {
		baroMB = 1013.25
	}
	pa := altFt + (1013.25-baroMB)*27 // about 27 ft per hPa near sea level
	pRatio := math.Pow(1-6.8756e-6*pa, 5.2559)
	sigma := pRatio * 288.15 / (oatC + 273.15)
	if sigma <= 0 {
		return ias
	}
	return ias / math.Sqrt(sigma)
}

// StallSpeed is the speed at which the wing would stall at the present
// load factor, from the angle of attack (TXi PG 3-29: the low-speed
// awareness band "incorporates angle of attack information"). Lift goes
// with the angle above zero lift times the speed squared, so the stall
// comes at ias * sqrt((aoa - zero) / (stall - zero)). It is 0 when the
// sender has no angle of attack, on the ground and at very low angles.
func StallSpeed(ias float64, a labels.AirframeRec) float64 {
	aoa, stall, zero := float64(a.AOADeg), float64(a.StallAOADeg), float64(a.ZeroLiftAOADeg)
	if stall-zero < 2 || aoa-zero < 0.5 || ias < 40 {
		return 0
	}
	return ias * math.Sqrt((aoa-zero)/(stall-zero))
}
