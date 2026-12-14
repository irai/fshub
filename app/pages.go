package app

import (
	"bytes"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/face"
)

// The instance's pages are split by how often they are used:
//
//   - Flight (/) is for every flight: the simulator or the demo aircraft,
//     this host's panels to open, close and turn off, the panels that can
//     be added here, and the panels on other hosts.
//   - Setup (/setup) is set once, when the cockpit is built: how the panels
//     work together, each panel's display, services, hardware, terrain,
//     this host's screen and aircraft profiles.
//   - Status (/status) is for finding faults: the bus, the instances, the
//     load on the simulator, this host's memory, and stopping fshub.
//
// Panels are listed by group (panels.Groups), so a cockpit with many panels
// stays easy to read, and a filter box finds one by name.

// pageTab is one tab of the pages' top bar.
type pageTab struct{ path, title string }

var pageTabs = []pageTab{{"/", "Flight"}, {"/setup", "Setup"}, {"/status", "Status"}}

// filterMin is the number of panel types from which the Flight page has a
// filter box.
const filterMin = 10

// writeTop writes the head of a page with the top bar: the tabs, with the
// one at path marked, and this host's name and role.
func (a *App) writeTop(w io.Writer, path, title string) {
	fmt.Fprint(w, pageHead(title))
	fmt.Fprint(w, `<header class=top><div class=in><a class=brand href="/">fshub</a><nav class=tabs>`)
	for _, t := range pageTabs {
		cur := ""
		if t.path == path {
			cur = ` class=on aria-current=page`
		}
		fmt.Fprintf(w, `<a href="%s"%s>%s</a>`, t.path, cur, t.title)
	}
	role, _ := a.Instance.Role()
	fmt.Fprintf(w, `</nav><span class=who>%s <span class=tag>%s</span></span></div></header><main>`,
		html.EscapeString(a.host()), html.EscapeString(role.String()))
}

const pageEnd = "</main></body></html>"

// redirectBack answers a form with a redirect to the page that sent it,
// one of the tabs, else the Flight page. frag is the form's part of the
// Setup page ("#terrain"), added only when going back there: a setting
// such as "screen only" is also on the Flight page, which has no such
// anchor.
func redirectBack(w http.ResponseWriter, r *http.Request, frag string) {
	to := "/"
	if u, err := url.Parse(r.Referer()); err == nil && u.Host == r.Host {
		for _, t := range pageTabs {
			if u.Path == t.path {
				to = t.path
			}
		}
	}
	if to != "/setup" {
		frag = ""
	}
	http.Redirect(w, r, to+frag, http.StatusSeeOther)
}

// peerPage is the URL of another instance's Flight page, or "".
func (a *App) peerPage(id uint64) (string, bool) {
	if h := a.peerWeb(id); h != "" {
		return "http://" + h + "/", true
	}
	return "", false
}

// byGroup sorts panel types into their groups, in panels.Groups order,
// each by title. Empty groups are left out.
func byGroup(list []panels.Info) [][]panels.Info {
	m := map[string][]panels.Info{}
	for _, i := range list {
		m[i.GroupOf()] = append(m[i.GroupOf()], i)
	}
	var out [][]panels.Info
	for _, g := range panels.Groups {
		l := m[g]
		if len(l) == 0 {
			continue
		}
		sort.Slice(l, func(i, j int) bool { return l[i].Title < l[j].Title })
		out = append(out, l)
	}
	return out
}

// filterKey is what the filter box matches a panel type on: its title, its
// group and the names of its running panels.
func filterKey(i panels.Info, names []string) string {
	return html.EscapeString(strings.ToLower(i.Title + " " + i.GroupOf() + " " + strings.Join(names, " ")))
}

