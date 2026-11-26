package app

import (
	"fmt"
	"html"
	"net/http"
	"runtime"
	"sort"

	"github.com/irai/fshub/gns/navdb"
)

// dataSection shows what this host holds in memory: the process's memory
// use and the navigation data by source. On a Pi it answers whether this
// host can hold its own data or should ask another host for it
// (docs/network-architecture.md, "Data services").
func (a *App) dataSection(w http.ResponseWriter) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	fmt.Fprintf(w, "<h2>This host's data</h2><table><tr><td>Memory</td><td>%.0f MB in use, %.0f MB from the system</td></tr><tr><td>Goroutines</td><td>%d</td></tr>",
		float64(ms.HeapInuse)/(1<<20), float64(ms.Sys)/(1<<20), runtime.NumGoroutine())
	a.envLoad.mu.Lock()
	env := a.envLoad.env
	a.envLoad.mu.Unlock()
	if env != nil && env.DB != nil {
		counts := env.DB.CountBySource()
		var srcs []navdb.Source
		for s := range counts {
			srcs = append(srcs, s)
		}
		sort.Slice(srcs, func(i, j int) bool { return srcs[i] < srcs[j] })
		for _, s := range srcs {
			fmt.Fprintf(w, "<tr><td>Waypoints, %s</td><td>%d</td></tr>", html.EscapeString(s.String()), counts[s])
		}
	} else {
		fmt.Fprint(w, "<tr><td>Navigation data</td><td class=muted>not loaded: no navigator runs here</td></tr>")
	}
	fmt.Fprint(w, "</table>")
}
