package nav

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// Along Track waypoints and user-defined holds: what the pilot adds to a
// flight plan's waypoints (GTN PG 4.2.1.4 and 4.2.3; GNC 355 PG "Hold at
// Waypoint").
//
// Both are plan waypoints of their own, with a PlanLeg:
//
//   - an Along Track (ATK) waypoint is a point on the plan's path a whole
//     number of miles before or after a waypoint. Its position is set when it
//     is made and never moves, whatever happens to the plan afterwards;
//   - a user hold is an HM leg behind the waypoint it is at, on a copy of that
//     waypoint, just as a procedure's hold is. Sequencing onto it suspends the
//     plan until the pilot leaves the hold.

// AlongTrack says where an ATK waypoint is: NM along the plan from the
// waypoint Ref, negative before it.
type AlongTrack struct {
	Ref string
	NM  int
}

// Ident is the waypoint's name, "NPBR -14" or "NPBR +30" (trainer).
func (a AlongTrack) Ident() string { return fmt.Sprintf("%s %+d", a.Ref, a.NM) }

// Name is the line under the ident, "14.0 NM Before NPBR" (trainer).
func (a AlongTrack) Name() string {
	if a.NM < 0 {
		return fmt.Sprintf("%.1f NM Before %s", float64(-a.NM), a.Ref)
	}
	return fmt.Sprintf("%.1f NM After %s", float64(a.NM), a.Ref)
}

// MaxATKNM is the furthest an ATK waypoint can be from its reference (PG
// 4.2.1.4: 1 to 200 NM).
const MaxATKNM = 200

// Errors of InsertATK.
var (
	// ErrATKRange: the point is not on the leg before or after the waypoint.
	ErrATKRange = errors.New("nav: along track offset out of range")
	// ErrATK: no waypoint can be made there: no offset, or there is one
	// already (trainer: "Along Track Waypoint could not be created").
	ErrATK = errors.New("nav: along track waypoint could not be created")
)

// UserHold is a hold the pilot defines at a waypoint.
type UserHold struct {
	Course float64       // inbound course, degrees true
	Left   bool          // left turns
	Time   time.Duration // straight leg time, when DistNM is 0
	DistNM float64       // straight leg length
	EFC    time.Time     // expect further clearance, a reminder only (zero: none)
}

// DefaultHoldNM is the straight leg length a hold by distance starts with
// (trainer).
const DefaultHoldNM = 4.0

// leg is h as the HM leg of a hold at fix. Its segment and procedure are
// those of the fix's leg, so removing the procedure removes its hold.
func (h UserHold) leg(fix *navdb.Waypoint, at *PlanLeg) *PlanLeg {
	l := &PlanLeg{Type: "HM", User: true, EFC: h.EFC, Course: geo.Norm360(h.Course), HasCourse: true, Turn: 'R'}
	if h.Left {
		l.Turn = 'L'
	}
	l.Src = navdb.Leg{Type: "HM", Fix: fix, DistNM: h.DistNM}
	if h.DistNM <= 0 {
		l.Src.HoldMin = h.Time.Minutes()
	}
	if at != nil {
		l.Seg, l.Proc = at.Seg, at.Proc
	}
	return l
}

// IsUserHold reports a hold the pilot defined.
func (l *PlanLeg) IsUserHold() bool { return l != nil && l.User && l.IsHold() }

// IsHoldAt reports a hold whose fix is at p.
func (l *PlanLeg) IsHoldAt(p geo.LatLon) bool {
	return l != nil && l.IsHold() && l.Src.Fix != nil && geo.Distance(l.Src.Fix.Pos, p) < 0.1
}

// UserHold returns the pilot's definition of a user hold leg.
func (l *PlanLeg) UserHold() UserHold {
	return UserHold{Course: l.Course, Left: l.Turn == 'L', DistNM: l.Src.DistNM, EFC: l.EFC,
		Time: time.Duration(math.Round(l.Src.HoldMin*60)) * time.Second}
}

// setLeg gives plan waypoint w a leg.
func (fp *FlightPlan) setLeg(w *navdb.Waypoint, l *PlanLeg) {
	if fp.legs == nil {
		fp.legs = map[*navdb.Waypoint]*PlanLeg{}
	}
	fp.legs[w] = l
}

// Enroute reports whether w is in the en route part of the plan: not a
// waypoint of a procedure. The pilot's ATK waypoints and holds there are.
func (fp *FlightPlan) Enroute(w *navdb.Waypoint) bool {
	l := fp.Leg(w)
	return l == nil || l.Seg == SegEnroute
}

