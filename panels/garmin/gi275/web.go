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
	mux.HandleFunc("/touch", post(func(r *http.Request) {
		if v, ok := ints(r, "x", "y"); ok {
			p.Touch(v[0], v[1])
		}
	}))
	mux.HandleFunc("/hold", post(func(r *http.Request) {
		if v, ok := ints(r, "x", "y"); ok {
			p.TouchHold(v[0], v[1])
		}
	}))
	mux.HandleFunc("/drag", post(func(r *http.Request) {
		if v, ok := ints(r, "x", "y", "dx", "dy"); ok {
			p.Drag(v[0], v[1], v[2], v[3])
		}
	}))
	mux.HandleFunc("/key", post(func(r *http.Request) {
		q := r.URL.Query()
		p.Key(q.Get("name"), q.Get("hold") == "1")
	}))
	mux.HandleFunc("/knob", post(func(r *http.Request) {
		if v, ok := ints(r, "n"); ok {
			p.Knob(r.URL.Query().Get("name"), v[0])
		}
	}))
	return mux
}

func post(fn func(*http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		fn(r)
		w.WriteHeader(http.StatusNoContent)
	}
}

func ints(r *http.Request, names ...string) ([]int, bool) {
	out := make([]int, len(names))
	for i, n := range names {
		v, err := strconv.Atoi(r.URL.Query().Get(n))
		if err != nil {
			return nil, false
		}
		out[i] = v
	}
	return out, true
}