// flightPage is the page for every flight (/).
func (a *App) flightPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	a.writeTop(w, "/", "fshub")
	for _, n := range a.BridgeNotes() {
		fmt.Fprintf(w, "<p class=note>%s</p>", html.EscapeString(n))
	}
	a.simBox(w)

	var on, off []panels.Info
	for _, i := range panels.List() {
		if !i.User || !i.Viewable() {
			continue // services are set up on the Setup page
		}
		if a.Enabled(i.Type) || a.keyOfType(i.Type) != "" {
			on = append(on, i)
		} else {
			off = append(off, i)
		}
	}
	fmt.Fprintf(w, `<div class=bar><h2>Panels on %s</h2>`, html.EscapeString(a.host()))
	if len(on)+len(off) >= filterMin {
		fmt.Fprint(w, `<input type=search id=filter placeholder="Find a panel" aria-label="Find a panel" oninput="fshubFilter(this.value)">`)
	}
	fmt.Fprint(w, `</div>`)
	if len(on) == 0 {
		fmt.Fprint(w, `<p class=muted>No panel runs here yet. Open one below: it starts, and stays on across restarts until you turn it off.</p>`)
	}
	wins := a.windowsFor(r)
	// each group is a band of its own, its panels across it
	for _, g := range byGroup(on) {
		fmt.Fprintf(w, `<section class="box grp"><h3>%s</h3><div class=cards>`, html.EscapeString(g[0].GroupOf()))
		for _, i := range g {
			a.panelCard(w, i, wins)
		}
		fmt.Fprint(w, `</div></section>`)
	}
	addBox(w, off, len(on) == 0)
	a.elsewhereBox(w)
	fmt.Fprint(w, pageEnd)
}

// simBox says what the cockpit flies: the simulator this instance is
// connected to, the gateway that is, or nothing, with the demo aircraft's
// switch.
func (a *App) simBox(w io.Writer) {
	in := a.Instance
	fmt.Fprint(w, `<section class="box sim">`)
	connected := true
	if s, ok := a.gatewaySim(); ok {
		fmt.Fprintf(w, `<div class=state>Connected to %s</div>`, html.EscapeString(s.Name()))
		if t := aircraftTitle(s); t != "" {
			fmt.Fprintf(w, `<div class=big>%s</div>`, html.EscapeString(t))
		}
		if p := a.profileInUse(); p != "" {
			fmt.Fprintf(w, `<div class=muted>Aircraft profile: %s</div>`, html.EscapeString(p))
		}
	} else if gw := in.GatewayID(); gw != 0 && gw != in.ID() {
		host := "another host"
		for _, p := range in.Peers() {
			if p.ID == gw {
				host = p.Host
			}
		}
		link := html.EscapeString(host)
		if u, ok := a.peerPage(gw); ok {
			link = fmt.Sprintf(`<a href="%s">%s</a>`, u, link)
		}
		fmt.Fprintf(w, `<div class=state>Simulator on %s</div><div class=muted>The gateway there is connected to it. Its page shows the aircraft.</div>`, link)
	} else {
		connected = false
		fmt.Fprint(w, `<div class="state wait">No simulator</div><div class=muted>Start MSFS or X-Plane on any host in the cockpit and fshub connects to it. To try the panels without one, fly the demo aircraft.</div>`)
	}
	switch {
	case a.DemoOn():
		fmt.Fprint(w, `<div class=acts><span class=muted>Demo aircraft on: it flies while no simulator runs, from the flight test panel.</span><form method=post action="/demo?on=0"><button>Turn the demo off</button></form></div>`)
	case !connected:
		fmt.Fprint(w, `<div class=acts><form method=post action="/demo?on=1"><button class=primary>Fly the demo aircraft</button></form></div>`)
	}
	fmt.Fprint(w, `</section>`)
}

