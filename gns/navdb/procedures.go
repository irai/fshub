package navdb

// Instrument procedures (SIDs, STARs and approaches) read from the FAA's
// Coded Instrument Flight Procedures file (CIFP, "FAACIFP18"): public domain
// ARINC 424 data covering the US only. The user supplies the file; nothing is
// shipped. Field positions are the ARINC 424-18 fixed columns (1-based):
//
//	procedure (P, subsection D/E/F at col 13): airport 7-10, ident 14-19,
//	  route type 20, transition 21-25, sequence 27-29, fix 30-34, fix ICAO
//	  35-36, fix section/subsection 37-38, continuation 39, waypoint
//	  description 40-43, turn direction 44, path terminator 48-49,
//	  recommended navaid 51-54 (+ICAO 55-56, section 79-80), arc radius 57-62,
//	  theta 63-66, rho 67-70, course 71-74, distance/time 75-78, altitude
//	  description 83, altitudes 85-89 and 90-94, vertical angle 103-106,
//	  centre fix 107-111 (+ICAO 113-114, section 115-116).
//	fixes: lat 33-41 (N3626375 0), lon 42-51; airport magnetic variation 52-56.

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/gns/geo"
)

// ProcKind is the kind of procedure.
type ProcKind int

const (
	Departure ProcKind = iota // SID / DP
	Arrival                   // STAR
	Approach                  // IAP
)

func (k ProcKind) String() string {
	return [...]string{"Departure", "Arrival", "Approach"}[k]
}

// Leg is one ARINC 424 leg (path and terminator).
type Leg struct {
	Type     string    // path terminator: IF, TF, DF, CF, RF, AF, HM, HF, HA, PI, VI, CI, CA, ...
	Fix      *Waypoint // terminating (or reference) fix; nil for legs without one. A runway ("RW04") is at its landing threshold, whatever the source: the glidepath is built on it
	FixIdent string
	Desc     string // 4-char waypoint description code
	Turn     byte   // 'L', 'R' or 0

	Course     float64 // degrees (magnetic unless CourseTrue)
	CourseTrue bool
	HasCourse  bool
	DistNM     float64 // route/holding distance
	HoldMin    float64 // holding leg time, minutes

	Navaid      *Waypoint // recommended navaid
	NavaidIdent string    // its ident, also when the navaid itself is not in the data (localizers)
	Theta       float64   // bearing from the navaid to the fix, degrees magnetic
	Rho         float64   // distance from the navaid, NM
	ArcRadius   float64   // RF radius, NM
	Center      *Waypoint // RF centre fix

	AltDesc   byte    // ' ', '+', '-', 'B', '@'...
	Alt1      float64 // feet
	Alt2      float64
	VertAngle float64 // degrees, negative descending; 0 if none
}

// IAF, FAF and MAP report the approach fix role from the description code.
func (l *Leg) IAF() bool { return len(l.Desc) == 4 && strings.ContainsRune("ACD", rune(l.Desc[3])) }
func (l *Leg) FAF() bool { return len(l.Desc) == 4 && l.Desc[3] == 'F' }
func (l *Leg) MAP() bool { return len(l.Desc) == 4 && l.Desc[3] == 'M' }

// MissedStart marks the first leg of a missed approach procedure.
func (l *Leg) MissedStart() bool { return len(l.Desc) == 4 && l.Desc[2] == 'M' }

// Flyover marks a fly-over (rather than fly-by) waypoint.
func (l *Leg) Flyover() bool { return len(l.Desc) == 4 && l.Desc[1] == 'Y' }

// CourseTrueDeg returns the leg course in degrees true, using magVar (east
// positive) for magnetic courses.
func (l *Leg) CourseTrueDeg(magVar float64) float64 {
	if l.CourseTrue || math.IsNaN(magVar) {
		return l.Course
	}
	return geo.Norm360(l.Course + magVar)
}

// Transition is a named sequence of legs (an approach transition, a SID/STAR
// en route transition or a runway transition).
type Transition struct {
	Name string
	Legs []Leg
}

