package unit

import (
	"fmt"
	"image"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
)

// ---- Trip Planning and Fuel Planning (guide 14.4, 14.5) ----

// tripInputs are kept between visits, as on the unit.
type tripInputs struct {
	ppos     bool // from present position (trainer default)
	from, to *navdb.Waypoint
	sensor   bool // ground speed from the GPS
	fplMode  bool // Flight Plan mode, else Point to Point
	leg      int  // flight plan leg (ending at waypoint leg); 0 = cumulative
	depart   time.Time
	gsKt     float64 // 0 = not entered
	fob, ff  float64 // fuel on board, fuel flow (per hour)
}

type tripPage struct {
	fuel     bool // Fuel Planning
	computed bool // statistics shown instead of the inputs
}

// newTripPage opens Trip (or Fuel) Planning; To starts on the active
// waypoint, as on the trainer.
func newTripPage(u *Unit, fuel bool) *tripPage {
	if u.trip.to == nil {
		u.trip.to = u.sol.ToWaypoint
	}
	return &tripPage{fuel: fuel}
}

func (p *tripPage) name() string {
	if p.fuel {
		return "Fuel Planning"
	}
	return "Trip Planning"
}

func (p *tripPage) title() string { return p.name() }

func (p *tripPage) keys(u *Unit) frameKeys {
	if p.computed {
		return frameKeys{right: []*softKey{{label: "Edit Input\nData", fn: func() { p.computed = false }}}}
	}
	return frameKeys{right: []*softKey{{label: "Compute\nData", fn: func() { p.computed = true }}}}
}

// legs is the route being planned: the points and, for each point after
// the first, the leg ending there.
func (u *Unit) tripRoute() (pts []geo.LatLon, names []string, single bool) {
	t := &u.trip
	if !t.fplMode {
		if t.to == nil {
			return nil, nil, false
		}
		from, name := u.state.Pos, "P.POS"
		if !t.ppos {
			if t.from == nil {
				return nil, nil, false
			}
			from, name = t.from.Pos, t.from.Ident
		} else if !u.state.Valid {
			return nil, nil, false
		}
		return []geo.LatLon{from, t.to.Pos}, []string{name, t.to.Ident}, true
	}
	fp := u.Nav.Plan()
	if fp == nil || len(fp.Waypoints) < 2 {
		return nil, nil, false
	}
	t.leg = clamp(t.leg, 0, len(fp.Waypoints)-1)
	if t.leg > 0 {
		a, b := fp.Waypoints[t.leg-1], fp.Waypoints[t.leg]
		return []geo.LatLon{a.Pos, b.Pos}, []string{a.Ident, b.Ident}, true
	}
	for _, w := range fp.Waypoints {
		pts = append(pts, w.Pos)
		names = append(names, w.Ident)
	}
	return pts, names, false
}

func (u *Unit) tripGS() float64 {
	if u.trip.sensor {
		if u.state.Valid {
			return u.state.GSKt
		}
		return 0
	}
	return u.trip.gsKt
}

func (u *Unit) tripDepart() time.Time {
	if u.trip.depart.IsZero() {
		return u.now().UTC().Truncate(time.Minute)
	}
	return u.trip.depart
}

// geometry (trainer, scaled)
var (
	tpPPOS   = image.Rect(71, 30, 160, 91)
	tpFrom   = image.Rect(171, 30, 290, 91)
	tpTo     = image.Rect(355, 30, 474, 91)
	tpSensor = image.Rect(72, 102, 200, 163)
	tpMode   = image.Rect(208, 102, 350, 163)
	tpRight1 = image.Rect(357, 102, 474, 163)
	tpRow3   = [3]image.Rectangle{image.Rect(72, 176, 200, 244), image.Rect(208, 176, 350, 244), image.Rect(357, 176, 474, 244)}
	tpFPL    = image.Rect(71, 30, 290, 91)
)

