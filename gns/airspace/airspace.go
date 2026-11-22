// Package airspace holds controlled and special-use airspace read from
// user-supplied OpenAir files, with the lateral/vertical queries the
// navigator needs for map drawing, alert messages and the Nearest Airspace
// page.
//
// Nothing is shipped: the pilot provides the OpenAir file (see gns/README.md
// for the clean-room rules). Geometry is held as densified polygons on the
// sphere; queries work in a local flat projection around the query point,
// which is accurate for airspace-sized shapes (tens of miles).
package airspace

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/irai/fshub/gns/geo"
)

// Class is the airspace classification, normalised from the OpenAir AC record.
type Class int

const (
	ClassUnknown Class = iota
	ClassA
	ClassB
	ClassC
	ClassD
	ClassE
	ClassF
	ClassG
	ClassCTR
	ClassCTA
	ClassTMA
	ClassRestricted
	ClassProhibited
	ClassDanger
	ClassMOA
	ClassOther // gliding, wave windows, TMZ/RMZ and anything not listed above
)

var classNames = [...]string{"Unspecified", "Class A", "Class B", "Class C", "Class D", "Class E", "Class F", "Class G",
	"CTR", "CTA", "TMA", "Restricted", "Prohibited", "Danger", "MOA", "Other"}

func (c Class) String() string {
	if c >= 0 && int(c) < len(classNames) {
		return classNames[c]
	}
	return "?"
}

// parseClass maps an OpenAir AC value to a Class.
func parseClass(s string) Class {
	switch s {
	case "A":
		return ClassA
	case "B":
		return ClassB
	case "C":
		return ClassC
	case "D":
		return ClassD
	case "E":
		return ClassE
	case "F":
		return ClassF
	case "G":
		return ClassG
	case "CTR":
		return ClassCTR
	case "CTA":
		return ClassCTA
	case "TMA":
		return ClassTMA
	case "R", "TRA", "TSA":
		return ClassRestricted
	case "P":
		return ClassProhibited
	case "Q":
		return ClassDanger
	case "MOA":
		return ClassMOA
	case "", "UNKNOWN", "UNCLASSIFIED":
		return ClassUnknown
	}
	return ClassOther
}

// AlarmGroup is one of the per-type On/Off airspace alarm settings
// (pilot guide, AUX Setup 1 "CDI / Alarms"). Prohibited areas always alert.
type AlarmGroup int

const (
	AlarmClassB AlarmGroup = iota // Class A, Class B, TMA
	AlarmClassC                   // Class C, CTA
	AlarmClassD                   // Class D, CTR
	AlarmRestricted
	AlarmMOAOther // "MOAs & Other Airspace": MOA, danger, Class E/F/G, other
	AlarmGroups
	AlarmProhibited AlarmGroup = -1 // not switchable
)

// AlarmGroupNames are the Setup 1 labels for each switchable group.
var AlarmGroupNames = [AlarmGroups]string{"CLASS B/TMA", "CLASS C/CTA", "CLASS D", "RESTRICTED", "MOA/OTHER"}

// AlarmGroup returns the Setup 1 alarm group the class belongs to.
func (c Class) AlarmGroup() AlarmGroup {
	switch c {
	case ClassA, ClassB, ClassTMA:
		return AlarmClassB
	case ClassC, ClassCTA:
		return AlarmClassC
	case ClassD, ClassCTR:
		return AlarmClassD
	case ClassRestricted:
		return AlarmRestricted
	case ClassProhibited:
		return AlarmProhibited
	}
	return AlarmMOAOther
}

// Ref is the reference of a vertical limit.
type Ref int

const (
	RefMSL Ref = iota
	RefAGL
	RefFL
	RefSurface
	RefUnlimited
	RefUnknown
)

// Limit is a floor or ceiling.
type Limit struct {
	Ref Ref
	Ft  float64 // feet (MSL / AGL), or flight level * 100
}

