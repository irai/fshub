package unit

import (
	"encoding/json"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// ---- Flight Plan Catalog (CRG "Flight Plan Menu", "Flight Plan Catalog") ----
//
// Store copies the active plan into the catalog (without its procedures:
// the CRG warns against storing modified procedures). The catalog lists the
// stored plans; each has Activate, Invert & Activate, Preview, Copy and
// Delete. Plans are saved to a JSON file between runs.

const catalogMax = 99

// savedWaypoint is a stored waypoint: ident, kind and position, so it can
// be found again in whatever database is loaded.
type savedWaypoint struct {
	Ident string  `json:"ident"`
	Kind  string  `json:"kind"`
	Lat   float64 `json:"lat"`
	Lon   float64 `json:"lon"`
}

type savedPlan struct {
	Comment   string          `json:"comment,omitempty"`
	Waypoints []savedWaypoint `json:"waypoints"`
}

type savedCatalog struct {
	Plans []savedPlan     `json:"plans"`
	Users []savedWaypoint `json:"user_waypoints,omitempty"`
	Freqs []savedFreq     `json:"user_frequencies,omitempty"` // GTN 635
}

// savedFreq is a GTN 635 user frequency.
type savedFreq struct {
	Name string `json:"name"`
	KHz  int    `json:"khz"`
}

// LoadCatalog reads stored flight plans from path and saves later changes
// there. A missing file is not an error.
func (u *Unit) LoadCatalog(path string) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.catalogPath = path
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var sc savedCatalog
	if err := json.Unmarshal(b, &sc); err != nil {
		return err
	}
	// user waypoints first, so stored plans that use them find them
	for _, s := range sc.Users {
		w := &navdb.Waypoint{Ident: s.Ident, Name: "User Waypoint", Kind: navdb.User, Pos: geo.LatLon{Lat: s.Lat, Lon: s.Lon}, MagVar: math.NaN()}
		u.DB.Add(w)
		u.userWpts = append(u.userWpts, w)
	}
	u.gtn.users = nil
	for _, f := range sc.Freqs {
		if f.Name != "" && f.KHz >= comLoKHz && f.KHz <= comHiKHz+15 && len(u.gtn.users) < userFreqMax {
			u.gtn.users = append(u.gtn.users, userFreq{name: f.Name, khz: f.KHz})
		}
	}
	u.catalog = nil
	for _, sp := range sc.Plans {
		fp := &nav.FlightPlan{Comment: sp.Comment}
		for _, s := range sp.Waypoints {
			fp.Waypoints = append(fp.Waypoints, u.resolveSaved(s))
		}
		if len(fp.Waypoints) > 0 {
			u.catalog = append(u.catalog, fp)
		}
	}
	return nil
}

// resolveSaved finds a stored waypoint in the database (same ident and
// kind within 1 NM), else recreates it as a user waypoint.
func (u *Unit) resolveSaved(s savedWaypoint) *navdb.Waypoint {
	p := geo.LatLon{Lat: s.Lat, Lon: s.Lon}
	for _, w := range u.DB.Find(s.Ident, p) {
		if w.Kind.String() == s.Kind && geo.Distance(w.Pos, p) < 1 {
			return w
		}
	}
	return &navdb.Waypoint{Ident: s.Ident, Kind: navdb.User, Pos: p, MagVar: math.NaN()}
}

// saveCatalog writes the catalog when a path was given; a failure becomes
// a message.
func (u *Unit) saveCatalog() {
	if u.catalogPath == "" {
		return
	}
	var sc savedCatalog
	for _, fp := range u.catalog {
		sp := savedPlan{Comment: fp.Comment}
		for _, w := range fp.Waypoints {
			sp.Waypoints = append(sp.Waypoints, savedWaypoint{Ident: w.Ident, Kind: w.Kind.String(), Lat: w.Pos.Lat, Lon: w.Pos.Lon})
		}
		sc.Plans = append(sc.Plans, sp)
	}
	for _, w := range u.userWpts {
		sc.Users = append(sc.Users, savedWaypoint{Ident: w.Ident, Kind: w.Kind.String(), Lat: w.Pos.Lat, Lon: w.Pos.Lon})
	}
	for _, f := range u.gtn.users {
		sc.Freqs = append(sc.Freqs, savedFreq{Name: f.name, KHz: f.khz})
	}
	b, _ := json.MarshalIndent(sc, "", "  ")
	if err := os.MkdirAll(filepath.Dir(u.catalogPath), 0o755); err == nil {
		if err = os.WriteFile(u.catalogPath, b, 0o644); err == nil {
			return
		}
	}
	u.msgs = append(u.msgs, "Unable to save flight plans")
}

