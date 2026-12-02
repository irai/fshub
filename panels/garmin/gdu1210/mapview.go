package gdu1210

import (
	"image"
	"image/color"

	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The map is the shared one (panels/garmin/efis): its projection, the
// flight plan, navaids, airspace, runways, terrain and traffic. These are
// the display's own adapters from its state.

// Map ranges, NM from the aircraft to the top of the map (PG section 5).
var mapRanges = efis.MapRanges

var (
	stepRange     = efis.StepRange
	clipCircle    = efis.ClipCircle
	ownship       = efis.Ownship
	trafficItems  = efis.TrafficItems
	topoColour    = efis.TopoColour
	lerpRGBA      = efis.LerpRGBA
	planLegs      = efis.PlanLegs
	drawFrom      = efis.DrawFrom
	runwayHeading = efis.RunwayHeading
)

// mapView is the shared map with the display's layers.
type mapView struct{ efis.MapView }

func (v mapView) xy(p geo.LatLon) (float64, float64)                  { return v.XY(p) }
func (v mapView) inside(x, y, margin float64) bool                    { return v.Inside(x, y, margin) }
func (v mapView) line(x0, y0, x1, y1 float64, w int, col color.Color) { v.Line(x0, y0, x1, y1, w, col) }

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

// navFilter is what the Map Setup Aviation tab lets the map show (PG 5-21).
type navFilter = efis.NavFilter

func (v mapView) navaids(db *navdb.DB, rangeNM float64, f navFilter) { v.Navaids(db, rangeNM, f) }

// traffic draws the TRAFFIC targets (PG section 7; the advisory rule is
// in alerts.go).
func (v mapView) traffic(st state, ownAlt float64) {
	if !st.trafficOK {
		return
	}
	o, ok := ownshipOf(st)
	v.Traffic(st.traffic, o, ok, ownAlt)
}

// terrain shades the map: topographic on the map page (PG section 5, map
// setup), relative to the aircraft on a terrain display (PG section 8).
func (v mapView) terrain(st state, elev func(geo.LatLon) (float64, bool), relative bool) {
	if relative && !st.airOK {
		return
	}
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

func (v mapView) airspace(set *airspace.Set, rangeNM float64) { v.Airspace(set, rangeNM) }
func (v mapView) runways(db *navdb.DB, rangeNM float64)       { v.Runways(db, rangeNM) }

// drawTerrainLegend draws the terrain page's legend (Terrain Menu >
// Legend): the colours of terrain relative to the aircraft.
func drawTerrainLegend(c *gfx.Canvas) {
	b := c.Bounds()
	r := image.Rect(b.Max.X-150, b.Max.Y-110, b.Max.X-8, b.Max.Y-14)
	c.FillRound(r, 4, color.RGBA{0x00, 0x00, 0x00, 0xd0})
	c.RoundRect(r, 4, 1, fieldRim)
	for i, row := range []struct {
		col   color.Color
		label string
	}{
		{efis.TerrainRed, "Above -100FT"},
		{efis.TerrainYellow, "-100 to -1000"},
		{efis.TerrainBlack, "Below -1000FT"},
	} {
		y := r.Min.Y + 8 + i*30
		c.Fill(image.Rect(r.Min.X+8, y, r.Min.X+28, y+20), row.col)
		c.Rect(image.Rect(r.Min.X+8, y, r.Min.X+28, y+20), grey)
		c.Text(r.Min.X+34, y+2, row.label, white, small)
	}
}
