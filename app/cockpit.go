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
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sensor"
)

// Cockpit setup: the cockpit profile (panels/cockpit) on each instance's
// page. An edit made on any instance reaches every instance.

// cockpitPanel is this instance's cockpit panel, if it runs.
func (a *App) cockpitPanel() (*cockpit.Panel, bool) {
	p, _, ok := a.Instance.Panel(CockpitKey)
	if !ok {
		return nil, false
	}
	cp, ok := p.(*cockpit.Panel)
	return cp, ok
}

// editButton is a one-button form that posts an edit.
func editButton(label string, on bool, e cockpit.Edit) string {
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
	if on {
		return fmt.Sprintf(`<b>%s</b>`, html.EscapeString(label))
	}
	return fmt.Sprintf(`<form method=post action="/cockpit?%s" style="display:inline"><button>%s</button></form>`,
		html.EscapeString(v.Encode()), html.EscapeString(label))
}

// cockpitSection shows the profile with buttons to change it.
func (a *App) cockpitSection(w http.ResponseWriter) {
	cp, ok := a.cockpitPanel()
	if !ok {
		return
	}
	prof := cp.Profile()
	dir := a.Instance.Directory()
	fmt.Fprint(w, "<h2>Cockpit setup</h2><p class=muted>How the panels work together, as an aircraft's installation sets it. A change here reaches every instance and is kept across restarts.</p><table>")

	// crossfill
	g := prof.Group(navbus.Family)
	fmt.Fprintf(w, "<tr><td>Navigators (crossfill)</td><td>%s %s</td></tr>",
		editButton("share one flight plan", g.Mode == cockpit.Shared, cockpit.Edit{Op: "group", Group: navbus.Family, Mode: cockpit.Shared}),
		editButton("independent", g.Mode == cockpit.Independent, cockpit.Edit{Op: "group", Group: navbus.Family, Mode: cockpit.Independent}))

	port := cp.Port()
	var active avsys.Active
	if port != nil {
		avsysWatch.Do(func() { avsys.Watch(port) })
		active = avsys.ActiveUnits(port)
	}

	// nav source
	srcs := navbus.NavSources(dir)
	if len(srcs) > 0 {
		cur, set := prof.NavSource(1)
		gps1 := active[avsys.Key(avsys.GPS, 1)]
		var btns string
		for _, s := range srcs {
			on := set && cur.Panel == s.Name() || !set && s.Addr == gps1
			btns += editButton(s.Name(), on, cockpit.Edit{Op: "navsource", HSI: 1, Panel: s.Name()}) + " "
		}
		fmt.Fprintf(w, "<tr><td>Nav source, HSI 1</td><td>%s</td></tr>", btns)
	}

	a.systemRows(w, dir, prof, active)

	// radios: navigators with a COM radio
	for _, p := range dir.List() {
		if p.Desc == nil || !p.Desc.HasCap("radio.com1") {
			continue
		}
		com := prof.ComIndex(p.Name())
		fmt.Fprintf(w, "<tr><td>%s tunes</td><td>%s %s</td></tr>", html.EscapeString(p.Name()),
			editButton("COM 1", com == 1, cockpit.Edit{Op: "radio", Panel: p.Name(), Com: 1, Nav: prof.NavIndex(p.Name())}),
			editButton("COM 2", com == 2, cockpit.Edit{Op: "radio", Panel: p.Name(), Com: 2, Nav: prof.NavIndex(p.Name())}))
	}

	// sensors: only where the cockpit has more than one of a kind
	for _, role := range []string{sensor.RoleGPS, sensor.RoleADC, sensor.RoleAHRS} {
		units := dir.ByRole(role)
		if len(units) < 2 {
			continue
		}
		sort.Slice(units, func(i, j int) bool { return units[i].Unit < units[j].Unit })
		for _, p := range dir.List() {
			if p.Desc == nil || p.Desc.Kind == bus.KindSim || p.HasRole(cockpit.Role) {
				continue
			}
			cur := prof.SensorUnit(p.Name(), role)
			if cur == 0 {
				cur = 1
			}
			var btns string
			for _, u := range units {
				btns += editButton(u.Name(), cur == u.Unit, cockpit.Edit{Op: "sensor", Panel: p.Name(), Role: role, Unit: u.Unit}) + " "
			}
			fmt.Fprintf(w, "<tr><td>%s reads</td><td>%s</td></tr>", html.EscapeString(p.Name()), btns)
		}
	}
	fmt.Fprint(w, "</table>")
}

// avsysWatch makes this instance fetch the gateway's avsys object once.
var avsysWatch sync.Once

// systemRows shows the numbered systems (panels/avsys): for each function,
// its systems with their units and which unit is active, what each drives
// in the aircraft, and buttons to move a unit to another system.
func (a *App) systemRows(w http.ResponseWriter, dir bus.Directory, prof cockpit.Profile, active avsys.Active) {
	for _, fn := range avsys.Functions {
		units := dir.ByRole(avsys.Role(fn))
		if len(units) == 0 {
			continue
		}
		sort.Slice(units, func(i, j int) bool { return units[i].Addr < units[j].Addr })
		// the systems in use, and the aircraft's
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
		for _, n := range order {
			what := "not in the aircraft: works inside fshub only"
			if s, ok := avsys.AircraftSystem(dir, fn, n); ok {
				var modes []string
				for _, m := range s.Modes {
					modes = append(modes, string(m))
				}
				what = "drives the aircraft's " + avsys.Name(fn, n) + " (" + strings.Join(modes, ", ") + ")"
			}
			var names []string
			for _, u := range avsys.Units(dir, prof, fn, n) {
				name := html.EscapeString(u.Name())
				if active[avsys.Key(fn, n)] == u.Addr {
					name = "<b>" + name + "</b> (active)"
				}
				names = append(names, name)
			}
			if len(names) == 0 {
				names = []string{"<span class=muted>no unit</span>"}
			}
			fmt.Fprintf(w, "<tr><td>%s</td><td>%s<br><span class=muted>%s</span></td></tr>",
				html.EscapeString(avsys.Name(fn, n)), strings.Join(names, ", "), html.EscapeString(what))
		}
		// moving units: offer one more system than in use
		top := order[len(order)-1] + 1
		for _, u := range units {
			cur := avsys.Number(prof, u, fn)
			var btns string
			for n := 1; n <= min(top, cockpit.MaxSystem); n++ {
				e := cockpit.Edit{Op: "system", Panel: u.Name(), Function: fn, System: n}
				btns += editButton(avsys.Name(fn, n), cur == n, e) + " "
			}
			fmt.Fprintf(w, "<tr><td>%s is</td><td>%s</td></tr>", html.EscapeString(u.Name()), btns)
		}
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