// Procedure is one SID, STAR or approach at an airport.
type Procedure struct {
	Kind      ProcKind
	Airport   *Waypoint
	Ident     string // ARINC ident, e.g. "R04", "I22L", "CSTL2"
	Name      string // as listed on the unit, e.g. "RNAV 04", "ILS 22L"
	RouteType byte   // approach: type of the final route (R, I, V...)
	MagVar    float64

	// Approaches: Transitions are the IAF transitions and Common the final
	// approach followed by the missed approach. SIDs: Runways, then Common,
	// then en route Transitions. STARs: Transitions, Common, then Runways.
	Transitions []*Transition
	Common      []Leg
	Runways     []*Transition

	// SBAS reports an SBAS final approach path (LPV) for the approach.
	SBAS bool
	// LNAVVNAV and LP report LNAV/VNAV and LP minima (from the simulator's
	// data; the CIFP gives only SBAS).
	LNAVVNAV bool
	LP       bool

	// LocIdent and LocFreqKHz are the localizer (or VOR) the approach is
	// flown on, when known (e.g. "ISSY", 109100): ILS CDI auto-switching
	// and the approach frequency messages need them.
	LocIdent   string
	LocFreqKHz int

	runways map[string]geo.LatLon // the airport's runway thresholds
}

// RunwayThreshold returns the threshold of a runway transition name such as
// "RW04", "RW22L" or "RW04B" (both parallels: the first found is used).
func (p *Procedure) RunwayThreshold(name string) (geo.LatLon, bool) {
	if pos, ok := p.runways[name]; ok {
		return pos, true
	}
	if strings.HasSuffix(name, "B") {
		base := strings.TrimSuffix(name, "B")
		for _, s := range []string{"L", "R", "C"} {
			if pos, ok := p.runways[base+s]; ok {
				return pos, true
			}
		}
	}
	return geo.LatLon{}, false
}

// GPS reports whether the approach may be flown with GPS guidance ("GPS"
// shown next to the name); others are for monitoring only.
func (p *Procedure) GPS() bool {
	if p.Kind != Approach {
		return true
	}
	switch p.RouteType {
	case 'R', 'P', 'H':
		return true
	}
	return false
}

// Localizer reports a localizer-based approach (ILS, LOC, LDA, SDF, IGS):
// the ones the unit switches the CDI to VLOC for. Back courses are not.
func (p *Procedure) Localizer() bool {
	if p.Kind != Approach {
		return false
	}
	switch p.RouteType {
	case 'I', 'L', 'X', 'U', 'G':
		return true
	}
	return false
}

// VectorsOption is the approach transition that joins the final course.
const VectorsOption = "VECTORS"

// TransitionNames lists the transitions offered in the TRANS window. For
// approaches "VECTORS" comes first.
func (p *Procedure) TransitionNames() []string {
	var out []string
	if p.Kind == Approach {
		out = append(out, VectorsOption)
	}
	for _, t := range p.Transitions {
		out = append(out, t.Name)
	}
	return out
}

// RunwayNames lists the runway transitions of a SID or STAR.
func (p *Procedure) RunwayNames() []string {
	var out []string
	for _, t := range p.Runways {
		out = append(out, t.Name)
	}
	return out
}

func findTrans(list []*Transition, name string) []Leg {
	for _, t := range list {
		if t.Name == name {
			return t.Legs
		}
	}
	return nil
}

// Legs returns the full leg sequence for the chosen transition and runway
// (either may be empty). For approaches "VECTORS" or "" gives the final
// approach only.
func (p *Procedure) Legs(trans, runway string) []Leg {
	var parts [][]Leg
	switch p.Kind {
	case Approach:
		if trans != "" && trans != VectorsOption {
			parts = append(parts, findTrans(p.Transitions, trans))
		}
		parts = append(parts, p.Common)
	case Departure:
		parts = append(parts, findTrans(p.Runways, runway), p.Common, findTrans(p.Transitions, trans))
	case Arrival:
		parts = append(parts, findTrans(p.Transitions, trans), p.Common, findTrans(p.Runways, runway))
	}
	var out []Leg
	for _, part := range parts {
		for i, l := range part {
			// The next part normally starts with an IF at the fix the
			// previous part ended on.
			if i == 0 && len(out) > 0 && l.Fix != nil && out[len(out)-1].FixIdent == l.FixIdent &&
				(l.Type == "IF" || l.Type == "TF") {
				continue
			}
			out = append(out, l)
		}
	}
	return out
}