// HoldAt returns the user hold at plan waypoint i: the plan index after it
// when a user hold is there, else -1.
func (fp *FlightPlan) HoldAt(i int) int {
	if fp == nil || i < 0 || i+1 >= len(fp.Waypoints) {
		return -1
	}
	if fp.Leg(fp.Waypoints[i+1]).IsUserHold() && !fp.Leg(fp.Waypoints[i]).IsUserHold() {
		return i + 1
	}
	return -1
}

// ATK returns what plan waypoint w is along track from, or nil when it is
// not an ATK waypoint.
func (fp *FlightPlan) ATK(w *navdb.Waypoint) *AlongTrack {
	if l := fp.Leg(w); l != nil {
		return l.ATK
	}
	return nil
}

// atkNeighbour is the plan index of the nearest waypoint before (dir -1) or
// after (dir 1) i that is neither an ATK waypoint nor a user hold, or -1. An
// offset is limited by the leg to it, whatever ATK waypoints are on the leg
// already (trainer).
func (fp *FlightPlan) atkNeighbour(i, dir int) int {
	for j := i + dir; j >= 0 && j < len(fp.Waypoints); j += dir {
		if l := fp.Leg(fp.Waypoints[j]); !l.IsUserHold() && (l == nil || l.ATK == nil) {
			return j
		}
	}
	return -1
}

// ATKLimits returns the offsets an ATK waypoint at plan waypoint i can have:
// up to -lo NM before it and hi NM after it, each 0 when there is no straight
// leg on that side.
func (fp *FlightPlan) ATKLimits(i int) (lo, hi int) {
	if fp == nil || i < 0 || i >= len(fp.Waypoints) || !fp.CanATK(i) {
		return 0, 0
	}
	// the leg flown to waypoint k must be a straight one between two fixes
	straight := func(k int) bool {
		l := fp.Leg(fp.Waypoints[k])
		return l == nil || !l.Arc && !l.courseLeg() && !l.IsHold() && l.Type != "PI"
	}
	limit := func(j int) int {
		d := geo.Distance(fp.Waypoints[i].Pos, fp.Waypoints[j].Pos)
		return min(MaxATKNM, int(d+0.05)) // the leg as shown, in tenths
	}
	if j := fp.atkNeighbour(i, -1); j >= 0 && straight(i) {
		lo = -limit(j)
	}
	if j := fp.atkNeighbour(i, 1); j >= 0 && straight(j) {
		hi = limit(j)
	}
	return lo, hi
}

// CanATK reports whether plan waypoint i can be the reference of an ATK
// waypoint: an en route waypoint, not itself an ATK waypoint or a hold. The
// trainer's Along Track key is grey on the waypoints of an approach.
func (fp *FlightPlan) CanATK(i int) bool { return fp.Leg(fp.Waypoints[i]) == nil }

// placeATK works out an ATK waypoint nm along the plan from waypoint i: the
// waypoint, its leg and the plan index it goes at.
func (fp *FlightPlan) placeATK(i, nm int) (*navdb.Waypoint, *PlanLeg, int, error) {
	lo, hi := fp.ATKLimits(i)
	if nm == 0 {
		return nil, nil, 0, ErrATK
	}
	if nm < lo || nm > hi {
		return nil, nil, 0, ErrATKRange
	}
	ref := fp.Waypoints[i]
	dir, d := 1, float64(nm)
	if nm < 0 {
		dir, d = -1, float64(-nm)
	}
	end := fp.atkNeighbour(i, dir)
	pos := geo.Destination(ref.Pos, geo.Bearing(ref.Pos, fp.Waypoints[end].Pos), d)
	// in order along the leg: past the ATK waypoints nearer the reference, and
	// past the reference's own hold
	at := i
	if dir > 0 {
		at = i + 1
		if fp.HoldAt(i) >= 0 {
			at++
		}
	}
	for {
		j := at // the waypoint the new one would go in front of
		if dir < 0 {
			j = at - 1
		}
		if j < 0 || j >= len(fp.Waypoints) || j == end {
			break
		}
		w := fp.Waypoints[j]
		if geo.Distance(w.Pos, pos) < 0.05 {
			return nil, nil, 0, ErrATK
		}
		if geo.Distance(ref.Pos, w.Pos) > d {
			break
		}
		at += dir
	}
	atk := AlongTrack{Ref: ref.Ident, NM: nm}
	l := &PlanLeg{Type: "TF", ATK: &atk}
	// it belongs to the part of the plan its leg is in
	to := fp.Leg(ref)
	if dir > 0 {
		to = fp.Leg(fp.Waypoints[end])
	}
	if to != nil && to.Proc != nil {
		l.Seg, l.Proc = to.Seg, to.Proc
	}
	return navdb.NewUserWaypoint(atk.Ident(), atk.Name(), pos), l, at, nil
}

