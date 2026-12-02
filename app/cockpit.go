package app

import (
	"fmt"
	"html"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sensor"
)

// Cockpit setup: the cockpit profile (panels/cockpit) on each instance's
// page. An edit made on any instance reaches every instance.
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

// editQuery is the query string of a POST /cockpit for one edit.
func editQuery(e cockpit.Edit) string {
	v := url.Values{"op": {e.Op}}
	if e.HSI > 0 {
		v.Set("hsi", strconv.Itoa(e.HSI))
	}
	if e.Panel != "" {
		v.Set("panel", e.Panel)
	}
	if e.Role != "" {
		v.Set("role", e.Role)
	}
	if e.Group != "" {
		v.Set("group", e.Group)
	}
	if e.Mode != "" {
		v.Set("mode", string(e.Mode))
	}
	if e.Op == "sensor" {
		v.Set("unit", strconv.Itoa(e.Unit))
	}
	if e.Op == "radio" {
		v.Set("com", strconv.Itoa(e.Com))
		v.Set("nav", strconv.Itoa(e.Nav))
	}
	if e.Op == "system" {
		v.Set("function", e.Function)
		v.Set("system", strconv.Itoa(e.System))
	}
	return v.Encode()
}

// editForm is a one-button form that posts an edit. title is the
// button's tooltip and accessible name, when the label alone does not say
// what it does.
func editForm(label, title string, e cockpit.Edit) string {
	t := ""
	if title != "" {
		t = fmt.Sprintf(` title="%s" aria-label="%s"`, html.EscapeString(title), html.EscapeString(title))
	}
	return fmt.Sprintf(`<form method=post action="/cockpit?%s" style="display:inline"><button%s>%s</button></form>`,
		html.EscapeString(editQuery(e)), t, html.EscapeString(label))
}

// editButton is a choice among several: the current one in bold, the
// others as buttons.
func editButton(label string, on bool, e cockpit.Edit) string {
	if on {
		return fmt.Sprintf(`<b>%s</b>`, html.EscapeString(label))
	}
	return editForm(label, "", e)
}

// gridCol is one column of a grid: a system, or a sensor unit.
type gridCol struct {
	title, note string
}

// gridRow is one panel in a grid: the column it is in, and the edit that
// moves it to column i.
type gridRow struct {
	name    string
	cur     int  // index into the columns
	primary bool // the unit whose input reaches the simulator
	move    func(i int) cockpit.Edit
}

// writeGrid writes one grid: a heading, then a row per panel with its dot
// in its column and a circle in each other column to move it there.
func writeGrid(w http.ResponseWriter, title string, cols []gridCol, rows []gridRow) {
	fmt.Fprintf(w, "<h3>%s</h3><table class=grid><tr><th></th>", html.EscapeString(title))
	for _, c := range cols {
		fmt.Fprintf(w, "<th>%s", html.EscapeString(c.title))
		if c.note != "" {
			fmt.Fprintf(w, "<br><span class=muted>%s</span>", html.EscapeString(c.note))
		}
		fmt.Fprint(w, "</th>")
	}
	fmt.Fprint(w, "</tr>")
	for _, r := range rows {
		p := ""
		if r.primary {
			p = " <span class=muted>primary</span>"
		}
		fmt.Fprintf(w, "<tr><td>%s%s</td>", html.EscapeString(r.name), p)
		for i, c := range cols {
			if i == r.cur {
				fmt.Fprintf(w, `<td><span class="dot on" title="%s is on %s"></span></td>`,
					html.EscapeString(r.name), html.EscapeString(c.title))
				continue
			}
			t := html.EscapeString("Move " + r.name + " to " + c.title)
			fmt.Fprintf(w, `<td><form method=post action="/cockpit?%s" style="display:inline"><button title="%s" aria-label="%s"><span class=dot></span></button></form></td>`,
				html.EscapeString(editQuery(r.move(i))), t, t)
		}
		fmt.Fprint(w, "</tr>")
	}
	fmt.Fprint(w, "</table>")
}