// MissedIndex returns the index in legs of the first missed approach leg, or
// len(legs) if there is none. The MAP is the leg before it.
func MissedIndex(legs []Leg) int {
	for i := range legs {
		if legs[i].MissedStart() {
			return i
		}
	}
	for i := range legs {
		if legs[i].MAP() {
			return i + 1
		}
	}
	return len(legs)
}

// AirportProcs holds the procedures of one airport.
type AirportProcs struct {
	Airport    *Waypoint
	MagVar     float64
	Approaches []*Procedure
	Departures []*Procedure
	Arrivals   []*Procedure
	Runways    map[string]geo.LatLon // "RW04" -> threshold
}

// NewAirportProcs returns an empty procedure set for an airport, for
// sources other than CIFP. runways maps "RW04" to the threshold.
func NewAirportProcs(apt *Waypoint, magVar float64, runways map[string]geo.LatLon) *AirportProcs {
	if runways == nil {
		runways = map[string]geo.LatLon{}
	}
	return &AirportProcs{Airport: apt, MagVar: magVar, Runways: runways}
}

// Add files p under its kind, setting its airport, magnetic variation and
// runway thresholds.
func (a *AirportProcs) Add(p *Procedure) {
	p.Airport, p.MagVar, p.runways = a.Airport, a.MagVar, a.Runways
	switch p.Kind {
	case Departure:
		a.Departures = append(a.Departures, p)
	case Arrival:
		a.Arrivals = append(a.Arrivals, p)
	default:
		a.Approaches = append(a.Approaches, p)
	}
}

// Sort orders each list by name, as the unit lists them.
func (a *AirportProcs) Sort() {
	for _, l := range [][]*Procedure{a.Approaches, a.Departures, a.Arrivals} {
		sort.SliceStable(l, func(i, j int) bool { return l[i].Name < l[j].Name })
	}
}

// List returns the procedures of kind k.
func (a *AirportProcs) List(k ProcKind) []*Procedure {
	if a == nil {
		return nil
	}
	switch k {
	case Departure:
		return a.Departures
	case Arrival:
		return a.Arrivals
	}
	return a.Approaches
}

// ProcDB holds procedures by airport ident: either all loaded up front
// (CIFP) or fetched per airport on first use (NewFetchProcDB, e.g. from the
// simulator's navigation database).
type ProcDB struct {
	airports map[string]*AirportProcs

	// on-demand source (nil for a loaded database)
	fetch    ProcFetcher
	wait     time.Duration
	fallback *ProcDB
	mu       sync.Mutex
	fetched  map[string]*fetchEntry

	on    func() bool   // the source is on (SetSwitch); nil: always
	epoch func() uint64 // changes when answers must be fetched again; may be nil
	seen  uint64        // the epoch of fetched
}

// SetSwitch makes the source one that can be turned off: while on reports
// false the database has nothing of its own, only its fallback's. An
// on-demand source also forgets its answers each time epoch changes. Either
// may be nil. Call it before the database is used.
func (p *ProcDB) SetSwitch(on func() bool, epoch func() uint64) { p.on, p.epoch = on, epoch }

// SetFallback sets where procedures the database lacks come from. Call it
// before the database is used.
func (p *ProcDB) SetFallback(fb *ProcDB) { p.fallback = fb }

func (p *ProcDB) isOn() bool { return p.on == nil || p.on() }

// ProcFetcher gets the procedures of one airport. It runs on its own
// goroutine and may block (Airport waits a bounded time). It returns a build
// function that turns the answer into procedures; build runs later on the
// goroutine that calls Airport, so it may use the waypoint database (which
// is not safe for concurrent use). A nil build with a nil error means the
// airport is unknown to the source.
type ProcFetcher func(ident string) (build func() *AirportProcs, err error)

type fetchEntry struct {
	done  chan struct{}
	build func() *AirportProcs
	err   error
	at    time.Time

	built bool // guarded by ProcDB.mu
	ap    *AirportProcs
}

