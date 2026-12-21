package instructor

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/instructor/coach"
	"github.com/irai/fshub/panels/navbus"
)

// spot is where an aircraft is and how it flies there.
type spot struct {
	pos     geo.LatLon
	altFt   float64
	hdgTrue float64
	iasKt   float64
}

// runway is a runway's end and the true course to land on it.
type runway struct {
	name   string // "35"
	thr    geo.LatLon
	course float64
	approx bool // thr is the airport and course is from the name
}

// place is the Position page: where the aircraft will be put.
type place struct {
	ready   bool // to is set
	wpt     *navdb.Waypoint
	magVar  float64 // at wpt
	runways []runway
	rwy     int
	preset  string
	to      spot
	rng     float64 // the outer ring, NM

	pause bool
	back  *spot // where the aircraft was before the last move

	typing bool
	text   string
}

func (pl *place) init() { pl.pause = true }

// The presets.
const (
	onFinal10  = "10 NM final"
	onFinal5   = "5 NM final"
	beforeFAF  = "Before the final fix"
	onDownwind = "Left downwind"
	overhead   = "Overhead"
)

var presets = []string{onFinal10, onFinal5, beforeFAF, onDownwind, overhead}

// Where the presets put the aircraft.
const (
	// glideFtPerNM is a 3 degree path.
	glideFtPerNM = 318
	// circuitFt and overheadFt are above the airport.
	circuitFt  = 1000
	overheadFt = 1500
	downwindNM = 1.0
	// beforeFAFNM is how far before the final approach fix: time to settle.
	beforeFAFNM = 2.0
)

// start fills the page in when it is first shown: at the airport of the
// flight plan's approach, or the one nearest to the aircraft. The caller
// holds mu.
func (pl *place) start(p *Panel) {
	if pl.ready || p.screen.tab != tabPosition || !p.m.a.ok || p.env == nil || p.env.DB == nil {
		return
	}
	if ap := p.coach.ApproachPlate(); ap != nil && ap.Airport != "" {
		if ws := p.env.DB.Find(ap.Airport, p.m.a.pos); len(ws) > 0 {
			p.placeAt(ws[0])
			return
		}
	}
	if n := p.env.DB.Nearest(p.m.a.pos, navdb.Airport, 1, 200, nil); len(n) > 0 {
		p.placeAt(n[0].W)
	}
}

// placeAt makes w the waypoint the aircraft is placed from. The caller
// holds mu.
func (p *Panel) placeAt(w *navdb.Waypoint) {
	pl := &p.place
	pl.wpt, pl.ready, pl.rwy, pl.preset = w, true, 0, ""
	pl.magVar = p.magVarAt(w.Pos)
	if w.HasMagVar() {
		pl.magVar = w.MagVar
	}
	ap := p.coach.ApproachPlate()
	pl.runways = runwaysOf(w, pl.magVar, p.coach.Thresholds(w.Ident), ap)
	if ap != nil && ap.Airport == w.Ident && len(ap.Fixes) > 0 {
		end := ap.Fixes[len(ap.Fixes)-1].Ident
		for i, r := range pl.runways {
			if "RW"+r.name == end {
				pl.rwy = i
			}
		}
	}
	ias := math.Round(p.m.a.iasKt/5) * 5
	if ias < 60 {
		ias = 100
	}
	pl.to = spot{pos: w.Pos, iasKt: ias, altFt: p.elev() + overheadFt, hdgTrue: p.m.a.hdgMag + p.m.a.magVar}
	pl.to.altFt = math.Round(pl.to.altFt/100) * 100
	if len(pl.runways) > 0 {
		p.usePreset(onFinal10)
	} else {
		p.usePreset(overhead)
	}
}

func (p *Panel) elev() float64 { return float64(p.place.wpt.ElevFt) }

// magVarAt is the magnetic variation at a position: from the navigation
// data when this host has it, else the simulator's at the aircraft.
func (p *Panel) magVarAt(pos geo.LatLon) float64 {
	if p.env != nil && p.env.DB != nil {
		return navbus.MagVarAt(p.env.DB, pos)
	}
	return p.m.a.magVar
}

