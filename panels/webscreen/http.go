package webscreen

import (
	"net/http"
	"strconv"
)

// Post wraps h so it only accepts POST: a panel page's key, knob and touch
// endpoints change the unit, so a GET (a prefetch, a crawler) must not.
func Post(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		h(w, r)
	}
}

// Action is Post for an endpoint with nothing to answer: it runs fn and
// replies 204 No Content.
func Action(fn func(*http.Request)) http.HandlerFunc {
	return Post(func(w http.ResponseWriter, r *http.Request) {
		fn(r)
		w.WriteHeader(http.StatusNoContent)
	})
}

// Ints parses the named query parameters as integers. ok is false when one
// is missing or not a number.
func Ints(r *http.Request, names ...string) (v []int, ok bool) {
	out := make([]int, len(names))
	for i, n := range names {
		x, err := strconv.Atoi(r.URL.Query().Get(n))
		if err != nil {
			return nil, false
		}
		out[i] = x
	}
	return out, true
}