// panelCard is one panel type that is on here. Its title, with a light for
// whether it runs, is what the eye finds first and opens the panel; one
// quiet line under it gives its bus names, its state and, for a panel with
// a bezel, the "no bezel" tick (also on the Setup page, but it is what
// fits a panel to a case or a hardware bezel, so it belongs by the panel).
// Open is the one coloured button; the other actions are plain text, and
// turning the panel off is set apart at the end. With wins (this computer,
// with windows) Open opens its window, and its page is a second choice.
func (a *App) panelCard(w io.Writer, i panels.Info, wins bool) {
	names := a.namesOfType(i.Type)
	running := a.keyOfType(i.Type) != ""
	wins = wins && i.Screen
	win := wins && a.windowOpen(i.Type)
	state, led := "", "ok"
	switch {
	case !running:
		state, led = "not running: see the log", "bad" // a start error
	case len(names) == 0:
		state, led = "starting", "wait"
	case win:
		state = "in a window"
	}
	sub := html.EscapeString(strings.Join(names, ", "))
	if state != "" {
		if sub != "" {
			sub += " &middot; "
		}
		sub += fmt.Sprintf(`<span class=%s>%s</span>`, led, state)
	}
	fmt.Fprintf(w, `<div class=card data-name="%s"><a class=t href="/open/%s"><span class="led %s"></span>%s</a><div class=sub><span>%s</span>`,
		filterKey(i, names), i.Type, led, html.EscapeString(i.Title), sub)
	if i.Screen && face.Has(i.Type) {
		fmt.Fprint(w, screenOnlyTick(i.Type, !a.Controls(i.Type)))
	}
	fmt.Fprintf(w, `</div><div class=acts><a class="btn open" href="/open/%s">Open</a>`, i.Type)
	if wins {
		fmt.Fprintf(w, `<a class=lnk href="/open/%s?in=browser">In browser</a>`, i.Type)
		if win {
			fmt.Fprintf(w, `<form method=post action="/window?type=%s&amp;on=0"><button class=lnk>Close window</button></form>`, i.Type)
		}
	}
	fmt.Fprintf(w, `<form method=post action="/enable?type=%s&amp;on=0" class=end><button class="lnk off" title="Stop this panel. It stays off, across restarts, until you open it again.">Turn off</button></form></div></div>`, i.Type)
}

// addBox lists the panel types that are off here, by group. Opening one
// starts it; "turn on" starts it without opening it, for a host whose
// panels are seen elsewhere. It is folded away once panels run, since a
// cockpit is built once and then flown many times.
func addBox(w io.Writer, off []panels.Info, open bool) {
	if len(off) == 0 {
		return
	}
	o := ""
	if open {
		o = " open"
	}
	fmt.Fprintf(w, `<details class=box id=add%s><summary><h2>Add a panel</h2> <span class=muted>%d more</span></summary>`, o, len(off))
	fmt.Fprint(w, `<p class=muted>A panel starts here when you open it, and then stays on, across restarts, until you turn it off.</p><div class=groups>`)
	for _, g := range byGroup(off) {
		fmt.Fprintf(w, `<div class=grp><h3>%s</h3><ul class=avail>`, html.EscapeString(g[0].GroupOf()))
		for _, i := range g {
			fmt.Fprintf(w, `<li data-name="%s"><a href="/open/%s">%s</a><form method=post action="/enable?type=%s&amp;on=1"><button class=quiet title="Start it here without opening it">turn on</button></form></li>`,
				filterKey(i, nil), i.Type, html.EscapeString(i.Title), i.Type)
		}
		fmt.Fprint(w, `</ul></div>`)
	}
	fmt.Fprint(w, `</div></details>`)
}

// elsewhereBox lists the panels on other hosts, by host, with a link to
// each host's page, where they are opened and turned off.
func (a *App) elsewhereBox(w io.Writer) {
	type host struct {
		name, id string
		inst     uint64
		panels   []string
	}
	hosts := map[uint64]*host{}
	for _, p := range a.Instance.Directory().List() {
		if p.Local || p.Desc == nil || p.HasRole(cockpit.Role) {
			continue
		}
		if k := p.Desc.Kind; k == bus.KindSim || k == bus.KindAdapter {
			continue
		}
		h := hosts[p.Instance]
		if h == nil {
			h = &host{name: p.Host, inst: p.Instance}
			hosts[p.Instance] = h
		}
		h.panels = append(h.panels, modelName(p))
	}
	if len(hosts) == 0 {
		return
	}
	var list []*host
	for _, h := range hosts {
		sort.Strings(h.panels)
		list = append(list, h)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].name < list[j].name })
	fmt.Fprint(w, `<h2>Panels on other hosts</h2><p class=muted>Each host opens and turns off its own panels, on its own page.</p><div class=cards>`)
	for _, h := range list {
		name := html.EscapeString(h.name)
		if u, ok := a.peerPage(h.inst); ok {
			name = fmt.Sprintf(`<a href="%s">%s</a>`, u, name)
		}
		fmt.Fprintf(w, `<div class=card data-name="%s"><div class=head><span class=t>%s</span></div><div>`,
			html.EscapeString(strings.ToLower(h.name+" "+strings.Join(h.panels, " "))), name)
		for _, p := range h.panels {
			fmt.Fprintf(w, `<b class=tag>%s</b> `, html.EscapeString(p))
		}
		fmt.Fprint(w, `</div></div>`)
	}
	fmt.Fprint(w, `</div>`)
}

