package geo

import "math"

// Local places many points near one origin quickly, for drawing: terrain
// shading and synthetic vision look up thousands of points a frame, and
// Destination costs about half a microsecond each.
//
// Near the origin it is a flat chart, scaled as Destination scales its
// sphere: by the ellipsoid's radius of curvature at the origin in the
// direction of the point (localRadius). A great circle leaving the
// origin bends away from the parallel, so the chart's error grows as
// d²·tan(lat)/2R (about 0.1 NM at 25 NM and 45° of latitude). Points
// further out than the error allows go through Destination, so every point
// is within tolNM of where Destination puts it.
type Local struct {
	O          LatLon
	invM, invN float64 // 1/radius of curvature: meridian, prime vertical (1/NM)
	invCos     float64 // 1/cos(lat), floored as LonPerNM
	flatNM     float64 // the flat chart is used out to here
}

// NewLocal returns a chart around o whose points are within tolNM of
// Destination's.
func NewLocal(o LatLon, tolNM float64) Local {
	e2 := wgs84F * (2 - wgs84F)
	s, c := math.Sincos(Rad(o.Lat))
	w := 1 - e2*s*s
	m := wgs84A * (1 - e2) / (w * math.Sqrt(w)) // meridian radius, NM
	n := wgs84A / math.Sqrt(w)                  // prime vertical radius, NM
	if c = math.Abs(c); c < 0.02 {
		// within a degree of a pole the meridians converge too fast for a
		// flat chart
		return Local{O: o, invM: 1 / m, invN: 1 / n, invCos: 1 / 0.02}
	}
	l := Local{O: o, invM: 1 / m, invN: 1 / n, invCos: 1 / c}
	// error ≈ d²·|tan lat|/2R, the bend, plus smaller terms: allow for
	// them with 1.5 in place of 2 (TestLocal checks it)
	tan := math.Max(math.Abs(s)/c, 0.05)
	l.flatNM = math.Sqrt(1.5 * tolNM * m / tan)
	return l
}

// FlatNM is how far from the origin the flat chart is used.
func (l Local) FlatNM() float64 { return l.flatNM }

// Destination is Destination(l.O, brg, distNM).
func (l Local) Destination(brg, distNM float64) LatLon {
	if distNM > l.flatNM {
		return Destination(l.O, brg, distNM)
	}
	s, c := math.Sincos(Rad(brg))
	return l.at(distNM*s, distNM*c)
}

// Offset is the point east NM east and north NM north of the origin along
// the great circle through it: Destination on the bearing and distance of
// (east, north). With the sine and cosine of a bearing worked out once, a
// caller places points on many bearings without trigonometry.
func (l Local) Offset(east, north float64) LatLon {
	d := math.Hypot(east, north)
	if d > l.flatNM {
		return Destination(l.O, Deg(math.Atan2(east, north)), d)
	}
	return l.at(east, north)
}

// at places the point on the sphere of the radius in its direction
// (localRadius: 1/R = cos²/M + sin²/N), as Destination does.
func (l Local) at(east, north float64) LatLon {
	d2 := east*east + north*north
	if d2 == 0 {
		return l.O
	}
	k := (north*north*l.invM + east*east*l.invN) / d2 * 180 / math.Pi // degrees per NM
	p := LatLon{Lat: l.O.Lat + north*k, Lon: l.O.Lon + east*k*l.invCos}
	if p.Lon > 180 || p.Lon <= -180 {
		p.Lon = Norm180(p.Lon)
	}
	return p
}
