package navdb

// Procedures from the X-Plane installed on this computer. X-Plane keeps one
// file per airport in CIFP/<ICAO>.dat (X-Plane's "XP-CIFP" format: ARINC
// 424 fields separated by commas, one record per line). Navigation data the
// user bought (Custom Data) is preferred over the data X-Plane ships
// (Resources/default data). The files are read at run time only and never
// copied (AGENTS.md data licensing).
//
// Record kinds used: SID, STAR, APPCH (procedure legs), RWY (runway
// thresholds) and PRDAT (an approach's levels of service). A procedure
// leg's fields, 0-based after "APPCH:":
//
//	0 sequence, 1 route type, 2 ident, 3 transition, 4 fix, 5 fix ICAO,
//	6-7 fix section and subsection, 8 waypoint description, 9 turn
//	direction, 11 path terminator, 13 recommended navaid, 14 its ICAO,
//	15-16 its section and subsection, 17 arc radius, 18 theta, 19 rho,
//	20 course, 21 distance or time, 22 altitude description, 23-24
//	altitudes, 28 vertical angle, 30 centre fix, 31 its ICAO, 32-33 its
//	section and subsection.
//
// The files hold no fix coordinates other than runway thresholds: fixes
// come from the waypoint database (X-Plane's earth_fix.dat, loaded by
// LoadXPlaneFixFile, has the terminal fixes).

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/irai/fshub/gns/geo"
)

// XPlaneCIFPDir returns the CIFP folder of the X-Plane installed on this
// computer, or "" when there is none.
func XPlaneCIFPDir() string {
	for _, root := range xplaneRoots(xplaneSettingsDirs()) {
		for _, p := range []string{filepath.Join(root, "Custom Data", "CIFP"),
			filepath.Join(root, "Resources", "default data", "CIFP")} {
			if fi, err := os.Stat(p); err == nil && fi.IsDir() {
				return p
			}
		}
	}
	return ""
}

// XPlaneCIFPFetcher returns a ProcFetcher that reads an airport's file
// from an X-Plane CIFP folder. The fixes are resolved against db when the
// build function runs.
func XPlaneCIFPFetcher(dir string, db *DB) ProcFetcher {
	return func(ident string) (func() *AirportProcs, error) {
		ident = strings.ToUpper(strings.TrimSpace(ident))
		if ident == "" || strings.ContainsAny(ident, `/\.`) {
			return nil, nil
		}
		b, err := os.ReadFile(filepath.Join(dir, ident+".dat"))
		if os.IsNotExist(err) {
			return nil, nil // X-Plane has no procedures for this airport
		}
		if err != nil {
			return nil, fmt.Errorf("navdb: %w", err)
		}
		return func() *AirportProcs {
			ap, err := ParseXPlaneCIFP(strings.NewReader(string(b)), ident, db)
			if err != nil {
				return nil
			}
			return ap
		}, nil
	}
}

// xpRecord is one record split into its fields; after is what follows the
// first ';' (RWY records put the threshold there).
type xpRecord struct {
	kind  string
	f     []string
	after string
}

func (r xpRecord) field(i int) string {
	if i >= len(r.f) {
		return ""
	}
	return strings.TrimSpace(r.f[i])
}

func (r xpRecord) byteAt(i int) byte {
	if s := r.field(i); s != "" {
		return s[0]
	}
	return ' '
}