// setupSection is one part of the Setup page. write writes nothing when
// the part does not apply here.
type setupSection struct {
	id, title string
	write     func(io.Writer)
}

// setupPage is the page of settings made once (/setup), each part in its
// own box, with links to them at the top.
func (a *App) setupPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	a.writeTop(w, "/setup", "fshub setup")
	fmt.Fprint(w, `<h1>Setup</h1><p class=muted>Settings made once, when you build the cockpit. Each change is kept across restarts. Day to day, open and close panels on the <a href="/">Flight</a> page.</p>`)
	parts := []setupSection{
		{"cockpit", "Cockpit", a.cockpitSection},
		{"display", "Panel display", a.displaySection},
		{"services", "Services", a.servicesSection},
		{"realsimgear", "RealSimGear", a.realSimGearSection},
		{"terrain", "Terrain", a.terrainSection},
		{"screen", "This host's screen", a.mirrorSection},
		{"aircraft", "Aircraft profiles", a.aircraftSection},
	}
	var bodies []*bytes.Buffer
	fmt.Fprint(w, `<nav class=jump>`)
	for _, p := range parts {
		var b bytes.Buffer
		p.write(&b)
		bodies = append(bodies, &b)
		if b.Len() > 0 {
			fmt.Fprintf(w, `<a href="#%s">%s</a>`, p.id, html.EscapeString(p.title))
		}
	}
	fmt.Fprint(w, `</nav>`)
	for i, p := range parts {
		if bodies[i].Len() > 0 {
			fmt.Fprintf(w, `<section class=box id=%s>`, p.id)
			bodies[i].WriteTo(w)
			fmt.Fprint(w, `</section>`)
		}
	}
	fmt.Fprint(w, pageEnd)
}

// displaySection is the "screen only" tick of each panel type with a
// bezel, by group, whether it runs or not.
func (a *App) displaySection(w io.Writer) {
	var list []panels.Info
	for _, i := range panels.List() {
		if i.User && i.Screen && face.Has(i.Type) {
			list = append(list, i)
		}
	}
	if len(list) == 0 {
		return
	}
	fmt.Fprint(w, `<h2>Panel display</h2><p class=muted>No bezel draws a panel's screen alone, without its bezel's keys and knobs, in its window and its browser page: for a display behind a hardware bezel.</p><table>`)
	for _, g := range byGroup(list) {
		fmt.Fprintf(w, `<tr><th colspan=2>%s</th></tr>`, html.EscapeString(g[0].GroupOf()))
		for _, i := range g {
			fmt.Fprintf(w, `<tr><td>%s</td><td>%s</td></tr>`, html.EscapeString(i.Title), screenOnlyTick(i.Type, !a.Controls(i.Type)))
		}
	}
	fmt.Fprint(w, `</table>`)
}

// screenOnlyTick is the "screen only" tick of a panel type with a bezel:
// ticked, its window and browser page show the screen alone, without the
// bezel's keys and knobs, for a display in a case or behind a hardware
// bezel. It posts as soon as it changes.
func screenOnlyTick(typ string, on bool) string {
	checked := ""
	if on {
		checked = " checked"
	}
	return fmt.Sprintf(`<form method=post action="/screenonly?type=%s" class=tick><label title="the screen alone, without the bezel's keys and knobs, in the window and the browser (for a display in a case or behind a hardware bezel)"><input type=checkbox name=on value=1 onchange="this.form.submit()"%s> no bezel</label></form>`, typ, checked)
}

