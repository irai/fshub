package unit

// TERRAIN page, terrain annunciator and the ESA/MSA data items.
//
// From the 500W pilot guide (Terrain Operation, pp. 43-50) and quick
// reference (Terrain Page): track-up view only ("TRK"), 360° or 120° view,
// ranges 1/2/5/10/25/50/100 NM on the RNG key, GPS-MSL altitude in 20 ft
// steps followed by "G", red for terrain above or within 100 ft below the
// aircraft, yellow for 100-1000 ft below, MENU "Inhibit Terrain?" (selected
// by default) / "Enable Terrain?", "View 120°/360°?", "Show/Hide Aviation
// Data?", CLR toggles aviation data, "TERRAIN NOT AVAILABLE" without a 3-D
// position or outside the database.
//
// Alerting is a simplified forward-looking check (see terrainAlert); pop-up
// alerts, PDA and obstacles are not modelled.

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
	"github.com/irai/fshub/gns/terrain/relief"
)

// Terrain page ranges (pilot guide: seven ranges, 1 to 100 NM).
var terrRanges = []float64{1, 2, 5, 10, 25, 50, 100}

// terrainState holds the page settings and the values refreshed by Update.
type terrainState struct {
	db           *terrain.DB
	inhibit      bool
	view120      bool
	hideAviation bool
	rng          int          // index into terrRanges
	cache        relief.Cache // the page's terrain, kept between frames

	at      time.Time // last ESA/MSA computation
	pos     geo.LatLon
	path    []geo.LatLon
	covered bool
	msa     float64
	msaOK   bool
	esa     float64
	esaOK   bool
	alert   terrain.Alert
}

// SetTerrain gives the unit a terrain database (nil: none, "Ter N/A").
func (u *Unit) SetTerrain(db *terrain.DB) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.terr.db = db
	u.terr.at = time.Time{}
	u.updateTerrain()
}

// esaPath is the rest of the active route: the TO waypoint and the plan
// waypoints after it, or the direct-to target.
func (u *Unit) esaPath() []geo.LatLon {
	if !u.sol.Active {
		return nil
	}
	if fp := u.Nav.Plan(); fp != nil {
		if ai := u.Nav.ActiveIndex(); ai >= 0 && ai < len(fp.Waypoints) {
			var pts []geo.LatLon
			for _, w := range fp.Waypoints[ai:] {
				pts = append(pts, w.Pos)
			}
			return pts
		}
	}
	if d := u.Nav.DirectTarget(); d != nil {
		return []geo.LatLon{d.Pos}
	}
	return nil
}

