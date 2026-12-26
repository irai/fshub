package sim

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/fnv"
	"log/slog"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/simnav"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim/navcache"
)

// Procs serves PROC_FETCH: airport and navaid facility records from the
// simulator's navigation database (a facility.Source). Each answer is stored as an
// object of the sim panel ("fac/..."), which the navigator fetches and
// turns into procedures with its own waypoint data (gns/simnav).
//
// With a Cache, the gateway keeps the navigation database on disk
// (navcache) and answers from it, whatever simulator is connected, so
// navigators on any host have the same airports, fixes and procedures and
// never know where they came from. A simulator that has facility records
// (a facility.Source) keeps the cache in step: every answer goes into it,
// and a background crawl fetches the rest, nearest the aircraft first, and
// fetches it all again when the simulator's database changes. A simulator
// that has none (X-Plane, the demo aircraft) leaves the cache as it is.
//
// It also serves WAYPOINT_FIND, one ident looked up in the world lists while
// a pilot spells it (find.go).
type Procs struct {
	// Cache is the gateway's copy of the simulator's navigation database,
	// or nil for none (Hooks.NavCache fills it in).
	Cache *navcache.Store
}

// AirportLister is a simulator that lists every airport it has (MSFS 2024).
type AirportLister = facility.Lister

// Crawl pacing. A fetch holds the simulator's facility channel, so the
// pause is what lets a pilot's own request in between two of the crawl's.
var (
	crawlPause = 100 * time.Millisecond
	// crawlRetry is the wait after the simulator fails to answer, and
	// crawlTries how often one airport is tried before it is left for the
	// next connection.
	crawlRetry = 30 * time.Second
	crawlTries = 3
	// crawlTimeout is how long the crawl waits for one answer.
	crawlTimeout = 10 * time.Second
)

// source is where facility records come from: the simulator when it answers
// facility requests (live), else the cache when it has data (the demo
// aircraft, or X-Plane, which gives fshub no facility records), else nil.
// Under X-Plane the navigators so fly the procedures MSFS last gave; the
// X-Plane CIFP files stay their fallback for an airport the cache lacks.
func (pr Procs) source(p *Panel) (src facility.Source, live bool) {
	if s, ok := p.Sim.(facility.Source); ok {
		return s, true
	}
	if pr.Cache != nil && pr.Cache.Len() > 0 {
		return pr.Cache, false
	}
	return nil, false
}

func gzipJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if err := json.NewEncoder(zw).Encode(v); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// serveAirportList puts the simulator's world airport list on the bus as
// the object navbus.FacAirportList (gzipped JSON), once per connection, so
// navigators on any host can spell any airport the simulator has, and
// keeps it in the cache. It returns the list, sorted by ident; nil when the
// simulator gave none.
func (pr Procs) serveAirportList(ctx context.Context, l AirportLister, port bus.Port) []facility.ListAirport {
	start := time.Now()
	list, err := l.AllAirports(time.Minute)
	if err != nil {
		slog.Warn("sim: simulator airport list", "error", err)
		return nil
	}
	// in a fixed order, so the same database gives the same bytes and mark
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Ident != b.Ident {
			return a.Ident < b.Ident
		}
		if a.Lat != b.Lat {
			return a.Lat < b.Lat
		}
		return a.Lon < b.Lon
	})
	b, err := gzipJSON(list)
	if err != nil || ctx.Err() != nil {
		return nil
	}
	port.Objects().Put(navbus.FacAirportList, navbus.FacSchema, b)
	if pr.Cache != nil {
		if err := pr.Cache.SetAirportList(b); err != nil {
			slog.Warn("sim: navigation cache", "error", err)
		}
	}
	slog.Info("sim: simulator airport list", "airports", len(list), "bytes", len(b), "took", time.Since(start).Round(time.Millisecond))
	return list
}