// servicesSection turns services on or off. They run only on the gateway,
// the instance connected to the simulator; elsewhere it links to it.
func (a *App) servicesSection(w io.Writer) {
	fmt.Fprint(w, "<h2>Services</h2>")
	in := a.Instance
	if !a.IsGateway() {
		fmt.Fprint(w, "<p class=muted>Services send the simulator's data to other programs. They run only on the gateway, the instance connected to the simulator.")
		if gw := in.GatewayID(); gw == 0 {
			fmt.Fprint(w, " No instance is connected to a simulator yet.")
		} else if u, ok := a.peerPage(gw); ok {
			fmt.Fprintf(w, ` Turn them on or off on <a href="%ssetup#services">the gateway's setup page</a>.`, u)
		}
		fmt.Fprint(w, "</p>")
		return
	}
	fmt.Fprint(w, "<p class=muted>Services send the simulator's data to other programs. They run on this instance because it is the gateway, connected to the simulator.</p><table>")
	var list []panels.Info
	for _, i := range panels.List() {
		if i.User && !i.Viewable() {
			list = append(list, i)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Title < list[j].Title })
	for _, i := range list {
		state, button, to, cls := "off", "turn on", "1", ""
		if a.Enabled(i.Type) {
			state, button, to, cls = "on", "turn off", "0", " class=quiet"
			if a.keyOfType(i.Type) == "" {
				state = "on, not running: see the log"
			}
		}
		fmt.Fprintf(w, `<tr><td>%s</td><td class=muted>%s</td><td class=r><form method=post action="/enable?type=%s&amp;on=%s"><button%s>%s</button></form></td></tr>`,
			html.EscapeString(i.Title), state, i.Type, to, cls, button)
	}
	fmt.Fprint(w, "</table>")
}

// statusPage is the page for finding faults (/status).
func (a *App) statusPage(w http.ResponseWriter, r *http.Request) {
	in := a.Instance
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	a.writeTop(w, "/status", "fshub status")
	fmt.Fprintf(w, "<h1>Status</h1><p class=muted>This instance: %s &middot; %s</p>", html.EscapeString(a.host()), html.EscapeString(in.Status()))

	local := map[bus.Addr]string{}
	for _, k := range in.LocalKeys() {
		if _, port, ok := in.Panel(k); ok {
			local[port.Addr()] = k
		}
	}
	wins := a.windowsFor(r)
	fmt.Fprint(w, `<section class=box><h2>On the bus</h2><p class=muted>Every panel in the cockpit, on every instance: software panels, hardware on USB, services and the simulator connection.</p>`)
	fmt.Fprint(w, "<table><tr><th>Panel</th><th>Type</th><th>Host</th><th>Roles</th><th></th></tr>")
	for _, p := range in.Directory().List() {
		typ, roles := "?", ""
		if p.Desc != nil {
			typ = p.Desc.Type
			roles = strings.Join(p.Desc.Roles, ", ")
		}
		link := ""
		if k, ok := local[p.Addr]; ok && p.Local {
			if info, ok := panels.Lookup(typ); ok && info.Viewable() {
				link = fmt.Sprintf(`<a href="/panel/%s/">open</a>`, k)
				if info.Screen && wins {
					link = fmt.Sprintf(`<a href="/open/%s">open</a> &middot; <a href="/panel/%s/">in browser</a>`, info.Type, k)
				}
			}
		} else if u, ok := a.peerPage(p.Instance); ok {
			link = fmt.Sprintf(`<a href="%sstatus">on %s</a>`, u, html.EscapeString(p.Host))
		}
		state := ""
		if !p.Confirmed {
			state = " <span class=muted>(joining)</span>"
		}
		fmt.Fprintf(w, "<tr><td>%s%s</td><td>%s</td><td>%s</td><td class=muted>%s</td><td>%s</td></tr>",
			html.EscapeString(modelName(p)), state, html.EscapeString(typ), html.EscapeString(p.Host), html.EscapeString(roles), link)
	}
	fmt.Fprint(w, "</table></section>")

	fmt.Fprint(w, "<section class=box><h2>Instances</h2><table><tr><th>Host</th><th>App</th><th>Protocol</th><th>Role</th></tr>")
	for _, p := range in.Peers() {
		fmt.Fprintf(w, "<tr><td>%s</td><td>%s</td><td>%d.%d</td><td>%s</td></tr>", html.EscapeString(p.Host), html.EscapeString(p.App), p.ProtoMajor, p.ProtoMinor, p.Role)
	}
	fmt.Fprint(w, "</table></section>")
	for _, f := range []func(io.Writer){a.simLinkSection, a.dataSection, a.stopSection} {
		var b bytes.Buffer
		f(&b)
		if b.Len() > 0 {
			fmt.Fprint(w, "<section class=box>")
			b.WriteTo(w)
			fmt.Fprint(w, "</section>")
		}
	}
	fmt.Fprint(w, pageEnd)
}

