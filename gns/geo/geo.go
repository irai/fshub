// Package geo provides navigation maths. Distances are geodesic distances on
// the WGS-84 ellipsoid, as the 530W trainer shows them; courses, cross-track
// and along-track use great circles on a sphere scaled to agree with those
// distances.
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

// Rad converts degrees to radians.
func Rad(d float64) float64 { return d * math.Pi / 180 }

// Deg converts radians to degrees.
func Deg(r float64) float64 { return r * 180 / math.Pi }

// LonPerNM returns the degrees of longitude in one nautical mile east or
// west at latitude lat. The cosine is floored at 0.01 (about 89.4 degrees),
// so boxes drawn around a point near a pole stay finite.
func LonPerNM(lat float64) float64 { return 1 / (60 * math.Max(math.Cos(Rad(lat)), 0.01)) }

// Polar returns the components of a distance dist on bearing brg: x to the
// east and y to the north, or right and up on a chart whose top is brg 0.
func Polar(brg, dist float64) (x, y float64) {
	s, c := math.Sincos(Rad(brg))
	return dist * s, dist * c
}

// Offset returns where p lies from o on a flat chart centred on o with
// bearing up (degrees true) at the top: x NM to the right and y NM up.
// Distances and bearings from o are exact (an azimuthal equidistant
// projection), which is how the navigators' maps and the nav engine's
// local frames place points.
func Offset(o, p LatLon, up float64) (x, y float64) {
	return Polar(Bearing(o, p)-up, Distance(o, p))
}

// FromOffset is the inverse of Offset: the position x NM right and y NM up
// from o on a chart with bearing up at the top.
func FromOffset(o LatLon, x, y, up float64) LatLon {
	d := math.Hypot(x, y)
	if d == 0 {
		return o
	}
	return Destination(o, Norm360(Deg(math.Atan2(x, y))+up), d)
}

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

// WGS-84 ellipsoid.
const (
	wgs84A = 6378137.0 / 1852 // semi-major axis, NM
	wgs84F = 1 / 298.257223563
)

// Distance returns the geodesic distance between a and b in NM on the WGS-84
// ellipsoid (Lambert's formula, within ~0.02 NM of Vincenty at 9000 NM).
//
// The trainer measures on the ellipsoid: Sydney to Perth shows 1773 NM, the
// ellipsoid gives 1773.2 and a sphere 1769.5; YWOL to YGLB shows 54.6 NM
// (ellipsoid 54.62, sphere 54.52). See gns/checks/2026-11-24-turns-and-distances.md.
func Distance(a, b LatLon) float64 {
	β1 := math.Atan((1 - wgs84F) * math.Tan(Rad(a.Lat)))
	β2 := math.Atan((1 - wgs84F) * math.Tan(Rad(b.Lat)))
	dλ := Rad(b.Lon - a.Lon)
	h := math.Sin((β2-β1)/2)*math.Sin((β2-β1)/2) + math.Cos(β1)*math.Cos(β2)*math.Sin(dλ/2)*math.Sin(dλ/2)
	σ := 2 * math.Asin(math.Sqrt(math.Min(1, h)))
	if σ < 1e-12 {
		return 0
	}
	p, q := (β1+β2)/2, (β2-β1)/2
	sp, cp, sq, cq := math.Sin(p), math.Cos(p), math.Sin(q), math.Cos(q)
	c2, s2 := math.Cos(σ/2), math.Sin(σ/2)
	x := (σ - math.Sin(σ)) * sp * sp * cq * cq / (c2 * c2)
	y := (σ + math.Sin(σ)) * cp * cp * sq * sq / (s2 * s2)
	if c2 < 1e-9 { // antipodal
		return σ * wgs84A
	}
	return wgs84A * (σ - wgs84F/2*(x+y))
}

// legRadius is the earth radius that makes the spherical geometry of the
// a→b great circle agree with the ellipsoidal Distance(a, b), so that the
// along-track distance at b equals the leg length.
func legRadius(a, b LatLon) float64 {
	if δ := angularDistance(a, b); δ > 1e-9 {
		return Distance(a, b) / δ
	}
	return localRadius(a.Lat, 0)
}