// serveWaypointList puts the simulator's world waypoint list on the bus as
// the object navbus.FacWaypointList (gzipped JSON), once per connection, so
// navigators on any host have the enroute fixes of the simulator's AIRAC
// cycle, and keeps it in the cache. It returns the list, sorted.
func (pr Procs) serveWaypointList(ctx context.Context, l facility.WaypointLister, port bus.Port) []facility.ListWaypoint {
	start := time.Now()
	list, err := l.AllWaypoints(2 * time.Minute)
	if err != nil {
		slog.Warn("sim: simulator waypoint list", "error", err)
		return nil
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Ident != b.Ident {
			return a.Ident < b.Ident
		}
		if a.Lat != b.Lat {
			return a.Lat < b.Lat
		}
		return a.Lon < b.Lon
	})
	b, err := gzipJSON(list)
	if err != nil || ctx.Err() != nil {
		return nil
	}
	port.Objects().Put(navbus.FacWaypointList, navbus.FacSchema, b)
	if pr.Cache != nil {
		if err := pr.Cache.SetWaypointList(b); err != nil {
			slog.Warn("sim: navigation cache", "error", err)
		}
	}
	slog.Info("sim: simulator waypoint list", "waypoints", len(list), "bytes", len(b), "took", time.Since(start).Round(time.Millisecond))
	return list
}

// serveNavaidList puts the simulator's world navaid list on the bus as the
// object navbus.FacNavaidList (gzipped JSON), once per connection, and keeps
// it in the cache.
func (pr Procs) serveNavaidList(ctx context.Context, l facility.NavaidLister, port bus.Port) {
	start := time.Now()
	list, err := l.AllNavaids(time.Minute)
	if err != nil {
		slog.Warn("sim: simulator navaid list", "error", err)
		return
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Ident != b.Ident {
			return a.Ident < b.Ident
		}
		if a.Type != b.Type {
			return a.Type < b.Type
		}
		if a.Lat != b.Lat {
			return a.Lat < b.Lat
		}
		return a.Lon < b.Lon
	})
	b, err := gzipJSON(list)
	if err != nil || ctx.Err() != nil {
		return
	}
	port.Objects().Put(navbus.FacNavaidList, navbus.FacSchema, b)
	if pr.Cache != nil {
		if err := pr.Cache.SetNavaidList(b); err != nil {
			slog.Warn("sim: navigation cache", "error", err)
		}
	}
	slog.Info("sim: simulator navaid list", "navaids", len(list), "bytes", len(b), "took", time.Since(start).Round(time.Millisecond))
}

// generation marks the simulator's navigation database: a hash of its
// world airport and waypoint lists, which an AIRAC update or a new scenery
// package changes. The simulator states no cycle, so this is how the cache
// sees an update. It is 0 when the simulator gave no list (MSFS 2020); the
// cache then goes by the AIRAC dates alone.
func generation(apts []facility.ListAirport, wpts []facility.ListWaypoint) uint64 {
	if len(apts) == 0 && len(wpts) == 0 {
		return 0
	}
	h := fnv.New64a()
	var b [16]byte
	pos := func(ident string, lat, lon float64) {
		h.Write([]byte(ident))
		binary.LittleEndian.PutUint64(b[:], uint64(int64(lat*1e5)))
		binary.LittleEndian.PutUint64(b[8:], uint64(int64(lon*1e5)))
		h.Write(b[:])
	}
	for _, a := range apts {
		pos(a.Ident, a.Lat, a.Lon)
	}
	h.Write([]byte{0})
	for _, w := range wpts {
		pos(w.Ident, w.Lat, w.Lon)
	}
	if g := h.Sum64(); g != 0 {
		return g
	}
	return 1
}

// Describe implements Extension.
func (Procs) Describe(d *bus.Descriptor) {
	d.Accepts = append(d.Accepts, labels.CmdProcFetch, labels.CmdWaypointFind)
	d.Owns = append(d.Owns, bus.ObjectSchema{Name: "fac/*", Min: navbus.FacSchema, Max: navbus.FacSchema})
	d.Caps = append(d.Caps, navbus.CapProcs)
}

