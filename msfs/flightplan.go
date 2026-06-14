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
	count      uint32
	index      uint32
	active     bool
	nextID     string
	prevID     string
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
