// Package instructor is the instructor station (IOS#n): a browser page
// that shows every instance and panel on the bus with the labels each one
// publishes and their status, and injects failures with FAIL commands
// (Failure Warning or No Computed Data per label, or the whole panel).
// Receivers show the failure as they would a real one (red X, flags).
package instructor

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels"
)

// Type is the panel type name.
const Type = "fshub.instructor"

func init() {
	panels.Register(panels.Info{Type: Type, Title: "Instructor station (failures)", User: true, Page: true,
		New: func(panels.Config) (bus.Panel, error) { return New(), nil }})
}

// Panel is the instructor station.
type Panel struct {
	mu     sync.Mutex
	port   bus.Port
	ctx    context.Context
	failed map[[2]uint16]uint8 // {addr, label} -> status we set
}

// New returns an instructor station.
func New() *Panel { return &Panel{failed: map[[2]uint16]uint8{}} }

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSoftware)
	d.Impl = "fshub instructor station"
	d.Roles = []string{"instructor"}
	return d
}

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	p.mu.Lock()
	p.port, p.ctx = port, ctx
	p.mu.Unlock()
	<-ctx.Done()
	return nil
}

// Fail sets the status of a label (0 = all) of the panel at addr.
func (p *Panel) Fail(addr bus.Addr, l labels.Label, st bus.Status) error {
	p.mu.Lock()
	port, ctx := p.port, p.ctx
	p.mu.Unlock()
	if port == nil {
		return bus.ErrNotReady
	}
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, err := port.Command(cctx, bus.To(addr), labels.CmdFail, labels.FailCmd{Label: uint16(l), Status: uint8(st)}.Append(nil))
	if err == nil {
		p.mu.Lock()
		k := [2]uint16{uint16(addr), uint16(l)}
		if st == bus.Normal {
			delete(p.failed, k)
		} else {
			p.failed[k] = uint8(st)
		}
		p.mu.Unlock()
	}
	return err
}

var statusName = map[bus.Status]string{bus.Normal: "normal", bus.NoComputedData: "NCD", bus.FunctionalTest: "test", bus.FailureWarning: "FAIL"}

// Handler serves the instructor page.
func (p *Panel) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", p.page)
	mux.HandleFunc("/fail", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		a, _ := strconv.Atoi(r.FormValue("addr"))
		l, _ := strconv.ParseUint(r.FormValue("label"), 0, 16)
		st, _ := strconv.Atoi(r.FormValue("status"))
		if err := p.Fail(bus.Addr(a), labels.Label(l), bus.Status(st)); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		http.Redirect(w, r, "./", http.StatusSeeOther)
	})
	return mux
}

func (p *Panel) page(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	port := p.port
	failed := map[[2]uint16]uint8{}
	for k, v := range p.failed {
		failed[k] = v
	}
	p.mu.Unlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, `<!doctype html><html><head><meta charset=utf-8><meta name=viewport content="width=device-width,initial-scale=1">
<meta http-equiv=refresh content=3><title>Instructor station</title><style>body{font:14px system-ui,sans-serif;margin:16px;background:#111;color:#ddd}
table{border-collapse:collapse;margin-bottom:18px}td,th{padding:3px 8px;border-bottom:1px solid #333;text-align:left}
.fail{color:#f55;font-weight:bold}.ncd{color:#fb3}.ok{color:#5d5}button{font:inherit}form{display:inline}</style></head><body><h1>Instructor station</h1>`)
	if port == nil {
		fmt.Fprint(w, "<p>Joining the bus...</p></body></html>")
		return
	}
	btn := func(addr bus.Addr, l labels.Label, st bus.Status, text string) string {
		return fmt.Sprintf(`<form method=post action="fail"><input type=hidden name=addr value=%d><input type=hidden name=label value=%d><input type=hidden name=status value=%d><button>%s</button></form>`, addr, l, st, text)
	}
	list := port.Directory().List()
	sort.Slice(list, func(i, j int) bool { return list[i].Name() < list[j].Name() })
	for _, pi := range list {
		if pi.Desc == nil || !pi.Confirmed {
			continue
		}
		fmt.Fprintf(w, "<h2>%s <small>%s on %s</small></h2>", html.EscapeString(pi.Name()), html.EscapeString(pi.Desc.Type), html.EscapeString(pi.Host))
		if len(pi.Desc.Publishes) == 0 {
			fmt.Fprint(w, "<p>Publishes no data.</p>")
			continue
		}
		fmt.Fprintf(w, "<p>Whole panel: %s %s</p>", btn(pi.Addr, 0, bus.FailureWarning, "fail all"), btn(pi.Addr, 0, bus.Normal, "restore all"))
		fmt.Fprint(w, "<table><tr><th>Label</th><th>Status</th><th>Age</th><th></th></tr>")
		for _, lr := range pi.Desc.Publishes {
			name := labels.Info(lr.Label).Name
			stText, cls, age := "no data", "ncd", ""
			if s, ok := port.Latest(lr.Label, pi.Addr); ok {
				stText = statusName[s.Status]
				cls = map[bus.Status]string{bus.Normal: "ok", bus.FailureWarning: "fail"}[s.Status]
				if cls == "" {
					cls = "ncd"
				}
				age = time.Since(s.At).Round(100 * time.Millisecond).String()
			}
			mark := ""
			if _, ok := failed[[2]uint16{uint16(pi.Addr), uint16(lr.Label)}]; ok {
				mark = " (injected)"
			}
			fmt.Fprintf(w, `<tr><td>%s</td><td class=%s>%s%s</td><td>%s</td><td>%s %s %s</td></tr>`, name, cls, stText, mark, age,
				btn(pi.Addr, lr.Label, bus.FailureWarning, "fail"), btn(pi.Addr, lr.Label, bus.NoComputedData, "no data"), btn(pi.Addr, lr.Label, bus.Normal, "restore"))
		}
		fmt.Fprint(w, "</table>")
	}
	fmt.Fprint(w, "</body></html>")
}
