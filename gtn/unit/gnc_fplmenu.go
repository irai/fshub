package unit

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
)

// ---- GNC 355 flight plan pages ----
//
// On the GNC the flight plan's menus are pages of their own, titled in the
// bar, where the GTN opens windows over the list (trainer):
//
//   - FPL Menu: Catalog, Preview, Store, Delete, Parallel Track, Invert and
//     Edit Data Fields (PG 3-37 to 3-42);
//   - WPT Options: Insert Before, Activate Leg, Insert After, Hold at WPT,
//     WPT Info, Load PROC and Remove (PG 3-43);
//   - FPL Catalog with Route Options, RTE Preview and Edit CTLG FPL with its
//     CTLG FPL Menu (PG 3-39 to 3-42);
//   - Parallel Track (PG 3-37, 3-38).
//
// Leaving a page opened from a menu returns to the flight plan, not to the
// menu (trainer).

// shadeBehind dims what lies behind a window.
var shadeBehind = color.RGBA{0, 0, 0, 150}

// drawBehind draws a page's content dimmed under a window, without its
// touch targets.
func (u *Unit) drawBehind(c *gfx.Canvas, r image.Rectangle, draw func()) {
	n := len(u.hits)
	draw()
	u.hits = u.hits[:n]
	c.Shade(r, shadeBehind)
}

// bigKey is a menu key with the trainer's large caption, smaller when it
// does not fit, and an optional icon above it.
func (u *Unit) bigKey(c *gfx.Canvas, r image.Rectangle, k *softKey) {
	drawKeyFace(c, r, false)
	col := white
	if k.disabled {
		col = dim
	}
	size := gfx.Ident
	for _, l := range splitLines(k.label) {
		if gfx.TextW(l, gfx.Ident) > r.Dx()-3 {
			size = gfx.Body
		}
	}
	if k.icon != iconNone {
		th := gfx.LineH(size) * len(splitLines(k.label))
		ih := min(r.Dy()-th-10, 44)
		drawIcon(c, k.icon, image.Rect(r.Min.X+8, r.Min.Y+6, r.Max.X-8, r.Min.Y+6+ih), k.disabled)
		drawCaption(c, image.Rect(r.Min.X, r.Max.Y-th-4, r.Max.X, r.Max.Y-4), k.label, col, size)
	} else {
		drawCaption(c, r, k.label, col, size)
	}
	if !k.disabled && k.fn != nil {
		u.hit(r, k.fn)
	}
}

// keepCatalogPlan stores an edited catalog plan: a new one joins the
// catalog once it has a waypoint.
func (u *Unit) keepCatalogPlan(fp *nav.FlightPlan) {
	for _, c := range u.catalog {
		if c == fp {
			u.saveCatalog()
			return
		}
	}
	if len(fp.Waypoints) > 0 && len(u.catalog) < catalogMax {
		u.catalog = append(u.catalog, fp)
		u.saveCatalog()
	}
}

// catalogIndex is fp's place in the catalog, or -1.
func (u *Unit) catalogIndex(fp *nav.FlightPlan) int {
	for i, c := range u.catalog {
		if c == fp {
			return i
		}
	}
	return -1
}

// ---- FPL Menu ----

// gncFPLMenu is the flight plan's menu. For a catalog plan it is the CTLG
// FPL Menu: a window with the plan's comment, Preview, Edit Comment,
// Delete, Edit Data Fields and Invert (trainer).
type gncFPLMenu struct{ fpl *fplPage }

func (p *gncFPLMenu) title() string {
	if p.fpl.cat != nil {
		return "CTLG FPL Menu"
	}
	return "FPL Menu"
}

func (p *gncFPLMenu) keys(*Unit) frameKeys { return frameKeys{} }

// FPL Menu geometry (trainer, scaled)
var (
	gmCatalog = image.Rect(85, 4, 194, 83)
	gmPreview = image.Rect(85, 92, 194, 170)
	gmStore   = image.Rect(220, 4, 330, 55)
	gmDelete  = image.Rect(357, 4, 467, 55)
	gmPTK     = image.Rect(220, 61, 330, 112)
	gmInvert  = image.Rect(357, 61, 467, 112)
	gmFields  = image.Rect(290, 119, 399, 171)
	gmEFB     = image.Rect(357, 119, 467, 171)

	// CTLG FPL Menu
	gmCatWin     = image.Rect(72, 25, 479, 174)
	gmCatPreview = image.Rect(85, 77, 194, 156)
	gmCatComment = image.Rect(220, 61, 330, 112)
	gmCatDelete  = image.Rect(357, 61, 467, 112)
	gmCatFields  = image.Rect(220, 119, 330, 171)
	gmCatInvert  = image.Rect(357, 119, 467, 171)
)

