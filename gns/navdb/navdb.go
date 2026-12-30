// Package navdb holds the navigator's waypoint database.
//
// Data comes only from open sources (OurAirports CSV, user-supplied X-Plane
// fix files and VFR waypoints) or is added in code (user waypoints, test fixtures).
package navdb

import (
	"math"
	"sort"
	"strings"
	"sync"

	"github.com/irai/fshub/gns/geo"
)

// Kind is the waypoint type.
type Kind int

const (
	Airport Kind = iota
	VOR
	NDB
	Intersection
	User
)

func (k Kind) String() string {
	switch k {
	case Airport:
		return "APT"
	case VOR:
		return "VOR"
	case NDB:
		return "NDB"
	case Intersection:
		return "INT"
	case User:
		return "USR"
	}
	return "?"
}

// Runway is one physical runway.
type Runway struct {
	Name     string // e.g. "16R/34L"
	LengthFt int
	WidthFt  int
	Surface  string
	Hard     bool
	Lighted  bool
}

// Frequency is an airport communication frequency.
type Frequency struct {
	Type string // ATIS, TWR, GND, APP, CTAF...
	Desc string
	MHz  float64
}

// Waypoint is any navigable point.
type Waypoint struct {
	Ident   string
	Name    string
	City    string
	Region  string // ISO country / region
	Kind    Kind
	SubType string // e.g. "VORTAC", "large_airport"
	Pos     geo.LatLon
	ElevFt  float64
	MagVar  float64 // degrees, east positive; NaN if unknown
	FreqKHz float64 // navaid frequency (VOR in kHz, e.g. 112300; NDB e.g. 362)

	Runways []Runway
	Freqs   []Frequency

	// Partial: an airport from the simulator's world list, with only its
	// ident, region and position (enough to spell it). FindOrFetch,
	// Complete and CompleteKnown replace it with the whole airport.
	Partial bool
	// FromSim: the whole airport came from the simulator's navigation
	// database (the open data lacks it).
	FromSim bool
	// Source is where the waypoint came from.
	Source Source

	// raw is a navaid as its own source gave it, when other sources filled
	// in what it lacked (AddNavaids); nil when none did.
	raw *Waypoint
}

// Source is where a waypoint came from. Data from several sources lives in
// one database; the source says which, so a newer source can replace an
// older one and the settings can show what each host has.
type Source uint8

// Waypoint sources.
const (
	SourceUnit      Source = iota // made in the unit: user waypoints, map points
	SourceOpenData                // OurAirports CSV files (public domain)
	SourceXPlaneFix               // the user's X-Plane files (earth_fix.dat, earth_nav.dat), read at run time
	SourceSimulator               // the simulator's navigation database, at run time
	SourceDemo                    // fshub's built-in demo data
	SourceVFR                     // the user's file of VFR waypoints (LoadVFRFile)
)

func (s Source) String() string {
	switch s {
	case SourceOpenData:
		return "open data"
	case SourceXPlaneFix:
		return "X-Plane"
	case SourceSimulator:
		return "simulator"
	case SourceDemo:
		return "demo"
	case SourceVFR:
		return "VFR waypoint file"
	}
	return "unit"
}

// CountBySource returns how many waypoints come from each source.
func (db *DB) CountBySource() map[Source]int {
	db.mu.Lock()
	defer db.mu.Unlock()
	out := map[Source]int{}
	for _, w := range db.all {
		out[w.Source]++
	}
	return out
}

// HasMagVar reports whether MagVar is known.
func (w *Waypoint) HasMagVar() bool { return !math.IsNaN(w.MagVar) }

// NewUserWaypoint returns a user waypoint (a point made in the unit, by the
// pilot or from a position) at pos. It has no magnetic variation of its
// own, so readers use the aircraft's.
func NewUserWaypoint(ident, name string, pos geo.LatLon) *Waypoint {
	return &Waypoint{Ident: ident, Name: name, Kind: User, Pos: pos, MagVar: math.NaN()}
}

// DB is an in-memory waypoint database. Its methods are safe for concurrent
// use: navigator panels share one database, and waypoints are added while
// they run (user waypoints, airports fetched from the simulator).
type DB struct {
	mu      sync.Mutex
	all     []*Waypoint
	byIdent map[string][]*Waypoint
	sorted  []*Waypoint // sorted by ident for prefix search
	byName  []*Waypoint // sorted by upper-case name
	grid    map[cell][]*Waypoint
	dirty   bool
	version Version // where the data came from and its cycle

	// allow says which waypoints the database takes (SetAllow), nil for all
	allow func(Kind, Source) bool

	finder Finder             // where idents it lacks are looked up (remote.go)
	asked  map[string]*lookup // by ident

	home geo.LatLon // the home airport (SetHome), zero for none
}

// SetHome sets where Find looks from when the caller has no position: the
// home airport of the cockpit, or the zero value for none.
func (db *DB) SetHome(p geo.LatLon) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.home = p
}

type cell struct{ lat, lon int }

