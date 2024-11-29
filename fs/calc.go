package fs

import (
	"math"
)

// CalculateCrosswindComponent calculates the crosswind component given the wind speed, wind direction,
// and heading direction.
// windSpeed is the speed of the wind.
// windDirection is the direction from which the wind is coming, in degrees.
// heading is the heading or runway, in degrees.
func CalculateCrosswindComponent(windSpeed float64, windDegrees float64, headingDegrees float64) (float64, float64) {
	// Convert angles from degrees to radians
	windRad := windDegrees * math.Pi / 180
	hRad := headingDegrees * math.Pi / 180

	// Calculate the crosswind component
	crosswind := windSpeed * math.Sin(windRad-hRad)
	crosswind = math.Round(crosswind*100) / 100

	// Calculate the headwind component
	headwind := windSpeed * math.Cos(windRad-hRad)
	headwind = math.Round(headwind*100) / 100

	return headwind, crosswind
}