// then closes the menu and runs fn: what a menu key opens replaces the
// menu.
func (p *gncFPLMenu) then(u *Unit, fn func()) func() {
	return func() {
		u.back()
		fn()
	}
}

func (p *gncFPLMenu) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	if p.fpl.cat != nil {
		p.drawCatalog(u, c, r)
		return
	}
	c.Fill(r, black)
	fp := u.Nav.Plan()
	n := 0
	if fp != nil {
		n = len(fp.Waypoints)
	}
	u.bigKey(c, gmCatalog, &softKey{label: "Catalog", icon: iconCatalog, fn: p.then(u, func() { u.push(&catalogPage{sel: -1}) })})
	u.bigKey(c, gmPreview, &softKey{label: "Preview", icon: iconPreview, disabled: n == 0,
		fn: p.then(u, func() { u.push(newRTEPreview(u, fp, false)) })})
	u.bigKey(c, gmStore, &softKey{label: "Store", disabled: n == 0, fn: p.then(u, func() { u.storePlan(fp) })})
	u.bigKey(c, gmDelete, &softKey{label: "Delete", disabled: n == 0, fn: func() {
		u.push(&gncConfirm{heading: "FPL Menu", text: "Delete all waypoints in flight plan?", ok: func() {
			u.back() // the menu
			u.Nav.DeletePlan()
			u.recompute()
			p.fpl.top = 0
		}})
	}})
	// PG 3-38: with a parallel track active the key turns it off
	if u.Nav.ParallelTrack() != 0 {
		u.bigKey(c, gmPTK, &softKey{label: "Deactivate\nPTK", fn: p.then(u, func() {
			u.Nav.SetParallelTrack(0)
			u.recompute()
		})})
	} else {
		u.bigKey(c, gmPTK, &softKey{label: "Parallel\nTrack", disabled: n == 0, fn: p.then(u, func() { u.push(newPTKPage()) })})
	}
	u.bigKey(c, gmInvert, &softKey{label: "Invert", disabled: n < 2, fn: p.then(u, func() {
		u.Nav.InvertPlan()
		u.recompute()
	})})
	fields := gmFields
	if u.efb.connected {
		// EFB sync (MSFS 2024 bridge): activate the EFB's route
		fields = gmCatFields
		u.bigKey(c, gmEFB, &softKey{label: "Activate\nEFB FPL", disabled: u.efb.offer == nil, fn: p.then(u, u.activateEFBOffer)})
	}
	u.bigKey(c, fields, &softKey{label: "Edit Data\nFields", fn: p.then(u, func() { u.push(&fplFieldsPage{}) })})
}

func (p *gncFPLMenu) drawCatalog(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fp := p.fpl.cat
	u.drawBehind(c, r, func() { p.fpl.drawGNC(u, c, r) })
	c.FillRound(gmCatWin, 8, slateDk)
	c.RoundRect(gmCatWin, 8, 1, keyRim)
	u.block(gmCatWin)
	x := gmCatWin.Min.X + 10
	c.Text(x, gmCatWin.Min.Y+12, "Comment:", label, gfx.Body)
	c.Text(x+gfx.TextW("Comment:", gfx.Body)+2, gmCatWin.Min.Y+12, truncate(routeComment(fp), gfx.Body, 260), white, gfx.Body)
	n := len(fp.Waypoints)
	u.bigKey(c, gmCatPreview, &softKey{label: "Preview", icon: iconPreview, disabled: n == 0,
		fn: p.then(u, func() { u.back(); u.push(newRTEPreview(u, fp, true)) })})
	u.bigKey(c, gmCatComment, &softKey{label: "Edit\nComment", fn: func() {
		u.push(newTextKeypad(fp.Comment, 20, func(s string) {
			fp.Comment = s
			u.keepCatalogPlan(fp)
		}))
	}})
	u.bigKey(c, gmCatDelete, &softKey{label: "Delete", fn: func() {
		u.push(&gncConfirm{heading: "CTLG FPL Menu", text: "Delete flight plan from catalog?", ok: func() {
			u.back() // the menu
			u.back() // the plan
			if i := u.catalogIndex(fp); i >= 0 {
				u.catalog = append(u.catalog[:i], u.catalog[i+1:]...)
				u.saveCatalog()
			}
		}})
	}})
	u.bigKey(c, gmCatFields, &softKey{label: "Edit Data\nFields", fn: p.then(u, func() { u.push(&fplFieldsPage{}) })})
	u.bigKey(c, gmCatInvert, &softKey{label: "Invert", disabled: n < 2, fn: p.then(u, func() {
		fp.Invert()
		u.keepCatalogPlan(fp)
	})})
}

