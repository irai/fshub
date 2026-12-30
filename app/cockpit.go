package app

import (
	"errors"
	"sort"
	"strconv"
	"strings"

	"github.com/irai/fshub/app/sysui"
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sensor"
)

// How the panels work together: the cockpit profile (panels/cockpit), in
// the settings of the system screen. An edit made on any instance reaches
// every instance.
//
// Each function is one grid: a row per panel, a column per system. A
// panel's dot is in the column of its system, and clicking another
// column's circle moves it there. One grid per function keeps the page
// short however many panels there are, and shows at a glance which panels
// share a system.

// cockpitPanel is this instance's cockpit panel, if it runs.
func (a *App) cockpitPanel() (*cockpit.Panel, bool) {
	p, _, ok := a.Instance.Panel(CockpitKey)
	if !ok {
		return nil, false
	}
	cp, ok := p.(*cockpit.Panel)
	return cp, ok
}

// modelName is a panel's name with its model, so units of one numbering
// tell apart: GTN625#2 for GTN#2 when it is a GTN 625, GTN635#3 for a
// GTN 635. Where the type name adds nothing to the short name (fshub.ap
// is AP#1, adapter.xplaneudp is XPUDP#1) it is the panel name. Only for
// showing: the profile keeps the panel name.
func modelName(p bus.PanelInfo) string {
	for _, t := range labels.PanelTypes {
		if t.Code != p.TypeCode {
			continue
		}
		_, model, _ := strings.Cut(t.Name, ".")
		if s := strings.ToLower(p.Short); len(model) > len(s) && strings.HasPrefix(model, s) {
			return strings.ToUpper(model) + "#" + strconv.Itoa(p.Unit)
		}
		break
	}
	return p.Name()
}

// Ids of the wiring settings. A grid's row is "system|com|GTN#1" or
// "sensor|ahrs|GDU#2", and its value the number of the column.
const (
	setPlan   = "plan"
	setHSI    = "hsi"
	setSystem = "system"
	setSensor = "sensor"
)

// activeUnits is the unit each system follows.
func (a *App) activeUnits(port bus.Port) avsys.Active {
	a.avsysWatch.Do(func() { avsys.Watch(port) }) // fetch the gateway's avsys object
	return avsys.ActiveUnits(port)
}

// navigationSettings are how the navigators work together, on the Home page.
func (a *App) navigationSettings(port bus.Port, prof cockpit.Profile) sysui.Section {
	dir, active := port.Directory(), a.activeUnits(port)
	nav := cockpit.Section{Title: "Navigation", Items: []cockpit.Setting{{ID: setPlan, Kind: cockpit.KindChoice, Title: "Flight plan",
		Value: string(prof.Group(navbus.Family).Mode), Options: []cockpit.Option{
			{Value: string(cockpit.Shared), Title: "Shared by all navigators"}, {Value: string(cockpit.Independent), Title: "Each navigator its own"}}}}}
	if srcs := navbus.NavSources(dir); len(srcs) > 0 {
		cur, set := prof.NavSource(1)
		gps1 := active[avsys.Key(avsys.GPS, 1)]
		it := cockpit.Setting{ID: setHSI, Kind: cockpit.KindChoice, Title: "HSI 1 shows"}
		for _, s := range srcs {
			it.Options = append(it.Options, cockpit.Option{Value: s.Name(), Title: modelName(s)})
			if set && cur.Panel == s.Name() || !set && s.Addr == gps1 {
				it.Value = s.Name()
			}
		}
		nav.Items = append(nav.Items, it)
	}
	return sysui.Section{Section: nav}
}

// systemsPage is the Systems page: which panel does what, and which sensor
// each panel reads.
func (a *App) systemsPage() ([]sysui.Section, bool) {
	cp, ok := a.cockpitPanel()
	if !ok || cp.Port() == nil {
		return nil, false
	}
	port, prof := cp.Port(), cp.Profile()
	dir := port.Directory()
	grids := append(a.systemGrids(dir, prof, a.activeUnits(port)), a.sensorGrids(dir, prof)...)
	if len(grids) == 0 {
		return []sysui.Section{{Section: cockpit.Section{Title: "Systems", Note: "The jobs that panels do, such as COM 1 and GPS 1, show here when a panel is on."}}}, true
	}
	return append([]sysui.Section{{Section: cockpit.Section{Title: "Systems",
		Note: "Each table below is one job, with a row for each panel that does it and a column for each system. Click a circle to move a panel to that system. " +
			"Panels on one system show the same state, and the aircraft follows the primary, the first one in."}}}, grids...), true
}

// setWiring makes one change to the cockpit profile.
func (a *App) setWiring(id, value string) error {
	cp, ok := a.cockpitPanel()
	if !ok {
		return errors.New("fshub: no cockpit panel on this host")
	}
	f := strings.SplitN(id, "|", 3)
	switch {
	case id == setPlan:
		return cp.Edit(cockpit.Edit{Op: "group", Group: navbus.Family, Mode: cockpit.Mode(value)})
	case id == setHSI:
		// the gateway's coupler reads the nav source from the profile
		return cp.Edit(cockpit.Edit{Op: "navsource", HSI: 1, Panel: value})
	case len(f) == 3:
		n, err := strconv.Atoi(value)
		if err != nil {
			return err
		}
		switch f[0] {
		case setSystem:
			return cp.Edit(cockpit.Edit{Op: "system", Function: f[1], Panel: f[2], System: n})
		case setSensor:
			return cp.Edit(cockpit.Edit{Op: "sensor", Role: f[1], Panel: f[2], Unit: n})
		}
	}
	return errors.New("fshub: unknown setting " + id)
}

