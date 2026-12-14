package g1000

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/efis"
)

// MFD page groups (PG 1.7, MFD Page Groups): the large FMS knob selects
// the group, the small knob the page in it.
const (
	grpMAP = iota
	grpWPT
	grpAUX
	grpFPL
	grpNRST
	nGroups
)

// maxPages is the most pages a group has here.
const maxPages = 4

// groupNames are the page group tabs.
var groupNames = [nGroups]string{"MAP", "WPT", "AUX", "FPL", "NRST"}

// pageNames are the pages of each group that fshub has (PG 1.7, Figures
// 1-23 to 1-27). Weather, trip planning, XM and checklist pages are not
// done.
var pageNames = [nGroups][]string{
	{"NAVIGATION MAP", "TRAFFIC MAP", "TERRAIN PROXIMITY"},
	{"AIRPORT INFORMATION", "INTERSECTION INFORMATION", "NDB INFORMATION", "VOR INFORMATION"},
	{"SYSTEM SETUP", "SYSTEM STATUS"},
	{"ACTIVE FLIGHT PLAN", "FLIGHT PLAN CATALOG"},
	{"NEAREST AIRPORTS", "NEAREST INTERSECTIONS", "NEAREST NDB", "NEAREST VOR"},
}

// pageID names a page: the group times ten plus the page.
type pageID int

// The pages.
const (
	pgNavMap       pageID = grpMAP*10 + 0
	pgTrafficMap   pageID = grpMAP*10 + 1
	pgTerrain      pageID = grpMAP*10 + 2
	pgAirport      pageID = grpWPT*10 + 0
	pgInt          pageID = grpWPT*10 + 1
	pgNDB          pageID = grpWPT*10 + 2
	pgVOR          pageID = grpWPT*10 + 3
	pgSetup        pageID = grpAUX*10 + 0
	pgStatus       pageID = grpAUX*10 + 1
	pgActiveFPL    pageID = grpFPL*10 + 0
	pgCatalog      pageID = grpFPL*10 + 1
	pgNrstAirports pageID = grpNRST*10 + 0
	pgNrstInt      pageID = grpNRST*10 + 1
	pgNrstNDB      pageID = grpNRST*10 + 2
	pgNrstVOR      pageID = grpNRST*10 + 3
)

// pickTime is how long the page selection window stays after a turn.
const pickTime = 3 * time.Second

// page is the MFD page shown. Called with the lock held.
func (u *Unit) page() pageID { return pageID(u.grp*10 + u.pg[u.grp]) }

// setPage shows page p of group g.
func (u *Unit) setPage(g, p int) {
	if g != u.grp {
		if g == grpFPL {
			u.prevGrp = u.grp
		}
		u.grp = g
	}
	u.pg[g] = max(0, min(len(pageNames[g])-1, p))
	u.sk = nil
}

// pageSelect turns the FMS knobs with no cursor (PG 1.7): the large knob
// steps the group, the small knob the page; either shows the page
// selection window.
func (u *Unit) pageSelect(inner bool, n int) {
	u.pickAt = u.now()
	if inner {
		u.setPage(u.grp, u.pg[u.grp]+n)
		return
	}
	g := ((u.grp+n)%nGroups + nGroups) % nGroups
	u.setPage(g, u.pg[g])
}

// pageWindow is the page's cursor state, made on first use. Called with
// the lock held.
func (u *Unit) pageWindow() *window {
	g, p := u.grp, u.pg[u.grp]
	if u.pgw[g][p] == nil {
		k := winPage
		if u.page() == pgActiveFPL {
			k = winFPL
		}
		u.pgw[g][p] = &window{kind: k}
	}
	return u.pgw[g][p]
}

// wptKinds is the waypoint kind of a WPT or NRST page.
func wptKind(p pageID) navdb.Kind {
	switch p {
	case pgInt, pgNrstInt:
		return navdb.Intersection
	case pgNDB, pgNrstNDB:
		return navdb.NDB
	case pgVOR, pgNrstVOR:
		return navdb.VOR
	}
	return navdb.Airport
}

