package app

import (
	"fmt"
	"html"
	"net/http"
	"sort"
	"strings"

	"github.com/irai/fshub/bus"
)

// WebPort is the default HTTP port of every instance.
const WebPort = 8600

// Handler is the instance's web server: the pages of its panels, for a
// device that can't run fshub, their screens for other hosts, and the MCP
// endpoint. Nothing is turned on, off or set from a browser: that is the
// system screen's (system.go, settings.go).
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", a.indexPage)
	mux.HandleFunc("/panel/", a.panelPage)
	mux.HandleFunc("/addr/", a.addrScreen)
	mux.HandleFunc("/system", a.showSystem)
	mux.HandleFunc("/mcp", a.serveMCP)
	return mux
}

// indexPage links to the pages of the panels that are on here, and to the
// other hosts.
func (a *App) indexPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, indexHead, html.EscapeString(a.host()))
	n := 0
	for _, i := range viewablePanels() {
		for _, k := range a.keysOfType(i.Type) {
			fmt.Fprintf(w, `<a class=p href="/panel/%s/">%s</a>`, html.EscapeString(k), html.EscapeString(shortTitle(i.Title)))
			n++
		}
	}
	if n == 0 {
		fmt.Fprint(w, "<p>No panel is on here.</p>")
	}
	fmt.Fprint(w, "<p>Turn panels on and off, and change settings, in the fshub window on any computer running fshub.</p>")
	peers := a.Instance.Peers()
	sort.Slice(peers, func(i, j int) bool { return peers[i].Host < peers[j].Host })
	head := "<h2>Other hosts</h2>"
	for _, p := range peers {
		if web := a.peerWeb(p.ID); web != "" {
			fmt.Fprintf(w, `%s<a class=p href="http://%s/">%s</a>`, head, html.EscapeString(web), html.EscapeString(p.Host))
			head = ""
		}
	}
	fmt.Fprint(w, "</main></body></html>")
}

const indexHead = `<!doctype html><html lang=en><head><meta charset=utf-8><meta name=viewport content="width=device-width,initial-scale=1"><title>fshub</title>
<style>body{font:16px/1.5 system-ui,sans-serif;margin:0;background:#101214;color:#f3f4f2}main{max-width:560px;margin:0 auto;padding:16px 20px 40px}
h1{font-size:20px}h2{font-size:16px;margin-top:28px}p{color:#a9b0b7}
a.p{display:block;padding:12px 14px;margin:8px 0;background:#1c2024;border-radius:8px;color:#f3f4f2;text-decoration:none}a.p:hover{background:#2a2f35}</style>
</head><body><main><h1>Panels on %s</h1>`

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