// cockpitSection shows the profile with controls to change it.
func (a *App) cockpitSection(w http.ResponseWriter) {
	cp, ok := a.cockpitPanel()
	if !ok {
		return
	}
	prof := cp.Profile()
	dir := a.Instance.Directory()
	fmt.Fprint(w, "<h2>Cockpit setup</h2><p class=muted>How the panels work together, as an aircraft's installation sets it. A change here reaches every instance and is kept across restarts.</p>")

	port := cp.Port()
	var active avsys.Active
	if port != nil {
		avsysWatch.Do(func() { avsys.Watch(port) })
		active = avsys.ActiveUnits(port)
	}

	// navigation: crossfill and the HSI's source
	fmt.Fprint(w, "<h3>Navigation</h3><table>")
	g := prof.Group(navbus.Family)
	fmt.Fprintf(w, "<tr><td>Flight plan</td><td>%s %s</td></tr>",
		editButton("shared by all navigators", g.Mode == cockpit.Shared, cockpit.Edit{Op: "group", Group: navbus.Family, Mode: cockpit.Shared}),
		editButton("each navigator its own", g.Mode == cockpit.Independent, cockpit.Edit{Op: "group", Group: navbus.Family, Mode: cockpit.Independent}))
	if srcs := navbus.NavSources(dir); len(srcs) > 0 {
		cur, set := prof.NavSource(1)
		gps1 := active[avsys.Key(avsys.GPS, 1)]
		var btns []string
		for _, s := range srcs {
			on := set && cur.Panel == s.Name() || !set && s.Addr == gps1
			btns = append(btns, editButton(modelName(s), on, cockpit.Edit{Op: "navsource", HSI: 1, Panel: s.Name()}))
		}
		fmt.Fprintf(w, "<tr><td>HSI 1 shows</td><td>%s</td></tr>", strings.Join(btns, " "))
	}
	fmt.Fprint(w, "</table>")

	fmt.Fprint(w, `<p class=muted>Each grid below is one job. A row is a panel and a column is a system: the filled circle is the panel's system, and a click on an empty one moves it. Panels on one system show the same state, and the primary, the first one in, is the one the aircraft follows. A column marked "aircraft" drives that system in the simulator; "fshub only" links panels without touching the aircraft. Pass-through adapters (CSV panels, the X-Plane UDP facade) are not listed: they stay on system 1.</p>`)
	a.systemGrids(w, dir, prof, active)
	a.sensorGrids(w, dir, prof)
}

// avsysWatch makes this instance fetch the gateway's avsys object once.
var avsysWatch sync.Once

// functionTitles are the grids' headings.
var functionTitles = map[string]string{
	avsys.GPS:  "GPS navigators",
	avsys.AP:   "Autopilot computers",
	avsys.APC:  "Autopilot controls",
	avsys.COM:  "COM radios",
	avsys.NAV:  "NAV radios",
	avsys.XPDR: "Transponders",
}

// systemGrids writes a grid for each function with units (panels/avsys):
// its systems as columns, with what each drives in the aircraft, and its
// units as rows.
func (a *App) systemGrids(w http.ResponseWriter, dir bus.Directory, prof cockpit.Profile, active avsys.Active) {
	for _, fn := range avsys.Functions {
		units := dir.ByRole(avsys.Role(fn))
		if len(units) == 0 {
			continue
		}
		sort.Slice(units, func(i, j int) bool { return units[i].Name() < units[j].Name() })
		if cockpit.MaxSystemOf(fn) == 1 {
			oneSystem(w, dir, fn, units, active)
			continue
		}
		// the systems in use and the aircraft's, and one spare to move a
		// unit to
		nums := map[int]bool{}
		for _, u := range units {
			nums[avsys.Number(prof, u, fn)] = true
		}
		for _, s := range avsys.AircraftSystems(dir) {
			if s.Fn == fn {
				nums[s.N] = true
			}
		}
		var order []int
		for n := range nums {
			order = append(order, n)
		}
		sort.Ints(order)
		if spare := order[len(order)-1] + 1; spare <= cockpit.MaxSystem {
			order = append(order, spare)
		}
		cols := make([]gridCol, len(order))
		for i, n := range order {
			title := avsys.Name(fn, n)
			if fn == avsys.APC {
				title = avsys.Name(avsys.AP, n) // the heading says controls
			}
			note := "fshub only"
			if s, ok := avsys.AircraftSystem(dir, fn, n); ok {
				var modes []string
				for _, m := range s.Modes {
					modes = append(modes, string(m))
				}
				note = "aircraft, " + strings.Join(modes, ", ")
			}
			cols[i] = gridCol{title: title, note: note}
		}
		var rows []gridRow
		for _, u := range units {
			cur := avsys.Number(prof, u, fn)
			if passThrough(u) && cur == 1 {
				continue
			}
			name := u.Name()
			rows = append(rows, gridRow{
				name:    modelName(u),
				cur:     sort.SearchInts(order, cur),
				primary: active[avsys.Key(fn, cur)] == u.Addr,
				move: func(i int) cockpit.Edit {
					return cockpit.Edit{Op: "system", Panel: name, Function: fn, System: order[i]}
				},
			})
		}
		if len(rows) > 0 {
			writeGrid(w, functionTitles[fn], cols, rows)
		}
	}
}

