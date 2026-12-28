package unit

import (
	"encoding/json"
	"fmt"
	"image"
	"os"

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

type savedPlan struct {
	Comment   string               `json:"comment,omitempty"`
	Waypoints []nav.SharedWaypoint `json:"waypoints"`           // without the user legs
	UserLegs  []nav.SharedUserLeg  `json:"user_legs,omitempty"` // Along Track waypoints and holds
}

type savedCatalog struct {
	Plans []savedPlan          `json:"plans"`
	Users []nav.SharedWaypoint `json:"user_waypoints,omitempty"`
	Freqs []savedFreq          `json:"user_frequencies,omitempty"` // GTN 635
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
	u.userWpts.Load(u.DB, sc.Users)
	u.gtn.users = nil
	for _, f := range sc.Freqs {
		if f.Name != "" && f.KHz >= navdb.COMLoKHz && f.KHz <= navdb.COMHiKHz && len(u.gtn.users) < userFreqMax {
			u.gtn.users = append(u.gtn.users, userFreq{name: f.Name, khz: f.KHz})
		}
	}
	u.catalog = nil
	for _, sp := range sc.Plans {
		fp := &nav.FlightPlan{Comment: sp.Comment}
		for _, s := range sp.Waypoints {
			fp.Waypoints = append(fp.Waypoints, nav.ResolveWaypoint(u.DB, s))
		}
		fp.AddUserLegs(sp.UserLegs)
		if len(fp.Waypoints) > 0 {
			u.catalog = append(u.catalog, fp)
		}
	}
	return nil
}

// saveCatalog writes the catalog when a path was given; a failure becomes
// a message.
func (u *Unit) saveCatalog() {
	if u.catalogPath == "" {
		return
	}
	var sc savedCatalog
	for _, fp := range u.catalog {
		sp := savedPlan{Comment: fp.Comment, UserLegs: fp.ShareUserLegs()}
		for _, w := range fp.Waypoints {
			if fp.Leg(w) == nil {
				sp.Waypoints = append(sp.Waypoints, nav.ShareWaypoint(w))
			}
		}
		sc.Plans = append(sc.Plans, sp)
	}
	sc.Users = u.userWpts.Saved()
	for _, f := range u.gtn.users {
		sc.Freqs = append(sc.Freqs, savedFreq{Name: f.name, KHz: f.khz})
	}
	if err := nav.WriteJSON(u.catalogPath, sc); err != nil {
		u.msgs = append(u.msgs, "Unable to save flight plans")
	}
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
func planDistance(fp *nav.FlightPlan) float64 { return fp.Distance(0, len(fp.Waypoints)-1) }

// ---- catalog page ----

// catalogPage is the Flight Plan Catalog: a row per stored plan (departure,
// destination and comment) and Create New Catalog Route. Touching a plan
// opens Route Options beside the dimmed list; Menu has Delete All and
// Delete Pending (trainer, PG 4.3.1).
type catalogPage struct {
	top    int
	sel    int  // plan whose options are shown, -1 none
	menu   bool // GTN: the Flight Plan Catalog Menu window
	scroll dragScroll
}

func (p *catalogPage) title() string { return "Flight Plan Catalog" }

func (p *catalogPage) keys(u *Unit) frameKeys {
	if p.menu {
		return frameKeys{back: &softKey{label: "Back", icon: iconBack, fn: func() { p.menu = false }}}
	}
	n := p.catRows(u)
	fk := frameKeys{right: []*softKey{
		{label: "Up", icon: iconUp, disabled: p.top == 0, fn: func() { p.top-- }},
		{label: "Down", icon: iconDown, disabled: p.top+3 >= n, fn: func() { p.top++ }},
	}}
	fk.menu = &softKey{label: "Menu", icon: iconMenu, fn: func() { p.menu = true }}
	if u.model == GNC355 {
		fk.menu.fn = func() { u.push(&gncCatalogMenu{}) }
	}
	return fk
}

func (p *catalogPage) knob(u *Unit, k Knob, n int) {
	p.top = clamp(p.top+n, 0, max(0, p.catRows(u)-3))
}

func (p *catalogPage) drag(u *Unit, x, y, dx, dy int) {
	pitch := catPitch
	if u.model == GNC355 {
		pitch = gncFPLPitch
	}
	p.top = clamp(p.top-p.scroll.add(dy, pitch), 0, max(0, p.catRows(u)-3))
}

// catalog geometry (trainer, scaled)
const catPitch = 65

var (
	catRow0     = image.Rect(88, 45, 463, 107)
	catDivider  = 273
	catMenuWin  = image.Rect(70, 133, 479, 245)
	catMenuKeys = [2]image.Rectangle{image.Rect(164, 170, 258, 236), image.Rect(288, 170, 382, 236)}
)

// catalogRow is row i of the catalog.
func catalogRow(i int) image.Rectangle { return catRow0.Add(image.Pt(0, i*catPitch)) }

func (p *catalogPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	if u.model == GNC355 {
		p.drawGNC(u, c, r)
		return
	}
	if p.menu {
		u.drawBehind(c, r, func() { p.drawList(u, c, r) })
		p.drawMenu(u, c)
		return
	}
	p.drawList(u, c, r)
}

func (p *catalogPage) drawList(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	drawIcon(c, iconCatalog, image.Rect(r.Min.X+8, r.Min.Y+2, r.Min.X+28, r.Min.Y+22), false)
	c.Text(r.Min.X+34, r.Min.Y+3, "Flight Plan Catalog", white, gfx.Body)
	c.TextR(r.Max.X-6, r.Min.Y+4, fmt.Sprintf("Used: %d  Empty: %d", len(u.catalog), catalogMax-len(u.catalog)), label, gfx.Label)
	c.Text(catRow0.Min.X+6, r.Min.Y+27, "Departure", label, gfx.Label)
	c.Text(catDivider+4, r.Min.Y+27, "Destination", label, gfx.Label)
	n := p.catRows(u)
	p.top = clamp(p.top, 0, max(0, n-3))
	for row := 0; row < 3 && p.top+row < n; row++ {
		i := p.top + row
		kr := catalogRow(row)
		if i == len(u.catalog) {
			// a new route starts empty on the flight plan page
			drawKeyFace(c, kr, false)
			drawCaption(c, kr, "Create New Catalog Route", label, gfx.Body)
			u.hit(kr, func() { u.push(&fplPage{sel: -1, cat: &nav.FlightPlan{}}) })
			continue
		}
		fp := u.catalog[i]
		if p.sel == i {
			c.FillRoundGrad(kr, 5, colorRGBA(30, 140, 160), selTeal)
			c.RoundRect(kr, 5, 1, keyRim)
		} else {
			drawKeyFace(c, kr, false)
		}
		dep, dst := routeIDs(fp)
		c.Text(kr.Min.X+8, kr.Min.Y+4, dep, white, gfx.Ident)
		c.Text(kr.Min.X+8, kr.Min.Y+38, truncate(routeComment(fp), gfx.Label, catDivider-kr.Min.X-12), white, gfx.Label)
		c.VLine(catDivider, kr.Min.Y+4, kr.Min.Y+30, keyRim)
		c.Text(catDivider+8, kr.Min.Y+4, dst, white, gfx.Ident)
		if k := len(fp.Waypoints); k > 0 {
			drawIcon(c, kindIcon(fp.Waypoints[k-1].Kind), image.Rect(kr.Max.X-26, kr.Min.Y+7, kr.Max.X-8, kr.Min.Y+25), false)
		}
		u.hit(kr, func() { u.push(&gncRouteOptions{cp: p, i: i}) })
	}
}

// drawMenu is the Flight Plan Catalog Menu window: Delete All and Delete
// Pending. Plans are not pending deletion in fshub, so that key is grey.
func (p *catalogPage) drawMenu(u *Unit, c *gfx.Canvas) {
	wr := catMenuWin
	c.FillRound(wr, 8, colorRGBA(16, 20, 26))
	c.RoundRect(wr, 8, 1, keyRim)
	u.block(mainRect)
	c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+8, "Flight Plan Catalog Menu", white, gfx.Body)
	u.bigKey(c, catMenuKeys[0], &softKey{label: "Delete\nAll", disabled: len(u.catalog) == 0, fn: func() {
		p.menu = false
		u.push(&gtnConfirm{text: "Delete all flight plans in catalog?", ok: func() {
			u.catalog = nil
			u.saveCatalog()
		}})
	}})
	u.bigKey(c, catMenuKeys[1], &softKey{label: "Delete\nPending", disabled: true})
}