// retry failed fetches (simulator not ready, timeout) after this long
const fetchRetry = 30 * time.Second

// NewFetchProcDB returns a database that fetches each airport once on first
// use. Airport waits up to wait for a fetch, then returns what the fallback
// (may be nil) has; the answer is cached when it arrives.
func NewFetchProcDB(fetch ProcFetcher, wait time.Duration, fallback *ProcDB) *ProcDB {
	return &ProcDB{fetch: fetch, wait: wait, fallback: fallback, fetched: map[string]*fetchEntry{}}
}

// Airport returns the procedures for an airport ident, or nil.
func (p *ProcDB) Airport(ident string) *AirportProcs {
	if p == nil {
		return nil
	}
	ident = strings.ToUpper(ident)
	if !p.isOn() {
		return p.fallback.Airport(ident)
	}
	if p.fetch == nil {
		if ap := p.airports[ident]; ap != nil {
			return ap
		}
		return p.fallback.Airport(ident)
	}
	e := p.start(ident)
	select {
	case <-e.done:
	case <-time.After(p.wait):
		return p.fallback.Airport(ident)
	}
	p.mu.Lock()
	if !e.built {
		e.built = true
		if e.build != nil {
			e.ap = e.build()
		}
	}
	ap := e.ap
	p.mu.Unlock()
	if ap == nil || (len(ap.Approaches) == 0 && len(ap.Departures) == 0 && len(ap.Arrivals) == 0) {
		if fb := p.fallback.Airport(ident); fb != nil {
			return fb
		}
	}
	return ap
}

// Known returns an airport's procedures without waiting: from a loaded
// database at once, from an on-demand source only once its fetch is done
// (else it starts the fetch and reports false). Pages drawn many times a
// second, such as nearest lists, use it.
func (p *ProcDB) Known(ident string) (*AirportProcs, bool) {
	if p == nil {
		return nil, false
	}
	ident = strings.ToUpper(ident)
	if ap := p.airports[ident]; p.fetch == nil && ap != nil && p.isOn() {
		return ap, true
	}
	if p.fetch == nil || !p.isOn() {
		if p.fallback == nil {
			return nil, true
		}
		return p.fallback.Known(ident)
	}
	e := p.start(ident)
	select {
	case <-e.done:
	default:
		if fb, ok := p.fallback.Known(ident); ok && fb != nil {
			return fb, true
		}
		return nil, false
	}
	return p.Airport(ident), true
}

// Prefetch starts fetching an airport in the background (no-op for a loaded
// database or when already fetched).
func (p *ProcDB) Prefetch(ident string) {
	switch {
	case p == nil || ident == "":
	case p.fetch != nil && p.isOn():
		p.start(strings.ToUpper(ident))
	default:
		p.fallback.Prefetch(ident)
	}
}

func (p *ProcDB) start(ident string) *fetchEntry {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.epoch != nil {
		if n := p.epoch(); n != p.seen {
			p.seen, p.fetched = n, map[string]*fetchEntry{}
		}
	}
	if e := p.fetched[ident]; e != nil {
		select {
		case <-e.done:
			if e.err == nil || time.Since(e.at) < fetchRetry {
				return e
			}
		default:
			return e // in flight
		}
	}
	e := &fetchEntry{done: make(chan struct{})}
	p.fetched[ident] = e
	go func() {
		e.build, e.err = p.fetch(ident)
		e.at = time.Now()
		close(e.done)
	}()
	return e
}

// Len returns the number of airports with procedures (loaded, or fetched and
// used so far).
func (p *ProcDB) Len() int {
	if p == nil {
		return 0
	}
	if p.fetch != nil {
		p.mu.Lock()
		defer p.mu.Unlock()
		n := 0
		for _, e := range p.fetched {
			if e.ap != nil {
				n++
			}
		}
		return n
	}
	return len(p.airports)
}

// Airports returns the airports of a loaded database (nil for one fetched
// on demand), so a caller can add airports its waypoint data lacks.
func (p *ProcDB) Airports() []*Waypoint {
	if p == nil || p.fetch != nil {
		return nil
	}
	out := make([]*Waypoint, 0, len(p.airports))
	for _, a := range p.airports {
		if a.Airport != nil {
			out = append(out, a.Airport)
		}
	}
	return out
}

