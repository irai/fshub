package efis

import (
	"math"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
)

// TanksGal is the fuel in the profile's tanks, from the airframe's
// gauges.
func TanksGal(a labels.AirframeRec, tanks []Tank) float64 {
	t := 0.0
	for _, tk := range tanks {
		t += TankGal(a, tk.Which)
	}
	return t
}

// FuelCalc is a fuel computer's arithmetic (TXi PG 9-83, GI 275 PG
// section 3, Fuel): how long and how far the fuel on board lasts at the
// present flow and ground speed, and what is left at the destination.
// Unknown values are NaN.
type FuelCalc struct {
	FFGPH      float64 // the fuel flow, NaN below 0.5 gph: the engine stopped
	GSKt       float64 // the ground speed, NaN below 30 kt: on the ground
	EndurH     float64 // endurance, hours
	RangeNM    float64
	NMPerGal   float64 // economy
	AtDestGal  float64 // fuel left at the destination
	EndurDestH float64 // endurance left at the destination, hours
}

// Fuel works out a fuel computer's values from the fuel on board remGal
// (the gauges' total or the pilot's estimate), the fuel flow, the ground
// speed and, when destOK, the distance to the destination. A NaN input is
// unknown.
func Fuel(remGal, ffGPH, gsKt, destNM float64, destOK bool) FuelCalc {
	n := math.NaN()
	f := FuelCalc{FFGPH: n, GSKt: n, EndurH: n, RangeNM: n, NMPerGal: n, AtDestGal: n, EndurDestH: n}
	if ffGPH > 0.5 {
		f.FFGPH = ffGPH
	}
	if gsKt >= 30 {
		f.GSKt = gsKt
	}
	if math.IsNaN(f.FFGPH) || math.IsNaN(remGal) {
		return f
	}
	f.EndurH = remGal / f.FFGPH
	if math.IsNaN(f.GSKt) {
		return f
	}
	f.RangeNM, f.NMPerGal = f.EndurH*f.GSKt, f.GSKt/f.FFGPH
	if destOK {
		f.AtDestGal = remGal - f.FFGPH*destNM/f.GSKt
		f.EndurDestH = f.AtDestGal / f.FFGPH
	}
	return f
}

// DestDistance is the distance from here to the plan's destination along
// the plan: to the active TO waypoint, then the legs after it. With no
// active waypoint yet it runs along the whole plan. On a Direct-To it is
// the distance to the Direct-To waypoint and, when that waypoint is on the
// plan, the legs after it: an off-route Direct-To ends the flight there,
// and flying the plan's last waypoint direct would not be the route flown.
func DestDistance(sp nav.SharedPlan, here geo.LatLon) (float64, bool) {
	legs := PlanLegs(sp)
	pos := func(w nav.SharedWaypoint) geo.LatLon { return geo.LatLon{Lat: w.Lat, Lon: w.Lon} }
	if d := sp.Direct; d != nil {
		dist := geo.Distance(here, pos(*d))
		for j := len(legs) - 1; j >= 0; j-- {
			if legs[j].Ident == d.Ident && geo.Distance(pos(legs[j]), pos(*d)) < 0.1 {
				return dist + alongNM(legs[j:]), true
			}
		}
		return dist, true
	}
	if len(legs) == 0 {
		return 0, false
	}
	i := max(0, ActiveIndex(sp))
	return geo.Distance(here, pos(legs[i])) + alongNM(legs[i:]), true
}

// alongNM is the length of the legs joining the waypoints.
func alongNM(ws []nav.SharedWaypoint) float64 {
	d := 0.0
	for j := 0; j+1 < len(ws); j++ {
		d += geo.Distance(geo.LatLon{Lat: ws[j].Lat, Lon: ws[j].Lon}, geo.LatLon{Lat: ws[j+1].Lat, Lon: ws[j+1].Lon})
	}
	return d
}