// oneSystem writes a function the aircraft has one system of (the
// transponder): nothing to move, so no grid, only its units and what the
// system drives. Pass-through adapters are left out, as in the grids.
func oneSystem(w http.ResponseWriter, dir bus.Directory, fn string, units []bus.PanelInfo, active avsys.Active) {
	var names []string
	for _, u := range units {
		if passThrough(u) {
			continue
		}
		n := html.EscapeString(modelName(u))
		if active[avsys.Key(fn, 1)] == u.Addr {
			n += " <span class=muted>primary</span>"
		}
		names = append(names, n)
	}
	if len(names) == 0 {
		return
	}
	what := "fshub only"
	if s, ok := avsys.AircraftSystem(dir, fn, 1); ok {
		var modes []string
		for _, m := range s.Modes {
			modes = append(modes, string(m))
		}
		what = "aircraft, " + strings.Join(modes, ", ")
	}
	fmt.Fprintf(w, "<h3>%s</h3><table><tr><td>%s<br><span class=muted>%s</span></td><td>%s</td></tr></table><p class=muted>An aircraft has one of these: every unit is on %s.</p>",
		html.EscapeString(functionTitles[fn]), html.EscapeString(avsys.Name(fn, 1)), html.EscapeString(what),
		strings.Join(names, ", "), html.EscapeString(avsys.Name(fn, 1)))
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

// sensorGrids writes a grid for each kind of sensor the cockpit has more
// than one of: which sensor each panel reads.
func (a *App) sensorGrids(w http.ResponseWriter, dir bus.Directory, prof cockpit.Profile) {
	for _, role := range []string{sensor.RoleGPS, sensor.RoleADC, sensor.RoleAHRS} {
		units := dir.ByRole(role)
		if len(units) < 2 {
			continue
		}
		sort.Slice(units, func(i, j int) bool { return units[i].Unit < units[j].Unit })
		cols := make([]gridCol, len(units))
		for i, u := range units {
			cols[i] = gridCol{title: modelName(u)}
		}
		var rows []gridRow
		for _, p := range dir.List() {
			if p.Desc == nil || p.Desc.Kind == bus.KindSim || p.HasRole(cockpit.Role) {
				continue
			}
			cur := prof.SensorUnit(p.Name(), role)
			if cur == 0 {
				cur = 1
			}
			idx := -1
			for i, u := range units {
				if u.Unit == cur {
					idx = i
				}
			}
			name := p.Name()
			rows = append(rows, gridRow{name: modelName(p), cur: idx, move: func(i int) cockpit.Edit {
				return cockpit.Edit{Op: "sensor", Panel: name, Role: role, Unit: units[i].Unit}
			}})
		}
		writeGrid(w, sensorTitles[role]+": which one each panel reads", cols, rows)
	}
}

// cockpitEdit serves POST /cockpit: one edit to the profile.
func (a *App) cockpitEdit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	cp, ok := a.cockpitPanel()
	if !ok {
		http.Error(w, "fshub: no cockpit panel on this instance", http.StatusServiceUnavailable)
		return
	}
	atoi := func(k string) int { n, _ := strconv.Atoi(r.FormValue(k)); return n }
	e := cockpit.Edit{Op: r.FormValue("op"), HSI: atoi("hsi"), Panel: r.FormValue("panel"), VLOC: r.FormValue("vloc") == "1",
		Role: r.FormValue("role"), Unit: atoi("unit"), Group: r.FormValue("group"), Mode: cockpit.Mode(r.FormValue("mode")),
		Com: atoi("com"), Nav: atoi("nav"), Function: r.FormValue("function"), System: atoi("system")}
	if err := cp.Edit(e); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// the gateway's coupler reads the nav source from the profile
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