// Feet returns the limit as feet for comparison with GPS altitude, with no
// terrain model: AGL limits are taken as feet above sea level, and flight
// levels as pressure altitude = altitude (standard pressure).
func (l Limit) Feet(ceiling bool) float64 { return l.FeetOver(ceiling, Ground{}) }

// Ground is the terrain elevation used for AGL and surface limits.
type Ground struct {
	Ft float64
	OK bool // Ft is known (terrain tiles cover the position)
}

// FeetOver is Feet with AGL and surface limits taken above the given ground
// elevation when it is known.
func (l Limit) FeetOver(ceiling bool, g Ground) float64 {
	switch l.Ref {
	case RefSurface:
		if g.OK {
			return g.Ft
		}
		return 0
	case RefAGL:
		if g.OK {
			return l.Ft + g.Ft
		}
		return l.Ft
	case RefUnlimited:
		return math.Inf(1)
	case RefUnknown:
		if ceiling {
			return math.Inf(1)
		}
		return 0
	}
	return l.Ft
}

// String formats the limit as on the Airspace Information page (pilot
// guide examples: "11000ft msl", "500ft agl", "Unlimited", "Surface").
func (l Limit) String() string {
	switch l.Ref {
	case RefMSL:
		if l.Ft == 0 {
			return "MSL"
		}
		return fmt.Sprintf("%.0fft msl", l.Ft)
	case RefAGL:
		return fmt.Sprintf("%.0fft agl", l.Ft)
	case RefFL:
		return fmt.Sprintf("FL%03.0f", l.Ft/100)
	case RefSurface:
		return "Surface"
	case RefUnlimited:
		return "Unlimited"
	}
	return "Unknown"
}

// Airspace is one OpenAir airspace.
type Airspace struct {
	Name    string
	Class   Class
	AC      string // the raw OpenAir class
	Floor   Limit
	Ceiling Limit
	Freq    string       // AF record (MHz), if present
	Station string       // AG record (controlling agency / call sign), if present
	Points  []geo.LatLon // closed boundary (first point not repeated)

	minLat, maxLat, minLon, maxLon float64
}

func (a *Airspace) bounds() {
	a.minLat, a.maxLat, a.minLon, a.maxLon = 90, -90, 180, -180
	for _, p := range a.Points {
		a.minLat = math.Min(a.minLat, p.Lat)
		a.maxLat = math.Max(a.maxLat, p.Lat)
		a.minLon = math.Min(a.minLon, p.Lon)
		a.maxLon = math.Max(a.maxLon, p.Lon)
	}
}

// nearBox reports whether p is within radiusNM of the airspace's bounding box.
func (a *Airspace) nearBox(p geo.LatLon, radiusNM float64) bool {
	dLat := radiusNM / 60
	c := math.Cos(p.Lat * math.Pi / 180)
	if c < 0.01 {
		c = 0.01
	}
	dLon := radiusNM / (60 * c)
	return p.Lat >= a.minLat-dLat && p.Lat <= a.maxLat+dLat && p.Lon >= a.minLon-dLon && p.Lon <= a.maxLon+dLon
}

// local projects the boundary onto a flat plane (NM) centred on o.
func (a *Airspace) local(o geo.LatLon) [][2]float64 {
	c := math.Cos(o.Lat * math.Pi / 180)
	pts := make([][2]float64, len(a.Points))
	for i, p := range a.Points {
		pts[i] = [2]float64{geo.Norm180(p.Lon-o.Lon) * c * 60, (p.Lat - o.Lat) * 60}
	}
	return pts
}

// ContainsLatLon reports whether p is inside the lateral boundary.
func (a *Airspace) ContainsLatLon(p geo.LatLon) bool {
	if len(a.Points) < 3 || !a.nearBox(p, 0) {
		return false
	}
	pts := a.local(p)
	in := false
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		yi, yj := pts[i][1], pts[j][1]
		if (yi > 0) != (yj > 0) {
			x := pts[i][0] + (0-yi)*(pts[j][0]-pts[i][0])/(yj-yi)
			if x > 0 {
				in = !in
			}
		}
	}
	return in
}