// isWpt and isNrst say what kind of page p is.
func isWpt(p pageID) bool  { return int(p)/10 == grpWPT }
func isNrst(p pageID) bool { return int(p)/10 == grpNRST }

// nearList is a nearest page's list (PG 5.3: the 25 nearest within
// 200 nm).
func (u *Unit) nearList(k navdb.Kind) []navdb.Near {
	if k == navdb.Airport {
		return u.nearest.List(navdb.Airport)
	}
	if u.DB == nil || !u.state.Valid {
		return nil
	}
	return u.DB.Nearest(u.state.Pos, k, 25, 200, nil)
}

// pageWpt is the waypoint the page shows or has under its cursor, for
// Direct-To (PG 5.5) and the procedure softkeys. Called with the lock
// held.
func (u *Unit) pageWpt() *navdb.Waypoint {
	p := u.page()
	w := u.pageWindow()
	switch {
	case isWpt(p):
		return u.wptShown(w, p)
	case isNrst(p):
		if l := u.nearList(wptKind(p)); w.row < len(l) {
			return l[w.row].W
		}
	case p == pgActiveFPL:
		if r := u.fplRows(); w.cursor && w.row < len(r) {
			return r[w.row].w
		}
	}
	return nil
}

// wptShown is a WPT page's waypoint: the one entered, else the nearest of
// the page's kind.
func (u *Unit) wptShown(w *window, p pageID) *navdb.Waypoint {
	if w.wpt != nil {
		return w.wpt
	}
	if l := u.nearList(wptKind(p)); len(l) > 0 {
		return l[0].W
	}
	return nil
}

// pageKnob turns an FMS knob on a page with its cursor on.
func (u *Unit) pageKnob(w *window, inner bool, n int) {
	p := u.page()
	switch {
	case isWpt(p):
		if inner {
			u.startEntry(w, n, wptKind(p))
		}
	case isNrst(p):
		w.row = max(0, min(len(u.nearList(wptKind(p)))-1, w.row+n))
	case p == pgSetup:
		if !inner {
			w.row = max(0, min(setupRows-1, w.row+n))
			return
		}
		u.setupChange(w.row, n)
	case p == pgCatalog:
		w.row = max(0, min(catalogSize-1, w.row+n))
	}
}

// pageKey handles ENT, CLR and FMS_PUSH on a page.
func (u *Unit) pageKey(w *window, name string) {
	p := u.page()
	switch name {
	case "FMS_PUSH":
		w.cursor = !w.cursor
	case "CLR":
		if p == pgCatalog && w.cursor {
			u.catalogAction("delete")
			return
		}
		w.cursor = false
	case "ENT":
		switch {
		case p == pgNrstAirports:
			if l := u.nearList(navdb.Airport); w.row < len(l) && len(l[w.row].W.Freqs) > 0 {
				u.tuneStandby(int(math.Round(l[w.row].W.Freqs[0].MHz * 1000)))
			}
		case p == pgCatalog && w.cursor:
			u.catalogAction("activate")
		}
	}
}

// pageAccept takes a waypoint entered on a page.
func (u *Unit) pageAccept(w *window, pick *navdb.Waypoint) {
	if isWpt(u.page()) {
		w.wpt = pick
	}
}

// pageMenu is the MFD page's menu (PG 1.7).
func (u *Unit) pageMenu() {
	switch u.page() {
	case pgNavMap, pgTrafficMap, pgTerrain:
		orient := "Heading Up"
		if u.set.hdgUp {
			orient = "North Up"
		}
		u.openMenu("", []menuItem{
			{label: "Map Setup", off: true},
			{label: orient, act: func(u *Unit) { u.set.hdgUp = !u.set.hdgUp }},
			{label: "Measure Bearing/Distance", off: true},
		})
	case pgActiveFPL:
		w := u.pageWindow()
		var cur fplRow
		if rows := u.fplRows(); w.cursor && w.row < len(rows) {
			cur = rows[w.row]
		}
		u.fplMenu(w, cur)
	case pgCatalog:
		u.openMenu("", []menuItem{
			{label: "Create New Flight Plan", off: true},
			{label: "Activate Flight Plan", act: func(u *Unit) { u.catalogAction("activate") }},
			{label: "Invert & Activate FPL", act: func(u *Unit) { u.catalogAction("invert") }},
			{label: "Copy Flight Plan", act: func(u *Unit) { u.catalogAction("copy") }},
			{label: "Delete Flight Plan", act: func(u *Unit) { u.catalogAction("delete") }},
		})
	case pgSetup:
		u.openMenu("", []menuItem{{label: "Restore Defaults", act: func(u *Unit) {
			d := defaultSettings()
			u.set.dataBar, u.set.comSpace, u.set.timeLocal = d.dataBar, d.comSpace, d.timeLocal
		}}})
	default:
		u.openMenu("", nil)
	}
}