// ParseXPlaneCIFP reads one airport's X-Plane CIFP file. Fixes are looked
// up in db near the airport; legs whose fix is unknown are dropped unless
// they can be flown without it.
func ParseXPlaneCIFP(r io.Reader, ident string, db *DB) (*AirportProcs, error) {
	var recs []xpRecord
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 4096), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		kind, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		body, after, _ := strings.Cut(rest, ";")
		recs = append(recs, xpRecord{kind: kind, f: strings.Split(body, ","), after: after})
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("navdb: reading X-Plane CIFP: %w", err)
	}

	var apt *Waypoint
	if db != nil {
		for _, w := range db.Find(ident, geo.LatLon{}) {
			if w.Kind == Airport {
				apt = w
				break
			}
		}
	}
	runways := map[string]geo.LatLon{}
	for _, rc := range recs {
		if rc.kind != "RWY" {
			continue
		}
		parts := strings.Split(rc.after, ",")
		if len(parts) < 2 {
			continue
		}
		if pos, ok := parseLatLon(strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])); ok {
			runways[rc.field(0)] = pos
		}
	}
	if apt == nil {
		// not in the database: place it at the runways' centre
		var c geo.LatLon
		for _, p := range runways {
			c.Lat += p.Lat / float64(len(runways))
			c.Lon += p.Lon / float64(len(runways))
		}
		if len(runways) == 0 {
			return nil, fmt.Errorf("navdb: %s: no airport and no runways", ident)
		}
		apt = &Waypoint{Ident: ident, Kind: Airport, Pos: c, MagVar: math.NaN()}
	}

	// procedures in file order, PRDAT applying to the approach before it
	procs := map[string]*rawProc{}
	var order []string
	lvl := map[string]string{}
	last := ""
	for _, rc := range recs {
		var sub byte
		switch rc.kind {
		case "SID":
			sub = 'D'
		case "STAR":
			sub = 'E'
		case "APPCH":
			sub = 'F'
		case "PRDAT":
			if last != "" {
				lvl[last] += strings.Join(rc.f, ",")
			}
			continue
		default:
			continue
		}
		id := rc.field(2)
		key := string(sub) + "|" + id
		p := procs[key]
		if p == nil {
			p = &rawProc{apt: ident, sub: sub, ident: id}
			procs[key] = p
			order = append(order, key)
		}
		last = key
		typ, trans := rc.byteAt(1), rc.field(3)
		var rt *rawRoute
		if n := len(p.routes); n > 0 && p.routes[n-1].typ == typ && p.routes[n-1].trans == trans {
			rt = p.routes[n-1]
		} else {
			rt = &rawRoute{typ: typ, trans: trans}
			p.routes = append(p.routes, rt)
		}
		rt.legs = append(rt.legs, xpLeg(rc))
	}

	cache := map[string]*Waypoint{}
	wpt := func(key string) *Waypoint {
		if key == "" {
			return nil
		}
		if w, ok := cache[key]; ok {
			return w
		}
		w := xpFix(db, key, apt, runways)
		cache[key] = w
		return w
	}
	ap := &AirportProcs{Airport: apt, MagVar: apt.MagVar, Runways: runways}
	for _, key := range order {
		rp := procs[key]
		p := assembleProc(rp, ap, false, func(rl rawLeg) Leg {
			l := rl.leg
			l.Fix, l.Navaid, l.Center = wpt(rl.fixKey), wpt(rl.navKey), wpt(rl.cKey)
			return l
		})
		if p.Kind == Approach {
			s := lvl[key]
			p.SBAS = strings.Contains(s, "LPV")
			p.LNAVVNAV = strings.Contains(s, "LNAV/VNAV")
			p.LP = strings.Contains(strings.ReplaceAll(s, "LPV", ""), "LP")
		}
	}
	if !ap.hasMagVar() {
		ap.MagVar = xpMagVar(ap, db)
	}
	for _, l := range [][]*Procedure{ap.Approaches, ap.Departures, ap.Arrivals} {
		for _, p := range l {
			p.MagVar = ap.MagVar
		}
	}
	ap.Sort()
	return ap, nil
}

func (a *AirportProcs) hasMagVar() bool { return !math.IsNaN(a.MagVar) }

