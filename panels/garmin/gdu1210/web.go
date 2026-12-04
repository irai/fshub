package gdu1210

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"strconv"
	"sync"

	"github.com/irai/fshub/panels/webscreen"
)

//go:embed index.html
var indexHTML []byte

// Handler serves the panel's browser page: the screen in a bezel with the
// two dual concentric knobs. URLs are relative, so it can be mounted under
// any prefix.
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
		img := p.DrawScaled(s)
		enc.Serve(w, r, img, s) // keeps only the PNG
		p.Recycle(img)
	})
	mux.HandleFunc("/screen.js", webscreen.ServeScript)
	mux.HandleFunc("/touch", webscreen.Action(func(r *http.Request) {
		if v, ok := webscreen.Ints(r, "x", "y"); ok {
			p.Touch(v[0], v[1])
		}
	}))
	// voice messages and tones after a sequence number, for the page to
	// play (alerts.go)
	mux.HandleFunc("/aural", func(w http.ResponseWriter, r *http.Request) {
		after, _ := strconv.Atoi(r.URL.Query().Get("after"))
		p.mu.Lock()
		msgs, seq := p.aural.since(after), p.aural.seq
		p.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(struct {
			Seq  int     `json:"seq"`
			Msgs []aural `json:"msgs"`
		}{seq, msgs})
	})
	mux.HandleFunc("/key", webscreen.Action(func(r *http.Request) { p.Key(r.URL.Query().Get("name"), false) }))
	mux.HandleFunc("/knob", webscreen.Action(func(r *http.Request) {
		if v, ok := webscreen.Ints(r, "n"); ok {
			p.Knob(r.URL.Query().Get("name"), v[0])
		}
	}))
	return mux
}

// webState is the lazily built handler.
type webState struct {
	webOnce sync.Once
	web     http.Handler
}
