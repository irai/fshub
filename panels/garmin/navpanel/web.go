package navpanel

import (
	"net/http"
	"strconv"

	"github.com/irai/fshub/gtn/unit"
	"github.com/irai/fshub/panels/webscreen"
)

// handler serves a gtn/unit navigator in a browser: the bezel page, the
// live screen and the key, knob, touch and drag endpoints. URLs are
// relative, so it can be mounted under any prefix.
func handler(u *unit.Unit, page []byte) http.Handler {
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
	mux.HandleFunc("/key", webscreen.Post(func(w http.ResponseWriter, r *http.Request) {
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
	mux.HandleFunc("/knob", webscreen.Post(func(w http.ResponseWriter, r *http.Request) {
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
	mux.HandleFunc("/touch", webscreen.Post(func(w http.ResponseWriter, r *http.Request) {
		v, ok := webscreen.Ints(r, "x", "y")
		if !ok {
			http.Error(w, "bad touch", http.StatusBadRequest)
			return
		}
		u.Touch(v[0], v[1])
		w.WriteHeader(http.StatusNoContent)
	}))
	// drag?x=&y=&dx=&dy= is a finger at (x,y) that moved (dx,dy)
	mux.HandleFunc("/drag", webscreen.Post(func(w http.ResponseWriter, r *http.Request) {
		v, ok := webscreen.Ints(r, "x", "y", "dx", "dy")
		if !ok {
			http.Error(w, "bad drag", http.StatusBadRequest)
			return
		}
		u.Drag(v[0], v[1], v[2], v[3])
		w.WriteHeader(http.StatusNoContent)
	}))
	return mux
}
