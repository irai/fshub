package navdb

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Cycle is an AIRAC cycle: aeronautical data changes on fixed dates 28 days
// apart (ICAO Annex 15). A cycle is named by the year of its effective date
// and its number in that year, "2409" for the ninth cycle of 2024. The zero
// Cycle means none is known.
type Cycle struct {
	Year int // 2024
	N    int // 1 to 14
}

// cycleDays is the length of an AIRAC cycle.
const cycleDays = 28

// cycleRef is the effective date of cycle 2401, the reference every other
// cycle is counted from (AIRAC dates are public).
var cycleRef = time.Date(2024, time.January, 25, 0, 0, 0, 0, time.UTC)

// IsZero reports whether no cycle is known.
func (c Cycle) IsZero() bool { return c.N == 0 }

// String is the cycle as the units show it: "2409".
func (c Cycle) String() string {
	if c.IsZero() {
		return ""
	}
	return fmt.Sprintf("%02d%02d", c.Year%100, c.N)
}

// CycleAt returns the cycle in effect at t.
func CycleAt(t time.Time) Cycle {
	days := floorDiv(t.Unix()-cycleRef.Unix(), 86400)
	eff := cycleRef.AddDate(0, 0, int(floorDiv(days, cycleDays))*cycleDays)
	return Cycle{Year: eff.Year(), N: (eff.YearDay()-1)/cycleDays + 1}
}

// floorDiv divides rounding towards minus infinity.
func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// Effective returns the date the cycle takes effect (00:00 UTC).
func (c Cycle) Effective() time.Time {
	if c.IsZero() {
		return time.Time{}
	}
	jan1 := time.Date(c.Year, time.January, 1, 0, 0, 0, 0, time.UTC)
	days := floorDiv(jan1.Unix()-cycleRef.Unix(), 86400)
	k := -floorDiv(-days, cycleDays) // the first cycle on or after 1 January
	return cycleRef.AddDate(0, 0, (int(k)+c.N-1)*cycleDays)
}

// Expires returns the date the cycle ends: the next cycle's effective date.
func (c Cycle) Expires() time.Time {
	if c.IsZero() {
		return time.Time{}
	}
	return c.Effective().AddDate(0, 0, cycleDays)
}

// ParseCycle reads a cycle named like "2409". It reports false for anything
// else, a cycle number the year does not have included.
func ParseCycle(s string) (Cycle, bool) {
	s = strings.TrimSpace(s)
	if len(s) != 4 {
		return Cycle{}, false
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return Cycle{}, false
	}
	c := Cycle{Year: 2000 + n/100, N: n % 100}
	if c.N < 1 || c.N > 14 || c.Effective().Year() != c.Year {
		return Cycle{}, false
	}
	return c, true
}

// CycleStatus says whether a cycle is current at a time.
type CycleStatus int

// Cycle statuses.
const (
	CycleCurrent CycleStatus = iota
	CycleExpired             // on or after Expires
	CycleNotYet              // before Effective
	CycleUnknown             // no cycle
)

// Status returns whether the cycle is current at t.
func (c Cycle) Status(t time.Time) CycleStatus {
	switch {
	case c.IsZero():
		return CycleUnknown
	case t.Before(c.Effective()):
		return CycleNotYet
	case !t.Before(c.Expires()):
		return CycleExpired
	}
	return CycleCurrent
}

// FormatDBDate formats a database date as Garmin units show it: "03-OCT-24"
// (GTN and GNS trainers).
func FormatDBDate(t time.Time) string {
	return strings.ToUpper(t.UTC().Format("02-Jan-06"))
}

// xplaneCycleRe finds the cycle in the header line of X-Plane's navigation
// files: "1200 Version - data cycle 2406, build 20251002, ...".
var xplaneCycleRe = regexp.MustCompile(`(?i)data cycle\s+(\d{4})`)

// xplaneHeaderCycle returns the cycle a header line of an X-Plane data file
// names.
func xplaneHeaderCycle(line string) (Cycle, bool) {
	m := xplaneCycleRe.FindStringSubmatch(line)
	if m == nil {
		return Cycle{}, false
	}
	return ParseCycle(m[1])
}

// Version describes where a navigation database came from and its cycle,
// for the units' database pages.
type Version struct {
	// Region names the data as the GTN's Region field does. fshub's data
	// is worldwide; the field names its source ("X-Plane").
	Region string
	// Cycle is the AIRAC cycle the data states, or zero when its files
	// state none.
	Cycle Cycle
}

// At returns the version the units show at t. Data whose files state no
// cycle (the simulator's own database, the open data, the demo data) is
// taken as current: the simulators update their navigation data every
// cycle, and OurAirports is updated daily. Its cycle is the one in effect
// at t.
func (v Version) At(t time.Time) Version {
	if v.Cycle.IsZero() {
		v.Cycle = CycleAt(t)
	}
	if v.Region == "" {
		v.Region = "Simulator"
	}
	return v
}

// SetVersion records where the database's data came from and its cycle.
func (db *DB) SetVersion(v Version) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.version = v
}

// Version returns what SetVersion recorded, or what the loaders found: the
// cycle of the X-Plane data loaded.
func (db *DB) Version() Version {
	db.mu.Lock()
	defer db.mu.Unlock()
	return db.version
}