// ---- confirmation ----

// gncConfirm asks for OK over the page it came from: the bar keeps that
// page's title, dimmed, and the knob push is OK (trainer Delete).
type gncConfirm struct {
	heading string
	text    string
	ok      func()
}

func (p *gncConfirm) title() string  { return p.heading }
func (p *gncConfirm) titleDim() bool { return true }

func (p *gncConfirm) keys(u *Unit) frameKeys {
	return frameKeys{back: &softKey{label: "Cancel", icon: iconCancel, fn: u.back}, hint: "Push OK"}
}

func (p *gncConfirm) push(u *Unit) { p.accept(u) }

func (p *gncConfirm) accept(u *Unit) {
	u.back()
	p.ok()
}

// gncConfirmOK is the OK key.
var gncConfirmOK = image.Rect(220, 113, 330, 164)

func (p *gncConfirm) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	wr := image.Rect(79, 9, 470, 173)
	c.FillRound(wr, 8, colorRGBA(16, 20, 26))
	c.RoundRect(wr, 8, 1, keyRim)
	for i, l := range wrapText(p.text, gfx.Body, wr.Dx()-20) {
		c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+34+i*gfx.LineH(gfx.Body), l, white, gfx.Body)
	}
	u.bigKey(c, gncConfirmOK, &softKey{label: "OK", fn: func() { p.accept(u) }})
}

// ---- WPT Options ----

// gncWptOptions are a flight plan waypoint's options, a window beside the
// dimmed list with the waypoint selected (trainer, PG 3-43).
type gncWptOptions struct {
	fpl *fplPage
	i   int
}

func (p *gncWptOptions) title() string        { return "WPT Options" }
func (p *gncWptOptions) keys(*Unit) frameKeys { return frameKeys{} }

// WPT Options geometry (trainer, scaled)
var (
	gwoWin    = image.Rect(208, 0, 480, 175)
	gwoBefore = image.Rect(214, 6, 295, 58)
	gwoLeg    = image.Rect(303, 6, 476, 58)
	gwoAfter  = image.Rect(214, 63, 295, 115)
	gwoHold   = image.Rect(303, 63, 386, 115)
	gwoInfo   = image.Rect(392, 63, 476, 115)
	gwoProc   = image.Rect(214, 120, 295, 172)
	gwoRemove = image.Rect(303, 120, 476, 172)
)

func (p *gncWptOptions) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	f := p.fpl
	fp := f.plan(u)
	if fp == nil || p.i >= len(fp.Waypoints) {
		u.back()
		return
	}
	w, i, cat := fp.Waypoints[p.i], p.i, f.cat != nil
	u.drawBehind(c, r, func() {
		f.sel = i
		f.drawGNC(u, c, r)
		f.sel = -1
	})
	c.FillRound(gwoWin, 8, slateDk)
	c.RoundRect(gwoWin, 8, 1, keyRim)
	u.block(gwoWin)
	then := func(fn func()) func() { return func() { u.back(); fn() } }
	insert := func(at int) func() {
		return then(func() { u.push(newKeypad(nil, func(nw *navdb.Waypoint) { f.insert(u, at, nw) })) })
	}
	n := len(fp.Waypoints)
	hold, held := fp.Leg(w).IsUserHold(), fp.HoldAt(i) >= 0
	u.bigKey(c, gwoBefore, &softKey{label: "Insert\nBefore", disabled: hold, fn: insert(i)})
	u.bigKey(c, gwoLeg, &softKey{label: "Activate Leg", disabled: cat || i == 0 || n < 2, fn: then(func() {
		u.Nav.ActivateLeg(i)
		u.recompute()
	})})
	u.bigKey(c, gwoAfter, &softKey{label: "Insert\nAfter", disabled: held, fn: insert(i + 1)})
	// a hold's own row edits it, as does its waypoint's
	at, holdKey := i, "Hold at\nWPT"
	if hold {
		at = i - 1
	}
	if hold || held {
		holdKey = "Edit\nHold"
	}
	u.bigKey(c, gwoHold, &softKey{label: holdKey, disabled: !fp.CanHold(at), fn: func() { f.openHold(u, at, u.back) }})
	u.bigKey(c, gwoInfo, &softKey{label: "WPT\nInfo", fn: then(func() { u.push(u.wptInfoPage(w)) })})
	if hold {
		// where the GTN has Hold Options (not observed on a GNC)
		u.bigKey(c, gwoProc, &softKey{label: "Exit\nHold", disabled: cat || i != u.Nav.ActiveIndex() || !u.Nav.InHold(), fn: then(func() {
			u.Nav.ExitHold()
			u.recompute()
		})})
	} else {
		u.bigKey(c, gwoProc, &softKey{label: "Load\nPROC", disabled: cat, fn: then(func() { u.push(&procMainPage{}) })})
	}
	u.bigKey(c, gwoRemove, &softKey{label: "Remove", fn: then(func() {
		if cat {
			fp.Remove(i)
			u.keepCatalogPlan(fp)
			return
		}
		u.Nav.RemoveWaypoint(i)
		if len(u.Nav.Plan().Waypoints) == 0 {
			u.Nav.DeletePlan()
		}
		u.recompute()
	})})
}