// InsertATK adds an ATK waypoint nm along the plan from waypoint i (negative
// before it) and returns its plan index.
func (fp *FlightPlan) InsertATK(i, nm int) (int, error) {
	w, l, at, err := fp.placeATK(i, nm)
	if err != nil {
		return 0, err
	}
	fp.Insert(at, w)
	fp.setLeg(w, l)
	return at, nil
}

// SetHold adds a user hold at plan waypoint i, or changes the one there. It
// returns the hold's plan index, or -1 when i cannot have one.
func (fp *FlightPlan) SetHold(i int, h UserHold) int {
	if fp == nil || i < 0 || i >= len(fp.Waypoints) || !fp.CanHold(i) {
		return -1
	}
	fix := fp.Waypoints[i]
	l := h.leg(fix, fp.Leg(fix))
	if j := fp.HoldAt(i); j >= 0 {
		fp.setLeg(fp.Waypoints[j], l)
		return j
	}
	w := *fix
	fp.Insert(i+1, &w)
	fp.setLeg(&w, l)
	return i + 1
}

// DropPastEFC clears the EFC times that have passed, of a stored plan's holds.
func (fp *FlightPlan) DropPastEFC(now time.Time) {
	for i := range fp.Waypoints {
		if j := fp.HoldAt(i); j >= 0 {
			if h := fp.Leg(fp.Waypoints[j]).UserHold(); h.EFC.Before(now) {
				h.EFC = time.Time{}
				fp.SetHold(i, h)
			}
		}
	}
}

// CanHold reports whether plan waypoint i can have a user hold: it is a fix.
func (fp *FlightPlan) CanHold(i int) bool {
	l := fp.Leg(fp.Waypoints[i])
	return l == nil || !l.IsHold() && !l.courseLeg() && l.Type != "PI"
}

// HoldCourse is the inbound course (true) a hold at plan waypoint i starts
// with: the course the plan arrives on, or leaves on at its first waypoint
// (trainer).
func (fp *FlightPlan) HoldCourse(i int) float64 {
	w := fp.Waypoints[i]
	if l := fp.Leg(w); l != nil && l.Type == "CF" && l.HasCourse {
		return l.Course
	}
	for j := i - 1; j >= 0; j-- {
		if p := fp.Waypoints[j]; geo.Distance(p.Pos, w.Pos) > 0.05 {
			return geo.Norm360(geo.Bearing(w.Pos, p.Pos) + 180)
		}
	}
	for j := i + 1; j < len(fp.Waypoints); j++ {
		if n := fp.Waypoints[j]; geo.Distance(n.Pos, w.Pos) > 0.05 {
			return geo.Bearing(w.Pos, n.Pos)
		}
	}
	return 0
}

// AddATK adds an ATK waypoint nm along the active plan from waypoint i,
// keeping the active leg's TO waypoint; an ATK waypoint put on the active leg
// ahead of the aircraft becomes the TO waypoint, as it is the next one to
// pass.
func (e *Engine) AddATK(i, nm int) error {
	if e.plan == nil || i < 0 || i >= len(e.plan.Waypoints) {
		return ErrATK
	}
	w, l, at, err := e.plan.placeATK(i, nm)
	if err != nil {
		return err
	}
	onActive := e.planNav && e.direct == nil && at == e.activeIdx
	ahead := onActive && e.last.Valid && geo.AlongTrack(e.plan.Waypoints[at-1].Pos, w.Pos, e.last.Pos) < geo.Distance(e.plan.Waypoints[at-1].Pos, w.Pos)
	e.plan.setLeg(w, l)
	e.insertPlain(at, w)
	if ahead {
		e.activeIdx = at
	}
	e.PlanChanged()
	return nil
}

// SetHold adds a user hold at plan waypoint i of the active plan, or changes
// the one there, keeping the active leg.
func (e *Engine) SetHold(i int, h UserHold) bool {
	if e.plan == nil {
		return false
	}
	n := len(e.plan.Waypoints)
	j := e.plan.SetHold(i, h)
	if j < 0 {
		return false
	}
	if len(e.plan.Waypoints) > n && e.planNav && j <= e.activeIdx {
		e.activeIdx++
	}
	e.PlanChanged()
	return true
}

// ---- sharing ----