// DescribeSim implements SimDescriber: procedures only from a simulator
// that answers facility requests, the airport list only from one that
// lists its airports; or each of them from the cache with a simulator that
// has none (X-Plane, the demo aircraft).
func (pr Procs) DescribeSim(p *Panel, d *bus.Descriptor) {
	d.Accepts = append(d.Accepts, labels.CmdProcFetch, labels.CmdWaypointFind)
	d.Owns = append(d.Owns, bus.ObjectSchema{Name: "fac/*", Min: navbus.FacSchema, Max: navbus.FacSchema})
	src, live := pr.source(p)
	if src != nil {
		d.Caps = append(d.Caps, navbus.CapProcs)
	}
	cached := src != nil && !live
	if _, ok := p.Sim.(facility.Lister); ok || cached && pr.Cache.HasAirportList() {
		d.Caps = append(d.Caps, CapAirportList)
	}
	if _, ok := p.Sim.(facility.WaypointLister); ok || cached && pr.Cache.HasWaypointList() {
		d.Caps = append(d.Caps, CapWaypointList)
	}
	if _, ok := p.Sim.(facility.NavaidLister); ok || cached && pr.Cache.HasNavaidList() {
		d.Caps = append(d.Caps, CapNavaidList)
	}
}

// Run implements Extension.
func (pr Procs) Run(ctx context.Context, p *Panel, port bus.Port) {
	src, live := pr.source(p)
	var gen atomic.Uint64 // the simulator's database, once its lists are in
	var index waypointIndex
	port.Serve(labels.CmdWaypointFind, index.serve)
	if pr.Cache != nil && !live {
		go index.load(pr.Cache) // about a second for the whole world
	}
	switch {
	case live:
		go func() {
			if pr.Cache != nil {
				index.load(pr.Cache) // until the simulator has given its lists
			}
			// one list at a time: each opens its own connection to the simulator
			var apts []facility.ListAirport
			var wpts []facility.ListWaypoint
			if l, ok := p.Sim.(AirportLister); ok {
				if apts = pr.serveAirportList(ctx, l, port); apts != nil {
					index.setAirports(apts)
				}
			}
			if wl, ok := p.Sim.(facility.WaypointLister); ok {
				if wpts = pr.serveWaypointList(ctx, wl, port); wpts != nil {
					index.setWaypoints(wpts)
				}
			}
			if nl, ok := p.Sim.(facility.NavaidLister); ok {
				pr.serveNavaidList(ctx, nl, port)
			}
			if pr.Cache != nil && ctx.Err() == nil {
				g := generation(apts, wpts)
				gen.Store(g)
				pr.crawl(ctx, p, src, apts, g)
			}
		}()
	case src != nil:
		// no simulator: the lists as the simulator last gave them
		if b := pr.Cache.AirportList(); b != nil {
			port.Objects().Put(navbus.FacAirportList, navbus.FacSchema, b)
		}
		if b := pr.Cache.WaypointList(); b != nil {
			port.Objects().Put(navbus.FacWaypointList, navbus.FacSchema, b)
		}
		if b := pr.Cache.NavaidList(); b != nil {
			port.Objects().Put(navbus.FacNavaidList, navbus.FacSchema, b)
		}
		slog.Info("sim: navigation data from the cache", "airports", pr.Cache.Len())
	}
	port.Serve(labels.CmdProcFetch, func(c bus.Cmd) bus.Result {
		if src == nil {
			return bus.Result{Status: labels.StatusUnsupported}
		}
		q := labels.DecodeText(c.Rec).Text
		var name string
		var v any
		var err error
		if strings.HasPrefix(q, "NAV:") {
			parts := strings.SplitN(q, ":", 3)
			region := ""
			if len(parts) == 3 {
				region = parts[2]
			}
			name = navbus.FacNavaidPrefix + parts[1] + "/" + region
			v, err = pr.navaid(src, live, parts[1], region, gen.Load())
		} else {
			name = navbus.FacAirportPrefix + strings.ToUpper(q)
			v, err = pr.airport(src, live, strings.ToUpper(q), gen.Load())
		}
		if errors.Is(err, facility.ErrNotFound) {
			return bus.Result{Status: labels.StatusError, Rec: []byte(navbus.NotFound)}
		}
		if err != nil {
			return bus.Result{Status: labels.StatusError, Rec: []byte(err.Error())}
		}
		b, err := json.Marshal(v)
		if err != nil {
			return bus.Result{Status: labels.StatusError}
		}
		port.Objects().Put(name, navbus.FacSchema, b)
		return bus.Result{Status: labels.StatusOK, Rec: []byte(name)}
	})
	<-ctx.Done()
}