// valueKey draws a key with a label over a cyan value and registers it.
func (u *Unit) valueKey(c *gfx.Canvas, kr image.Rectangle, lbl, val, unit string, enabled bool, fn func()) {
	drawKeyFace(c, kr, false)
	lc, vc := colorT(label), colorT(cyan)
	if !enabled {
		lc, vc = dim, dim
	}
	c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+5, lbl, lc, gfx.Body)
	// a value too wide for a narrow key drops to the smaller size
	size, y := gfx.Ident, kr.Min.Y+29
	if gfx.TextW(val, size) > kr.Dx()-8 {
		size, y = gfx.Body, kr.Min.Y+31
	}
	drawValueUnit(c, kr.Min.X+kr.Dx()/2, y, val, unit, vc, size, 1)
	if enabled && fn != nil {
		u.hit(kr, fn)
	}
}

// toggleKey is a key with an on/off bar (trainer: green when on).
func (u *Unit) toggleKey(c *gfx.Canvas, kr image.Rectangle, s string, on, enabled bool, fn func()) {
	drawKeyFace(c, kr, false)
	col := white
	if !enabled {
		col = dim
	}
	drawCaption(c, image.Rect(kr.Min.X, kr.Min.Y, kr.Max.X, kr.Max.Y-12), s, col, gfx.Body)
	bar := image.Rect(kr.Min.X+kr.Dx()/2-28, kr.Max.Y-12, kr.Min.X+kr.Dx()/2+28, kr.Max.Y-7)
	bc := colorRGBA(70, 76, 84)
	if on {
		bc = green
	}
	c.FillRound(bar, 2, bc)
	if enabled {
		u.hit(kr, fn)
	}
}

