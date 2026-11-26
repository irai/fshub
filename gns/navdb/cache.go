package navdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/gns/geo"
)

// ErrNoWaypoint is what a WaypointFetcher returns when the source does not
// have the waypoint (as opposed to not being reachable).
var ErrNoWaypoint = errors.New("navdb: waypoint not found")

// WaypointFetcher gets one waypoint from the simulator's navigation
// database: a new waypoint, not one already in a DB. It returns
// ErrNoWaypoint when the simulator does not have it, and another error
// when the simulator can't be asked.
type WaypointFetcher func(ident string) (*Waypoint, error)

// CacheSize is how many waypoints a WaypointCache keeps (AGENTS.md: at
// most about 200).
const CacheSize = 200

// WaypointCache keeps the waypoints fetched from the simulator (airports
// the open data lacks, see FindOrFetch) in a small file in the user's cache
// folder, so they are there before the simulator connects. The simulator's
// data is licensed with it, so the cache holds only what a waypoint needs
// (ident, region, name, position, elevation, magnetic variation, runways
// and frequencies; no procedures), at most CacheSize entries, the most
// recently used. It is
// never shared with other hosts, and Refresh brings it up to date with the
// simulator after an AIRAC update. Its methods are safe for concurrent use.
type WaypointCache struct {
	path string
	max  int

	mu      sync.Mutex
	entries []*cacheEntry // most recently used first
	dirty   bool          // order changed since the last save
}

type cacheEntry struct {
	rec cachedWaypoint
	w   *Waypoint // in the DB the cache was added to; nil if not added
}

// cachedWaypoint is one waypoint on disk. Records only grow at the end.
type cachedWaypoint struct {
	Ident   string      `json:"ident"`
	Kind    string      `json:"kind"`
	Region  string      `json:"region,omitempty"`
	Name    string      `json:"name,omitempty"`
	Lat     float64     `json:"lat"`
	Lon     float64     `json:"lon"`
	ElevFt  float64     `json:"elevFt"`
	MagVar  *float64    `json:"magVar,omitempty"`
	Runways []Runway    `json:"runways,omitempty"`
	Freqs   []Frequency `json:"freqs,omitempty"`
}

type cacheFile struct {
	Schema    int              `json:"schema"`
	Waypoints []cachedWaypoint `json:"waypoints"`
}

const cacheSchema = 1

// OpenWaypointCache reads the cache at path (a missing file is an empty
// cache). max <= 0 means CacheSize.
func OpenWaypointCache(path string, max int) (*WaypointCache, error) {
	if max <= 0 {
		max = CacheSize
	}
	c := &WaypointCache{path: path, max: max}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, fmt.Errorf("navdb: waypoint cache: %w", err)
	}
	var f cacheFile
	if err := json.Unmarshal(b, &f); err != nil {
		return c, fmt.Errorf("navdb: waypoint cache %s: %w", path, err)
	}
	for _, r := range f.Waypoints {
		if r.Ident != "" && len(c.entries) < max {
			c.entries = append(c.entries, &cacheEntry{rec: r})
		}
	}
	return c, nil
}

// Len returns the number of cached waypoints.
func (c *WaypointCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

// addTo puts the cached waypoints into db. One the database already has
// (the open data now covers it) is dropped from the cache.
func (c *WaypointCache) addTo(db *DB) {
	c.mu.Lock()
	defer c.mu.Unlock()
	kept := c.entries[:0]
	for _, e := range c.entries {
		w := e.rec.waypoint()
		if got := db.addOnce(w); got != w {
			c.dirty = true
			continue
		}
		e.w = w
		kept = append(kept, e)
	}
	c.entries = kept
	c.saveLocked()
}

// put records a waypoint just fetched from the simulator as the most
// recently used, and saves the cache.
func (c *WaypointCache) put(w *Waypoint) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.removeLocked(w.Ident, w.Kind)
	c.entries = append([]*cacheEntry{{rec: recordOf(w), w: w}}, c.entries...)
	if len(c.entries) > c.max {
		c.entries = c.entries[:c.max]
	}
	c.dirty = true
	c.saveLocked()
}

// touch moves a cached waypoint to the front. The order is saved with the
// next change or refresh.
func (c *WaypointCache) touch(w *Waypoint) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, e := range c.entries {
		if e.w == w {
			if i > 0 {
				copy(c.entries[1:i+1], c.entries[:i])
				c.entries[0] = e
				c.dirty = true
			}
			return
		}
	}
}

func (c *WaypointCache) removeLocked(ident string, k Kind) *cacheEntry {
	for i, e := range c.entries {
		if e.rec.Ident == ident && e.rec.Kind == k.String() {
			c.entries = append(c.entries[:i], c.entries[i+1:]...)
			c.dirty = true
			return e
		}
	}
	return nil
}