// airport answers a navigator's request, the same way whatever the
// simulator: from the cache when its record is up to date, else from a
// simulator that has facility records. That answer goes into the cache, an
// airport the simulator does not have leaves it, and when the simulator
// does not answer the cache's older copy is given.
func (pr Procs) airport(src facility.Source, live bool, ident string, gen uint64) (*facility.Airport, error) {
	if live && pr.Cache != nil && pr.Cache.AirportFresh(ident, gen, navdb.CycleAt(time.Now()).Effective()) {
		if c, err := pr.Cache.AirportFacility(ident, 0); err == nil {
			return c, nil
		}
	}
	fa, err := src.AirportFacility(ident, 5*time.Second)
	if !live || pr.Cache == nil {
		return fa, err
	}
	switch {
	case err == nil:
		pr.cacheErr(pr.Cache.PutAirport(fa, gen, time.Now()))
	case errors.Is(err, facility.ErrNotFound):
		pr.cacheErr(pr.Cache.DeleteAirport(ident))
	default:
		if c, cerr := pr.Cache.AirportFacility(ident, 0); cerr == nil {
			return c, nil
		}
	}
	return fa, err
}

// navaid is airport for a navaid.
func (pr Procs) navaid(src facility.Source, live bool, ident, region string, gen uint64) (*facility.Navaid, error) {
	if live && pr.Cache != nil && pr.Cache.NavaidFresh(ident, region, gen, navdb.CycleAt(time.Now()).Effective()) {
		if c, err := pr.Cache.NavaidFacility(ident, region, 0); err == nil {
			return c, nil
		}
	}
	fn, err := src.NavaidFacility(ident, region, 5*time.Second)
	if !live || pr.Cache == nil {
		return fn, err
	}
	switch {
	case err == nil:
		pr.cacheErr(pr.Cache.PutNavaid(ident, region, fn, gen, time.Now()))
	case errors.Is(err, facility.ErrNotFound):
		pr.cacheErr(pr.Cache.DeleteNavaid(ident, region))
	default:
		if c, cerr := pr.Cache.NavaidFacility(ident, region, 0); cerr == nil {
			return c, nil
		}
	}
	return fn, err
}

// cacheErrAt rate-limits the log of a cache that can't be written (a full
// disk): once a minute.
var cacheErrAt atomic.Int64

func (Procs) cacheErr(err error) {
	if err == nil {
		return
	}
	now := time.Now().Unix()
	if last := cacheErrAt.Load(); now-last >= 60 && cacheErrAt.CompareAndSwap(last, now) {
		slog.Warn("sim: navigation cache", "error", err)
	}
}