// ---- AUX - System Setup (PG 1.7, System Setup Page) ----

const (
	setupTime = iota
	setupField1
	setupField2
	setupField3
	setupField4
	setupCOM
	setupRows
)

func (u *Unit) setupChange(row, n int) {
	s := &u.set
	switch row {
	case setupTime:
		s.timeLocal = !s.timeLocal
	case setupField1, setupField2, setupField3, setupField4:
		i := row - setupField1
		s.dataBar[i] = ((s.dataBar[i]+n)%len(dataFields) + len(dataFields)) % len(dataFields)
	case setupCOM:
		s.comSpace = 1 - s.comSpace
	}
}

func (u *Unit) drawSetup(c *gfx.Canvas, w *window, r image.Rectangle) {
	s := &u.set
	x, y := r.Min.X+30, r.Min.Y+40
	lh := gfx.LineH(fBody) + 8
	on := func(i int) bool { return w.cursor && w.row == i }
	box(c, image.Rect(x-14, y-14, x+360, y+lh+6), "DATE / TIME")
	c.Text(x, y, "TIME FORMAT", efis.White, fBody)
	tf := "UTC"
	if s.timeLocal {
		tf = "LOCAL"
	}
	field(c, x+200, y, tf, efis.Cyan, fBody, on(setupTime))
	y += lh + 30
	box(c, image.Rect(x-14, y-14, x+360, y+4*lh+6), "MFD DATA BAR FIELDS")
	for i := 0; i < 4; i++ {
		c.Text(x, y, "FIELD "+strconv.Itoa(i+1), efis.White, fBody)
		field(c, x+200, y, dataFields[s.dataBar[i]], efis.Cyan, fBody, on(setupField1+i))
		y += lh
	}
	y += 30
	box(c, image.Rect(x-14, y-14, x+360, y+lh+6), "COM CONFIG")
	c.Text(x, y, "CHANNEL SPACING", efis.White, fBody)
	cs := "8.33 KHZ"
	if s.comSpace == 1 {
		cs = "25.0 KHZ"
	}
	field(c, x+200, y, cs, efis.Cyan, fBody, on(setupCOM))
}

// ---- AUX - System Status (PG 1.7) ----

// drawStatus lists the panels on the bus, the G1000's line replaceable
// units' place, and the databases.
func (u *Unit) drawStatus(c *gfx.Canvas, r image.Rectangle) {
	x, y := r.Min.X+30, r.Min.Y+40
	lh := gfx.LineH(fBody) + 4
	box(c, image.Rect(x-14, y-14, r.Min.X+430, r.Max.Y-60), "LRU INFO")
	if u.port != nil {
		for _, p := range u.port.Directory().List() {
			if y > r.Max.Y-80 {
				break
			}
			c.Text(x, y, p.Name(), efis.White, fBody)
			st := "OK"
			if !p.Confirmed {
				st = "----"
			}
			c.TextR(r.Min.X+410, y, st, efis.Green, fBody)
			y += lh
		}
	}
	x2, y2 := r.Min.X+460, r.Min.Y+40
	box(c, image.Rect(x2-14, y2-14, r.Max.X-20, y2+6*lh), "DATABASE")
	nav := "DEMO"
	if u.env != nil && u.env.DB != nil && u.DB != nil {
		nav = "LOADED"
	}
	c.Text(x2, y2, "NAVIGATION", efis.White, fBody)
	c.TextR(r.Max.X-34, y2, nav, efis.Cyan, fBody)
	y2 += lh
	c.Text(x2, y2, "TERRAIN", efis.White, fBody)
	t := "NONE"
	if u.terr != nil {
		t = "LOADED"
	}
	c.TextR(r.Max.X-34, y2, t, efis.Cyan, fBody)
	y2 += lh
	c.Text(x2, y2, "AIRSPACE", efis.White, fBody)
	a := "NONE"
	if u.air != nil {
		a = "LOADED"
	}
	c.TextR(r.Max.X-34, y2, a, efis.Cyan, fBody)
	y2 += lh
	c.Text(x2, y2, "SIM LINK", efis.White, fBody)
	c.TextR(r.Max.X-34, y2, trunc(u.linkStatus, 16), efis.Cyan, fBody)
}