// Refresh fetches every cached waypoint from the simulator again and brings
// db and the cache up to date: a waypoint whose data changed (an AIRAC
// update) is replaced, and one the simulator no longer has is removed.
// It waits pause between fetches so the pilot's own requests are not held
// up. It stops at the first error other than ErrNoWaypoint (the simulator
// went away) and returns it; what was refreshed so far is kept.
func (c *WaypointCache) Refresh(ctx context.Context, db *DB, fetch WaypointFetcher, pause time.Duration) error {
	c.mu.Lock()
	todo := make([]*cacheEntry, len(c.entries))
	copy(todo, c.entries)
	c.mu.Unlock()
	defer c.Save()
	for i, e := range todo {
		if i > 0 && pause > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(pause):
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		nw, err := fetch(e.rec.Ident)
		if errors.Is(err, ErrNoWaypoint) {
			c.mu.Lock()
			c.removeLocked(e.rec.Ident, kindOf(e.rec.Kind))
			c.mu.Unlock()
			if e.w != nil {
				db.Remove(e.w)
			}
			continue
		}
		if err != nil {
			return err
		}
		if nw.Ident != e.rec.Ident || nw.Kind.String() != e.rec.Kind || sameRecord(recordOf(nw), e.rec) {
			continue
		}
		// changed: replace it. Plans that hold the old waypoint keep it
		// until they are next built.
		if e.w != nil {
			db.Remove(e.w)
		}
		w := db.addOnce(nw)
		c.mu.Lock()
		for _, x := range c.entries {
			if x == e {
				x.rec, x.w = recordOf(w), w
				c.dirty = true
			}
		}
		c.mu.Unlock()
	}
	return nil
}

// Save writes the cache if it changed.
func (c *WaypointCache) Save() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.saveLocked()
}

func (c *WaypointCache) saveLocked() {
	if !c.dirty || c.path == "" {
		return
	}
	f := cacheFile{Schema: cacheSchema, Waypoints: []cachedWaypoint{}}
	for _, e := range c.entries {
		f.Waypoints = append(f.Waypoints, e.rec)
	}
	b, err := json.MarshalIndent(f, "", " ")
	if err == nil {
		err = os.MkdirAll(filepath.Dir(c.path), 0o755)
	}
	if err == nil {
		tmp := c.path + ".tmp"
		if err = os.WriteFile(tmp, b, 0o644); err == nil {
			err = os.Rename(tmp, c.path)
		}
	}
	if err != nil {
		// the cache is a convenience: lookups still work without it
		return
	}
	c.dirty = false
}

func recordOf(w *Waypoint) cachedWaypoint {
	r := cachedWaypoint{Ident: w.Ident, Kind: w.Kind.String(), Region: w.Region, Name: w.Name,
		Lat: w.Pos.Lat, Lon: w.Pos.Lon, ElevFt: w.ElevFt, Runways: append([]Runway(nil), w.Runways...),
		Freqs: append([]Frequency(nil), w.Freqs...)}
	if w.HasMagVar() {
		mv := w.MagVar
		r.MagVar = &mv
	}
	return r
}

func (r cachedWaypoint) waypoint() *Waypoint {
	w := &Waypoint{Ident: strings.ToUpper(r.Ident), Kind: kindOf(r.Kind), Region: r.Region, Name: r.Name,
		Pos: geo.LatLon{Lat: r.Lat, Lon: r.Lon}, ElevFt: r.ElevFt, MagVar: math.NaN(), FromSim: true, Source: SourceSimulator,
		Runways: append([]Runway(nil), r.Runways...), Freqs: append([]Frequency(nil), r.Freqs...)}
	if r.MagVar != nil {
		w.MagVar = *r.MagVar
	}
	return w
}

func kindOf(s string) Kind {
	for _, k := range []Kind{Airport, VOR, NDB, Intersection, User} {
		if k.String() == s {
			return k
		}
	}
	return Airport
}

// sameRecord reports whether two records agree to within what the
// navigator shows (0.0001° is about 10 m).
func sameRecord(a, b cachedWaypoint) bool {
	near := func(x, y, tol float64) bool { return math.Abs(x-y) <= tol }
	mv := func(p *float64) float64 {
		if p == nil {
			return math.NaN()
		}
		return *p
	}
	ma, mb := mv(a.MagVar), mv(b.MagVar)
	if math.IsNaN(ma) != math.IsNaN(mb) || !math.IsNaN(ma) && !near(ma, mb, 0.05) {
		return false
	}
	if a.Name != b.Name || a.Region != b.Region || !near(a.Lat, b.Lat, 1e-4) || !near(a.Lon, b.Lon, 1e-4) ||
		!near(a.ElevFt, b.ElevFt, 1) || len(a.Runways) != len(b.Runways) || len(a.Freqs) != len(b.Freqs) {
		return false
	}
	for i := range a.Freqs {
		if a.Freqs[i] != b.Freqs[i] {
			return false
		}
	}
	for i := range a.Runways {
		ra, rb := a.Runways[i], b.Runways[i]
		if ra.Name != rb.Name || ra.LengthFt != rb.LengthFt || ra.WidthFt != rb.WidthFt || ra.Surface != rb.Surface ||
			ra.Hard != rb.Hard || ra.Lighted != rb.Lighted {
			return false
		}
	}
	return true
}