func cellOf(p geo.LatLon) cell {
	return cell{int(math.Floor(p.Lat)), int(math.Floor(p.Lon))}
}

// New returns an empty database.
func New() *DB {
	return &DB{byIdent: map[string][]*Waypoint{}, grid: map[cell][]*Waypoint{}}
}

// Add inserts a waypoint. Ident is upper-cased.
func (db *DB) Add(w *Waypoint) {
	w.Ident = strings.ToUpper(strings.TrimSpace(w.Ident))
	if w.Ident == "" {
		return
	}
	db.mu.Lock()
	defer db.mu.Unlock()
	db.add(w)
}

// permits reports whether the database takes w (db.mu held).
func (db *DB) permits(w *Waypoint) bool {
	return w.Kind == User || db.allow == nil || db.allow(w.Kind, w.Source)
}

// add adds w, unless its source is off (SetAllow).
func (db *DB) add(w *Waypoint) {
	if !db.permits(w) {
		return
	}
	db.all = append(db.all, w)
	db.byIdent[w.Ident] = append(db.byIdent[w.Ident], w)
	c := cellOf(w.Pos)
	db.grid[c] = append(db.grid[c], w)
	db.dirty = true
}

// Remove deletes w (by identity) from the database.
func (db *DB) Remove(w *Waypoint) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.remove(w)
}

func (db *DB) remove(w *Waypoint) {
	drop := func(list []*Waypoint) []*Waypoint {
		out := list[:0]
		for _, x := range list {
			if x != w {
				out = append(out, x)
			}
		}
		return out
	}
	db.all = drop(db.all)
	if l := drop(db.byIdent[w.Ident]); len(l) > 0 {
		db.byIdent[w.Ident] = l
	} else {
		delete(db.byIdent, w.Ident)
	}
	c := cellOf(w.Pos)
	db.grid[c] = drop(db.grid[c])
	db.dirty = true
}

// Len returns the number of waypoints.
func (db *DB) Len() int {
	db.mu.Lock()
	defer db.mu.Unlock()
	return len(db.all)
}

// index sorts the ident and name lists after a change. Called with mu held.
func (db *DB) index() {
	if !db.dirty {
		return
	}
	db.sorted = append(db.sorted[:0], db.all...)
	sort.SliceStable(db.sorted, func(i, j int) bool {
		if db.sorted[i].Ident != db.sorted[j].Ident {
			return db.sorted[i].Ident < db.sorted[j].Ident
		}
		return db.sorted[i].Kind < db.sorted[j].Kind
	})
	db.byName = append(db.byName[:0], db.all...)
	sort.SliceStable(db.byName, func(i, j int) bool {
		return strings.ToUpper(db.byName[i].Name) < strings.ToUpper(db.byName[j].Name)
	})
	db.dirty = false
}

// Find returns all waypoints with exactly this ident. When there are several
// (duplicate idents) they are ordered nearest first relative to ref. The zero
// ref means the position is not known, and distances from it say nothing: then
// they are ordered from the home airport (SetHome). With none set, the
// waypoints of the user's own VFR file come first, as they are where the user
// flies.
func (db *DB) Find(ident string, ref geo.LatLon) []*Waypoint {
	db.mu.Lock()
	list := db.byIdent[strings.ToUpper(strings.TrimSpace(ident))]
	out := append([]*Waypoint(nil), list...)
	if ref == (geo.LatLon{}) {
		ref = db.home
	}
	db.mu.Unlock()
	if ref == (geo.LatLon{}) {
		sort.SliceStable(out, func(i, j int) bool {
			return out[i].Source == SourceVFR && out[j].Source != SourceVFR
		})
		return out
	}
	sort.SliceStable(out, func(i, j int) bool {
		return geo.Distance(ref, out[i].Pos) < geo.Distance(ref, out[j].Pos)
	})
	return out
}

// FindKind is like Find but only returns waypoints of kind k.
func (db *DB) FindKind(ident string, k Kind, ref geo.LatLon) []*Waypoint {
	var out []*Waypoint
	for _, w := range db.Find(ident, ref) {
		if w.Kind == k {
			out = append(out, w)
		}
	}
	return out
}

// SpellNFind returns the first waypoint (in ident order) whose ident starts
// with prefix, optionally restricted to kinds. Returns nil when none match.
// This mirrors the unit's behaviour of completing an ident as it is spelled.
//
// When no waypoint has exactly the ident spelled so far, the Finder is asked
// for it in the background (SetFinder): a later call, at the next redraw,
// finds what it adds.
func (db *DB) SpellNFind(prefix string, kinds ...Kind) *Waypoint {
	w := db.spellNFind(prefix, kinds)
	if len(prefix) >= 2 && (w == nil || !strings.EqualFold(w.Ident, prefix)) {
		db.ask(prefix)
	}
	return w
}

// SpellNearest is SpellNFind, and of several waypoints with the ident it
// completes to, the one nearest to ref (Find).
func (db *DB) SpellNearest(prefix string, ref geo.LatLon, kinds ...Kind) *Waypoint {
	w := db.SpellNFind(prefix, kinds...)
	if w == nil {
		return nil
	}
	for _, x := range db.Find(w.Ident, ref) {
		if kindOK(x.Kind, kinds) {
			return x
		}
	}
	return w
}