// xpLeg turns a procedure record into a raw leg. Fix keys are
// "section subsection|ident|ICAO", resolved by xpFix.
func xpLeg(rc xpRecord) rawLeg {
	desc := ""
	if len(rc.f) > 8 {
		desc = rc.f[8]
	}
	l := Leg{
		Type:     rc.field(11),
		FixIdent: rc.field(4),
		Desc:     fmt.Sprintf("%-4.4s", desc),
		AltDesc:  rc.byteAt(22),
		Alt1:     parseAlt(rc.field(23)),
		Alt2:     parseAlt(rc.field(24)),
	}
	if t := rc.byteAt(9); t == 'L' || t == 'R' {
		l.Turn = t
	}
	if c := rc.field(20); c != "" {
		if strings.HasSuffix(c, "T") {
			if v, err := strconv.Atoi(strings.TrimSuffix(c, "T")); err == nil {
				l.Course, l.CourseTrue, l.HasCourse = float64(v), true, true
			}
		} else if v, ok := parseTenths(c); ok {
			l.Course, l.HasCourse = v, true
		}
	}
	if d := rc.field(21); strings.HasPrefix(d, "T") {
		l.HoldMin, _ = parseTenths(d[1:])
	} else if v, ok := parseTenths(d); ok {
		l.DistNM = v
	}
	l.Theta, _ = parseTenths(rc.field(18))
	l.Rho, _ = parseTenths(rc.field(19))
	if v, err := strconv.Atoi(rc.field(17)); err == nil {
		l.ArcRadius = float64(v) / 1000
	}
	if v, err := strconv.Atoi(rc.field(28)); err == nil {
		l.VertAngle = float64(v) / 100
	}
	rl := rawLeg{leg: l}
	key := func(ident, icao, sec, sub string) string {
		if ident == "" {
			return ""
		}
		return sec + sub + "|" + ident + "|" + icao
	}
	rl.fixKey = key(l.FixIdent, rc.field(5), rc.field(6), rc.field(7))
	if n := rc.field(13); n != "" {
		rl.leg.NavaidIdent = n
		rl.navKey = key(n, rc.field(14), rc.field(15), rc.field(16))
	}
	if l.Type == "RF" {
		rl.cKey = key(rc.field(30), rc.field(31), rc.field(32), rc.field(33))
	}
	return rl
}

// xpTerminalNM is how far from the airport a procedure's fixes are looked
// for.
const xpTerminalNM = 150

// xpFix resolves a fix key: runways from the file's thresholds, the
// airport itself, else the nearest database waypoint of that ident (and
// kind, when the section says) within xpTerminalNM of the airport.
func xpFix(db *DB, key string, apt *Waypoint, runways map[string]geo.LatLon) *Waypoint {
	parts := strings.SplitN(key, "|", 3)
	if len(parts) < 3 {
		return nil
	}
	sec, ident := parts[0], parts[1]
	switch {
	case sec == "PG":
		if pos, ok := runways[ident]; ok {
			return &Waypoint{Ident: ident, Kind: Intersection, SubType: "runway", Pos: pos, MagVar: apt.MagVar}
		}
		return nil
	case sec == "PA" || ident == apt.Ident:
		return apt
	}
	if db == nil {
		return nil
	}
	want := -1
	switch sec {
	case "D", "D ":
		want = int(VOR)
	case "DB", "PN":
		want = int(NDB)
	case "EA", "PC":
		want = int(Intersection)
	}
	var best *Waypoint
	for _, w := range db.Find(ident, apt.Pos) {
		if geo.Distance(w.Pos, apt.Pos) > xpTerminalNM || w.Kind == Airport {
			continue
		}
		if want >= 0 && int(w.Kind) != want {
			if best == nil {
				best = w // the right ident with another kind, if nothing better
			}
			continue
		}
		return w
	}
	return best
}

// xpMagVar is the airport's magnetic variation when the database has
// none: from a final approach leg (its magnetic course against the true
// bearing from the previous fix to the runway), else a nearby VOR or
// airport, else 0.
func xpMagVar(ap *AirportProcs, db *DB) float64 {
	for _, p := range ap.Approaches {
		legs := p.Common
		for i := 1; i < len(legs); i++ {
			l, prev := legs[i], legs[i-1]
			if l.Fix == nil || prev.Fix == nil || l.Fix.SubType != "runway" || !l.HasCourse || l.CourseTrue {
				continue
			}
			if geo.Distance(prev.Fix.Pos, l.Fix.Pos) < 2 {
				continue
			}
			return geo.Norm180(geo.Bearing(prev.Fix.Pos, l.Fix.Pos) - l.Course)
		}
	}
	if db != nil {
		for _, k := range []Kind{VOR, Airport} {
			for _, n := range db.Nearest(ap.Airport.Pos, k, 5, 300, nil) {
				if n.W.HasMagVar() {
					return n.W.MagVar
				}
			}
		}
	}
	return 0
}
