package app

import (
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/face"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/webscreen"
)

// WebPort is the default HTTP port of every instance.
const WebPort = 8600

// Handler is the instance's web server: the cockpit page (the panels to
// open, and every panel on the bus), each local panel's page, and
// starting or stopping panels.
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", a.cockpitPage)
	mux.HandleFunc("/open/", a.openPanel)
	mux.HandleFunc("/panel/", a.panelPage)
	mux.HandleFunc("/screen/", a.screenPage)
	mux.HandleFunc("/enable", a.enablePanel)
	mux.HandleFunc("/realsimgear", a.realSimGearSwitch)
	mux.HandleFunc("/terrain", a.terrainSetting)
	mux.HandleFunc("/demo", a.demoSwitch)
	mux.HandleFunc("/cockpit", a.cockpitEdit)
	mux.HandleFunc("/addr/", a.addrScreen)
	mux.HandleFunc("/mirror", a.mirrorSetting)
	mux.HandleFunc("/window", a.windowSetting)
	mux.HandleFunc("/screenonly", a.screenOnlySetting)
	mux.HandleFunc("/stop", a.stopApp)
	mux.HandleFunc("/aircraft", a.aircraftPage)
	mux.HandleFunc("/mcp", a.serveMCP)
	return mux
}

// stopDelay lets the "stopped" page reach the browser before the web
// server closes its connections.
const stopDelay = 300 * time.Millisecond

// stopSection is the button that stops this instance. The browser asks
// first, because the panels here go dark and only a restart on this host
// brings them back.
func (a *App) stopSection(w http.ResponseWriter) {
	fmt.Fprintf(w, `<h2>Stop fshub</h2><p class=muted>Stop fshub on %s. Its panels stop, and another instance takes over as the gateway if one can. To start it again, run fshub on this host.</p>`, html.EscapeString(a.host()))
	fmt.Fprint(w, `<form method=post action="/stop" onsubmit="return confirm('Stop fshub on this host?')"><button>stop fshub</button></form>`)
}

// stopApp stops this instance: it answers with a page saying so, then ends
// Run.
func (a *App) stopApp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if a.stop == nil {
		http.Error(w, "fshub: not running", http.StatusServiceUnavailable)
		return
	}
	a.Opts.Logger.Info("fshub: stopped from the cockpit page", "from", r.RemoteAddr)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, pageHead("fshub stopped"))
	fmt.Fprintf(w, "<h1>fshub stopped</h1><p>fshub on %s is stopping. Run it again on that host to bring its panels back.</p></body></html>", html.EscapeString(a.host()))
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	time.AfterFunc(stopDelay, a.stop)
}