// ---- WPT pages (PG 5.3) ----

// drawWptInfo draws a waypoint information page's text: identifier,
// facility, city, position, and an airport's runways and frequencies.
func (u *Unit) drawWptInfo(c *gfx.Canvas, w *window, r image.Rectangle, p pageID) image.Rectangle {
	info := image.Rect(r.Min.X+6, r.Min.Y+30, r.Min.X+380, r.Max.Y-50)
	box(c, info, kindName(wptKind(p)))
	x, y := info.Min.X+10, info.Min.Y+26
	shown := u.wptShown(w, p)
	if w.ent != nil {
		shown = w.ent.find(u.DB, u.state.Pos)
		w.ent.draw(c, x, y, shown, fMid)
	} else {
		id := "_____"
		if shown != nil {
			id = shown.Ident
		}
		field(c, x, y, id, efis.Cyan, fMid, w.cursor)
	}
	if w.list != nil {
		drawList(c, w, info)
	}
	y += gfx.LineH(fMid) + 6
	if shown == nil {
		return info
	}
	lh := gfx.LineH(fBody) + 3
	c.Text(x, y, trunc(shown.Name, 32), efis.White, fBody)
	y += lh
	c.Text(x, y, trunc(shown.City, 32), efis.White, fBody)
	y += lh + 4
	c.Text(x, y, geo.FormatLat(shown.Pos.Lat), efis.White, fBody)
	c.Text(x+170, y, geo.FormatLon(shown.Pos.Lon), efis.White, fBody)
	y += lh
	if u.state.Valid {
		c.Text(x, y, "BRG "+efis.Deg3(geo.Bearing(u.state.Pos, shown.Pos)-u.state.MagVar), efis.White, fBody)
		c.Text(x+170, y, "DIS "+fmtNM(geo.Distance(u.state.Pos, shown.Pos)), efis.White, fBody)
		y += lh
	}
	switch shown.Kind {
	case navdb.Airport:
		c.Text(x, y, "ELEV "+strconv.Itoa(int(shown.ElevFt))+"FT", efis.White, fBody)
		y += lh + 6
		c.Text(x, y, "RUNWAYS", titleCol, fSmall)
		y += gfx.LineH(fSmall) + 2
		for _, rw := range shown.Runways {
			if y > info.Max.Y-8*lh {
				break
			}
			c.Text(x+8, y, rw.Name, efis.Cyan, fBody)
			c.TextR(info.Max.X-12, y, strconv.Itoa(rw.LengthFt)+"FT x "+strconv.Itoa(rw.WidthFt)+"FT", efis.White, fBody)
			y += lh
		}
		y += 6
		c.Text(x, y, "FREQUENCIES", titleCol, fSmall)
		y += gfx.LineH(fSmall) + 2
		for _, f := range shown.Freqs {
			if y > info.Max.Y-lh {
				break
			}
			c.Text(x+8, y, f.Type, efis.White, fBody)
			c.TextR(info.Max.X-12, y, strconv.FormatFloat(f.MHz, 'f', 3, 64), efis.Cyan, fBody)
			y += lh
		}
	case navdb.VOR, navdb.NDB:
		if shown.FreqKHz > 0 {
			f := strconv.FormatFloat(shown.FreqKHz, 'f', 0, 64)
			if shown.Kind == navdb.VOR {
				f = strconv.FormatFloat(shown.FreqKHz/1000, 'f', 2, 64)
			}
			c.Text(x, y, "FREQ "+f, efis.Cyan, fBody)
			y += lh
		}
		if shown.SubType != "" {
			c.Text(x, y, shown.SubType, efis.White, fBody)
		}
	}
	return info
}

