package main

import (
	_ "embed"
	"image/png"
	"net/http"
	"strconv"

	"github.com/irai/fshub/gns/unit"
)

//go:embed index.html
var indexHTML []byte

var knobs = map[string]unit.Knob{
	"LeftOuter": unit.LeftOuter, "LeftInner": unit.LeftInner,
	"RightOuter": unit.RightOuter, "RightInner": unit.RightInner,
}

// post wraps a handler so it only accepts POST. (go.mod targets Go 1.21,
// so the 1.22 method/wildcard ServeMux patterns are not available.)
func post(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		h(w, r)
	}
}

func newServer(u *unit.Unit, src Source) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})
	mux.HandleFunc("/screen.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		png.Encode(w, u.Draw())
	})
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
			switch k {
			case unit.KeyCOMFlip:
				src.Radio(true, 0, 0, true)
			case unit.KeyVLOCFlip:
				src.Radio(false, 0, 0, true)
			}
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
		if k == unit.LeftOuter || k == unit.LeftInner {
			src.Radio(u.Radios().ComSel, k, n, false)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("/steer", post(func(w http.ResponseWriter, r *http.Request) {
		d, err := strconv.ParseFloat(r.URL.Query().Get("d"), 64)
		if err != nil {
			http.Error(w, "bad steer", http.StatusBadRequest)
			return
		}
		src.Steer(d)
		w.WriteHeader(http.StatusNoContent)
	}))
	return mux
}