// ---- CIFP parsing ----

type fixRec struct {
	ident  string
	kind   Kind
	sub    string // e.g. "runway"
	pos    geo.LatLon
	magVar float64
}

type rawLeg struct {
	leg                  Leg
	fixKey, navKey, cKey string
}

type rawRoute struct {
	typ   byte
	trans string
	legs  []rawLeg
}

type rawProc struct {
	apt    string
	sub    byte
	ident  string
	routes []*rawRoute
}

// col returns the 1-based inclusive columns a..b, trimmed.
func col(line string, a, b int) string {
	if a > len(line) {
		return ""
	}
	if b > len(line) {
		b = len(line)
	}
	return strings.TrimSpace(line[a-1 : b])
}

func colByte(line string, a int) byte {
	if a > len(line) {
		return ' '
	}
	return line[a-1]
}

// parseLatLon decodes "N36263750" / "W079094200" (degrees, minutes, seconds,
// hundredths of a second).
func parseLatLon(lat, lon string) (geo.LatLon, bool) {
	a, ok1 := parseDMS(lat, 2)
	b, ok2 := parseDMS(lon, 3)
	return geo.LatLon{Lat: a, Lon: b}, ok1 && ok2
}

func parseDMS(s string, degDigits int) (float64, bool) {
	if len(s) != 1+degDigits+6 {
		return 0, false
	}
	h := s[0]
	d, e1 := strconv.Atoi(s[1 : 1+degDigits])
	m, e2 := strconv.Atoi(s[1+degDigits : 3+degDigits])
	sec, e3 := strconv.Atoi(s[3+degDigits:])
	if e1 != nil || e2 != nil || e3 != nil {
		return 0, false
	}
	v := float64(d) + float64(m)/60 + float64(sec)/100/3600
	switch h {
	case 'S', 'W':
		v = -v
	case 'N', 'E':
	default:
		return 0, false
	}
	return v, true
}

// parseMagVar decodes "W0090" (tenths of a degree), east positive.
func parseMagVar(s string) float64 {
	if len(s) != 5 {
		return math.NaN()
	}
	v, err := strconv.Atoi(s[1:])
	if err != nil {
		return math.NaN()
	}
	switch s[0] {
	case 'E':
		return float64(v) / 10
	case 'W':
		return -float64(v) / 10
	case 'T':
		return 0
	}
	return math.NaN()
}

func parseTenths(s string) (float64, bool) {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0, false
	}
	return float64(v) / 10, true
}

func parseAlt(s string) float64 {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "FL") {
		v, _ := strconv.Atoi(s[2:])
		return float64(v) * 100
	}
	v, _ := strconv.Atoi(s)
	return float64(v)
}

// fixKey identifies a fix referenced from a procedure leg. Terminal fixes
// (section P) belong to the procedure's airport.
func fixKey(sec, sub byte, apt, ident, icao string) string {
	switch sec {
	case 'P':
		if sub == 'A' {
			return "PA|" + ident
		}
		return "P" + string(sub) + "|" + apt + "|" + ident
	case 'D':
		return "D" + string(sub) + "|" + ident + "|" + icao
	case 'E':
		return "E" + string(sub) + "|" + ident + "|" + icao
	}
	return ""
}

