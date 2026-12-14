package gdu1210

import (
	"image"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The map is the shared one (panels/garmin/efis): its projection, the
// flight plan, navaids, airspace, runways, terrain and traffic. These are
// the display's own adapters from its state.

// mapView is the shared map with the display's layers.
type mapView struct{ efis.MapView }

// plan draws the flight plan (PG section 5).
func (v mapView) plan(st state) {
	if st.hasPlan {
		v.Plan(st.plan)
	}
}

// activeIndex is the index of the active TO waypoint in planLegs, -1 on a
// direct-to or with no plan.
func activeIndex(st state) int {
	if !st.hasPlan {
		return -1
	}
	return efis.ActiveIndex(st.plan)
}

// traffic draws the TRAFFIC targets (PG section 7; the advisory rule is
// in alerts.go).
func (v mapView) traffic(st state, ownAlt float64) {
	if !st.trafficOK {
		return
	}
	o, ok := efis.OwnFrom(st.gps, st.gpsOK, st.air, st.airOK)
	v.Traffic(st.traffic, o, ok, ownAlt)
}

// terrain shades the map: topographic on the map page (PG section 5, map
// setup), relative to the aircraft on a terrain display (PG section 8).
func (v mapView) terrain(st state, elev func(geo.LatLon) (float64, bool), relative bool) {
	if relative && !st.airOK {
		return
	}
	v.Cache = st.terrCache
	v.Terrain(elev, float64(st.air.AltIndFt), relative)
}

// altitudeArc draws the range to altitude arc (PG 3-36).
func (v mapView) altitudeArc(st state) {
	if !st.apOK || !st.airOK || !st.gpsOK {
		return
	}
	v.AltitudeArc(float64(st.gps.GSKt), float64(st.gps.TrackTrue), float64(st.air.VSFPM), float64(st.air.AltIndFt), float64(st.ap.AltitudeTarget))
}

// trackVector draws the track vector (Map Setup, PG 5-20).
func (v mapView) trackVector(st state, sec float64) {
	if st.gpsOK {
		v.TrackVector(float64(st.gps.GSKt), float64(st.gps.TrackTrue), sec)
	}
}

// drawTerrainLegend draws the terrain page's legend (Terrain Menu >
// Legend) at the foot of the page.
func drawTerrainLegend(c *gfx.Canvas) {
	b := c.Bounds()
	efis.TerrainLegend(c, image.Rect(b.Max.X-150, b.Max.Y-110, b.Max.X-8, b.Max.Y-14), fieldRim)
}