// pageHead is the head of every page: the style and the scripts.
func pageHead(title string) string {
	return `<!doctype html><html lang=en><head><meta charset=utf-8><meta name=viewport content="width=device-width,initial-scale=1"><title>` + title + `</title>
<style>` + pageStyle + `</style>` + pageScript + `</head><body>`
}

const pageStyle = `:root{--bg:#0e1014;--box:#161920;--line:#262b35;--text:#dde1e8;--muted:#8b93a3;--accent:#6cc4ff;--ok:#4cd07d;--warn:#f0b44c;--bad:#f06a6a}
*{box-sizing:border-box}
body{font:15px/1.45 system-ui,sans-serif;margin:0;background:var(--bg);color:var(--text)}
main{max-width:1100px;margin:0 auto;padding:12px 20px 60px}
a{color:var(--accent);text-decoration:none}a:hover{text-decoration:underline}
h1{font-size:22px;margin:18px 0 4px}h2{font-size:17px;margin:26px 0 10px}h3{margin:18px 0 8px;font-size:13px;font-weight:600;text-transform:uppercase;letter-spacing:.06em;color:var(--muted)}
.muted{color:var(--muted)}.r{text-align:right}
.note{border-left:3px solid var(--warn);padding:8px 12px;background:#221d10;border-radius:4px}
table{border-collapse:collapse;width:100%}
td,th{padding:6px 10px;border-bottom:1px solid var(--line);text-align:left;vertical-align:middle}th{font-weight:600;color:var(--muted)}
form{display:inline;margin:0}
button,.btn{font:inherit;font-size:14px;color:var(--text);background:#222733;border:1px solid #323a49;border-radius:8px;padding:5px 12px;cursor:pointer;display:inline-block;line-height:1.3}
button:hover,.btn:hover{border-color:var(--accent);text-decoration:none}
button.primary,.btn.primary{background:var(--accent);border-color:var(--accent);color:#06121c;font-weight:600}
button.quiet{background:none;border-color:transparent;color:var(--muted)}button.quiet:hover{color:var(--text);border-color:#323a49}
button.danger{color:var(--bad);border-color:#5a2a2a;background:#2a1717}
input[type=search],select{font:inherit;color:var(--text);background:#0b0d11;border:1px solid #323a49;border-radius:8px;padding:5px 10px}
header.top{position:sticky;top:0;z-index:5;background:#0a0c10f0;border-bottom:1px solid var(--line)}
header.top .in{max-width:1100px;margin:0 auto;padding:8px 20px;display:flex;align-items:center;gap:18px;flex-wrap:wrap}
.brand{font-weight:700;color:var(--text);letter-spacing:.03em}
nav.tabs{display:flex;gap:2px}nav.tabs a{padding:6px 14px;border-radius:8px;color:var(--muted)}nav.tabs a:hover{color:var(--text);text-decoration:none}nav.tabs a.on{background:var(--box);color:var(--text)}
.who{margin-left:auto;color:var(--muted);font-size:13px}
.tag{display:inline-block;font-size:12px;font-weight:600;padding:1px 8px;border-radius:999px;background:#232835;color:var(--muted)}
.box{background:var(--box);border:1px solid var(--line);border-radius:12px;padding:2px 18px 16px;margin:16px 0}
.box>h2:first-child{margin-top:16px}
details.box>summary{cursor:pointer;list-style:none;display:flex;align-items:baseline;gap:10px}details.box>summary::-webkit-details-marker{display:none}
details.box>summary h2{margin:14px 0}details.box>summary::before{content:"\25B8";color:var(--muted)}details.box[open]>summary::before{content:"\25BE"}
.bar{display:flex;align-items:center;gap:16px;flex-wrap:wrap}.bar input{margin-left:auto;min-width:220px}
.cards{display:grid;grid-template-columns:repeat(auto-fill,minmax(240px,1fr));gap:10px}
.box.grp{padding:2px 14px 14px;margin:12px 0}.box.grp>h3{margin:12px 2px 10px}
.grp .card{background:#1c2029;border-color:transparent;gap:6px;padding:12px 14px 10px}.grp .card:hover{border-color:#2f3644}
.card a.t{color:var(--text);font-weight:600;font-size:15px;line-height:1.3}.card a.t:hover{color:var(--accent);text-decoration:none}
.led{display:inline-block;width:8px;height:8px;border-radius:50%;margin-right:8px;vertical-align:2px;background:var(--ok)}.led.wait{background:var(--warn)}.led.bad{background:var(--bad)}
.sub{display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:12.5px;color:var(--muted);min-height:20px}
.sub .bad{color:var(--bad)}.sub .wait{color:var(--warn)}
.btn.open{background:#6cc4ff1f;border-color:transparent;color:var(--accent);font-weight:600;padding:4px 14px}.btn.open:hover{background:#6cc4ff33}
button.lnk,a.lnk{background:none;border:0;padding:4px 2px;font:inherit;font-size:13px;color:var(--muted);cursor:pointer}button.lnk:hover,a.lnk:hover{color:var(--text);text-decoration:none}
.acts .end{margin-left:auto}button.lnk.off:hover{color:var(--bad)}
.card{background:var(--box);border:1px solid var(--line);border-radius:12px;padding:12px 14px;display:flex;flex-direction:column;gap:8px}
.card .head{display:flex;flex-wrap:wrap;align-items:center;gap:6px}.card .t{font-weight:600;margin-right:auto}
.acts{display:flex;gap:8px;flex-wrap:wrap;align-items:center;margin-top:auto}
.tick{font-size:13px;color:var(--muted)}.tick label{cursor:pointer}.tick input{vertical-align:-2px;margin:0 4px 0 0}
.state{font-size:13px;color:var(--muted)}.state::before{content:"";display:inline-block;width:8px;height:8px;border-radius:50%;margin-right:7px;background:var(--ok);vertical-align:1px}
.state.wait::before{background:var(--warn)}.state.bad{color:var(--bad)}.state.bad::before{background:var(--bad)}
.sim{display:flex;flex-direction:column;gap:6px;padding:14px 18px}.sim .state{font-size:14px;color:var(--text)}.sim .big{font-size:18px;font-weight:600}
.groups{display:grid;grid-template-columns:repeat(auto-fill,minmax(250px,1fr));gap:4px 24px}
ul.avail{list-style:none;margin:0;padding:0}ul.avail li{display:flex;align-items:center;justify-content:space-between;gap:8px;padding:3px 0;border-bottom:1px solid var(--line)}
nav.jump{display:flex;flex-wrap:wrap;gap:6px;margin:12px 0}nav.jump a{padding:3px 10px;border:1px solid var(--line);border-radius:999px;font-size:13px}
[hidden]{display:none!important}
.grid{width:auto}.grid th,.grid td+td{text-align:center;min-width:6em}.grid th{font-weight:normal}
.grid button{background:none;border:0;cursor:pointer;padding:4px}.dot{display:inline-block;width:12px;height:12px;border-radius:50%;border:2px solid #666;vertical-align:middle}
.dot.on{background:var(--accent);border-color:var(--accent)}.grid button:hover .dot{border-color:var(--accent)}
pre{background:#0b0d11;padding:10px;border-radius:8px;overflow:auto}`