func (p *tripPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	ic := iconTrip
	if p.fuel {
		ic = iconFuel
	}
	utilTitle(c, r, ic, p.name())
	if p.computed {
		p.drawStats(u, c, r)
		return
	}
	t := &u.trip
	if t.fplMode {
		fp := u.Nav.Plan()
		name := "None"
		if fp != nil {
			name = fplName(fp, fp.Name())
		}
		u.valueKey(c, tpFPL, "Flight Plan", "Active FPL: "+name, "", false, nil)
		leg := "Cumulative"
		if fp != nil && t.leg > 0 && t.leg < len(fp.Waypoints) {
			leg = fp.Waypoints[t.leg-1].Ident + ">" + fp.Waypoints[t.leg].Ident
		}
		u.valueKey(c, tpTo, "Leg", leg, "", fp != nil && len(fp.Waypoints) > 1, func() {
			// Cumulative, then each leg in turn
			t.leg = (t.leg + 1) % len(fp.Waypoints)
		})
	} else {
		u.toggleKey(c, tpPPOS, "P.POS", t.ppos, true, func() { t.ppos = !t.ppos })
		if t.ppos {
			cx := tpFrom.Min.X + tpFrom.Dx()/2
			c.TextC(cx, tpFrom.Min.Y+2, "From", label, gfx.Body)
			if u.state.Valid {
				c.TextC(cx, tpFrom.Min.Y+22, geo.FormatLat(u.state.Pos.Lat), white, gfx.Label)
				c.TextC(cx, tpFrom.Min.Y+38, geo.FormatLon(u.state.Pos.Lon), white, gfx.Label)
			}
		} else {
			from := "_____"
			if t.from != nil {
				from = t.from.Ident
			}
			u.valueKey(c, tpFrom, "From", from, "", true, func() {
				u.push(newKeypad(t.from, func(w *navdb.Waypoint) { t.from = w }))
			})
		}
		drawArrow(c, (tpFrom.Max.X+tpTo.Min.X)/2+4, tpTo.Min.Y+tpTo.Dy()/2, white)
		to := "_____"
		if t.to != nil {
			to = t.to.Ident
		}
		u.valueKey(c, tpTo, "To", to, "", true, func() {
			u.push(newKeypad(t.to, func(w *navdb.Waypoint) { t.to = w }))
		})
	}
	u.toggleKey(c, tpSensor, "Use Sensor\nData", t.sensor, true, func() { t.sensor = !t.sensor })
	mode := "Point to Point"
	if t.fplMode {
		mode = "Flight Plan"
	}
	u.valueKey(c, tpMode, "Mode", mode, "", true, func() { t.fplMode, t.leg = !t.fplMode, 0 })

	gs := "___"
	if v := u.tripGS(); v > 0 {
		gs = u.fmtSpd(v)
	}
	gsKey := func(kr image.Rectangle) {
		u.valueKey(c, kr, "Ground Speed", gs, u.spdU(), !t.sensor, func() {
			u.push(newNumPage("Ground Speed", u.spdU(), "", 4, fmt.Sprintf("%.0f", t.gsKt*u.distK()), func(d string, _ bool) {
				t.gsKt = float64(atoi(d)) / u.distK()
			}))
		})
	}
	if !p.fuel {
		c.TextC(tpRight1.Min.X+tpRight1.Dx()/2, tpRight1.Min.Y+4, "FOR PLANNING", label, gfx.Label)
		c.TextC(tpRight1.Min.X+tpRight1.Dx()/2, tpRight1.Min.Y+20, "PURPOSES", label, gfx.Label)
		c.TextC(tpRight1.Min.X+tpRight1.Dx()/2, tpRight1.Min.Y+36, "ONLY", label, gfx.Label)
		dep := u.tripDepart()
		ld := u.localTime(dep) // entered and shown in the Date/Time setup's zone
		depS, zone := u.clock(dep)
		u.valueKey(c, tpRow3[0], "Depart Time", depS, zone, true, func() {
			u.push(newNumPage("Depart Time", u.zone(), "##:##", 0, ld.Format("1504"), func(d string, _ bool) {
				h, m := atoi(d[:2]), atoi(d[2:])
				if h < 24 && m < 60 {
					t.depart = u.fromLocalDate(ld.Year(), int(ld.Month()), ld.Day(), h, m)
				}
			}))
		})
		u.valueKey(c, tpRow3[1], "Depart Date", fmtDate(ld), "", true, func() {
			u.push(&datePage{heading: "Departure Date", y: ld.Year(), m: int(ld.Month()), d: ld.Day(), enter: func(y, m, d int) {
				t.depart = u.fromLocalDate(y, m, d, ld.Hour(), ld.Minute())
			}})
		})
		gsKey(tpRow3[2])
		return
	}
	fuelKey := func(kr image.Rectangle, lbl, unit string, v *float64) {
		s := "___"
		if *v > 0 {
			s = fmt.Sprintf("%.0f", *v)
		}
		u.valueKey(c, kr, lbl, s, unit, true, func() {
			u.push(newNumPage(lbl, unit, "", 4, fmt.Sprintf("%.0f", *v), func(d string, _ bool) {
				*v = float64(atoi(d))
			}))
		})
	}
	fuelKey(tpRight1, "Fuel on Board", u.fuelU(), &t.fob)
	fuelKey(tpRow3[0], "Fuel Flow", u.fuelFlowU(), &t.ff)
	gsKey(tpRow3[1])
}

func fmtDate(t time.Time) string {
	return fmt.Sprintf("%02d-%s-%02d", t.Day(), monthNames[t.Month()-1], t.Year()%100)
}

func atoi(s string) int {
	v := 0
	for _, c := range s {
		if c >= '0' && c <= '9' {
			v = v*10 + int(c-'0')
		}
	}
	return v
}