func (db *DB) spellNFind(prefix string, kinds []Kind) *Waypoint {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.index()
	prefix = strings.ToUpper(prefix)
	i := sort.Search(len(db.sorted), func(i int) bool { return db.sorted[i].Ident >= prefix })
	for ; i < len(db.sorted); i++ {
		w := db.sorted[i]
		if !strings.HasPrefix(w.Ident, prefix) {
			return nil
		}
		if kindOK(w.Kind, kinds) {
			return w
		}
	}
	return nil
}

// Step returns the waypoint after (dir>0) or before (dir<0) cur in ident order,
// restricted to kinds. Used when scrolling the last character of an ident.
func (db *DB) Step(cur *Waypoint, dir int, kinds ...Kind) *Waypoint {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.index()
	if cur == nil || len(db.sorted) == 0 {
		return nil
	}
	i := sort.Search(len(db.sorted), func(i int) bool { return db.sorted[i].Ident >= cur.Ident })
	for i < len(db.sorted) && db.sorted[i] != cur {
		i++
	}
	if i == len(db.sorted) {
		return nil
	}
	for {
		i += dir
		if i < 0 || i >= len(db.sorted) {
			return nil
		}
		if kindOK(db.sorted[i].Kind, kinds) {
			return db.sorted[i]
		}
	}
}

// FindByName returns waypoints whose name starts with prefix (case-insensitive).
func (db *DB) FindByName(prefix string, max int, kinds ...Kind) []*Waypoint {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.index()
	prefix = strings.ToUpper(prefix)
	i := sort.Search(len(db.byName), func(i int) bool { return strings.ToUpper(db.byName[i].Name) >= prefix })
	var out []*Waypoint
	for ; i < len(db.byName) && len(out) < max; i++ {
		w := db.byName[i]
		if !strings.HasPrefix(strings.ToUpper(w.Name), prefix) {
			break
		}
		if kindOK(w.Kind, kinds) {
			out = append(out, w)
		}
	}
	return out
}

// FindByCity returns waypoints whose city starts with prefix (case-insensitive),
// in city then name order.
func (db *DB) FindByCity(prefix string, max int, kinds ...Kind) []*Waypoint {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.index()
	prefix = strings.ToUpper(prefix)
	var out []*Waypoint
	for _, w := range db.byName {
		if len(out) >= max {
			break
		}
		if strings.HasPrefix(strings.ToUpper(w.City), prefix) && kindOK(w.Kind, kinds) {
			out = append(out, w)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToUpper(out[i].City) < strings.ToUpper(out[j].City) })
	return out
}

func kindOK(k Kind, kinds []Kind) bool {
	if len(kinds) == 0 {
		return true
	}
	for _, x := range kinds {
		if x == k {
			return true
		}
	}
	return false
}

// Near is a waypoint with its distance and true bearing from a reference.
type Near struct {
	W       *Waypoint
	DistNM  float64
	BrgTrue float64
}

// Nearest returns up to n waypoints of kind k within maxNM of p, nearest first.
// filter, if non-nil, may reject candidates (e.g. short runways).
func (db *DB) Nearest(p geo.LatLon, k Kind, n int, maxNM float64, filter func(*Waypoint) bool) []Near {
	dLat := int(math.Ceil(maxNM/60)) + 1
	dLon := int(math.Ceil(maxNM*geo.LonPerNM(p.Lat))) + 1
	if dLon > 180 {
		dLon = 180
	}
	c := cellOf(p)
	// collect under the lock, filter outside it: filter may use the database
	var cand []*Waypoint
	db.mu.Lock()
	for la := c.lat - dLat; la <= c.lat+dLat; la++ {
		for lo := c.lon - dLon; lo <= c.lon+dLon; lo++ {
			wlo := lo
			if wlo < -180 {
				wlo += 360
			} else if wlo >= 180 {
				wlo -= 360
			}
			for _, w := range db.grid[cell{la, wlo}] {
				if w.Kind == k {
					cand = append(cand, w)
				}
			}
		}
	}
	db.mu.Unlock()
	var out []Near
	for _, w := range cand {
		if filter != nil && !filter(w) {
			continue
		}
		d := geo.Distance(p, w.Pos)
		if d <= maxNM {
			out = append(out, Near{W: w, DistNM: d, BrgTrue: geo.Bearing(p, w.Pos)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DistNM < out[j].DistNM })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// InBox returns all waypoints within maxNM of p (any kind), unsorted.
// Used by the map renderer.
func (db *DB) InBox(p geo.LatLon, maxNM float64) []*Waypoint {
	var out []*Waypoint
	for _, k := range []Kind{Airport, VOR, NDB, Intersection, User} {
		for _, n := range db.Nearest(p, k, math.MaxInt32, maxNM, nil) {
			out = append(out, n.W)
		}
	}
	return out
}