// pageScript keeps the page where it was when a button posts a change (the
// server answers with a redirect to the page, which a browser would show
// from the top), keeps "Add a panel" open or folded as it was, and filters
// the panels by name. The position is kept for the page that sent the
// form only, and only once.
const pageScript = `<script>
addEventListener("submit", function () {
  try { sessionStorage.setItem("fshub.scroll", JSON.stringify({p: location.pathname, y: scrollY})) } catch (e) {}
}, true);
addEventListener("DOMContentLoaded", function () {
  try {
    var s = JSON.parse(sessionStorage.getItem("fshub.scroll") || "null");
    sessionStorage.removeItem("fshub.scroll");
    var d = document.getElementById("add"), o = sessionStorage.getItem("fshub.add");
    if (d) {
      if (o !== null) d.open = o === "1";
      d.addEventListener("toggle", function () { sessionStorage.setItem("fshub.add", d.open ? "1" : "0") });
    }
    if (s && s.p === location.pathname) scrollTo(0, s.y);
  } catch (e) {}
});
function fshubFilter(q) {
  q = q.trim().toLowerCase();
  document.querySelectorAll("[data-name]").forEach(function (e) { e.hidden = q !== "" && e.dataset.name.indexOf(q) < 0 });
  document.querySelectorAll(".grp").forEach(function (g) { g.hidden = !g.querySelector("[data-name]:not([hidden])") });
  var d = document.getElementById("add");
  if (d && q !== "") d.open = true;
}
</script>`