// LoadCIFP reads an FAA CIFP file and returns the procedures of every
// airport in it. Fixes are matched to db waypoints (same ident and kind
// within 1 NM) when db is non-nil, so pages show their names; otherwise they
// are created from the CIFP coordinates.
func LoadCIFP(r io.Reader, db *DB) (*ProcDB, error) {
	fixes := map[string]*fixRec{}
	airports := map[string]*fixRec{}
	procs := map[string]*rawProc{}
	var order []string
	sbas := map[string]bool{}

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 4096), 1024*1024)
	lines := 0
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if len(line) < 22 || line[0] != 'S' {
			continue
		}
		if len(line) < 132 { // tolerate right-trimmed records
			line += strings.Repeat(" ", 132-len(line))
		}
		lines++
		sec := colByte(line, 5)
		switch sec {
		case 'D': // navaids
			if c := colByte(line, 22); c != '0' && c != '1' {
				continue
			}
			sub := colByte(line, 6)
			ident, icao := col(line, 14, 17), col(line, 20, 21)
			pos, ok := parseLatLon(col(line, 33, 41), col(line, 42, 51))
			if !ok && sub == ' ' {
				pos, ok = parseLatLon(col(line, 56, 64), col(line, 65, 74)) // DME only
			}
			if !ok {
				continue
			}
			k := VOR
			if sub == 'B' {
				k = NDB
			}
			fixes[fixKey('D', sub, "", ident, icao)] = &fixRec{ident: ident, kind: k, pos: pos, magVar: parseMagVar(col(line, 75, 79))}
		case 'E':
			if colByte(line, 6) != 'A' {
				continue
			}
			if c := colByte(line, 22); c != '0' && c != '1' {
				continue
			}
			ident, icao := col(line, 14, 18), col(line, 20, 21)
			if pos, ok := parseLatLon(col(line, 33, 41), col(line, 42, 51)); ok {
				fixes[fixKey('E', 'A', "", ident, icao)] = &fixRec{ident: ident, kind: Intersection, pos: pos, magVar: math.NaN()}
			}
		case 'P':
			apt := col(line, 7, 10)
			sub := colByte(line, 13)
			switch sub {
			case 'A', 'C', 'G', 'N':
				if c := colByte(line, 22); c != '0' && c != '1' {
					continue
				}
				ident := col(line, 14, 18)
				if sub == 'N' {
					ident = col(line, 14, 17)
				}
				pos, ok := parseLatLon(col(line, 33, 41), col(line, 42, 51))
				if !ok {
					continue
				}
				f := &fixRec{ident: ident, kind: Intersection, pos: pos, magVar: math.NaN()}
				switch sub {
				case 'A':
					f.ident, f.kind, f.magVar = apt, Airport, parseMagVar(col(line, 52, 56))
					airports[apt] = f
					fixes[fixKey('P', 'A', apt, apt, "")] = f
					continue
				case 'G':
					f.sub = "runway"
				case 'N':
					f.kind = NDB
				}
				fixes[fixKey('P', sub, apt, ident, "")] = f
			case 'P': // SBAS path point: the approach has an LPV final
				sbas[apt+"|"+col(line, 14, 19)] = true
			case 'D', 'E', 'F':
				if c := colByte(line, 39); c != '0' && c != '1' {
					continue
				}
				ident := col(line, 14, 19)
				key := apt + "|" + string(sub) + "|" + ident
				p := procs[key]
				if p == nil {
					p = &rawProc{apt: apt, sub: sub, ident: ident}
					procs[key] = p
					order = append(order, key)
				}
				typ, trans := colByte(line, 20), col(line, 21, 25)
				var rt *rawRoute
				if n := len(p.routes); n > 0 && p.routes[n-1].typ == typ && p.routes[n-1].trans == trans {
					rt = p.routes[n-1]
				} else {
					rt = &rawRoute{typ: typ, trans: trans}
					p.routes = append(p.routes, rt)
				}
				rt.legs = append(rt.legs, parseLeg(line, apt))
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("navdb: reading CIFP: %w", err)
	}
	if lines == 0 {
		return nil, fmt.Errorf("navdb: no ARINC 424 records found")
	}

	out := &ProcDB{airports: map[string]*AirportProcs{}}
	cache := map[*fixRec]*Waypoint{}
	wpt := func(key string) *Waypoint {
		f := fixes[key]
		if f == nil {
			return nil
		}
		if w := cache[f]; w != nil {
			return w
		}
		w := matchDB(db, f)
		cache[f] = w
		return w
	}
	for _, key := range order {
		rp := procs[key]
		ap := out.airports[rp.apt]
		if ap == nil {
			apt := airports[rp.apt]
			if apt == nil {
				continue
			}
			ap = &AirportProcs{Airport: wpt(fixKey('P', 'A', rp.apt, rp.apt, "")), MagVar: apt.magVar, Runways: map[string]geo.LatLon{}}
			out.airports[rp.apt] = ap
		}
		assembleProc(rp, ap, sbas[rp.apt+"|"+rp.ident], func(rl rawLeg) Leg {
			l := rl.leg
			l.Fix, l.Navaid, l.Center = wpt(rl.fixKey), wpt(rl.navKey), wpt(rl.cKey)
			return l
		})
	}
	for apt, ap := range out.airports {
		for k, f := range fixes {
			if f.sub == "runway" && strings.HasPrefix(k, "PG|"+apt+"|") {
				ap.Runways[f.ident] = f.pos
			}
		}
		ap.Sort()
	}
	return out, nil
}

