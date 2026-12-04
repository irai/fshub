package flightctl

import (
	_ "embed"
	"net/http"
	"strconv"

	"github.com/irai/fshub/panels/webscreen"
)

//go:embed index.html
var indexHTML []byte

// newHandler serves the panel in a browser: the page, the live screen and
// the touch, drag and wheel endpoints. URLs are relative, so it can be
// mounted under any prefix.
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
		if s < 1 || s > 4 {
			s = 1
		}
		enc.Serve(w, r, p.DrawScaled(s), s)
	})
	mux.HandleFunc("/screen.js", webscreen.ServeScript)
	// touch?x=&y= answers what was hit: "repeat" (keep sending while the
	// button is held), "drag" (follow with drag) or "once"/"none".
	mux.HandleFunc("/touch", webscreen.Post(func(w http.ResponseWriter, r *http.Request) {
		v, ok := webscreen.Ints(r, "x", "y")
		if !ok {
			http.Error(w, "bad touch", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte(p.touch(v[0], v[1]).String()))
	}))
	mux.HandleFunc("/drag", webscreen.Post(func(w http.ResponseWriter, r *http.Request) {
		v, ok := webscreen.Ints(r, "x", "y")
		if !ok {
			http.Error(w, "bad drag", http.StatusBadRequest)
			return
		}
		p.Drag(v[0], v[1], 0, 0)
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("/wheel", webscreen.Post(func(w http.ResponseWriter, r *http.Request) {
		v, ok := webscreen.Ints(r, "x", "y", "n")
		if !ok {
			http.Error(w, "bad wheel", http.StatusBadRequest)
			return
		}
		p.wheel(v[0], v[1], v[2])
		w.WriteHeader(http.StatusNoContent)
	}))
	return mux
}