// storePlan adds a copy of fp (en route waypoints only) to the catalog.
func (u *Unit) storePlan(fp *nav.FlightPlan) {
	if fp == nil {
		return
	}
	if len(u.catalog) >= catalogMax {
		u.msgs = append(u.msgs, "Flight plan catalog full")
		return
	}
	cp := fp.WithoutProcedures()
	if len(cp.Waypoints) == 0 {
		return
	}
	u.catalog = append(u.catalog, cp)
	u.saveCatalog()
	u.msgs = append(u.msgs, "Flight plan stored: "+cp.Name())
	u.msgSeen = len(u.msgs) // a confirmation, not an alert
}

// planDistance is the total length of a plan in NM.
func planDistance(fp *nav.FlightPlan) float64 {
	d := 0.0
	for i := 1; i < len(fp.Waypoints); i++ {
		d += fp.LegDistance(i)
	}
	return d
}

// ---- catalog page ----

type catalogPage struct {
	top    int
	sel    int // plan whose options are shown, -1 none
	scroll dragScroll
}

func (p *catalogPage) title() string { return "Flight Plan Catalog" }

func (p *catalogPage) keys(u *Unit) frameKeys {
	n := p.catRows(u)
	fk := frameKeys{right: []*softKey{
		{label: "Up", icon: iconUp, disabled: p.top == 0, fn: func() { p.top-- }},
		{label: "Down", icon: iconDown, disabled: p.top+3 >= n, fn: func() { p.top++ }},
	}}
	if u.model == GNC355 {
		fk.menu = &softKey{label: "Menu", icon: iconMenu, fn: func() { u.push(&gncCatalogMenu{}) }}
	}
	return fk
}

func (p *catalogPage) knob(u *Unit, k Knob, n int) {
	p.top = clamp(p.top+n, 0, max(0, p.catRows(u)-3))
}

func (p *catalogPage) drag(u *Unit, x, y, dx, dy int) {
	pitch := fplPitch
	if u.model == GNC355 {
		pitch = gncFPLPitch
	}
	p.top = clamp(p.top-p.scroll.add(dy, pitch), 0, max(0, p.catRows(u)-3))
}

func catalogRow(i int) image.Rectangle { return fplRow.Add(image.Pt(0, i*fplPitch)) }

func (p *catalogPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	if u.model == GNC355 {
		p.drawGNC(u, c, r)
		return
	}
	c.Fill(r, black)
	drawIcon(c, iconFPL, image.Rect(r.Min.X+8, r.Min.Y+3, r.Min.X+30, r.Min.Y+25), false)
	c.Text(r.Min.X+34, r.Min.Y+5, "Flight Plan Catalog", white, gfx.Body)
	if len(u.catalog) == 0 {
		drawCaption(c, r, "No stored flight plans", label, gfx.Body)
		return
	}
	p.top = clamp(p.top, 0, max(0, len(u.catalog)-3))
	for row := 0; row < 3 && p.top+row < len(u.catalog); row++ {
		i := p.top + row
		fp := u.catalog[i]
		kr := catalogRow(row)
		drawKeyFace(c, kr, p.sel == i)
		tc, sc := colorT(cyan), colorT(white)
		if p.sel == i {
			tc, sc = black, black
		}
		c.Text(kr.Min.X+8, kr.Min.Y+5, fmt.Sprintf("%02d  %s", i+1, fp.Name()), tc, gfx.Ident)
		c.Text(kr.Min.X+40, kr.Min.Y+36, fmt.Sprintf("%d waypoints  %s %s", len(fp.Waypoints), u.fmtDist(planDistance(fp)), u.distU()), sc, gfx.Body)
		u.hit(kr, func() {
			if p.sel == i {
				p.sel = -1
			} else {
				p.sel = i
			}
		})
	}
	if p.sel >= len(u.catalog) {
		p.sel = -1
	}
	if p.sel >= 0 {
		p.drawOptions(u, c, r, p.sel)
	}
}