// assembleProc builds one procedure from its raw routes and files it in
// ap. resolve fills in a leg's fixes; a leg whose fix is unknown is dropped
// unless it can be flown without it.
func assembleProc(rp *rawProc, ap *AirportProcs, sbas bool, fill func(rawLeg) Leg) *Procedure {
	p := &Procedure{Airport: ap.Airport, Ident: rp.ident, MagVar: ap.MagVar, runways: ap.Runways}
	resolve := func(rr *rawRoute) []Leg {
		var legs []Leg
		for _, rl := range rr.legs {
			l := fill(rl)
			if l.Fix == nil && l.FixIdent != "" {
				// unknown fix: keep the leg only if it can be flown without it
				switch l.Type {
				case "CA", "VA", "VM", "VI", "CI", "VR", "CR", "VD", "CD":
				default:
					continue
				}
			}
			legs = append(legs, l)
		}
		return legs
	}
	switch rp.sub {
	case 'F':
		p.Kind = Approach
		p.SBAS = sbas
		for _, rr := range rp.routes {
			switch {
			case rr.typ == 'A':
				p.Transitions = append(p.Transitions, &Transition{Name: rr.trans, Legs: resolve(rr)})
			case rr.typ == 'Z':
				p.Common = append(p.Common, resolve(rr)...)
			default:
				if p.RouteType == 0 {
					p.RouteType = rr.typ
				}
				if rr.typ == p.RouteType {
					p.Common = append(p.Common, resolve(rr)...)
				}
			}
		}
		p.Name = approachName(rp.ident)
		if !p.GPS() {
			// the localizer / VOR the approach is flown on: the FAF
			// leg's recommended navaid
			for _, l := range p.Common {
				if l.FAF() && l.NavaidIdent != "" {
					p.LocIdent = l.NavaidIdent
					break
				}
			}
		}
		ap.Approaches = append(ap.Approaches, p)
	case 'D', 'E':
		p.Kind = Departure
		runway, common, enroute := "14FTR", "25MN", "36SVP"
		if rp.sub == 'E' {
			p.Kind = Arrival
			enroute, common, runway = "147FR", "258MN", "369SP"
		}
		for _, rr := range rp.routes {
			t := &Transition{Name: rr.trans, Legs: resolve(rr)}
			switch c := string(rr.typ); {
			case strings.Contains(runway, c) || (strings.Contains(common, c) && strings.HasPrefix(rr.trans, "RW")):
				p.Runways = append(p.Runways, t)
			case strings.Contains(common, c):
				p.Common = append(p.Common, t.Legs...)
			case strings.Contains(enroute, c):
				p.Transitions = append(p.Transitions, t)
			}
		}
		p.Name = rp.ident
		if p.Kind == Departure {
			ap.Departures = append(ap.Departures, p)
		} else {
			ap.Arrivals = append(ap.Arrivals, p)
		}
	}
	return p
}