// cockpitPage has three parts: the panels this instance runs (turned on
// or off here), the services (only on the gateway, the instance connected
// to the simulator), and every panel on the bus, which is read-only
// because each panel is turned on or off on its own instance.
func (a *App) cockpitPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	in := a.Instance
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, pageHead("fshub cockpit"))
	fmt.Fprintf(w, "<h1>fshub cockpit</h1><p class=muted>This instance: %s &middot; %s</p>", html.EscapeString(a.host()), html.EscapeString(in.Status()))
	for _, n := range a.BridgeNotes() {
		fmt.Fprintf(w, "<p class=note>%s</p>", html.EscapeString(n))
	}

	// instance id -> web address
	web := map[uint64]string{}
	for _, p := range in.Peers() {
		if h, _, err := net.SplitHostPort(p.Addr); err == nil {
			web[p.ID] = "http://" + net.JoinHostPort(h, strconv.Itoa(WebPort)) + "/"
		}
	}

	list := panels.List()
	sort.Slice(list, func(i, j int) bool { return list[i].Title < list[j].Title })
	fmt.Fprintf(w, "<h2>Panels on %s</h2>", html.EscapeString(a.host()))
	fmt.Fprint(w, "<p class=muted>A panel starts here when you open it, and then stays on, across restarts, until you turn it off.</p><table>")
	wins := a.windowsFor(r)
	for _, i := range list {
		if i.User && i.Viewable() {
			a.enableRow(w, i, a.keyOfType(i.Type) != "", wins)
		}
	}
	fmt.Fprint(w, "</table>")
	a.realSimGearSection(w)
	a.terrainSection(w)
	a.demoSection(w)

	a.cockpitSection(w)
	a.mirrorSection(w)
	a.simLinkSection(w)
	a.aircraftSection(w)
	a.dataSection(w)
	fmt.Fprint(w, "<h2>Services</h2>")
	if a.IsGateway() {
		fmt.Fprint(w, "<p class=muted>Services send the simulator's data to other programs. They run on this instance because it is the gateway, connected to the simulator.</p><table>")
		for _, i := range list {
			if i.User && !i.Viewable() {
				a.enableRow(w, i, a.keyOfType(i.Type) != "", false)
			}
		}
		fmt.Fprint(w, "</table>")
	} else {
		fmt.Fprint(w, "<p class=muted>Services run only on the gateway, the instance connected to the simulator.")
		if gw := in.GatewayID(); gw == 0 {
			fmt.Fprint(w, " No instance is connected to a simulator yet.")
		} else if u, ok := web[gw]; ok {
			fmt.Fprintf(w, ` Turn them on or off on <a href="%s">the gateway's page</a>.`, u)
		}
		fmt.Fprint(w, "</p>")
	}

	local := map[bus.Addr]string{}
	for _, k := range in.LocalKeys() {
		if _, port, ok := in.Panel(k); ok {
			local[port.Addr()] = k
		}
	}
	fmt.Fprint(w, "<h2>On the bus</h2><p class=muted>Every panel in the cockpit, on every instance: software panels, hardware on USB, services and the simulator connection.</p>")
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
		} else if u, ok := web[p.Instance]; ok {
			link = fmt.Sprintf(`<a href="%s">on %s</a>`, u, html.EscapeString(p.Host))
		}
		state := ""
		if !p.Confirmed {
			state = " (joining)"
		}
		fmt.Fprintf(w, "<tr><td>%s%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>",
			html.EscapeString(modelName(p)), state, html.EscapeString(typ), html.EscapeString(p.Host), html.EscapeString(roles), link)
	}
	fmt.Fprint(w, "</table>")
	fmt.Fprint(w, "<h2>Instances</h2><table><tr><th>Host</th><th>App</th><th>Protocol</th><th>Role</th></tr>")
	for _, p := range in.Peers() {
		fmt.Fprintf(w, "<tr><td>%s</td><td>%s</td><td>%d.%d</td><td>%s</td></tr>", html.EscapeString(p.Host), html.EscapeString(p.App), p.ProtoMajor, p.ProtoMinor, p.Role)
	}
	fmt.Fprint(w, "</table>")
	a.stopSection(w)
	fmt.Fprint(w, "</body></html>")
}

// simLinkSection shows fshub's load on the simulator: messages per second
// each way, and data updates per group. Only the gateway has it.
func (a *App) simLinkSection(w http.ResponseWriter) {
	p, _, ok := a.Instance.Panel(bus.SimPanelKey)
	if !ok {
		return
	}
	sp, ok := p.(*sim.Panel)
	if !ok {
		return
	}
	lr, ok := sp.LinkRates()
	if !ok {
		return
	}
	fmt.Fprintf(w, "<h2>Simulator link</h2><p class=muted>fshub's load on %s, over the last second.</p>", html.EscapeString(sp.Sim.Name()))
	fmt.Fprintf(w, "<table><tr><td>received</td><td>%.0f messages/s</td><td>%.1f KB/s</td></tr><tr><td>sent</td><td>%.0f messages/s</td><td>%.1f KB/s</td></tr></table>",
		lr.RxHz, lr.RxKBps, lr.TxHz, lr.TxKBps)
	var groups []string
	for g := range lr.Groups {
		groups = append(groups, g)
	}
	sort.Strings(groups)
	if len(groups) > 0 {
		fmt.Fprint(w, "<table><tr><th>Data group</th><th>Updates/s</th></tr>")
		for _, g := range groups {
			fmt.Fprintf(w, "<tr><td>%s</td><td>%.1f</td></tr>", html.EscapeString(g), lr.Groups[g])
		}
		fmt.Fprint(w, "</table>")
	}
}

func (a *App) host() string {
	if a.Opts.Host != "" {
		return a.Opts.Host
	}
	return "this host"
}