// functionTitles are the grids' headings.
var functionTitles = map[string]string{
	avsys.GPS:   "GPS navigators",
	avsys.AP:    "Autopilot computers",
	avsys.APC:   "Autopilot controls",
	avsys.COM:   "COM radios",
	avsys.NAV:   "NAV radios",
	avsys.XPDR:  "Transponders",
	avsys.AUDIO: "Audio panels",
}

// systemGrids makes a grid for each function with units (panels/avsys): its
// systems as columns, with what each drives in the aircraft, and its units
// as rows.
func (a *App) systemGrids(dir bus.Directory, prof cockpit.Profile, active avsys.Active) []sysui.Section {
	var out []sysui.Section
	for _, fn := range avsys.Functions {
		units := dir.ByRole(avsys.Role(fn))
		if len(units) == 0 {
			continue
		}
		sort.Slice(units, func(i, j int) bool { return units[i].Name() < units[j].Name() })
		// the systems in use and the aircraft's, and one spare to move a
		// unit to; a function the aircraft has one of (the autopilot, the
		// transponder) is one column, with nothing to move
		most := cockpit.MaxSystemOf(fn)
		nums := map[int]bool{1: true}
		for _, u := range units {
			nums[avsys.Number(prof, u, fn)] = true
		}
		for _, s := range avsys.AircraftSystems(dir) {
			if s.Fn == fn && s.N <= most {
				nums[s.N] = true
			}
		}
		var order []int
		for n := range nums {
			order = append(order, n)
		}
		sort.Ints(order)
		if spare := order[len(order)-1] + 1; spare <= most {
			order = append(order, spare)
		}
		g := &sysui.Grid{}
		for _, n := range order {
			col := sysui.GridCol{Value: strconv.Itoa(n), Title: avsys.Name(fn, n), Note: "fshub only"}
			if fn == avsys.APC {
				col.Title = avsys.Name(avsys.AP, n) // the heading says controls
			}
			if s, ok := avsys.AircraftSystem(dir, fn, n); ok {
				var modes []string
				for _, m := range s.Modes {
					modes = append(modes, string(m))
				}
				col.Note = "aircraft, " + strings.Join(modes, ", ")
			}
			g.Cols = append(g.Cols, col)
		}
		for _, u := range units {
			cur := avsys.Number(prof, u, fn)
			if passThrough(u) && cur == 1 {
				continue
			}
			g.Rows = append(g.Rows, sysui.GridRow{ID: setSystem + "|" + fn + "|" + u.Name(), Name: modelName(u),
				At: strconv.Itoa(cur), Primary: active[avsys.Key(fn, cur)] == u.Addr})
		}
		if len(g.Rows) > 0 {
			out = append(out, sysui.Section{Section: cockpit.Section{Title: functionTitles[fn]}, Grid: g})
		}
	}
	return out
}

// passThrough reports whether a panel only passes writes through from
// outside fshub: a CSV panel, or an adapter that can write any variable
// (the X-Plane UDP facade). They are units of every function, so they
// would fill every grid, and moving one says little: it has no display or
// state of its own. The grids leave them out while they are on system 1,
// and show one a profile has moved, so it can be moved back. They are left
// out even as the primary: a unit sends its copy all the time, so an idle
// adapter alone on a system is its primary, and it only relays the state
// the system's other units share.
func passThrough(p bus.PanelInfo) bool {
	if p.Desc == nil {
		return false
	}
	switch p.Desc.Kind {
	case bus.KindHardwareCSV:
		return true
	case bus.KindAdapter:
		for _, fn := range avsys.AllControls {
			if !p.HasRole(avsys.Role(fn)) {
				return false
			}
		}
		return true
	}
	return false
}

// sensorTitles are the sensor grids' headings.
var sensorTitles = map[string]string{
	sensor.RoleGPS:  "GPS receivers",
	sensor.RoleADC:  "Air data computers",
	sensor.RoleAHRS: "Attitude sources (AHRS)",
}

// sensorGrids makes a grid for each kind of sensor the cockpit has more
// than one of: which sensor each panel reads.
func (a *App) sensorGrids(dir bus.Directory, prof cockpit.Profile) []sysui.Section {
	var out []sysui.Section
	for _, role := range []string{sensor.RoleGPS, sensor.RoleADC, sensor.RoleAHRS} {
		units := dir.ByRole(role)
		if len(units) < 2 {
			continue
		}
		sort.Slice(units, func(i, j int) bool { return units[i].Unit < units[j].Unit })
		g := &sysui.Grid{}
		for _, u := range units {
			g.Cols = append(g.Cols, sysui.GridCol{Value: strconv.Itoa(u.Unit), Title: modelName(u)})
		}
		for _, p := range dir.List() {
			if p.Desc == nil || p.Desc.Kind == bus.KindSim || p.HasRole(cockpit.Role) {
				continue
			}
			g.Rows = append(g.Rows, sysui.GridRow{ID: setSensor + "|" + role + "|" + p.Name(), Name: modelName(p),
				At: strconv.Itoa(max(1, prof.SensorUnit(p.Name(), role)))})
		}
		out = append(out, sysui.Section{Section: cockpit.Section{Title: sensorTitles[role], Note: "Which one each panel reads."}, Grid: g})
	}
	return out
}
