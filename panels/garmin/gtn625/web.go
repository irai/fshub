package gtn625

import (
	_ "embed"
	"net/http"
	"strconv"

	"github.com/irai/fshub/gtn/unit"
	"github.com/irai/fshub/panels/webscreen"
)

//go:embed index.html
var indexHTML []byte

var knobs = map[string]unit.Knob{"Large": unit.Large, "Small": unit.Small, "Volume": unit.Volume}

// post wraps a handler so it only accepts POST.
func post(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		h(w, r)
	}
}

// ints parses the named query parameters.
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

// Handler serves the unit in a browser: the bezel page, the live screen and
// the key, knob, touch and drag endpoints. URLs are relative, so it can be
// mounted under any prefix. steer (may be nil) nudges a demo aircraft.
func Handler(u *unit.Unit, steer func(float64)) http.Handler {
	return HandlerPage(u, steer, indexHTML)
}

// HandlerPage is Handler with another bezel page: units of other models
// (the GNC 355) share the screen, key, knob, touch and drag endpoints.
func HandlerPage(u *unit.Unit, steer func(float64), page []byte) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	})
	// screen.png?s=N renders the screen at N device pixels per screen
	// pixel; a frame is sent only when the screen changed (webscreen).
	var enc webscreen.Encoder
	mux.HandleFunc("/screen.png", func(w http.ResponseWriter, r *http.Request) {
		s, _ := strconv.Atoi(r.URL.Query().Get("s"))
		enc.Serve(w, r, u.DrawScaled(s), s)
	})
	mux.HandleFunc("/screen.js", webscreen.ServeScript)
	mux.HandleFunc("/key", post(func(w http.ResponseWriter, r *http.Request) {
		k, ok := unit.ParseKey(r.URL.Query().Get("k"))
		if !ok {
			http.Error(w, "unknown key", http.StatusBadRequest)
			return
		}
		if r.URL.Query().Get("hold") == "1" {
			u.Hold(k)
		} else {
			u.Press(k)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("/knob", post(func(w http.ResponseWriter, r *http.Request) {
		k, ok := knobs[r.URL.Query().Get("k")]
		n, err := strconv.Atoi(r.URL.Query().Get("n"))
		if !ok || err != nil {
			http.Error(w, "bad knob", http.StatusBadRequest)
			return
		}
		u.Turn(k, n)
		w.WriteHeader(http.StatusNoContent)
	}))
	// touch?x=&y= is a tap at a screen pixel (unit.Size)
	mux.HandleFunc("/touch", post(func(w http.ResponseWriter, r *http.Request) {
		v, ok := ints(r, "x", "y")
		if !ok {
			http.Error(w, "bad touch", http.StatusBadRequest)
			return
		}
		u.Touch(v[0], v[1])
		w.WriteHeader(http.StatusNoContent)
	}))
	// drag?x=&y=&dx=&dy= is a finger at (x,y) that moved (dx,dy)
	mux.HandleFunc("/drag", post(func(w http.ResponseWriter, r *http.Request) {
		v, ok := ints(r, "x", "y", "dx", "dy")
		if !ok {
			http.Error(w, "bad drag", http.StatusBadRequest)
			return
		}
		u.Drag(v[0], v[1], v[2], v[3])
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("/steer", post(func(w http.ResponseWriter, r *http.Request) {
		d, err := strconv.ParseFloat(r.URL.Query().Get("d"), 64)
		if err != nil {
			http.Error(w, "bad steer", http.StatusBadRequest)
			return
		}
		if steer != nil {
			steer(d)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	return mux
}