// panelPage serves /panel/<key>/...: the panel's own page if it has one,
// else a generic screen page. A panel with a bezel set to "screen only"
// gets the screen-only page instead of its own. Every reply says which in
// a header, so an open page reloads itself when the setting changes
// (webscreen.Script).
func (a *App) panelPage(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/panel/")
	key, sub, _ := strings.Cut(rest, "/")
	panel, port, found := a.Instance.Panel(key)
	if !found {
		http.NotFound(w, r)
		return
	}
	if typ := panel.Descriptor().Type; face.Has(typ) {
		only := !a.Controls(typ)
		w.Header().Set(webscreen.ViewHeader, strconv.FormatBool(only))
		if only && sub == "" {
			if !a.serveScreenOnly(w, key, panel, port, "/screen/"+key+"/") {
				http.NotFound(w, r)
			}
			return
		}
	}
	if h, ok := panel.(interface{ Handler() http.Handler }); ok {
		http.StripPrefix("/panel/"+key, h.Handler()).ServeHTTP(w, r)
		return
	}
	scr, ok := panel.(bus.Screen)
	if !ok {
		http.NotFound(w, r)
		return
	}
	switch sub {
	case "":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, genericScreen)
	case "screen.png":
		// one encoder per panel key, so each panel's last frame is kept
		enc, _ := a.screens.LoadOrStore(key, new(webscreen.Encoder))
		enc.(*webscreen.Encoder).Serve(w, r, scr.Draw(), 1)
	case "screen.js":
		webscreen.ServeScript(w, r)
	case "touch":
		if in, ok := panel.(bus.Input); ok && r.Method == http.MethodPost {
			x, _ := strconv.Atoi(r.URL.Query().Get("x"))
			y, _ := strconv.Atoi(r.URL.Query().Get("y"))
			in.Touch(x, y)
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

// openPanel serves /open/<type>: the panel in a window on this computer
// when the request comes from it and the panel has a screen (back to the
// cockpit page, with the window in front), else the panel's page; ?in=
// browser asks for the page. It starts the panel if none of that type
// runs here yet.
func (a *App) openPanel(w http.ResponseWriter, r *http.Request) {
	typ := strings.TrimPrefix(r.URL.Path, "/open/")
	if info, ok := panels.Lookup(typ); ok && info.Screen && r.URL.Query().Get("in") != "browser" && a.windowsFor(r) {
		err := a.OpenWindow(typ)
		if err == nil {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		a.Opts.Logger.Warn("fshub: panel window; opening it in the browser", "type", typ, "error", err)
	}
	key, err := a.OpenPanel(typ)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	http.Redirect(w, r, "/panel/"+key+"/", http.StatusSeeOther)
}

// enableRow writes one row of the panel or service table: its title (a
// link that opens it), on/off, and the switch. With wins (this computer,
// with windows) the title opens the panel in a window and "in browser"
// opens its page. A panel with a bezel has a "screen only" tick, which
// takes the bezel's keys and knobs off its window and its browser page.
func (a *App) enableRow(w http.ResponseWriter, i panels.Info, running, wins bool) {
	title := html.EscapeString(i.Title)
	wins = wins && i.Screen
	if i.Viewable() {
		// opening a panel starts it if it is off
		title = fmt.Sprintf(`<a href="/open/%s">%s</a>`, i.Type, title)
	}
	// the running panels' names, as the rest of the page shows them
	if ids := a.namesOfType(i.Type); len(ids) > 0 {
		title += " <b>" + html.EscapeString(strings.Join(ids, ", ")) + "</b>"
	}
	if i.Viewable() {
		if wins {
			title += fmt.Sprintf(` <a class=muted href="/open/%s?in=browser">in browser</a>`, i.Type)
		}
	}
	state, button, to := "off", "turn on", "1"
	if a.Enabled(i.Type) {
		state, button, to = "on", "turn off", "0"
		if !running {
			state = "on, not running" // a start error; see the log
		}
	}
	win := ""
	if i.Screen && face.Has(i.Type) {
		checked := ""
		if !a.Controls(i.Type) {
			checked = " checked"
		}
		win += fmt.Sprintf(` <form method=post action="/screenonly?type=%s" style="display:inline"><label title="the screen alone, without the bezel's keys and knobs, in the window and the browser (for a display behind a hardware bezel)"><input type=checkbox name=on value=1 onchange="this.form.submit()"%s> screen only</label></form>`, i.Type, checked)
	}
	if wins && a.windowOpen(i.Type) {
		win += fmt.Sprintf(` <form method=post action="/window?type=%s&amp;on=0" style="display:inline"><button>close window</button></form>`, i.Type)
	}
	fmt.Fprintf(w, `<tr><td>%s</td><td class=muted>%s</td><td><form method=post action="/enable?type=%s&amp;on=%s" style="display:inline"><button>%s</button></form>%s</td></tr>`,
		title, state, i.Type, to, button, win)
}

// realSimGearSection lists the RealSimGear units plugged into this host,
// each with its own switch. It is left out when there are none.
func (a *App) realSimGearSection(w http.ResponseWriter) {
	units := a.RealSimGearUnits()
	if len(units) == 0 {
		return
	}
	fmt.Fprint(w, "<h2>RealSimGear</h2><p class=muted>RealSimGear units plugged into this host. A unit that is on drives the matching navigator on the bus. Turn it off to leave its port to RealSimGear's own software.</p><table>")
	for _, u := range units {
		button, to := "turn on", "1"
		if a.RealSimGearEnabled(u.ID) {
			button, to = "turn off", "0"
		}
		detail := u.Port
		if u.ID != u.Port { // the USB serial number
			detail += " &middot; SN " + html.EscapeString(u.ID)
		}
		if u.Ident.Unit > 0 {
			detail += fmt.Sprintf(" &middot; unit %d", u.Ident.Unit)
		}
		fmt.Fprintf(w, `<tr><td>%s <span class=muted>%s</span></td><td class=muted>%s</td><td><form method=post action="/realsimgear?id=%s&amp;on=%s" style="display:inline"><button>%s</button></form></td></tr>`,
			html.EscapeString(u.Title()), detail, html.EscapeString(u.State), url.QueryEscape(u.ID), to, button)
	}
	fmt.Fprint(w, "</table>")
}

// realSimGearSwitch turns capture of one RealSimGear unit on or off.
func (a *App) realSimGearSwitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	id := r.FormValue("id")
	if id == "" {
		http.Error(w, "no unit id", http.StatusBadRequest)
		return
	}
	a.SetRealSimGear(id, r.FormValue("on") == "1")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// enablePanel turns a panel type on or off for this instance.
func (a *App) enablePanel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if err := a.SetEnabled(r.FormValue("type"), r.FormValue("on") == "1"); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func pageHead(title string) string {
	return `<!doctype html><html><head><meta charset=utf-8><meta name=viewport content="width=device-width,initial-scale=1"><title>` + title + `</title>
<style>body{font:15px system-ui,sans-serif;margin:16px;background:#111;color:#ddd}a{color:#7cf}table{border-collapse:collapse}
td,th{padding:4px 10px;border-bottom:1px solid #333;text-align:left}.muted{color:#888}.note{border-left:3px solid #fc6;padding:4px 10px;background:#221d10}button{font:inherit}
h3{margin:18px 0 6px;font-size:16px}.grid th,.grid td+td{text-align:center;min-width:6em}.grid th{font-weight:normal}
.grid button{background:none;border:0;cursor:pointer;padding:4px}.dot{display:inline-block;width:12px;height:12px;border-radius:50%;border:2px solid #666;vertical-align:middle}
.dot.on{background:#7cf;border-color:#7cf}.grid button:hover .dot{border-color:#7cf}</style>` + keepScroll + `</head><body>`
}

// keepScroll keeps the page where it was when a button posts a change:
// the server answers with a redirect to the page, which a browser would
// show from the top. The position is kept for the page that sent the form
// only, and only once.
const keepScroll = `<script>
addEventListener("submit", function () {
  try { sessionStorage.setItem("fshub.scroll", JSON.stringify({p: location.pathname, y: scrollY})) } catch (e) {}
}, true);
addEventListener("DOMContentLoaded", function () {
  try {
    var s = JSON.parse(sessionStorage.getItem("fshub.scroll") || "null");
    sessionStorage.removeItem("fshub.scroll");
    if (s && s.p === location.pathname) scrollTo(0, s.y);
  } catch (e) {}
});
</script>`

const genericScreen = `<!doctype html><html><head><meta charset=utf-8><title>panel</title>
<style>body{margin:0;background:#000}img{width:100vw;height:100vh;object-fit:contain}</style></head><body>
<img id=s><script src="screen.js"></script><script>
const s=document.getElementById('s');
let busy=false;
const refresh=()=>{if(busy)return;busy=true;fetchScreen(s,'screen.png',()=>{busy=false})};
refresh();setInterval(refresh,200);
s.onclick=e=>{const r=s.getBoundingClientRect();fetch('touch?x='+Math.round((e.clientX-r.left)*s.naturalWidth/r.width)+'&y='+Math.round((e.clientY-r.top)*s.naturalHeight/r.height),{method:'POST'})};
</script></body></html>`