// ---- FPL Catalog ----

// routeIDs are a plan's departure and destination identifiers, blank
// ("______") when the plan has no departure (trainer).
func routeIDs(fp *nav.FlightPlan) (string, string) {
	const blank = "______"
	n := len(fp.Waypoints)
	if n > 1 && fp.HoldAt(n-2) >= 0 {
		n-- // a hold at the destination
	}
	switch n {
	case 0:
		return blank, blank
	case 1:
		return blank, fp.Waypoints[0].Ident
	default:
		return fp.Waypoints[0].Ident, fp.Waypoints[n-1].Ident
	}
}

// routeComment is the plan's comment, by default "DEP / DEST" (PG 3-39).
func routeComment(fp *nav.FlightPlan) string {
	if fp.Comment != "" {
		return fp.Comment
	}
	a, b := routeIDs(fp)
	return a + " / " + b
}

// gncCatRows is how many catalog rows show at once.
const gncCatRows = 3

// gncCatRow is catalog row k on the screen.
func gncCatRow(k int) image.Rectangle {
	y := 3 + k*gncFPLPitch
	return image.Rect(75, y, 479, y+gncFPLRowH)
}

// gncCatKey is the route key of row k.
func gncCatKey(k int) image.Rectangle {
	rr := gncCatRow(k)
	return image.Rect(rr.Min.X, rr.Min.Y, 339, rr.Max.Y)
}

// gncCatCols are the DIS and ESA column centres.
var gncCatCols = [2]int{375, 442}

// planESA is a plan's en route safe altitude: terrain along the route plus
// the clearance (PG 3-39).
func (u *Unit) planESA(fp *nav.FlightPlan) (string, bool) {
	if u.terrain == nil || len(fp.Waypoints) < 2 {
		return "_____", false
	}
	var pts []geo.LatLon
	for _, w := range fp.Waypoints {
		pts = append(pts, w.Pos)
	}
	h, ok := u.terrain.MaxAlong(pts, 10)
	if !ok {
		return "_____", false
	}
	return fmt.Sprintf("%.0f", terrain.SafeAltitude(h)), true
}

// drawCatalogRow draws stored plan fp as catalog row k.
func (u *Unit) drawCatalogRow(c *gfx.Canvas, k int, fp *nav.FlightPlan, sel bool) {
	rr, kr := gncCatRow(k), gncCatKey(k)
	c.RoundRect(rr, 6, 1, keyRim)
	drawKeyFace(c, kr, sel)
	tc, sc := colorT(white), colorT(white)
	if sel {
		tc, sc = black, black
	}
	dep, dst := routeIDs(fp)
	c.Text(kr.Min.X+8, kr.Min.Y+4, dep, tc, gfx.Ident)
	// "-> DEST" toward the right of the key, the destination's symbol last
	ax, ay := 202, kr.Min.Y+15
	c.ThickLine(ax-10, ay, ax-2, ay, 1, tc)
	c.FillPoly([][2]float64{{float64(ax), float64(ay)}, {float64(ax - 4), float64(ay - 3)}, {float64(ax - 4), float64(ay + 3)}}, tc)
	c.Text(ax+3, kr.Min.Y+4, dst, tc, gfx.Ident)
	if n := len(fp.Waypoints); n > 0 {
		drawIcon(c, kindIcon(fp.Waypoints[n-1].Kind), image.Rect(kr.Max.X-26, kr.Min.Y+7, kr.Max.X-8, kr.Min.Y+25), false)
	}
	c.Text(kr.Min.X+8, kr.Min.Y+32, truncate(routeComment(fp), gfx.Label, kr.Dx()-16), sc, gfx.Label)
	c.VLine(kr.Max.X+1, rr.Min.Y+2, rr.Max.Y-2, keyRim)
	c.VLine((gncCatCols[0]+gncCatCols[1])/2, rr.Min.Y+2, rr.Max.Y-2, keyRim)
	c.TextC(gncCatCols[0], rr.Min.Y+2, "DIS", label, gfx.Label)
	c.TextC(gncCatCols[1], rr.Min.Y+2, "ESA", label, gfx.Label)
	dis := "____"
	if len(fp.Waypoints) > 1 {
		dis = u.fmtDist(planDistance(fp))
	}
	esa, _ := u.planESA(fp)
	unit := ""
	if dis != "____" {
		unit = u.distU()
	}
	drawValueUnit(c, gncCatCols[0], rr.Min.Y+22, dis, unit, white, gfx.Body, 1)
	unit = ""
	if esa != "_____" {
		unit = "FT"
	}
	drawValueUnit(c, gncCatCols[1], rr.Min.Y+22, esa, unit, white, gfx.Body, 1)
}

// catRows is how many rows the catalog has: the plans, then Create New
// Catalog Route on the GNC.
func (p *catalogPage) catRows(u *Unit) int { return len(u.catalog) + 1 }

func (p *catalogPage) drawGNC(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	n := p.catRows(u)
	p.top = clamp(p.top, 0, max(0, n-gncCatRows))
	for k := 0; k < gncCatRows && p.top+k < n; k++ {
		i := p.top + k
		if i == len(u.catalog) {
			// PG 3-42: a new route starts on Edit CTLG FPL
			kr := gncCatRow(k)
			drawKeyFace(c, kr, false)
			drawCaption(c, kr, "Create New Catalog Route", label, gfx.Body)
			u.hit(kr, func() { u.push(&fplPage{sel: -1, cat: &nav.FlightPlan{}}) })
			continue
		}
		u.drawCatalogRow(c, k, u.catalog[i], p.sel == i)
		u.hit(gncCatRow(k), func() { u.push(&gncRouteOptions{cp: p, i: i}) })
	}
}

// gncCatalogMenu is the catalog's Menu: Delete All (PG 3-41).
type gncCatalogMenu struct{}

func (p *gncCatalogMenu) title() string        { return "CTLG Menu" }
func (p *gncCatalogMenu) keys(*Unit) frameKeys { return frameKeys{} }

func (p *gncCatalogMenu) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	u.bigKey(c, gmStore, &softKey{label: "Delete All", disabled: len(u.catalog) == 0, fn: func() {
		u.push(&gncConfirm{heading: "CTLG Menu", text: "Delete all flight plans in catalog?", ok: func() {
			u.back()
			u.catalog = nil
			u.saveCatalog()
		}})
	}})
}

// ---- Route Options ----

// gncRouteOptions are a stored plan's options, a window beside the dimmed
// catalog (trainer, PG 3-40).
type gncRouteOptions struct {
	cp *catalogPage
	i  int
}

func (p *gncRouteOptions) title() string        { return "Route Options" }
func (p *gncRouteOptions) keys(*Unit) frameKeys { return frameKeys{} }

// Route Options geometry (trainer, scaled)
var (
	groWin      = image.Rect(297, 0, 480, 175)
	groActivate = image.Rect(302, 6, 386, 56)
	groInvert   = image.Rect(392, 6, 476, 56)
	groPreview  = image.Rect(302, 61, 386, 113)
	groEdit     = image.Rect(392, 61, 476, 113)
	groCopy     = image.Rect(302, 119, 386, 171)
	groDelete   = image.Rect(392, 119, 476, 171)

	// GTN: a window down the right of the catalog
	groWinG  = image.Rect(275, 0, 480, 242)
	groKeysG = [6]image.Rectangle{
		image.Rect(285, 28, 375, 90), image.Rect(383, 28, 473, 90),
		image.Rect(285, 100, 375, 162), image.Rect(383, 100, 473, 162),
		image.Rect(285, 170, 375, 233), image.Rect(383, 170, 473, 233),
	}
)

// activateStored activates a copy of a stored plan, inverted if asked, and
// shows the flight plan (PG 3-40).
func (u *Unit) activateStored(fp *nav.FlightPlan, invert bool) {
	cp := fp.Clone()
	if invert {
		cp.Invert()
	}
	cp.DropPastEFC(u.now())
	u.Nav.ActivatePlan(cp)
	u.recompute()
	u.showFromHome(newFPLPage())
}

func (p *gncRouteOptions) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	if p.i >= len(u.catalog) {
		u.back()
		return
	}
	fp := u.catalog[p.i]
	gtn := u.model != GNC355
	u.drawBehind(c, r, func() {
		p.cp.sel = p.i
		if gtn {
			p.cp.drawList(u, c, r)
		} else {
			p.cp.drawGNC(u, c, r)
		}
		p.cp.sel = -1
	})
	win, keys := groWin, [6]image.Rectangle{groActivate, groInvert, groPreview, groEdit, groCopy, groDelete}
	if gtn {
		win, keys = groWinG, groKeysG
	}
	c.FillRound(win, 8, slateDk)
	c.RoundRect(win, 8, 1, keyRim)
	u.block(win)
	if gtn {
		c.TextC(win.Min.X+win.Dx()/2, win.Min.Y+5, "Route Options", white, gfx.Body)
	}
	then := func(fn func()) func() { return func() { u.back(); fn() } }
	n := len(fp.Waypoints)
	u.bigKey(c, keys[0], &softKey{label: "Activate", fn: then(func() { u.activateStored(fp, false) })})
	u.bigKey(c, keys[1], &softKey{label: "Invert &\nActivate", disabled: n < 2, fn: then(func() { u.activateStored(fp, true) })})
	u.bigKey(c, keys[2], &softKey{label: "Preview", fn: then(func() { u.push(newRTEPreview(u, fp, true)) })})
	u.bigKey(c, keys[3], &softKey{label: "Edit", fn: then(func() { u.push(&fplPage{sel: -1, cat: fp}) })})
	u.bigKey(c, keys[4], &softKey{label: "Copy", fn: then(func() {
		if len(u.catalog) >= catalogMax {
			u.msgs = append(u.msgs, "Flight plan catalog full")
			return
		}
		// trainer: the copy's comment is the original's with " 2"
		cp := fp.Clone()
		cp.Comment = routeComment(fp) + " 2"
		u.catalog = append(u.catalog, cp)
		u.saveCatalog()
	})})
	del := func() {
		u.back() // the options
		if i := u.catalogIndex(fp); i >= 0 {
			u.catalog = append(u.catalog[:i], u.catalog[i+1:]...)
			u.saveCatalog()
		}
	}
	u.bigKey(c, keys[5], &softKey{label: "Delete", fn: func() {
		if gtn {
			u.push(&gtnConfirm{text: "Delete Flight Plan " + routeComment(fp) + "?", ok: del})
			return
		}
		u.push(&gncConfirm{heading: "Route Options", text: "Delete all waypoints in flight plan?", ok: del})
	}})
}

// ---- RTE Preview ----

// rtePreview shows a plan's waypoints beside a north-up map of the route.
// A stored plan has Edit and ACTV under the list (PG 3-40, trainer).
type rtePreview struct {
	fp     *nav.FlightPlan
	stored bool
	rng    int
	gtn    bool // the GTN's Flight Plan Preview: titled, In and Out keys (trainer)
}

func newRTEPreview(u *Unit, fp *nav.FlightPlan, stored bool) *rtePreview {
	p := &rtePreview{fp: fp, stored: stored, rng: defaultPreviewRange(nil), gtn: u.model != GNC355}
	if len(fp.Waypoints) == 1 {
		p.rng = defaultPreviewRange(fp.Waypoints[0])
	} else if len(fp.Waypoints) > 1 {
		var pts []geo.LatLon
		for _, w := range fp.Waypoints {
			pts = append(pts, w.Pos)
		}
		_, span := fitBox(pts)
		half := math.Max(span[0], span[1]) * 0.6
		for i, r := range mapRanges {
			p.rng = i
			if r >= half {
				break
			}
		}
	}
	return p
}

func (p *rtePreview) title() string {
	if p.gtn {
		return "Flight Plan Preview"
	}
	return "RTE Preview"
}

func (p *rtePreview) keys(*Unit) frameKeys {
	if !p.gtn {
		return frameKeys{}
	}
	return frameKeys{right: []*softKey{
		{label: "In", icon: iconZoomIn, disabled: p.rng == 0, fn: func() { p.rng-- }},
		{label: "Out", icon: iconZoomOut, disabled: p.rng == len(mapRanges)-1, fn: func() { p.rng++ }},
	}}
}

func (p *rtePreview) knob(u *Unit, k Knob, n int) {
	if k == Small {
		p.rng = clamp(p.rng-n, 0, len(mapRanges)-1)
	}
}

// RTE Preview geometry (trainer, scaled)
var (
	rpList = image.Rect(73, 1, 214, 174)
	rpEdit = image.Rect(75, 119, 141, 170)
	rpACTV = image.Rect(147, 119, 214, 170)
	rpMap  = image.Rect(217, 0, 481, 176)
)

// GTN Flight Plan Preview geometry (trainer, scaled): the title above the
// list and the map
var (
	rpListG = image.Rect(69, 26, 245, 242)
	rpEditG = image.Rect(71, 190, 155, 240)
	rpACTVG = image.Rect(159, 190, 243, 240)
	rpMapG  = image.Rect(249, 26, 479, 242)
)

func (p *rtePreview) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	list, edit, actv, mr := rpList, rpEdit, rpACTV, rpMap
	rowH := 22
	if p.gtn {
		list, edit, actv, mr = rpListG, rpEditG, rpACTVG, rpMapG
		rowH = 26
		drawTitle(c, r, iconPreview, p.title())
	}
	if p.stored {
		list.Max.Y = edit.Min.Y - 4
	}
	c.RoundRect(list, 4, 1, keyRim)
	y := list.Min.Y + 1
	for _, w := range p.fp.Waypoints {
		if y+rowH > list.Max.Y {
			break
		}
		row := image.Rect(list.Min.X+1, y, list.Max.X-1, y+rowH)
		c.RoundRect(row, 3, 1, keyRim)
		c.Text(row.Min.X+5, row.Min.Y+(rowH-gfx.LineH(gfx.Body))/2, w.Ident, white, gfx.Body)
		mark := image.Rect(row.Max.X-20, row.Min.Y+4, row.Max.X-4, row.Max.Y-4)
		switch {
		case p.fp.Leg(w).IsUserHold():
			drawHoldIcon(c, row.Max.X-14, row.Min.Y+rowH/2, 18, white)
		case p.fp.ATK(w) == nil:
			drawIcon(c, kindIcon(w.Kind), mark, false)
		}
		y += rowH
	}
	if p.stored {
		fp := p.fp
		u.bigKey(c, edit, &softKey{label: "Edit", fn: func() {
			u.back()
			u.push(&fplPage{sel: -1, cat: fp})
		}})
		u.bigKey(c, actv, &softKey{label: "ACTV", disabled: len(fp.Waypoints) == 0, fn: func() { u.activateStored(fp, false) }})
	}
	p.drawMap(u, c, mr)
}

func (p *rtePreview) drawMap(u *Unit, c *gfx.Canvas, mr image.Rectangle) {
	sub := c.Sub(mr)
	sub.Fill(mr, black)
	var pts []geo.LatLon
	for _, w := range p.fp.Waypoints {
		pts = append(pts, w.Pos)
	}
	if len(pts) == 0 {
		return
	}
	centre, _ := fitBox(pts)
	v := mapView{r: mr, centre: image.Pt(mr.Min.X+mr.Dx()/2, mr.Min.Y+mr.Dy()/2),
		pxPerNM: float64(mr.Dy()/2) / mapRanges[p.rng], pos: centre}
	if p.fp == u.Nav.Plan() {
		u.drawMap(sub, v, mapRanges[p.rng])
	} else {
		u.drawWaypoints(sub, v, mapRanges[p.rng])
		for i := 1; i < len(pts); i++ {
			a, b := v.project(pts[i-1]), v.project(pts[i])
			sub.ThickLine(a.X, a.Y, b.X, b.Y, 3, white)
		}
		for _, w := range p.fp.Waypoints {
			drawDotted(sub, v.points(nav.HoldLap(p.fp.Leg(w), u.holdKt(), 0)), mr, white)
		}
	}
	for _, w := range p.fp.Waypoints {
		drawPlanSymbol(sub, v.project(w.Pos), p.fp, w)
	}
	if u.state.Valid {
		if a := v.project(u.state.Pos); a.In(mr) {
			drawAircraft(sub, a, u.state.TrackTrue)
		}
	}
	nx, ny := float64(mr.Min.X+16), float64(mr.Min.Y+8)
	sub.FillPoly([][2]float64{{nx, ny}, {nx + 8, ny + 20}, {nx - 8, ny + 20}}, white)
	sub.TextC(int(nx), int(ny)+8, "N", black, gfx.Label)
	num, unit := u.mapRangeLabel(mapRanges[p.rng])
	drawValueUnit(sub, mr.Max.X-8, mr.Max.Y-20, num, unit, white, gfx.Label, 2)
}

// ---- Parallel Track ----

// ptkPage sets up a parallel track: the direction, left or right of the
// plan, and the offset, 1 to 99 NM (PG 3-37, 3-38). Activate is in the
// right column and Back is Cancel (trainer).
type ptkPage struct {
	right  bool
	offset int // NM, 0 not set
	status string
}

func newPTKPage() *ptkPage { return &ptkPage{right: true} }

func (p *ptkPage) title() string { return "Parallel Track" }

func (p *ptkPage) keys(u *Unit) frameKeys {
	return frameKeys{
		back: &softKey{label: "Cancel", icon: iconCancel, fn: u.back},
		right: []*softKey{{label: "Activate", icon: iconPTK, disabled: p.offset < 1 || !u.Nav.PTKAllowed(),
			fn: func() { p.activate(u) }}},
	}
}

func (p *ptkPage) activate(u *Unit) {
	off := float64(p.offset)
	if !p.right {
		off = -off
	}
	if err := u.Nav.SetParallelTrack(off); err != nil {
		p.status = "Bad geometry. Parallel track not activated."
		return
	}
	u.recompute()
	u.back()
}

// Parallel Track geometry (trainer, scaled)
var (
	ptkDirection = image.Rect(140, 16, 253, 79)
	ptkOffset    = image.Rect(298, 16, 412, 79)
)

// GTN Parallel Track geometry (trainer, scaled): a window over the dimmed
// flight plan
var (
	ptkWinG       = image.Rect(90, 10, 460, 235)
	ptkDirectionG = image.Rect(105, 50, 263, 112)
	ptkOffsetG    = image.Rect(285, 50, 443, 112)
)

func (p *ptkPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	dirKey, offKey := ptkDirection, ptkOffset
	lineY, statusX, statusY, textW := 92, r.Min.X+16, 98, r.Dx()-40
	if u.model == GNC355 {
		c.Fill(r, black)
	} else {
		if n := len(u.stack); n >= 2 {
			below := u.stack[n-2]
			u.drawBehind(c, r, func() { below.draw(u, c, r) })
		}
		wr := ptkWinG
		c.FillRound(wr, 8, black)
		c.RoundRect(wr, 8, 1, keyRim)
		u.block(r)
		drawTitle(c, image.Rect(wr.Min.X, wr.Min.Y+4, wr.Max.X, wr.Max.Y), iconPTK, "Parallel Track")
		dirKey, offKey = ptkDirectionG, ptkOffsetG
		lineY, statusX, statusY, textW = 124, wr.Min.X+18, 136, wr.Dx()-36
		c.HLine(wr.Min.X+14, wr.Max.X-14, lineY, keyRim)
		lineY = -1
	}
	dir := "Left"
	if p.right {
		dir = "Right"
	}
	u.valueKey(c, dirKey, "Direction", dir, "", true, func() {
		sel := 0
		if p.right {
			sel = 1
		}
		u.push(&choicePage{heading: "Direction", choices: []string{"Left", "Right"}, sel: sel, set: func(i int) { p.right = i == 1 }})
	})
	off := "__"
	if p.offset > 0 {
		off = strconv.Itoa(p.offset)
	}
	u.valueKey(c, offKey, "Offset", off, "NM", true, func() {
		cur := ""
		if p.offset > 0 {
			cur = strconv.Itoa(p.offset)
		}
		u.push(newNumPage("Offset", "NM", "", 2, cur, func(d string, _ bool) {
			if n, err := strconv.Atoi(d); err == nil && n >= 1 && n <= nav.MaxPTKNM {
				p.offset = n
			}
		}))
	})
	if lineY > 0 {
		c.HLine(r.Min.X+13, r.Max.X-24, lineY, keyRim)
	}
	c.Text(statusX, statusY, "Status", label, gfx.Body)
	st := p.status
	switch {
	case st != "":
	case u.Nav.DirectTarget() != nil && u.Nav.ActiveIndex() < 0:
		st = "Not available with Direct-To active." // PG 3-37
	case u.Nav.ParallelTrack() != 0:
		st = "Parallel track active."
	}
	for i, l := range wrapText(st, gfx.Body, textW) {
		c.Text(statusX, statusY+22+i*gfx.LineH(gfx.Body), l, white, gfx.Body)
	}
}
