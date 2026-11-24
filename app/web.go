package app

import (
	"fmt"
	"html"
	"image/png"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels"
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
	mux.HandleFunc("/start", a.startPanel)
	mux.HandleFunc("/remove", a.removePanel)
	return mux
}

func (a *App) cockpitPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	in := a.Instance
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, pageHead("fshub cockpit"))
	fmt.Fprintf(w, "<h1>fshub cockpit</h1><p class=muted>This instance: %s &middot; %s</p>", html.EscapeString(a.host()), html.EscapeString(in.Status()))

	// Panels to look at: one click opens it, starting it on first open.
	list := panels.List()
	sort.Slice(list, func(i, j int) bool { return list[i].Title < list[j].Title })
	fmt.Fprint(w, "<h2>Open a panel</h2><ul class=open>")
	for _, i := range list {
		if i.User && i.Viewable() {
			note := ""
			if a.keyOfType(i.Type) != "" {
				note = " <span class=muted>(running)</span>"
			}
			fmt.Fprintf(w, `<li><a href="/open/%s">%s%s</a></li>`, i.Type, html.EscapeString(i.Title), note)
		}
	}
	fmt.Fprint(w, "</ul>")

	// instance id -> web address
	web := map[uint64]string{}
	for _, p := range in.Peers() {
		if h, _, err := net.SplitHostPort(p.Addr); err == nil {
			web[p.ID] = "http://" + net.JoinHostPort(h, strconv.Itoa(WebPort)) + "/"
		}
	}
	local := map[bus.Addr]string{}
	for _, k := range in.LocalKeys() {
		if _, port, ok := in.Panel(k); ok {
			local[port.Addr()] = k
		}
	}
	fmt.Fprint(w, "<h2>On the bus</h2><table><tr><th>Panel</th><th>Type</th><th>Host</th><th>Roles</th><th></th></tr>")
	for _, p := range in.Directory().List() {
		typ, roles := "?", ""
		if p.Desc != nil {
			typ = p.Desc.Type
			roles = strings.Join(p.Desc.Roles, ", ")
		}
		link := ""
		if k, ok := local[p.Addr]; ok && p.Local {
			if info, ok := panels.Lookup(typ); ok && info.User {
				if info.Viewable() {
					link = fmt.Sprintf(`<a href="/panel/%s/">open</a>`, k)
				}
				link += fmt.Sprintf(` <form method=post action="/remove?key=%s" style="display:inline"><button>stop</button></form>`, k)
			}
		} else if u, ok := web[p.Instance]; ok {
			link = fmt.Sprintf(`<a href="%s">on %s</a>`, u, html.EscapeString(p.Host))
		}
		state := ""
		if !p.Confirmed {
			state = " (joining)"
		}
		fmt.Fprintf(w, "<tr><td>%s%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>",
			html.EscapeString(p.Name()), state, html.EscapeString(typ), html.EscapeString(p.Host), html.EscapeString(roles), link)
	}
	fmt.Fprint(w, "</table>")
	// Background services (EFB output, X-Plane facade...): nothing to
	// look at, so they are started explicitly.
	fmt.Fprint(w, "<h2>Services on this instance</h2><table>")
	for _, i := range list {
		if !i.User || i.Viewable() {
			continue
		}
		action := fmt.Sprintf(`<form method=post action="/start?type=%s" style="display:inline"><button>start</button></form>`, i.Type)
		if k := a.keyOfType(i.Type); k != "" {
			action = "running"
		}
		fmt.Fprintf(w, "<tr><td>%s</td><td>%s</td></tr>", html.EscapeString(i.Title), action)
	}
	fmt.Fprint(w, "</table>")
	fmt.Fprint(w, "<h2>Instances</h2><table><tr><th>Host</th><th>App</th><th>Protocol</th><th>Role</th></tr>")
	for _, p := range in.Peers() {
		fmt.Fprintf(w, "<tr><td>%s</td><td>%s</td><td>%d.%d</td><td>%s</td></tr>", html.EscapeString(p.Host), html.EscapeString(p.App), p.ProtoMajor, p.ProtoMinor, p.Role)
	}
	fmt.Fprint(w, "</table></body></html>")
}

func (a *App) host() string {
	if a.Opts.Host != "" {
		return a.Opts.Host
	}
	return "this host"
}

// panelPage serves /panel/<key>/...: the panel's own page if it has one,
// else a generic screen page.
func (a *App) panelPage(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/panel/")
	key, sub, _ := strings.Cut(rest, "/")
	panel, _, found := a.Instance.Panel(key)
	if !found {
		http.NotFound(w, r)
		return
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
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		png.Encode(w, scr.Draw())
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

// openPanel serves /open/<type>: the panel's page, starting the panel if
// none of that type runs here yet.
func (a *App) openPanel(w http.ResponseWriter, r *http.Request) {
	key, err := a.OpenPanel(strings.TrimPrefix(r.URL.Path, "/open/"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	http.Redirect(w, r, "/panel/"+key+"/", http.StatusSeeOther)
}

// startPanel starts a background service panel.
func (a *App) startPanel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if _, err := a.OpenPanel(r.FormValue("type")); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *App) removePanel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	a.RemovePanel(r.URL.Query().Get("key"))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func pageHead(title string) string {
	return `<!doctype html><html><head><meta charset=utf-8><meta name=viewport content="width=device-width,initial-scale=1"><title>` + title + `</title>
<style>body{font:15px system-ui,sans-serif;margin:16px;background:#111;color:#ddd}a{color:#7cf}table{border-collapse:collapse}
td,th{padding:4px 10px;border-bottom:1px solid #333;text-align:left}.muted{color:#888}button{font:inherit}
ul.open{list-style:none;padding:0;display:flex;flex-wrap:wrap;gap:8px}ul.open a{display:block;padding:10px 14px;border:1px solid #444;border-radius:6px;text-decoration:none}</style></head><body>`
}

const genericScreen = `<!doctype html><html><head><meta charset=utf-8><title>panel</title>
<style>body{margin:0;background:#000}img{width:100vw;height:100vh;object-fit:contain}</style></head><body>
<img id=s src="screen.png"><script>
const s=document.getElementById('s');
setInterval(()=>{s.src='screen.png?'+Date.now()},200);
s.onclick=e=>{const r=s.getBoundingClientRect();fetch('touch?x='+Math.round((e.clientX-r.left)*s.naturalWidth/r.width)+'&y='+Math.round((e.clientY-r.top)*s.naturalHeight/r.height),{method:'POST'})};
</script></body></html>`
