package navpanel

import (
	"strconv"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/fsconv"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gtn/unit"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/navbus"
)

// xpdrModes maps fshub transponder states to the XPDR window's mode.
var xpdrModes = map[string]string{
	fs.TransponderStateOff: "OFF", fs.TransponderStateStby: "STBY", fs.TransponderStateTst: "TEST",
	fs.TransponderStateOn: "ON", fs.TransponderStateAlt: "ALT",
}

// feedXPDR gives the unit the transponder to show. See xpdrShown.
func feedXPDR(port bus.Port, sim *navbus.SimQueue, u *unit.Unit) {
	x, ok := sim.Controls().Xpdr()
	var rb *labels.XpdrRec
	if s, ok := port.Latest(labels.Xpdr, 0); ok {
		r := labels.DecodeXpdr(s.Rec)
		rb = &r
	}
	if code, mode, ok := xpdrShown(x, ok, sim.Controls().System(avsys.XPDR), rb); ok {
		u.SetXPDR(code, mode)
	}
}

// xpdrShown is the transponder the unit shows: the state of the XPDR system
// the panel is a unit of, which every unit of that system shows. Only on
// XPDR 1, the simulator's own transponder, before the system has a state
// (the read-back has not arrived), is it the simulator's read-back rb; and
// so when the panel is no unit of a system (a gateway from before them). A
// panel on another system never shows the simulator's transponder: its
// system is independent of XPDR 1. ok is false when there is nothing to
// show yet.
func xpdrShown(x avsys.Xpdr, managed bool, system int, rb *labels.XpdrRec) (code, mode string, ok bool) {
	if managed && (x != avsys.Xpdr{} || system > 1) {
		code = strconv.Itoa(x.Code)
		for len(code) < 4 {
			code = "0" + code
		}
		mode = xpdrModes[x.Mode]
		if mode == "" {
			mode = "STBY" // a system inside fshub that no unit has switched on
		}
		return code, mode, true
	}
	if rb != nil {
		return rb.Code, xpdrModes[rb.State], true
	}
	return "", "", false
}

// xpdrControl sends the XPDR window's changes through sim, which makes them
// changes to the transponder system's state.
func xpdrControl(sim *navbus.SimQueue) unit.XPDRControl {
	return unit.XPDRControl{
		Code: func(code string) {
			if v, err := strconv.Atoi(code); err == nil {
				sim.Set("TRANSPONDER", float32(v))
			}
		},
		Mode: func(mode string) {
			st := map[string]string{"STBY": fs.TransponderStateStby, "ON": fs.TransponderStateOn, "ALT": fs.TransponderStateAlt}[mode]
			sim.SetString("TRANSPONDER_STATE", st)
		},
		Ident: func() { sim.Set("TRANSPONDER_IDENT", 1) },
	}
}

// feedTraffic gives the unit the simulator's traffic (TRAFFIC from the sim
// panel) when it is fresh, for the Traffic page. Without it the page shows
// No Data.
func feedTraffic(port bus.Port, u *unit.Unit) {
	if t, ok := port.Latest(labels.Traffic, 0); ok && t.Status == bus.Normal && time.Since(t.At) < navbus.MaxAge {
		u.SetTraffic(traffic(fsconv.Traffic(t.Items())))
	}
}

// traffic converts the simulator's targets for the unit.
func traffic(ts []fs.TrafficTarget) []unit.Traffic {
	out := make([]unit.Traffic, 0, len(ts))
	for _, t := range ts {
		out = append(out, unit.Traffic{ID: t.ID, Pos: geo.LatLon{Lat: t.Lat, Lon: t.Lon}, AltFt: t.AltFt,
			TrackTrue: t.TrackTrue, GSKt: t.GSKt, VSFpm: t.VSFpm, OnGround: t.OnGround})
	}
	return out
}