func samePath(a, b []geo.LatLon) bool {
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

// updateTerrain refreshes coverage and alerting every update, and MSA/ESA
// when the aircraft has moved, the route changed or every few seconds.
// Called with u.mu held.
func (u *Unit) updateTerrain() {
	t := &u.terr
	s := u.state
	if t.db == nil || !s.Valid {
		t.covered, t.msaOK, t.esaOK, t.alert = false, false, false, terrain.NoAlert
		return
	}
	t.covered = t.db.Covered(s.Pos)
	t.alert = u.terrainAlert()
	path := u.esaPath()
	if !t.at.IsZero() && time.Since(t.at) < 5*time.Second && geo.Distance(t.pos, s.Pos) < 1 && samePath(t.path, path) {
		return
	}
	t.at, t.pos, t.path = time.Now(), s.Pos, path
	// MSA: within 10 NM of present position (guide glossary).
	if h, ok := t.db.MaxWithin(s.Pos, 10); ok {
		t.msa, t.msaOK = terrain.SafeAltitude(h), true
	} else {
		t.msaOK = false
	}
	// ESA: within 10 NM of the course ahead (guide glossary).
	t.esaOK = false
	if len(path) > 0 {
		if h, ok := t.db.MaxAlong(append([]geo.LatLon{s.Pos}, path...), 10); ok {
			t.esa, t.esaOK = terrain.SafeAltitude(h), true
		}
	}
}

// terrainAlert is the forward-looking alert (terrain.ForwardAlert) unless
// the pilot inhibited alerts or there is no terrain data here.
func (u *Unit) terrainAlert() terrain.Alert {
	t := &u.terr
	if t.inhibit || !t.covered {
		return terrain.NoAlert
	}
	return t.db.ForwardAlert(u.state.TerrainAircraft(u.sol.Mode, u.nearest.First(navdb.Airport)))
}

// terrainAvailable reports whether the page can show terrain.
func (u *Unit) terrainAvailable() bool {
	return u.terr.db != nil && u.state.Valid && u.terr.covered
}

// drawTerrainAnnun draws the top line of the left-column annunciators.
func (u *Unit) drawTerrainAnnun(c *gfx.Canvas, x, y int) {
	switch {
	case u.terr.inhibit:
		c.Text(x, y, "Ter INHB", gfx.White, 1)
	case !u.terrainAvailable():
		c.Text(x, y, "Ter N/A", gfx.White, 1)
	case u.terr.alert == terrain.Warning:
		c.TextInv(x, y, "TERRAIN", gfx.Red, 1)
	case u.terr.alert == terrain.Caution:
		c.TextInv(x, y, "TERRAIN", gfx.Yellow, 1)
	}
}

// terrainColor returns the colour for terrain elevFt below an aircraft at
// altFt, or nil when it is more than 1000 ft below (drawn black).
func terrainColor(elevFt, altFt float64) color.Color {
	switch terrain.RelativeTo(elevFt, altFt) {
	case terrain.Hazard:
		return gfx.Red
	case terrain.Near:
		return gfx.Yellow
	}
	return nil
}

// ---- TERRAIN page ----

type terrainPage struct{}

func (p *terrainPage) title() string               { return "TERRAIN" }
func (p *terrainPage) cursorOn(u *Unit) bool       { return false }
func (p *terrainPage) turn(u *Unit, k Knob, n int) {}

func (p *terrainPage) rangeKey(u *Unit, d int) {
	u.terr.rng = clamp(u.terr.rng+d, 0, len(terrRanges)-1)
}

func (p *terrainPage) key(u *Unit, k Key) bool {
	t := &u.terr
	switch k {
	case KeyMENU:
		inh := menuItem{label: "Inhibit Terrain?", fn: func() { t.inhibit, t.alert = true, terrain.NoAlert }}
		if t.inhibit {
			inh = menuItem{label: "Enable Terrain?", fn: func() { t.inhibit = false }}
		}
		view := menuItem{label: "View 120°?", fn: func() { t.view120 = true }}
		if t.view120 {
			view = menuItem{label: "View 360°?", fn: func() { t.view120 = false }}
		}
		av := menuItem{label: "Hide Aviation Data?", fn: func() { t.hideAviation = true }}
		if t.hideAviation {
			av = menuItem{label: "Show Aviation Data?", fn: func() { t.hideAviation = false }}
		}
		u.openMenu(pageMenu, inh, view, av)
		return true
	case KeyCLR:
		t.hideAviation = !t.hideAviation
		return true
	}
	return false
}

// terrainView is the page geometry: the aircraft point, the range ring
// radius in pixels and the visible sector.
type terrainView struct {
	acft    image.Point
	ringPx  float64
	pxPerNM float64
	half    float64 // half-angle of the visible sector, degrees (180 = all round)
}

func (u *Unit) terrainView(r image.Rectangle) terrainView {
	rng := terrRanges[u.terr.rng]
	top := r.Min.Y + gfx.CharH + 4
	if u.terr.view120 {
		acft := image.Pt(r.Min.X+r.Dx()/2, r.Max.Y-10)
		ring := float64(acft.Y - top)
		return terrainView{acft: acft, ringPx: ring, pxPerNM: ring / rng, half: 60}
	}
	ring := float64(r.Max.Y-top-gfx.CharH-2) / 2
	acft := image.Pt(r.Min.X+r.Dx()/2, top+int(ring))
	return terrainView{acft: acft, ringPx: ring, pxPerNM: ring / rng, half: 180}
}

// inView reports whether pixel offset (dx, dy) from the aircraft is inside
// the ring and the sector; a is the relative bearing in degrees.
func (v terrainView) inView(dx, dy float64) (dist, a float64, ok bool) {
	dist = math.Hypot(dx, dy)
	a = geo.Deg(math.Atan2(dx, -dy))
	return dist, a, dist <= v.ringPx && math.Abs(a) <= v.half
}

func (p *terrainPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	t := &u.terr
	s := u.state
	v := u.terrainView(r)
	rng := terrRanges[t.rng]

	if u.terrainAvailable() {
		// the shared terrain renderer (gns/terrain/relief): smooth edges; no
		// hill shading, as the unit's screen has flat primary colours
		// (gns/checks/2026-11-22-look-and-feel.md); wide ranges use the
		// highest terrain near each point, so no peak is lost
		m := relief.Map{Here: s.Pos, X: float64(v.acft.X), Y: float64(v.acft.Y), Up: s.TrackTrue, PxPerNM: v.pxPerNM,
			Peak: t.db.MaxNear, Conservative: true,
			In: func(x, y float64) bool {
				_, _, ok := v.inView(x-float64(v.acft.X), y-float64(v.acft.Y))
				return ok
			}}
		key := relief.Key{Tag: terrainTag{t.db, t.view120}, AltFt: s.AltFt}
		t.cache.Draw(c, r, m, key, t.db.Sampler(), relief.Relative(s.AltFt, gfx.Red, gfx.Yellow, color.RGBA{}))
		if !t.hideAviation {
			p.drawAviation(u, c, v, rng)
		}
	}

	// range ring (dashed) with its label
	for deg := -v.half; deg <= v.half; deg += 4 {
		a := geo.Rad(deg)
		px := v.acft.X + int(math.Round(v.ringPx*math.Sin(a)))
		py := v.acft.Y - int(math.Round(v.ringPx*math.Cos(a)))
		c.Fill(image.Rect(px, py, px+2, py+2), gfx.White)
	}
	if t.view120 {
		for _, deg := range []float64{-60, 60} {
			a := geo.Rad(deg)
			c.Line(v.acft.X, v.acft.Y, v.acft.X+int(v.ringPx*math.Sin(a)), v.acft.Y-int(v.ringPx*math.Cos(a)), gfx.Grey)
		}
	}
	lbl := fmtRange(rng)
	lx := v.acft.X + int(v.ringPx*math.Sin(geo.Rad(-45))) - gfx.TextW(lbl, 1) - 2
	ly := v.acft.Y - int(v.ringPx*math.Cos(geo.Rad(-45))) - gfx.CharH
	if t.view120 {
		lx, ly = v.acft.X-gfx.TextW(lbl, 1)/2, v.acft.Y-int(v.ringPx)+2
	}
	c.Text(lx, ly, lbl, gfx.White, 1)

	// header: track-up orientation and track, GPS altitude with "G"
	c.Text(r.Min.X+2, r.Min.Y+2, "TRK", gfx.Cyan, 1)
	if s.Valid {
		c.Text(r.Min.X+2+gfx.TextW("TRK ", 1), r.Min.Y+2, fmtDeg(u.sol.TRKMag), gfx.Green, 1)
		alt := fmt.Sprintf("%.0fft", math.Round(s.AltFt/20)*20)
		c.TextR(r.Max.X-2-gfx.CharW-1, r.Min.Y+2, alt, gfx.Green, 1)
		c.TextR(r.Max.X-2, r.Min.Y+2, "G", gfx.Cyan, 1)
	}
	view := "360°"
	if t.view120 {
		view = "120°"
	}
	c.Text(r.Min.X+2, r.Max.Y-gfx.CharH-1, view, gfx.Cyan, 1)

	if !u.terrainAvailable() {
		c.TextInv(r.Min.X+r.Dx()/2-gfx.TextW("TERRAIN NOT AVAILABLE", 1)/2, r.Min.Y+r.Dy()/2-gfx.CharH-8, "TERRAIN NOT AVAILABLE", gfx.Yellow, 1)
	}
	if s.Valid {
		drawAircraft(c, v.acft, 0)
	}
}

// drawAviation draws airports and navaids over the terrain.
func (p *terrainPage) drawAviation(u *Unit, c *gfx.Canvas, v terrainView, rng float64) {
	mv := mapView{acft: v.acft, pxPerNM: v.pxPerNM, rotation: u.state.TrackTrue, pos: u.state.Pos}
	for _, w := range u.mapWaypoints(u.state.Pos, rng) {
		pt := mv.project(w.Pos)
		if _, _, ok := v.inView(float64(pt.X-v.acft.X), float64(pt.Y-v.acft.Y)); !ok {
			continue
		}
		drawSymbol(c, pt, w)
		if rng <= 25 {
			c.Text(pt.X+5, pt.Y-6, w.Ident, gfx.White, 1)
		}
	}
}

// rangeKeyer is a page with its own RNG key ranges.
type rangeKeyer interface {
	rangeKey(u *Unit, d int)
}

// terrainTag tells apart the terrain the page keeps between frames.
type terrainTag struct {
	db      *terrain.DB
	view120 bool
}