// InVertical reports whether altFt is between the floor and ceiling, each
// widened by bufferFt (the Setup 1 altitude buffer).
func (a *Airspace) InVertical(altFt, bufferFt float64) bool {
	return a.InVerticalOver(altFt, bufferFt, Ground{})
}

// InVerticalOver is InVertical with AGL limits above ground g.
func (a *Airspace) InVerticalOver(altFt, bufferFt float64, g Ground) bool {
	return altFt >= a.Floor.FeetOver(false, g)-bufferFt && altFt <= a.Ceiling.FeetOver(true, g)+bufferFt
}

// Contains reports whether the 3-D position is inside the airspace.
func (a *Airspace) Contains(p geo.LatLon, altFt, bufferFt float64) bool {
	return a.InVertical(altFt, bufferFt) && a.ContainsLatLon(p)
}

// BoundaryNM returns the lateral distance from p to the boundary (0 inside).
func (a *Airspace) BoundaryNM(p geo.LatLon) float64 {
	if a.ContainsLatLon(p) {
		return 0
	}
	pts := a.local(p)
	best := math.Inf(1)
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		best = math.Min(best, segDist(pts[j], pts[i]))
	}
	return best
}

// segDist is the distance from the origin to segment ab.
func segDist(a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	l2 := dx*dx + dy*dy
	t := 0.0
	if l2 > 0 {
		t = math.Max(0, math.Min(1, -(a[0]*dx+a[1]*dy)/l2))
	}
	return math.Hypot(a[0]+t*dx, a[1]+t*dy)
}

// EntryNM returns the distance along the true track trk from p at which the
// lateral boundary is first crossed inwards, if within maxNM. It returns
// 0, true when p is already inside.
func (a *Airspace) EntryNM(p geo.LatLon, trk, maxNM float64) (float64, bool) {
	if a.ContainsLatLon(p) {
		return 0, true
	}
	if !a.nearBox(p, maxNM) {
		return 0, false
	}
	s, c := math.Sincos(trk * math.Pi / 180)
	pts := a.local(p)
	best := math.Inf(1)
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		// solve t*(s,c) = A + u*(B-A), t >= 0, 0 <= u <= 1
		ax, ay := pts[j][0], pts[j][1]
		ex, ey := pts[i][0]-ax, pts[i][1]-ay
		den := s*(-ey) - c*(-ex)
		if math.Abs(den) < 1e-12 {
			continue
		}
		t := (ax*(-ey) - ay*(-ex)) / den
		u := (s*ay - c*ax) / den
		if t >= 0 && u >= 0 && u <= 1 && t < best {
			best = t
		}
	}
	if best <= maxNM {
		return best, true
	}
	return 0, false
}

// Set is a collection of airspaces.
type Set struct {
	All []*Airspace
	// Warnings lists OpenAir lines that could not be understood (with line
	// numbers); they are skipped.
	Warnings []string
}

// Len returns the number of airspaces.
func (s *Set) Len() int {
	if s == nil {
		return 0
	}
	return len(s.All)
}

// InBox returns the airspaces whose bounding box is within radiusNM of p (a
// cheap pre-filter, e.g. for drawing).
func (s *Set) InBox(p geo.LatLon, radiusNM float64) []*Airspace {
	if s == nil {
		return nil
	}
	var out []*Airspace
	for _, a := range s.All {
		if a.nearBox(p, radiusNM) {
			out = append(out, a)
		}
	}
	return out
}

// Near returns the airspaces whose lateral boundary is within radiusNM of p.
func (s *Set) Near(p geo.LatLon, radiusNM float64) []*Airspace {
	if s == nil {
		return nil
	}
	var out []*Airspace
	for _, a := range s.All {
		if a.nearBox(p, radiusNM) && a.BoundaryNM(p) <= radiusNM {
			out = append(out, a)
		}
	}
	return out
}