func parseLeg(line, apt string) rawLeg {
	l := Leg{
		Type:     col(line, 48, 49),
		FixIdent: col(line, 30, 34),
		Desc:     fmt.Sprintf("%-4s", line[39:43]),
		AltDesc:  colByte(line, 83),
		Alt1:     parseAlt(col(line, 85, 89)),
		Alt2:     parseAlt(col(line, 90, 94)),
	}
	if t := colByte(line, 44); t == 'L' || t == 'R' {
		l.Turn = t
	}
	if c := col(line, 71, 74); c != "" {
		if strings.HasSuffix(c, "T") {
			if v, err := strconv.Atoi(strings.TrimSuffix(c, "T")); err == nil {
				l.Course, l.CourseTrue, l.HasCourse = float64(v), true, true
			}
		} else if v, ok := parseTenths(c); ok {
			l.Course, l.HasCourse = v, true
		}
	}
	if d := col(line, 75, 78); strings.HasPrefix(d, "T") {
		l.HoldMin, _ = parseTenths(d[1:])
	} else if v, ok := parseTenths(d); ok {
		l.DistNM = v
	}
	l.Theta, _ = parseTenths(col(line, 63, 66))
	l.Rho, _ = parseTenths(col(line, 67, 70))
	if v, err := strconv.Atoi(col(line, 57, 62)); err == nil {
		l.ArcRadius = float64(v) / 1000
	}
	if v, err := strconv.Atoi(col(line, 103, 106)); err == nil {
		l.VertAngle = float64(v) / 100
	}
	rl := rawLeg{leg: l}
	if l.FixIdent != "" {
		rl.fixKey = fixKey(colByte(line, 37), colByte(line, 38), apt, l.FixIdent, col(line, 35, 36))
	}
	if n := col(line, 51, 54); n != "" {
		rl.leg.NavaidIdent = n
		rl.navKey = fixKey(colByte(line, 79), colByte(line, 80), apt, n, col(line, 55, 56))
	}
	if c := col(line, 107, 111); c != "" {
		rl.cKey = fixKey(colByte(line, 115), colByte(line, 116), apt, c, col(line, 113, 114))
	}
	return rl
}

// matchDB returns the database waypoint for a CIFP fix when there is one
// (same ident and kind within 1 NM), else a new waypoint.
func matchDB(db *DB, f *fixRec) *Waypoint {
	return db.Match(f.ident, f.kind, f.sub, f.pos, f.magVar)
}

// Match returns the database waypoint for a procedure fix when there is one
// (same ident and kind within 1 NM, sub empty), else a new waypoint that is
// not added to the database. db may be nil.
func (db *DB) Match(ident string, k Kind, sub string, pos geo.LatLon, magVar float64) *Waypoint {
	if db != nil && sub == "" {
		for _, w := range db.Find(ident, pos) {
			// a partial airport is replaced by the whole one, not filled in
			if w.Kind == k && !w.Partial && geo.Distance(w.Pos, pos) < 1 {
				return w
			}
		}
	}
	return &Waypoint{Ident: ident, Kind: k, SubType: sub, Pos: pos, MagVar: magVar}
}

var approachTypes = map[byte]string{
	'I': "ILS", 'L': "LOC", 'B': "LOC BC", 'R': "RNAV", 'H': "RNAV", 'P': "GPS",
	'V': "VOR", 'D': "VOR/DME", 'S': "VOR/DME", 'N': "NDB", 'Q': "NDB/DME",
	'X': "LDA", 'U': "SDF", 'G': "IGS", 'J': "GLS", 'T': "TACAN",
}

// approachName turns an ARINC approach ident ("R04", "I22L", "R16-Y",
// "VDM-A") into the name listed on the unit ("RNAV 04", "ILS 22L",
// "RNAV 16 Y", "VOR/DME-A").
func approachName(ident string) string {
	if ident == "" {
		return ""
	}
	t, ok := approachTypes[ident[0]]
	if !ok {
		return ident
	}
	rest := ident[1:]
	if i := strings.IndexByte(rest, '-'); i >= 0 {
		rwy, suffix := rest[:i], rest[i+1:]
		if rwy == "" || !isDigit(rwy[0]) {
			return t + "-" + suffix // circling: "VOR-A"
		}
		return t + " " + rwy + " " + suffix
	}
	if rest == "" || !isDigit(rest[0]) {
		return t
	}
	// "R04Y" style suffix letter after the runway
	if n := len(rest); n >= 3 && rest[n-1] >= 'S' && rest[n-1] <= 'Z' && isDigit(rest[1]) {
		return t + " " + rest[:n-1] + " " + rest[n-1:]
	}
	return t + " " + rest
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }
