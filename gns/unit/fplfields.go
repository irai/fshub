package unit

import (
	"fmt"
	"image"
	"math"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
)

// Active Flight Plan data columns (pilot guide "Change Fields?"; trainer
// SELECT FIELD TYPE window). The last column also offers ESA.
type fplField int

const (
	fldCUM fplField = iota
	fldDIS
	fldDTK
	fldESA
	fldETA
	fldETE
)

var fplFieldNames = [...]string{"CUM", "DIS", "DTK", "ESA", "ETA", "ETE"}
var fplFieldDesc = [...]string{"Cumultv Dist.", "Leg Distance", "Desired Track", "Enrte Safe Alt", "Est Time Arvl", "Est Time Enrte"}

func (f fplField) String() string { return fplFieldNames[f] }

// defaultFPLFields: DTK, DIS and CUM (pilot guide). The trainer labels its
// third column "ALT" and repeats the leg distance there; see
// gns/checks/2026-11-22-fpl-fidelity.md.
var defaultFPLFields = [3]fplField{fldDTK, fldDIS, fldCUM}

// fieldChoices are the types offered for column col.
func fieldChoices(col int) []fplField {
	if col == 2 {
		return []fplField{fldCUM, fldDIS, fldDTK, fldESA, fldETA, fldETE}
	}
	return []fplField{fldCUM, fldDIS, fldDTK, fldETA, fldETE}
}

// fplRowData is what the active (or a stored) plan shows for waypoint i.
type fplRowData struct {
	blank   bool    // flown leg, or every row during a direct-to off the plan
	hold    bool    // holding leg: DTK shows "hold"
	dtk     float64 // magnetic
	dis     float64 // leg length, or distance from the aircraft on the active row
	cum     float64 // distance along the route from the aircraft (or plan start)
	from    geo.LatLon
	hasFrom bool
}

// fplData computes the rows of fp. Trainer: rows before the active one are
// blank; the active row shows the course being flown and the distance from
// the aircraft; later rows the legs; CUM accumulates from the aircraft.
func (u *Unit) fplData(fp *nav.FlightPlan, stored bool) []fplRowData {
	if fp == nil {
		return nil
	}
	w := fp.Waypoints
	rows := make([]fplRowData, len(w))
	active := -1
	offPlan := false
	if !stored {
		active = u.Nav.ActiveIndex()
		offPlan = u.Nav.DirectTarget() != nil && active < 0
	}
	cum := 0.0
	for i := range w {
		r := &rows[i]
		switch {
		case offPlan || (active >= 0 && i < active):
			r.blank = true
			continue
		case active >= 0 && i == active && (i > 0 || u.Nav.DirectTarget() == w[0]):
			// active row (also a direct-to the first waypoint): from the aircraft
			r.dtk, r.dis = u.sol.DTKMag, u.sol.DISNM
			r.from, r.hasFrom = u.state.Pos, true
		case i == 0:
			r.blank = true
			continue
		default:
			r.dtk = geo.Bearing(w[i-1].Pos, w[i].Pos) - u.state.MagVar
			r.dis = legLength(fp.Leg(w[i]), w[i-1].Pos, w[i])
			r.from, r.hasFrom = w[i-1].Pos, true
		}
		if l := fp.Leg(w[i]); l != nil && l.IsHold() {
			r.hold = true
		}
		cum += r.dis
		r.cum = cum
	}
	return rows
}

// legLength is the distance flown from prev to w: along the arc for RF and
// DME-arc (AF) legs, else the great-circle distance.
// l is w's procedure leg, or nil.
func legLength(l *nav.PlanLeg, prev geo.LatLon, w *navdb.Waypoint) float64 {
	if l == nil || !l.Arc || l.Radius <= 0 {
		return geo.Distance(prev, w.Pos)
	}
	a := geo.Norm360(geo.Bearing(l.Center, w.Pos) - geo.Bearing(l.Center, prev)) // clockwise sweep
	if l.Turn == 'L' {
		a = 360 - a
	}
	if a > 359.9 {
		a = 0
	}
	return a * math.Pi / 180 * l.Radius
}