// drawNearList draws a nearest page's list (PG 5.3).
func (u *Unit) drawNearList(c *gfx.Canvas, w *window, r image.Rectangle, p pageID) image.Rectangle {
	info := image.Rect(r.Min.X+6, r.Min.Y+30, r.Min.X+380, r.Max.Y-50)
	box(c, info, kindName(wptKind(p)))
	x, y := info.Min.X+10, info.Min.Y+26
	l := u.nearList(wptKind(p))
	if len(l) == 0 {
		c.TextC(info.Min.X+info.Dx()/2, y+40, "NONE WITHIN 200NM", efis.White, fBody)
		return info
	}
	row := gfx.LineH(fBody) + 4
	if wptKind(p) == navdb.Airport {
		row += gfx.LineH(fSmall) + 2
	}
	n := max(1, (info.Max.Y-y-6)/row)
	if w.row < w.top {
		w.top = w.row
	}
	if w.row >= w.top+n {
		w.top = w.row - n + 1
	}
	for i := w.top; i < len(l) && i < w.top+n; i++ {
		a := l[i]
		field(c, x, y, a.W.Ident, efis.Cyan, fBody, w.cursor && i == w.row)
		c.TextR(x+200, y, efis.Deg3(a.BrgTrue-u.state.MagVar), efis.White, fBody)
		c.TextR(info.Max.X-12, y, fmtNM(a.DistNM), efis.White, fBody)
		y += gfx.LineH(fBody) + 2
		if wptKind(p) == navdb.Airport {
			f := ""
			if len(a.W.Freqs) > 0 {
				f = a.W.Freqs[0].Type + " " + strconv.FormatFloat(a.W.Freqs[0].MHz, 'f', 3, 64)
			}
			c.Text(x+12, y, f, efis.White, fSmall)
			if rw := longestRunway(a.W); rw > 0 {
				c.TextR(info.Max.X-12, y, strconv.Itoa(rw)+"FT", efis.White, fSmall)
			}
			y += gfx.LineH(fSmall) + 4
		} else {
			y += 2
		}
	}
	return info
}

// ---- page selection (PG 1.7, Figure 1-22) ----

// drawPageGroup draws the page group tabs and the page list at the lower
// right of the MFD, the current ones cyan. The page list shows only for a
// while after the knobs turn.
func (u *Unit) drawPageGroup(c *gfx.Canvas) {
	tabW := 52
	x0 := mfdArea.Max.X - nGroups*tabW - 6
	y0 := mfdArea.Max.Y - 26
	if u.now().Sub(u.pickAt) < pickTime {
		names := pageNames[u.grp]
		lh := gfx.LineH(fBody) + 4
		r := image.Rect(mfdArea.Max.X-290, y0-len(names)*lh-30, mfdArea.Max.X-6, y0-4)
		box(c, r, groupNames[u.grp]+" PAGES")
		for i, n := range names {
			col := color.Color(efis.White)
			if i == u.pg[u.grp] {
				col = efis.Cyan
			}
			c.Text(r.Min.X+12, r.Min.Y+24+i*lh, n, col, fBody)
		}
	}
	for g := 0; g < nGroups; g++ {
		r := image.Rect(x0+g*tabW, y0, x0+(g+1)*tabW-2, y0+22)
		c.Fill(r, tabBg)
		col := color.Color(efis.White)
		if g == u.grp {
			c.Rect(r, efis.Cyan)
			col = efis.Cyan
		}
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+3, groupNames[g], col, fSmall)
	}
	// one box per page in the group, the current one filled (the page
	// icons, PG 1.7)
	n := len(pageNames[u.grp])
	for i := 0; i < n; i++ {
		x := x0 - (n-i)*14 - 6
		r := image.Rect(x, y0+6, x+10, y0+16)
		if i == u.pg[u.grp] {
			c.Fill(r, efis.Cyan)
		} else {
			c.Rect(r, efis.White)
		}
	}
}