// runwaysOf are the runway ends of an airport. The thresholds give the true
// course when the gateway has sent them; the approach's plate does for its
// runway; else it is the runway's number.
func runwaysOf(w *navdb.Waypoint, magVar float64, thr map[string]geo.LatLon, ap *coach.PlateData) []runway {
	if w.Kind != navdb.Airport {
		return nil
	}
	ends := map[string]string{} // end -> the other end
	for _, r := range w.Runways {
		e := strings.Split(strings.TrimSpace(r.Name), "/")
		for i, n := range e {
			other := ""
			if len(e) == 2 {
				other = e[1-i]
			}
			ends[strings.TrimSpace(n)] = strings.TrimSpace(other)
		}
	}
	for n := range thr {
		if n = strings.TrimPrefix(n, "RW"); ends[n] == "" {
			ends[n] = ""
			for o := range thr { // the one the other way
				if o = strings.TrimPrefix(o, "RW"); reciprocal(n) == o {
					ends[n] = o
				}
			}
		}
	}
	var out []runway
	for n, other := range ends {
		num, ok := rwyNumber(n)
		if !ok { // a helipad or a water runway
			continue
		}
		r := runway{name: n, thr: w.Pos, course: geo.Norm360(float64(num)*10 + magVar), approx: true}
		if t, ok := thr["RW"+n]; ok {
			r.thr = t
			if o, ok := thr["RW"+other]; ok && geo.Distance(t, o) > 0.1 {
				r.course, r.approx = geo.Bearing(t, o), false
			}
		}
		if r.approx && ap != nil && ap.Airport == w.Ident {
			if i := len(ap.Fixes) - 1; i > 0 && ap.Fixes[i].Ident == "RW"+n {
				r.thr, r.course, r.approx = ap.Fixes[i].Pos, geo.Bearing(ap.Fixes[i-1].Pos, ap.Fixes[i].Pos), false
			}
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

// rwyNumber is the number of a runway's name: 16 of "16R".
func rwyNumber(n string) (int, bool) {
	v, err := strconv.Atoi(strings.TrimRight(n, "LRCTW"))
	return v, err == nil && v >= 1 && v <= 36
}

// reciprocal is the name of the same runway the other way: "34L" of "16R".
func reciprocal(n string) string {
	v, ok := rwyNumber(n)
	if !ok {
		return ""
	}
	v = (v+17)%36 + 1
	side := map[string]string{"L": "R", "R": "L", "C": "C"}[strings.TrimLeft(n, "0123456789")]
	return fmt.Sprintf("%02d%s", v, side)
}

// runwayNow is the runway chosen.
func (pl *place) runwayNow() (runway, bool) {
	if pl.rwy < 0 || pl.rwy >= len(pl.runways) {
		return runway{}, false
	}
	return pl.runways[pl.rwy], true
}

// faf is the final approach fix of the plan's approach, when it is at the
// page's airport, and the fix before it.
func (p *Panel) faf() (f, before *coach.PlateFix) {
	ap := p.coach.ApproachPlate()
	if ap == nil || p.place.wpt == nil || ap.Airport != p.place.wpt.Ident {
		return nil, nil
	}
	for i := range ap.Fixes {
		if ap.Fixes[i].FAF {
			if i > 0 {
				before = &ap.Fixes[i-1]
			}
			return &ap.Fixes[i], before
		}
	}
	return nil, nil
}

// canPreset reports whether a preset has what it needs.
func (p *Panel) canPreset(name string) bool {
	if p.place.wpt == nil {
		return false
	}
	switch name {
	case overhead:
		return true
	case beforeFAF:
		f, _ := p.faf()
		return f != nil
	}
	_, ok := p.place.runwayNow()
	return ok
}

// usePreset puts the target where a preset says. The caller holds mu.
func (p *Panel) usePreset(name string) {
	if !p.canPreset(name) {
		return
	}
	pl := &p.place
	pl.preset = name
	r, _ := pl.runwayNow()
	alt := p.elev()
	final := func(nm float64) {
		pl.to.pos, pl.to.hdgTrue = geo.Destination(r.thr, r.course+180, nm), r.course
		alt += nm * glideFtPerNM
	}
	switch name {
	case onFinal10:
		final(10)
	case onFinal5:
		final(5)
	case beforeFAF:
		f, before := p.faf()
		crs := r.course
		if before != nil && geo.Distance(before.Pos, f.Pos) > 0.5 {
			crs = geo.Bearing(before.Pos, f.Pos)
		} else if ap := p.coach.ApproachPlate(); ap != nil {
			crs = geo.Bearing(f.Pos, ap.Fixes[len(ap.Fixes)-1].Pos)
		}
		pl.to.pos, pl.to.hdgTrue = geo.Destination(f.Pos, crs+180, beforeFAFNM), crs
		if alt = f.MinFt; alt == 0 {
			if alt = f.MaxFt; alt == 0 {
				alt = p.elev() + glideFtPerNM*geo.Distance(f.Pos, pl.wpt.Pos)
			}
		}
	case onDownwind:
		pl.to.pos, pl.to.hdgTrue = geo.Destination(r.thr, r.course-90, downwindNM), r.course+180
		alt += circuitFt
	case overhead:
		pl.to.pos = pl.wpt.Pos
		alt += overheadFt
	}
	pl.to.hdgTrue = geo.Norm360(pl.to.hdgTrue)
	pl.to.altFt = math.Round(alt/100) * 100
	pl.rng = 0
	pl.fit()
}

// fit makes the map reach the target.
func (pl *place) fit() {
	d := geo.Distance(pl.wpt.Pos, pl.to.pos)
	for _, r := range []float64{2, 5, 10, 20, 50, 100, 200, 500} {
		if r >= pl.rng && d <= r*1.05 {
			pl.rng = r
			return
		}
	}
	pl.rng = 500
}

// bearing and distance of the target from the waypoint, magnetic.
func (pl *place) from() (brg, nm float64) {
	nm = geo.Distance(pl.wpt.Pos, pl.to.pos)
	if nm < 0.05 {
		return 0, 0
	}
	return geo.Norm360(geo.Bearing(pl.wpt.Pos, pl.to.pos) - pl.magVar), nm
}

// next is the next multiple of step from v in d's direction.
func next(v, step float64, d int) float64 {
	if d > 0 {
		return (math.Floor(v/step+0.01) + 1) * step
	}
	return (math.Ceil(v/step-0.01) - 1) * step
}

// step changes one of the values.
func (p *Panel) step(what string, d int) {
	pl := &p.place
	if pl.wpt == nil {
		return
	}
	brg, nm := pl.from()
	switch what {
	case "rwy":
		if n := len(pl.runways); n > 0 {
			pl.rwy = (pl.rwy + d + n) % n
			name := pl.preset
			if name == "" || name == beforeFAF {
				name = onFinal10
			}
			p.usePreset(name)
		}
		return
	case "brg":
		if nm == 0 {
			nm = 1
		}
		brg = geo.Norm360(next(brg, 5, d))
	case "dist":
		s := 1.0
		if nm < 5 || nm == 5 && d < 0 {
			s = 0.5
		}
		nm = math.Max(0, math.Min(500, next(nm, s, d)))
	case "alt":
		pl.to.altFt = math.Max(-1000, math.Min(50000, next(pl.to.altFt, 100, d)))
		return
	case "hdg":
		pl.to.hdgTrue = geo.Norm360(next(geo.Norm360(pl.to.hdgTrue-pl.magVar), 5, d) + pl.magVar)
		return
	case "ias":
		pl.to.iasKt = math.Max(50, math.Min(600, next(pl.to.iasKt, 5, d)))
		return
	}
	pl.preset = ""
	pl.to.pos = geo.Destination(pl.wpt.Pos, brg+pl.magVar, nm)
	pl.fit()
}

// move puts the aircraft at the target. The caller holds mu.
func (p *Panel) move() {
	pl := &p.place
	if pl.wpt == nil {
		return
	}
	p.moveTo(pl.to, pl.pause && p.m.canPause, fmt.Sprintf("Aircraft moved: %.0f ft, heading %s.", pl.to.altFt, heading(pl.to.hdgTrue-pl.magVar)))
}

// moveTo puts the aircraft at to, and pauses the simulator after it.
func (p *Panel) moveTo(to spot, pause bool, said string) {
	a := p.now()
	if !a.ok {
		p.say(true, "Not moved: the simulator gives no position yet.")
		return
	}
	was := spot{a.pos, a.trueFt, geo.Norm360(a.hdgMag + a.magVar), a.iasKt}
	cmd := labels.SimPositionCmd{Lat: to.pos.Lat, Lon: to.pos.Lon, AltFt: float32(to.altFt), HeadingTrue: float32(geo.Norm360(to.hdgTrue)), IASKt: float32(to.iasKt)}
	p.do("Moving the aircraft", func(ctx context.Context, port bus.Port) (string, error) {
		if err := simCommand(ctx, port, labels.CmdSimPosition, cmd.Append(nil)); err != nil {
			return "", fmt.Errorf("not moved: %w", err)
		}
		p.mu.Lock()
		p.place.back = &was
		p.mu.Unlock()
		if pause {
			if err := simCommand(ctx, port, labels.CmdSimPause, labels.SimPauseCmd{Paused: true}.Append(nil)); err != nil {
				return "", errors.New("moved, but the simulator did not pause: " + err.Error())
			}
		}
		p.waitFor(func(a aircraftNow) bool { return a.ok && geo.Distance(a.pos, to.pos) < 1 && (!pause || a.paused) })
		return said, nil
	})
}

// putBack undoes the last move.
func (p *Panel) putBack() {
	b := p.place.back
	if b == nil {
		return
	}
	to := *b
	to.iasKt = math.Max(50, to.iasKt) // slower is refused: it would stall
	p.moveTo(to, p.place.pause && p.m.canPause, "The aircraft is back where it was.")
}

// ---- typing a waypoint ----

// identMax is the longest ident (navdb.FetchableIdent).
const identMax = 7

func (p *Panel) typeKey(name string) {
	pl := &p.place
	switch {
	case name == "Escape":
		pl.typing = false
	case name == "Backspace":
		if n := len(pl.text); n > 0 {
			pl.text = pl.text[:n-1]
		}
	case name == "Enter":
		p.enterWaypoint()
	case len(name) == 1 && len(pl.text) < identMax:
		pl.text += name
	}
}

// enterWaypoint looks up what was typed.
func (p *Panel) enterWaypoint() {
	pl := &p.place
	id := pl.text
	pl.typing = false
	if id == "" {
		return
	}
	near := p.m.a.pos
	p.do("Looking up "+id, func(context.Context, bus.Port) (string, error) {
		w := p.coach.FindWaypoint(id, near)
		if w == nil {
			return "", fmt.Errorf("waypoint %s not found", id)
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		p.placeAt(w)
		return "", nil
	})
}