// fplValue formats column type f of row i.
func (u *Unit) fplValue(f fplField, fp *nav.FlightPlan, rows []fplRowData, i int) string {
	r := rows[i]
	if r.blank {
		if i == 0 {
			return ""
		}
		switch f {
		case fldDTK:
			return "___"
		case fldDIS, fldCUM:
			return "__._"
		case fldESA:
			return "____"
		}
		return "__:__"
	}
	gs := u.sol.GSKt
	switch f {
	case fldDTK:
		if r.hold {
			return "hold"
		}
		return fmtDeg(r.dtk)
	case fldDIS:
		return fmtNM(r.dis)
	case fldCUM:
		return fmtNM(r.cum)
	case fldETE:
		if gs < 1 {
			return "__:__"
		}
		return fmtDur(time.Duration(r.dis / gs * float64(time.Hour)))
	case fldETA:
		if gs < 1 || !u.state.Valid {
			return "__:__"
		}
		return u.fmtClock(u.state.Time.Add(time.Duration(r.cum / gs * float64(time.Hour))))
	case fldESA:
		if u.terr.db == nil || !r.hasFrom {
			return "____"
		}
		if h, ok := u.terr.db.MaxAlong([]geo.LatLon{r.from, fp.Waypoints[i].Pos}, 10); ok {
			return fmt.Sprintf("%.0fft", terrain.SafeAltitude(h))
		}
		return "____"
	}
	return ""
}

// fieldEdit is the Change Fields? mode of the active FPL page: the cursor
// moves along the column titles; the small knob opens SELECT FIELD TYPE.
type fieldEdit struct {
	col  int
	list bool // SELECT FIELD TYPE open
	idx  int
}

func (p *fplPage) fieldTurn(u *Unit, k Knob, n int) {
	fe := p.fields
	if fe.list {
		ch := fieldChoices(fe.col)
		fe.idx = clamp(fe.idx+n, 0, len(ch)-1)
		return
	}
	if k == RightOuter {
		fe.col = clamp(fe.col+n, 0, 2)
		return
	}
	// open the list on the column's current type
	ch := fieldChoices(fe.col)
	fe.list, fe.idx = true, 0
	for i, f := range ch {
		if f == u.fplFields[fe.col] {
			fe.idx = i
		}
	}
}

func (p *fplPage) fieldKey(u *Unit, k Key) bool {
	fe := p.fields
	switch k {
	case KeyENT:
		if fe.list {
			u.fplFields[fe.col] = fieldChoices(fe.col)[fe.idx]
			fe.list = false
		}
		return true
	case KeyCLR:
		if fe.list {
			fe.list = false
			return true
		}
		p.fields = nil
		u.cursor = false
		return true
	case KeyRightPush:
		p.fields = nil
		return true
	}
	return true
}

// drawFieldList draws SELECT FIELD TYPE ("CUM - Cumultv Dist." ...).
func drawFieldList(c *gfx.Canvas, r image.Rectangle, fe *fieldEdit) {
	ch := fieldChoices(fe.col)
	lh := gfx.CharH + 2
	w := gfx.TextW("DTK - Est Time Enrte", gfx.Normal) + 20
	h := (len(ch)+1)*lh + 8
	min := image.Pt(r.Min.X+(r.Dx()-w)/2, r.Min.Y+30)
	box := image.Rectangle{Min: min, Max: min.Add(image.Pt(w, h))}
	c.Fill(box, gfx.Blue)
	c.Rect(box, gfx.Cyan)
	c.TextC(box.Min.X+w/2, box.Min.Y+2, "SELECT FIELD TYPE", gfx.Cyan, gfx.Small)
	for i, f := range ch {
		y := box.Min.Y + 4 + (i+1)*lh
		s := f.String() + " - " + fplFieldDesc[f]
		if i == fe.idx {
			c.TextOn(box.Min.X+8, y, s, gfx.Blue, gfx.White, gfx.Normal)
		} else {
			c.Text(box.Min.X+8, y, s, gfx.White, gfx.Normal)
		}
	}
}