// crawl brings the cache up to date with the simulator's database while the
// simulator is connected: it fetches every airport the cache lacks or has
// from an earlier database, nearest the aircraft first, and removes the
// airports the simulator no longer lists. An airport is up to date when it
// was fetched from this database (gen) in the current AIRAC cycle, so the
// whole cache is fetched again when the lists change and at each cycle.
// What is fetched is kept as it goes, so a crawl cut short carries on at
// the next connection.
//
// apts is the simulator's airport list; without one (MSFS 2020) only the
// airports already in the cache are refreshed.
func (pr Procs) crawl(ctx context.Context, p *Panel, src facility.Source, apts []facility.ListAirport, gen uint64) {
	c := pr.Cache
	since := navdb.CycleAt(time.Now()).Effective()
	type item struct {
		ident string
		dist  float64
	}
	var todo []item
	if len(apts) > 0 {
		listed := make(map[string]bool, len(apts))
		ci := p.Sim.GetCoreInstruments()
		here := geo.LatLon{Lat: ci.Latitude, Lon: ci.Longitude}
		for _, a := range apts {
			id := strings.ToUpper(a.Ident)
			if listed[id] {
				continue
			}
			listed[id] = true
			if !c.AirportFresh(id, gen, since) {
				todo = append(todo, item{id, geo.Distance(here, geo.LatLon{Lat: a.Lat, Lon: a.Lon})})
			}
		}
		removed := 0
		for _, id := range c.AirportIdents() {
			if !listed[id] {
				pr.cacheErr(c.DeleteAirport(id))
				removed++
			}
		}
		if removed > 0 {
			slog.Info("sim: navigation cache: airports the simulator no longer has", "removed", removed)
		}
		sort.SliceStable(todo, func(i, j int) bool { return todo[i].dist < todo[j].dist })
	} else {
		for _, id := range c.AirportIdents() {
			if !c.AirportFresh(id, gen, since) {
				todo = append(todo, item{ident: id})
			}
		}
	}
	if len(todo) == 0 {
		slog.Info("sim: navigation cache is up to date", "airports", c.Len())
		return
	}
	slog.Info("sim: navigation cache: fetching from the simulator", "airports", len(todo), "cached", c.Len())
	start := time.Now()
	sleep := func(d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d):
			return true
		}
	}
	done, skipped := 0, 0
	for i, it := range todo {
		ok := false
		for try := 0; try < crawlTries && !ok; try++ {
			if ctx.Err() != nil {
				return
			}
			err := pr.crawlAirport(src, it.ident, gen, since)
			if ok = err == nil; !ok && !sleep(crawlRetry) {
				return
			}
		}
		if ok {
			done++
		} else {
			skipped++ // left for the next connection
		}
		if (i+1)%2000 == 0 {
			slog.Info("sim: navigation cache: fetching", "done", i+1, "of", len(todo))
		}
		if !sleep(crawlPause) {
			return
		}
	}
	slog.Info("sim: navigation cache fetched", "airports", done, "skipped", skipped, "cached", c.Len(),
		"took", time.Since(start).Round(time.Second))
}

// crawlAirport fetches one airport and the navaids of its approaches into
// the cache. It returns an error only when the simulator did not answer.
func (pr Procs) crawlAirport(src facility.Source, ident string, gen uint64, since time.Time) error {
	c := pr.Cache
	now := time.Now()
	fa, err := src.AirportFacility(ident, crawlTimeout)
	if errors.Is(err, facility.ErrNotFound) {
		pr.cacheErr(c.MarkAirportMissing(ident, gen, now))
		return nil
	}
	if err != nil {
		return err
	}
	pr.cacheErr(c.PutAirport(fa, gen, now))
	asked := map[string]bool{}
	for _, a := range fa.Approaches {
		nav, region := simnav.ApproachNavaid(a)
		if nav == "" || asked[nav+":"+region] || c.NavaidFresh(nav, region, gen, since) {
			continue
		}
		asked[nav+":"+region] = true
		fn, err := src.NavaidFacility(nav, region, crawlTimeout)
		switch {
		case err == nil:
			pr.cacheErr(c.PutNavaid(nav, region, fn, gen, now))
		case errors.Is(err, facility.ErrNotFound):
			pr.cacheErr(c.DeleteNavaid(nav, region))
		}
		// a navaid that did not answer is asked for again with the airport
	}
	return nil
}
