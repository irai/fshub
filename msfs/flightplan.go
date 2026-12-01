package msfs

import (
	"strings"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/simconnect"
)

var flightPlanVars = []*simVar{
	{Name: "GPS FLIGHT PLAN WP COUNT", Unit: "number", DataType: simconnect.INT32},
	{Name: "GPS FLIGHT PLAN WP INDEX", Unit: "number", DataType: simconnect.INT32},
	{Name: "GPS IS ACTIVE FLIGHT PLAN", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GPS WP NEXT ID", Unit: "", DataType: simconnect.STRING256},
	{Name: "GPS WP PREV ID", Unit: "", DataType: simconnect.STRING256},
}

type flightPlanRaw struct {
	count  uint32
	index  uint32
	active bool
	nextID string
	prevID string
}

func (s *FS2020) varsToFlightPlanRaw(b []byte) flightPlanRaw {
	return flightPlanRaw{
		count:  simconnect.ToUint32(b[0:4]),
		index:  simconnect.ToUint32(b[4:8]),
		active: simconnect.ToUint32(b[8:12]) == 1,
		nextID: strings.TrimSpace(simconnect.ToString(b[12 : 12+256])),
		prevID: strings.TrimSpace(simconnect.ToString(b[268 : 268+256])),
	}
}

// gpsLegVars are the active leg of the sim's GPS flight plan. The MSFS 2024
// avionics (GNS 530, G1000) publish the FROM and TO positions here but not
// the waypoint count or idents, so this is all SimConnect gives of a plan
// entered in the sim (checked on MSFS 2024, 2026-11-24).
var gpsLegVars = []*simVar{
	{Name: "GPS IS ACTIVE FLIGHT PLAN", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GPS IS ACTIVE WAY POINT", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GPS WP PREV VALID", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GPS WP PREV LAT", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.0001},
	{Name: "GPS WP PREV LON", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.0001},
	{Name: "GPS WP NEXT LAT", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.0001},
	{Name: "GPS WP NEXT LON", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.0001},
}

// varsToGPSLeg decodes gpsLegVars. A leg needs an active plan or waypoint
// and a TO position; (0, 0) means the sim has none.
func varsToGPSLeg(b []byte) fs.GPSLeg {
	if len(b) < 44 {
		return fs.GPSLeg{}
	}
	plan := simconnect.ToUint32(b[0:4]) == 1
	wpt := simconnect.ToUint32(b[4:8]) == 1
	prevValid := simconnect.ToUint32(b[8:12]) == 1
	l := fs.GPSLeg{
		PrevLat: simconnect.ToFloat64(b[12:20]), PrevLon: simconnect.ToFloat64(b[20:28]),
		NextLat: simconnect.ToFloat64(b[28:36]), NextLon: simconnect.ToFloat64(b[36:44]),
	}
	l.HasPrev = prevValid && (l.PrevLat != 0 || l.PrevLon != 0)
	l.Valid = (plan || wpt) && (l.NextLat != 0 || l.NextLon != 0)
	if !l.Valid {
		return fs.GPSLeg{}
	}
	return l
}

// GPSLeg implements fs.GPSLegReporter. While fshub overrides the sim GPS
// (AP coupling), the sim's GPS variables are fshub's own output, so the
// sim's leg can't be read: it is Hidden, not gone. Reporting it as no leg
// made the navigators drop the leg they were flying, the coupler then let
// go, the leg came back, and so on (user report 2026-12-01: no CDI
// deviation in MSFS).
func (s *FS2020) GPSLeg() fs.GPSLeg {
	if s.gpsOverrideOn.Load() {
		return fs.GPSLeg{Hidden: true}
	}
	l, _ := s.gpsLeg.Load().(fs.GPSLeg)
	return l
}

func flightPlanChanged(a, b fs.FlightPlan) bool {
	if a.ActiveLeg != b.ActiveLeg || a.Scroll != b.Scroll || len(a.Legs) != len(b.Legs) {
		return true
	}
	for i := range a.Legs {
		if a.Legs[i].Ident != b.Legs[i].Ident || a.Legs[i].DistanceNM != b.Legs[i].DistanceNM {
			return true
		}
	}
	return false
}

func (s *FS2020) rebuildFlightPlan(raw flightPlanRaw) fs.FlightPlan {
	if !raw.active || raw.count == 0 {
		return fs.FlightPlan{}
	}
	count := int(raw.count)
	if count > 50 {
		count = 50
	}
	active := int(raw.index)
	if active < 0 {
		active = 0
	}
	if active >= count {
		active = count - 1
	}
	legs := make([]fs.FlightPlanLeg, count)
	for i := 0; i < count; i++ {
		switch {
		case i == active:
			legs[i].Ident = raw.nextID
			if legs[i].Ident == "" {
				legs[i].Ident = s.navigation.StationIdent
			}
			legs[i].DistanceNM = s.navigation.DistanceNM
		case i == active-1 && active > 0:
			legs[i].Ident = raw.prevID
		default:
			legs[i].Ident = ""
		}
	}
	return fs.FlightPlan{ActiveLeg: active, Scroll: 0, Legs: legs}
}