// drawStats shows the computed trip or fuel statistics.
func (p *tripPage) drawStats(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	pts, names, single := u.tripRoute()
	cx := r.Min.X + r.Dx()/2
	if len(pts) < 2 {
		drawCaption(c, r, "Select the waypoints first", label, gfx.Body)
		return
	}
	// header: from -> to
	from := names[0]
	if from == "P.POS" {
		c.TextC(cx-90, r.Min.Y+30, geo.FormatLat(pts[0].Lat), white, gfx.Body)
		c.TextC(cx-90, r.Min.Y+48, geo.FormatLon(pts[0].Lon), white, gfx.Body)
	} else {
		c.TextC(cx-90, r.Min.Y+36, from, white, gfx.Ident)
	}
	drawArrow(c, cx, r.Min.Y+46, white)
	c.TextC(cx+90, r.Min.Y+36, names[len(names)-1], white, gfx.Ident)

	dis := 0.0
	for i := 1; i < len(pts); i++ {
		dis += geo.Distance(pts[i-1], pts[i])
	}
	gs := u.tripGS()
	var ete time.Duration
	if gs > 0 {
		ete = time.Duration(dis / gs * float64(time.Hour)).Round(time.Second)
	}
	stat := func(x, y int, lbl, val, unit string) {
		c.TextC(x, y, lbl, label, gfx.Label)
		drawValueUnit(c, x, y+16, val, unit, white, gfx.Ident, 1)
	}
	if !p.fuel {
		dtk := "___"
		if single {
			dtk = u.fmtAngle(geo.Bearing(pts[0], pts[1]), u.state.MagVar)
		}
		esa := "_____"
		if h, ok := u.terrain.MaxAlong(pts, 10); ok {
			esa = fmt.Sprintf("%.0f", terrain.SafeAltitude(h))
		}
		stat(cx-95, r.Min.Y+70, "DIS", u.fmtDist(dis), u.distU())
		stat(cx, r.Min.Y+70, "DTK", dtk, u.angleU())
		stat(cx+95, r.Min.Y+70, "ESA", esa, "FT")
		eteS, eta, zone := "__:__:__", "__:__", u.zone()
		if gs > 0 {
			eteS = fmtHMS(ete)
			eta, zone = u.clock(u.tripDepart().Add(ete))
		}
		stat(cx-60, r.Min.Y+118, "ETE", eteS, "")
		stat(cx+60, r.Min.Y+118, "ETA", eta, zone)
		dest := pts[len(pts)-1]
		c.TextC(cx, r.Min.Y+168, "Sunrise / Sunset at "+names[len(names)-1], label, gfx.Body)
		sun := "__:__ / __:__"
		if rise, set, ok := sunTimes(u.tripDepart(), dest.Lat, dest.Lon); ok {
			r1, z := u.clock(rise)
			s1, _ := u.clock(set)
			sun = r1 + " / " + s1 + " " + z
		}
		c.TextC(cx, r.Min.Y+188, sun, white, gfx.Ident)
		return
	}

	// fuel statistics (guide figure 14-28)
	t := u.trip
	dash := "___._"
	f1 := func(v float64) string {
		if v <= 0 && t.ff <= 0 {
			return dash
		}
		return fmt.Sprintf("%.1f", v)
	}
	need, left, endurance, rng, eff := 0.0, 0.0, time.Duration(0), 0.0, 0.0
	if t.ff > 0 && gs > 0 {
		need = ete.Hours() * t.ff
		left = t.fob - need
		endurance = time.Duration(t.fob / t.ff * float64(time.Hour))
		rng = t.fob / t.ff * gs
		eff = gs / t.ff
	}
	ok := t.ff > 0 && gs > 0
	hm := func(d time.Duration) string {
		if !ok {
			return "__:__"
		}
		if d < 0 {
			return "-" + geo.FormatDuration(-d)
		}
		return geo.FormatDuration(d)
	}
	leftTime := time.Duration(0)
	if ok {
		leftTime = time.Duration(left / t.ff * float64(time.Hour))
	}
	stat(cx-125, r.Min.Y+70, "Distance", u.fmtDist(dis), u.distU())
	stat(cx, r.Min.Y+70, "Fuel Required", f1(need), u.fuelU())
	stat(cx+125, r.Min.Y+70, "Fuel at Dest", f1(left), u.fuelU())
	stat(cx-125, r.Min.Y+122, "Time at Dest", hm(leftTime), "")
	stat(cx, r.Min.Y+122, "Endurance", hm(endurance), "")
	stat(cx+125, r.Min.Y+122, "Range", u.fmtDist(rng), u.distU())
	stat(cx, r.Min.Y+174, "Efficiency", f1(eff), "NM/GL")
}