// localRadius is the ellipsoid's radius of curvature at latitude lat in the
// direction brg (Euler's formula), in NM.
func localRadius(lat, brg float64) float64 {
	e2 := wgs84F * (2 - wgs84F)
	s := math.Sin(Rad(lat))
	w := 1 - e2*s*s
	m := wgs84A * (1 - e2) / (w * math.Sqrt(w)) // meridian
	n := wgs84A / math.Sqrt(w)                  // prime vertical
	c, sn := math.Cos(Rad(brg)), math.Sin(Rad(brg))
	return 1 / (c*c/m + sn*sn/n)
}

func angularDistance(a, b LatLon) float64 {
	φ1, φ2 := Rad(a.Lat), Rad(b.Lat)
	dφ := φ2 - φ1
	dλ := Rad(b.Lon - a.Lon)
	h := math.Sin(dφ/2)*math.Sin(dφ/2) + math.Cos(φ1)*math.Cos(φ2)*math.Sin(dλ/2)*math.Sin(dλ/2)
	return 2 * math.Atan2(math.Sqrt(h), math.Sqrt(1-h))
}

// Bearing returns the initial true bearing from a to b in degrees [0,360).
func Bearing(a, b LatLon) float64 {
	φ1, φ2 := Rad(a.Lat), Rad(b.Lat)
	dλ := Rad(b.Lon - a.Lon)
	y := math.Sin(dλ) * math.Cos(φ2)
	x := math.Cos(φ1)*math.Sin(φ2) - math.Sin(φ1)*math.Cos(φ2)*math.Cos(dλ)
	return Norm360(Deg(math.Atan2(y, x)))
}

// Destination returns the point reached from p travelling distNM on the initial true bearing brg.
func Destination(p LatLon, brg, distNM float64) LatLon {
	δ := distNM / localRadius(p.Lat, brg)
	q := sphereDest(p, brg, δ)
	// refine so that Distance(p, q) is distNM on the ellipsoid
	for i := 0; i < 2 && distNM > 0; i++ {
		if d := Distance(p, q); d > 0 {
			δ *= distNM / d
			q = sphereDest(p, brg, δ)
		}
	}
	return q
}

// sphereDest moves angular distance δ (radians) from p on initial bearing brg.
func sphereDest(p LatLon, brg, δ float64) LatLon {
	θ := Rad(brg)
	φ1, λ1 := Rad(p.Lat), Rad(p.Lon)
	φ2 := math.Asin(math.Sin(φ1)*math.Cos(δ) + math.Cos(φ1)*math.Sin(δ)*math.Cos(θ))
	λ2 := λ1 + math.Atan2(math.Sin(θ)*math.Sin(δ)*math.Cos(φ1), math.Cos(δ)-math.Sin(φ1)*math.Sin(φ2))
	return LatLon{Lat: Deg(φ2), Lon: Norm180(Deg(λ2))}
}

// CrossTrack returns the signed cross-track distance in NM of p from the
// great circle from a to b. Positive means p is right of course.
func CrossTrack(a, b, p LatLon) float64 {
	δ13 := angularDistance(a, p)
	θ13 := Rad(Bearing(a, p))
	θ12 := Rad(Bearing(a, b))
	return math.Asin(math.Sin(δ13)*math.Sin(θ13-θ12)) * legRadius(a, b)
}

// AlongTrack returns the distance in NM from a, along the great circle a→b,
// to the point abeam p. Negative when p is behind a.
func AlongTrack(a, b, p LatLon) float64 {
	δ13 := angularDistance(a, p)
	θ13x, θ12x := Rad(Bearing(a, p)), Rad(Bearing(a, b))
	δxt := math.Asin(math.Sin(δ13) * math.Sin(θ13x-θ12x))
	c := math.Cos(δ13) / math.Cos(δxt)
	if c > 1 {
		c = 1
	} else if c < -1 {
		c = -1
	}
	d := math.Acos(c) * legRadius(a, b)
	θ13 := Rad(Bearing(a, p))
	θ12 := Rad(Bearing(a, b))
	if math.Cos(θ13-θ12) < 0 {
		d = -d
	}
	return d
}
