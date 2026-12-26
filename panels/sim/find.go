package sim

import (
	"encoding/json"
	"log/slog"
	"math"
	"sort"
	"strings"
	"sync"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim/navcache"
)

// waypointIndex answers WAYPOINT_FIND: the world airport and waypoint lists
// in memory, sorted by ident. They come from the cache, and from the
// simulator once it has given them.
type waypointIndex struct {
	mu    sync.Mutex
	apts  []facility.ListAirport
	fixes []facility.ListWaypoint
}

func (x *waypointIndex) setAirports(l []facility.ListAirport) {
	less := func(i, j int) bool { return l[i].Ident < l[j].Ident }
	if !sort.SliceIsSorted(l, less) {
		sort.SliceStable(l, less)
	}
	x.mu.Lock()
	x.apts = l
	x.mu.Unlock()
}

func (x *waypointIndex) setWaypoints(l []facility.ListWaypoint) {
	less := func(i, j int) bool { return l[i].Ident < l[j].Ident }
	if !sort.SliceIsSorted(l, less) {
		sort.SliceStable(l, less)
	}
	x.mu.Lock()
	x.fixes = l
	x.mu.Unlock()
}

// load takes the lists of the cache.
func (x *waypointIndex) load(c *navcache.Store) {
	if b := c.AirportList(); b != nil {
		if l, err := navbus.DecodeAirportList(b); err == nil {
			x.setAirports(l)
		} else {
			slog.Warn("sim: navigation cache: airport list", "error", err)
		}
	}
	if b := c.WaypointList(); b != nil {
		if l, err := navbus.DecodeWaypointList(b); err == nil {
			x.setWaypoints(l)
		} else {
			slog.Warn("sim: navigation cache: waypoint list", "error", err)
		}
	}
}

// find returns the waypoints q asks for (navbus.FoundWaypoint). ok is false
// while there are no lists.
func (x *waypointIndex) find(q navbus.WaypointQuery) (out []navbus.FoundWaypoint, ok bool) {
	id := strings.ToUpper(strings.TrimSpace(q.Ident))
	out = []navbus.FoundWaypoint{}
	x.mu.Lock()
	apts, fixes := x.apts, x.fixes // never changed in place
	x.mu.Unlock()
	if len(apts) == 0 && len(fixes) == 0 {
		return nil, false
	}
	if id == "" {
		return out, true
	}
	apt := func(a facility.ListAirport) navbus.FoundWaypoint {
		return navbus.FoundWaypoint{Ident: a.Ident, Region: a.Region, Lat: a.Lat, Lon: a.Lon, ElevFt: math.Round(a.ElevFt), Airport: true}
	}
	fix := func(w facility.ListWaypoint) navbus.FoundWaypoint {
		return navbus.FoundWaypoint{Ident: w.Ident, Region: w.Region, Lat: w.Lat, Lon: w.Lon}
	}
	i := sort.Search(len(apts), func(i int) bool { return apts[i].Ident >= id })
	j := sort.Search(len(fixes), func(j int) bool { return fixes[j].Ident >= id })
	// the first of each that starts with id, for when none is exact
	var next []navbus.FoundWaypoint
	if i < len(apts) && strings.HasPrefix(apts[i].Ident, id) {
		next = append(next, apt(apts[i]))
	}
	if j < len(fixes) && strings.HasPrefix(fixes[j].Ident, id) {
		next = append(next, fix(fixes[j]))
	}
	for ; i < len(apts) && apts[i].Ident == id; i++ {
		out = append(out, apt(apts[i]))
	}
	for ; j < len(fixes) && fixes[j].Ident == id; j++ {
		out = append(out, fix(fixes[j]))
	}
	if len(out) == 0 {
		sort.SliceStable(next, func(a, b int) bool { return next[a].Ident < next[b].Ident })
		return append(out, next[:min(1, len(next))]...), true
	}
	here := geo.LatLon{Lat: q.Lat, Lon: q.Lon}
	sort.SliceStable(out, func(a, b int) bool {
		return geo.Distance(here, geo.LatLon{Lat: out[a].Lat, Lon: out[a].Lon}) < geo.Distance(here, geo.LatLon{Lat: out[b].Lat, Lon: out[b].Lon})
	})
	return out[:min(navbus.MaxFound, len(out))], true
}

// serve answers WAYPOINT_FIND.
func (x *waypointIndex) serve(c bus.Cmd) bus.Result {
	var q navbus.WaypointQuery
	if err := json.Unmarshal(c.Rec, &q); err != nil {
		return bus.Result{Status: labels.StatusError, Rec: []byte(err.Error())}
	}
	l, ok := x.find(q)
	if !ok {
		return bus.Result{Status: labels.StatusError, Rec: []byte("no waypoint lists yet")}
	}
	b, err := json.Marshal(l)
	if err != nil {
		return bus.Result{Status: labels.StatusError, Rec: []byte(err.Error())}
	}
	return bus.Result{Status: labels.StatusOK, Rec: b}
}