// SharedUserLeg is an ATK waypoint or a user hold in a SharedPlan or a
// stored plan. At is its 1-based index in the whole plan, with the
// procedures' waypoints and the other user legs in it.
type SharedUserLeg struct {
	At  int    `json:"at"`
	Ref string `json:"ref"` // ident of the ATK's reference, or of the hold's fix

	// an ATK waypoint: its offset, never 0, and its position, which is not
	// worked out again as the plan may have changed since it was made
	ATK int     `json:"atk,omitempty"`
	Lat float64 `json:"lat,omitempty"`
	Lon float64 `json:"lon,omitempty"`

	// a user hold (ATK is 0)
	Course float64 `json:"course,omitempty"` // inbound, degrees true
	Left   bool    `json:"left,omitempty"`
	Secs   int     `json:"secs,omitempty"`   // leg time
	DistNM float64 `json:"distNM,omitempty"` // leg length, instead of the time
	EFC    int64   `json:"efc,omitempty"`    // Unix seconds
}

// WithoutUserLegs is a copy of the plan without its ATK waypoints and user
// holds, for the units that have neither.
func (fp *FlightPlan) WithoutUserLegs() *FlightPlan {
	out := fp.Clone()
	for i := len(out.Waypoints) - 1; i >= 0; i-- {
		if l := out.Leg(out.Waypoints[i]); l != nil && (l.ATK != nil || l.IsUserHold()) {
			out.Remove(i)
		}
	}
	return out
}

// Lap is once round a shared hold at fix, for the maps of units that have the
// plan from the bus; nil for an ATK waypoint.
func (s SharedUserLeg) Lap(fix geo.LatLon, gsKt, altFt float64) []geo.LatLon {
	if s.ATK != 0 {
		return nil
	}
	fp := &FlightPlan{Waypoints: []*navdb.Waypoint{{Ident: s.Ref, Pos: fix}}}
	return HoldLap(fp.Leg(fp.Waypoints[fp.SetHold(0, s.hold())]), gsKt, altFt)
}

// ShareUserLegs lists the plan's ATK waypoints and user holds.
func (fp *FlightPlan) ShareUserLegs() []SharedUserLeg {
	if fp == nil {
		return nil
	}
	var out []SharedUserLeg
	for i, w := range fp.Waypoints {
		l := fp.Leg(w)
		switch {
		case l == nil:
		case l.ATK != nil:
			out = append(out, SharedUserLeg{At: i + 1, Ref: l.ATK.Ref, ATK: l.ATK.NM, Lat: w.Pos.Lat, Lon: w.Pos.Lon})
		case l.IsUserHold():
			out = append(out, shareHold(i+1, w.Ident, l))
		}
	}
	return out
}

// AddUserLegs puts shared ATK waypoints and user holds back in a plan that
// has everything else. One that no longer fits is left out: a hold whose
// waypoint is missing, because a procedure was not found, say.
func (fp *FlightPlan) AddUserLegs(ls []SharedUserLeg) {
	if fp == nil {
		return
	}
	for _, s := range ls {
		i := s.At - 1
		if s.ATK != 0 {
			if i < 1 || i >= len(fp.Waypoints) {
				continue // always between two waypoints
			}
			atk := AlongTrack{Ref: s.Ref, NM: s.ATK}
			w := navdb.NewUserWaypoint(atk.Ident(), atk.Name(), geo.LatLon{Lat: s.Lat, Lon: s.Lon})
			l := &PlanLeg{Type: "TF", ATK: &atk}
			if to := fp.Leg(fp.Waypoints[i]); to != nil && to.Proc != nil {
				l.Seg, l.Proc = to.Seg, to.Proc
			}
			fp.Insert(i, w)
			fp.setLeg(w, l)
			continue
		}
		if i < 1 || i > len(fp.Waypoints) || !strings.EqualFold(fp.Waypoints[i-1].Ident, s.Ref) {
			continue
		}
		fp.SetHold(i-1, s.hold())
	}
}

// hold is the user hold s describes.
func (s SharedUserLeg) hold() UserHold {
	h := UserHold{Course: s.Course, Left: s.Left, DistNM: s.DistNM, Time: time.Duration(s.Secs) * time.Second}
	if s.EFC != 0 {
		h.EFC = time.Unix(s.EFC, 0).UTC()
	}
	return h
}

// shareHold is user hold leg l, at 1-based plan index at on waypoint ident.
func shareHold(at int, ident string, l *PlanLeg) SharedUserLeg {
	h := l.UserHold()
	s := SharedUserLeg{At: at, Ref: ident, Course: h.Course, Left: h.Left, DistNM: h.DistNM}
	if h.DistNM <= 0 {
		s.Secs = int(h.Time.Seconds())
	}
	if !h.EFC.IsZero() {
		s.EFC = h.EFC.Unix()
	}
	return s
}

func sameUserLegs(a, b []SharedUserLeg) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