// At returns the airspaces containing p laterally (any altitude), smallest first.
func (s *Set) At(p geo.LatLon) []*Airspace {
	if s == nil {
		return nil
	}
	var out []*Airspace
	for _, a := range s.All {
		if a.ContainsLatLon(p) {
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return (out[i].maxLat-out[i].minLat)*(out[i].maxLon-out[i].minLon) < (out[j].maxLat-out[j].minLat)*(out[j].maxLon-out[j].minLon)
	})
	return out
}

// Status is an airspace alert condition (pilot guide, Nearest Airspace Page).
// Lower values are more urgent.
type Status int

const (
	StatusInside    Status = iota // "Inside of airspace" / message "Inside Airspace"
	StatusAheadNear               // "Ahead < 2nm" / "Airspace near and ahead"
	StatusNear                    // "Within 2nm of airspace" / "Near airspace less than 2nm"
	StatusAhead                   // "Ahead" / "Airspace ahead -- less than 10 minutes"
	StatusNone
)

// String is the status text on the Nearest Airspace page.
func (s Status) String() string {
	return [...]string{"Inside of airspace", "Ahead < 2nm", "Within 2nm of airspace", "Ahead", ""}[s]
}

// Message is the alert message text for the status (pilot guide wording).
func (s Status) Message() string {
	return [...]string{"Inside Airspace", "Airspace near and ahead", "Near airspace less than 2nm", "Airspace ahead -- less than 10 minutes", ""}[s]
}

// Alert distances and times from the pilot guide.
const (
	NearNM       = 2.0
	AheadMinutes = 10.0
	// MinProjectGS is the ground speed below which no course projection is
	// made (the aircraft is treated as stationary).
	MinProjectGS = 30.0
)

// Aircraft is the state used for alerting.
type Aircraft struct {
	Pos       geo.LatLon
	TrackTrue float64
	GSKt      float64
	AltFt     float64
	// Ground is the terrain elevation below the aircraft, used for AGL
	// floors and ceilings (unknown: AGL taken as MSL).
	Ground Ground
}

// Alert is one airspace with its condition.
type Alert struct {
	A        *Airspace
	Status   Status
	DistNM   float64       // lateral distance to the boundary (0 inside)
	ToEntry  time.Duration // projected time to entry (0 when inside or not ahead)
	EntryNM  float64
	Entering bool // projected to enter on the current course
}

// Assess returns the alert condition of every airspace near the aircraft,
// most urgent first. The aircraft is assumed to hold its altitude; the
// vertical limits are widened by bufferFt.
func (s *Set) Assess(ac Aircraft, bufferFt float64) []Alert {
	if s == nil {
		return nil
	}
	ahead := 0.0
	if ac.GSKt >= MinProjectGS {
		ahead = ac.GSKt * AheadMinutes / 60
	}
	radius := math.Max(NearNM, ahead)
	var out []Alert
	for _, a := range s.All {
		if !a.nearBox(ac.Pos, radius) || !a.InVerticalOver(ac.AltFt, bufferFt, ac.Ground) {
			continue
		}
		al := Alert{A: a, Status: StatusNone, DistNM: a.BoundaryNM(ac.Pos)}
		if al.DistNM == 0 {
			al.Status = StatusInside
			out = append(out, al)
			continue
		}
		if ahead > 0 {
			if d, ok := a.EntryNM(ac.Pos, ac.TrackTrue, ahead); ok {
				al.Entering, al.EntryNM = true, d
				al.ToEntry = time.Duration(d / ac.GSKt * float64(time.Hour))
			}
		}
		switch {
		case al.DistNM <= NearNM && al.Entering:
			al.Status = StatusAheadNear
		case al.DistNM <= NearNM:
			al.Status = StatusNear
		case al.Entering:
			al.Status = StatusAhead
		default:
			continue
		}
		out = append(out, al)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Status != out[j].Status {
			return out[i].Status < out[j].Status
		}
		if out[i].ToEntry != out[j].ToEntry {
			return out[i].ToEntry < out[j].ToEntry
		}
		return out[i].DistNM < out[j].DistNM
	})
	return out
}
