// Package gnc355 is the GNC 355-style GPS/COM (gtn/unit, model GNC355) as a
// panel on the bus: position from the sim panel, its solution and steering
// out to the gateway's coupler, and its COM radio a unit of a COM system.
// What it shares with the other navigators is in panels/garmin/navpanel.
package gnc355

import (
	"github.com/irai/fshub/gtn/unit"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/garmin/navpanel"
	"github.com/irai/fshub/panels/navbus"
)

// Type is the panel type name.
const Type = "garmin.gnc355"

func init() {
	panels.Register(panels.Info{Type: Type, Title: "GNC 355 GPS/COM", Group: panels.GroupNavigators, Screen: true, User: true,
		Data: []string{panels.DataAirports, panels.DataNavaids, panels.DataFixes, panels.DataVFR, panels.DataProcedures, panels.DataAirspace, panels.DataTerrain, panels.DataTraffic},
		New:  navpanel.Factory("gnc355", New)})
}

// Panel is a GNC 355 on the bus.
type Panel = navpanel.GTN

// New creates the panel; key names its stored flight plan file.
func New(env *navbus.Env, key string) *Panel {
	return navpanel.NewGTN(env, key, navpanel.GTNModel{
		Type: Type, Name: "gnc355", Plans: "gnc", Model: unit.GNC355,
		COM: true, ExternalOBS: true,
		Caps: []string{"screen.600x195", "radio.com1"},
	})
}