// drawOptions is the Route Options window.
func (p *catalogPage) drawOptions(u *Unit, c *gfx.Canvas, r image.Rectangle, i int) {
	fp := u.catalog[i]
	wr := image.Rect(r.Min.X+30, r.Min.Y+24, r.Max.X-30, r.Max.Y-8)
	c.FillRound(wr, 8, slateDk)
	c.RoundRect(wr, 8, 1, keyRim)
	u.block(wr)
	c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+5, "Route Options - "+fp.Name(), white, gfx.Body)
	activate := func(invert bool) {
		cp := fp.Clone()
		if invert {
			cp.Invert()
		}
		u.Nav.ActivatePlan(cp)
		u.sol = u.Nav.Update(u.state)
		u.showFromHome(newFPLPage())
	}
	opts := []struct {
		s  string
		fn func()
	}{
		{"Activate", func() { activate(false) }},
		{"Invert &\nActivate", func() { activate(true) }},
		{"Preview", func() { u.push(&planPreview{fp: fp}) }},
		{"Copy", func() {
			if len(u.catalog) < catalogMax {
				u.catalog = append(u.catalog, fp.Clone())
				u.saveCatalog()
			}
		}},
		{"Delete", func() {
			u.catalog = append(u.catalog[:i], u.catalog[i+1:]...)
			u.saveCatalog()
		}},
		{"Close", func() {}},
	}
	bw, bh := (wr.Dx()-40)/3, min(76, (wr.Dy()-42)/2)
	for k, o := range opts {
		col, row := k%3, k/3
		kr := image.Rect(wr.Min.X+10+col*(bw+10), wr.Min.Y+32+row*(bh+10), wr.Min.X+10+col*(bw+10)+bw, wr.Min.Y+32+row*(bh+10)+bh)
		fn := o.fn
		u.drawKey(c, kr, &softKey{label: o.s, fn: func() { p.sel = -1; fn() }})
	}
}

// catalogOption is the rectangle of option k in the Route Options window.
func catalogOption(k int) image.Rectangle {
	wr := image.Rect(mainRect.Min.X+30, mainRect.Min.Y+24, mainRect.Max.X-30, mainRect.Max.Y-8) // GTN only (tests)
	bw, bh := (wr.Dx()-40)/3, 76
	col, row := k%3, k/3
	return image.Rect(wr.Min.X+10+col*(bw+10), wr.Min.Y+32+row*(bh+10), wr.Min.X+10+col*(bw+10)+bw, wr.Min.Y+32+row*(bh+10)+bh)
}

// planPreview draws a stored plan on a north-up map with its waypoints.
type planPreview struct{ fp *nav.FlightPlan }

func (p *planPreview) title() string        { return "Preview - " + p.fp.Name() }
func (p *planPreview) keys(*Unit) frameKeys { return frameKeys{} }

func (p *planPreview) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	list := image.Rect(r.Min.X+4, r.Min.Y+4, r.Min.X+120, r.Max.Y-4)
	c.FillRound(list, 6, slateDk)
	c.RoundRect(list, 6, 1, keyRim)
	y := list.Min.Y + 4
	var pts []geo.LatLon
	for _, w := range p.fp.Waypoints {
		pts = append(pts, w.Pos)
		if y <= list.Max.Y-gfx.LineH(gfx.Body) {
			c.Text(list.Min.X+8, y, w.Ident, cyan, gfx.Body)
			y += gfx.LineH(gfx.Body) + 2
		}
	}
	mr := image.Rect(list.Max.X+4, r.Min.Y, r.Max.X, r.Max.Y)
	centre, span := fitBox(pts)
	v := mapView{r: mr, centre: image.Pt(mr.Min.X+mr.Dx()/2, mr.Min.Y+mr.Dy()/2), pos: centre}
	v.pxPerNM = math.Min(float64(mr.Dx()-40)/math.Max(span[0], 0.5), float64(mr.Dy()-40)/math.Max(span[1], 0.5))
	sub := c.Sub(mr)
	for i := 1; i < len(pts); i++ {
		a, b := v.project(pts[i-1]), v.project(pts[i])
		sub.ThickLine(a.X, a.Y, b.X, b.Y, 2, white)
	}
	for _, w := range p.fp.Waypoints {
		pt := v.project(w.Pos)
		drawWaypointSymbol(sub, pt, w)
		sub.Text(pt.X+8, pt.Y-14, w.Ident, white, gfx.Label)
	}
	c.TextR(mr.Max.X-6, mr.Min.Y+4, "NORTH UP", label, gfx.Label)
}
