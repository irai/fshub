package app

import (
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/sim"
)

// WebPort is the default HTTP port of every instance.
const WebPort = 8600

// Handler is the instance's web server: the Flight, Setup and Status pages
// (pages.go), each local panel's page, and the forms they post.
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", a.flightPage)
	mux.HandleFunc("/setup", a.setupPage)
	mux.HandleFunc("/status", a.statusPage)
	mux.HandleFunc("/open/", a.openPanel)
	mux.HandleFunc("/panel/", a.panelPage)
	mux.HandleFunc("/enable", a.enablePanel)
	mux.HandleFunc("/realsimgear", a.realSimGearSwitch)
	mux.HandleFunc("/terrain", a.terrainSetting)
	mux.HandleFunc("/demo", a.demoSwitch)
	mux.HandleFunc("/cockpit", a.cockpitEdit)
	mux.HandleFunc("/addr/", a.addrScreen)
	mux.HandleFunc("/mirror", a.mirrorSetting)
	mux.HandleFunc("/system", a.showSystem)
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
func (a *App) stopSection(w io.Writer) {
	fmt.Fprintf(w, `<h2>Stop fshub</h2><p class=muted>Stop fshub on %s. Its panels stop, and another instance takes over as the gateway if one can. To start it again, run fshub on this host.</p>`, html.EscapeString(a.host()))
	fmt.Fprint(w, `<form method=post action="/stop" onsubmit="return confirm('Stop fshub on this host?')"><button class=danger>Stop fshub</button></form>`)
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
	fmt.Fprintf(w, "<main><h1>fshub stopped</h1><p>fshub on %s is stopping. Run it again on that host to bring its panels back.</p></main></body></html>", html.EscapeString(a.host()))
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	time.AfterFunc(stopDelay, a.stop)
}

// simLinkSection shows fshub's load on the simulator: messages per second
// each way, and data updates per group. Only the gateway has it.
func (a *App) simLinkSection(w io.Writer) {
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

// panelPage serves /panel/<key>/...: the page of a panel that has its own
// (the instructor stations, which have no screen), else the browser page
// every panel with a screen shares (facepage.go).
func (a *App) panelPage(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/panel/")
	key, sub, slash := strings.Cut(rest, "/")
	panel, port, found := a.Instance.Panel(key)
	if !found {
		http.NotFound(w, r)
		return
	}
	if h, ok := panel.(interface{ Handler() http.Handler }); ok {
		http.StripPrefix("/panel/"+key, h.Handler()).ServeHTTP(w, r)
		return
	}
	if _, ok := panel.(bus.Screen); !ok {
		http.NotFound(w, r)
		return
	}
	if !slash {
		// relative URLs on the page need the trailing slash
		http.Redirect(w, r, "/panel/"+key+"/", http.StatusMovedPermanently)
		return
	}
	a.facePage(w, r, key, sub, port, a.webViewOf(key, a.asSeen(key, panel)))
}

// openPanel serves /open/<type>: the panel in a window on this computer
// when the request comes from it and the panel has a screen (back to the
// page it came from, with the window in front), else the panel's page; ?in=
// browser asks for the page. It starts the panel if none of that type
// runs here yet.
func (a *App) openPanel(w http.ResponseWriter, r *http.Request) {
	typ := strings.TrimPrefix(r.URL.Path, "/open/")
	if info, ok := panels.Lookup(typ); ok && info.Screen && r.URL.Query().Get("in") != "browser" && a.windowsFor(r) {
		err := a.OpenWindow(typ)
		if err == nil {
			redirectBack(w, r, "")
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

// realSimGearSection lists the RealSimGear units plugged into this host,
// each with its own switch. It is left out when there are none.
func (a *App) realSimGearSection(w io.Writer) {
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
	redirectBack(w, r, "")
}

// enablePanel turns a panel type on or off for this instance.
func (a *App) enablePanel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if err := a.PowerPanel(r.FormValue("type"), r.FormValue("on") == "1"); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	redirectBack(w, r, "")
}
