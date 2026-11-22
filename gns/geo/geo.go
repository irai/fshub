// Package geo provides great-circle navigation maths on a spherical earth.
//
// Distances are in nautical miles and angles in degrees unless stated.
package geo

import "math"

// EarthRadiusNM is the mean earth radius in nautical miles.
const EarthRadiusNM = 3440.065

// LatLon is a position in decimal degrees (north and east positive).
type LatLon struct {
	Lat float64
	Lon float64
}

func rad(d float64) float64 { return d * math.Pi / 180 }
func deg(r float64) float64 { return r * 180 / math.Pi }

// Norm360 normalises an angle to [0,360).
func Norm360(d float64) float64 {
	d = math.Mod(d, 360)
	if d < 0 {
		d += 360
	}
	return d
}

// Norm180 normalises an angle to (-180,180].
func Norm180(d float64) float64 {
	d = Norm360(d)
	if d > 180 {
		d -= 360
	}
	return d
}

// Distance returns the great-circle distance between a and b in NM (haversine).
func Distance(a, b LatLon) float64 {
	return angularDistance(a, b) * EarthRadiusNM
}

func angularDistance(a, b LatLon) float64 {
	φ1, φ2 := rad(a.Lat), rad(b.Lat)
	dφ := φ2 - φ1
	dλ := rad(b.Lon - a.Lon)
	h := math.Sin(dφ/2)*math.Sin(dφ/2) + math.Cos(φ1)*math.Cos(φ2)*math.Sin(dλ/2)*math.Sin(dλ/2)
	return 2 * math.Atan2(math.Sqrt(h), math.Sqrt(1-h))
}

// Bearing returns the initial true bearing from a to b in degrees [0,360).
func Bearing(a, b LatLon) float64 {
	φ1, φ2 := rad(a.Lat), rad(b.Lat)
	dλ := rad(b.Lon - a.Lon)
	y := math.Sin(dλ) * math.Cos(φ2)
	x := math.Cos(φ1)*math.Sin(φ2) - math.Sin(φ1)*math.Cos(φ2)*math.Cos(dλ)
	return Norm360(deg(math.Atan2(y, x)))
}

// Destination returns the point reached from p travelling distNM on the initial true bearing brg.
func Destination(p LatLon, brg, distNM float64) LatLon {
	δ := distNM / EarthRadiusNM
	θ := rad(brg)
	φ1, λ1 := rad(p.Lat), rad(p.Lon)
	φ2 := math.Asin(math.Sin(φ1)*math.Cos(δ) + math.Cos(φ1)*math.Sin(δ)*math.Cos(θ))
	λ2 := λ1 + math.Atan2(math.Sin(θ)*math.Sin(δ)*math.Cos(φ1), math.Cos(δ)-math.Sin(φ1)*math.Sin(φ2))
	return LatLon{Lat: deg(φ2), Lon: Norm180(deg(λ2))}
}

// CrossTrack returns the signed cross-track distance in NM of p from the
// great circle from a to b. Positive means p is right of course.
func CrossTrack(a, b, p LatLon) float64 {
	δ13 := angularDistance(a, p)
	θ13 := rad(Bearing(a, p))
	θ12 := rad(Bearing(a, b))
	return math.Asin(math.Sin(δ13)*math.Sin(θ13-θ12)) * EarthRadiusNM
}

// AlongTrack returns the distance in NM from a, along the great circle a→b,
// to the point abeam p. Negative when p is behind a.
func AlongTrack(a, b, p LatLon) float64 {
	δ13 := angularDistance(a, p)
	δxt := CrossTrack(a, b, p) / EarthRadiusNM
	c := math.Cos(δ13) / math.Cos(δxt)
	if c > 1 {
		c = 1
	} else if c < -1 {
		c = -1
	}
	d := math.Acos(c) * EarthRadiusNM
	θ13 := rad(Bearing(a, p))
	θ12 := rad(Bearing(a, b))
	if math.Cos(θ13-θ12) < 0 {
		d = -d
	}
	return d
}
