package gi275

import (
	_ "embed"
	"net/http"
	"strconv"
	"sync"

	"github.com/irai/fshub/panels/webscreen"
)

//go:embed index.html
var indexHTML []byte

// webState is the lazily built handler.
type webState struct {
	webOnce sync.Once
	web     http.Handler
}

// Handler serves the panel's browser page: the round screen in its bezel
// with the knob in the lower left corner. URLs are relative, so it can be
// mounted under any prefix.
func (p *Panel) Handler() http.Handler {
	p.webOnce.Do(func() { p.web = p.newHandler() })
	return p.web
}

func (p *Panel) newHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})
	var enc webscreen.Encoder
	mux.HandleFunc("/screen.png", func(w http.ResponseWriter, r *http.Request) {
		s, _ := strconv.Atoi(r.URL.Query().Get("s"))
		s = max(1, min(4, s))
		enc.Serve(w, r, p.DrawScaled(s), s)
	})
	mux.HandleFunc("/screen.js", webscreen.ServeScript)
	mux.HandleFunc("/touch", webscreen.Action(func(r *http.Request) {
		if v, ok := webscreen.Ints(r, "x", "y"); ok {
			p.Touch(v[0], v[1])
		}
	}))
	mux.HandleFunc("/hold", webscreen.Action(func(r *http.Request) {
		if v, ok := webscreen.Ints(r, "x", "y"); ok {
			p.TouchHold(v[0], v[1])
		}
	}))
	mux.HandleFunc("/drag", webscreen.Action(func(r *http.Request) {
		if v, ok := webscreen.Ints(r, "x", "y", "dx", "dy"); ok {
			p.Drag(v[0], v[1], v[2], v[3])
		}
	}))
	mux.HandleFunc("/key", webscreen.Action(func(r *http.Request) {
		q := r.URL.Query()
		p.Key(q.Get("name"), q.Get("hold") == "1")
	}))
	mux.HandleFunc("/knob", webscreen.Action(func(r *http.Request) {
		if v, ok := webscreen.Ints(r, "n"); ok {
			p.Knob(r.URL.Query().Get("name"), v[0])
		}
	}))
	return mux
}
