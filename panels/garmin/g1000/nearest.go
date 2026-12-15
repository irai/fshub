package g1000

import (
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The NRST page group on the MFD (PG 5.3, 5.4, 4.2) and the PFD's
// Nearest Airports window (PG 5.3, 4.2).
//
// Each page has boxes; the softkeys or the FMS knob push put the cursor
// in a box, the FMS knobs move it in the box, and ENT acts on the item:
// it moves to the next airport in a list, or loads a frequency into the
// standby of the selected COM or NAV radio (PG 4.2, Auto-tuning).

// Boxes of the Nearest Airports page (PG 5.3, Figure 5-37).
const (
	boxApt = iota
	boxRwy
	boxFreq
	boxApr
)

// Boxes of the Nearest Frequencies page (PG 4.2, Figure 4-12).
const (
	boxARTCC = iota
	boxFSS
	boxWX
)

// nrstBoxes is how many boxes the cursor can be in on page p; the first
// is the page's list.
func nrstBoxes(p pageID) int {
	switch p {
	case pgNrstAirports:
		return 4
	case pgNrstVOR, pgNrstAirspace:
		return 2
	case pgNrstFreq:
		return 3
	}
	return 1
}

// freqItem is one frequency in a list: who it belongs to, its type and
// where the facility is.
type freqItem struct {
	ident, typ string
	mhz        float64
	brg, nm    float64 // from the aircraft, magnetic bearing
}

// nearFreqs lists the frequencies of the types given at the nearest
// airports, nearest first (the Nearest Frequencies page: ARTCC, FSS and
// weather; PG 4.2). fshub's databases hold frequencies by airport, so a
// centre or flight service frequency is listed under the airport that
// publishes it.
func (u *Unit) nearFreqs(types ...string) []freqItem {
	var out []freqItem
	for _, n := range u.nearList(navdb.Airport) {
		for _, f := range n.W.Freqs {
			if !slicesHas(types, strings.ToUpper(f.Type)) {
				continue
			}
			out = append(out, freqItem{ident: n.W.Ident, typ: f.Type, mhz: f.MHz,
				brg: geo.Norm360(n.BrgTrue - u.state.MagVar), nm: n.DistNM})
		}
	}
	return out
}

func slicesHas(l []string, s string) bool {
	for _, v := range l {
		if v == s {
			return true
		}
	}
	return false
}

// The frequency types of the Nearest Frequencies boxes.
var (
	artccTypes = []string{"CTR", "CENTER", "ARTCC"}
	fssTypes   = []string{"FSS"}
	wxTypes    = []string{"ATIS", "AWOS", "ASOS"}
)

// freqBoxList is the list of a Nearest Frequencies box.
func (u *Unit) freqBoxList(box int) []freqItem {
	switch box {
	case boxARTCC:
		return u.nearFreqs(artccTypes...)
	case boxFSS:
		return u.nearFreqs(fssTypes...)
	}
	return u.nearFreqs(wxTypes...)
}

// airspaceAlerts are the Nearest Airspaces page's alerts (PG 5.4): the
// airspaces the aircraft is in, near, or projected to enter, most urgent
// first, with the 200 ft altitude buffer (PG 5.4, default).
func (u *Unit) airspaceAlerts() []airspace.Alert {
	if u.air == nil || !u.state.Valid {
		return nil
	}
	ac := airspace.Aircraft{Pos: u.state.Pos, TrackTrue: u.state.TrackTrue, GSKt: u.state.GSKt, AltFt: u.state.AltFt}
	var out []airspace.Alert
	for _, a := range u.air.Assess(ac, 200) {
		if a.Status != airspace.StatusNone {
			out = append(out, a)
		}
	}
	return out
}

// aptApproaches are an airport's approaches in the procedure database.
func (u *Unit) aptApproaches(apt *navdb.Waypoint) []*navdb.Procedure {
	if apt == nil || u.Procs == nil {
		return nil
	}
	if a := u.Procs.Airport(apt.Ident); a != nil {
		return a.List(navdb.Approach)
	}
	return nil
}

// nrstLen is the length of box b's list on page p.
func (u *Unit) nrstLen(w *window, p pageID, b int) int {
	switch p {
	case pgNrstAirports:
		apt := u.nrstSel(w, p)
		switch b {
		case boxRwy:
			if apt != nil {
				return len(apt.Runways)
			}
			return 0
		case boxFreq:
			if apt != nil {
				return len(apt.Freqs)
			}
			return 0
		case boxApr:
			return len(u.aptApproaches(apt))
		}
	case pgNrstVOR:
		if b == 1 {
			if u.nrstSel(w, p) != nil {
				return 1
			}
			return 0
		}
	case pgNrstFreq:
		return len(u.freqBoxList(b))
	case pgNrstAirspace:
		if b == 1 {
			if l := u.airspaceAlerts(); w.row < len(l) && l[w.row].A.Freq != "" {
				return 1
			}
			return 0
		}
		return len(u.airspaceAlerts())
	}
	return len(u.nearList(wptKind(p)))
}

// nrstSel is the waypoint selected in a nearest page's list.
func (u *Unit) nrstSel(w *window, p pageID) *navdb.Waypoint {
	if p == pgNrstFreq || p == pgNrstAirspace {
		return nil
	}
	if l := u.nearList(wptKind(p)); w.row < len(l) {
		return l[w.row].W
	}
	return nil
}

// nrstCursor puts the cursor in box b of the page (the APT, RNWY, FREQ,
// APR, VOR, ARTCC, FSS, WX and ALERTS softkeys; PG 5.3, 4.2, 5.4).
func (u *Unit) nrstCursor(b int) {
	w := u.pageWindow()
	if b > 0 && u.nrstLen(w, u.page(), b) == 0 {
		return
	}
	w.cursor, w.box = true, b
}

// nrstKnob turns the FMS knobs on a nearest page with the cursor on:
// either knob moves in the box (PG 5.3: "turn either FMS Knob").
func (u *Unit) nrstKnob(w *window, n int) {
	p := u.page()
	if w.box == 0 && p != pgNrstFreq {
		l := u.nrstLen(w, p, 0)
		row := max(0, min(l-1, w.row+n))
		if row != w.row {
			w.row, w.sub = row, [4]int{}
		}
		return
	}
	l := u.nrstLen(w, p, w.box)
	w.sub[w.box] = max(0, min(l-1, w.sub[w.box]+n))
}

// nrstKey is ENT, CLR and FMS_PUSH on a nearest page.
func (u *Unit) nrstKey(w *window, name string) {
	p := u.page()
	switch name {
	case "FMS_PUSH":
		w.cursor = !w.cursor
		if w.cursor {
			w.box = 0
		}
	case "CLR":
		w.cursor = false
	case "ENT":
		if !w.cursor {
			return
		}
		switch {
		case w.box == 0 && p != pgNrstFreq:
			// ENT moves to the next item (PG 5.3)
			w.row = min(u.nrstLen(w, p, 0)-1, w.row+1)
			w.sub = [4]int{}
		case p == pgNrstAirports && w.box == boxFreq:
			if apt := u.nrstSel(w, p); apt != nil && w.sub[boxFreq] < len(apt.Freqs) {
				u.tuneFreq(apt.Freqs[w.sub[boxFreq]].MHz)
				w.sub[boxFreq] = min(len(apt.Freqs)-1, w.sub[boxFreq]+1) // the cursor moves on (PG 4.2)
			}
		case p == pgNrstAirports && w.box == boxApr:
			u.loadNrstApproach(w)
		case p == pgNrstVOR && w.box == 1:
			if v := u.nrstSel(w, p); v != nil && v.FreqKHz > 0 {
				u.tuneFreq(v.FreqKHz / 1000)
			}
		case p == pgNrstFreq:
			if l := u.freqBoxList(w.box); w.sub[w.box] < len(l) {
				u.tuneFreq(l[w.sub[w.box]].mhz)
			}
		case p == pgNrstAirspace && w.box == 1:
			if l := u.airspaceAlerts(); w.row < len(l) {
				if mhz, err := strconv.ParseFloat(strings.TrimSpace(l[w.row].A.Freq), 64); err == nil {
					u.tuneFreq(mhz)
				}
			}
		}
	}
}

// loadNrstApproach is LD APR (PG 5.3): the approach loading page for the
// airport and approach under the cursor.
func (u *Unit) loadNrstApproach(w *window) {
	apt := u.nrstSel(w, pgNrstAirports)
	aprs := u.aptApproaches(apt)
	if apt == nil || w.sub[boxApr] >= len(aprs) {
		return
	}
	u.openProcLoad(navdb.Approach, apt)
	if pw := u.win; pw.is(winProcLoad) {
		pw.pl.pi = w.sub[boxApr]
		u.plProcChanged(pw.pl)
		pw.pl.field = min(len(pw.pl.fields())-1, 2) // on to the transition
	}
}

// tuneFreq loads a frequency into the standby of the selected radio: a
// NAV frequency (108.00 to 117.95 MHz) into the NAV radio with the tuning
// box, a COM one into the selected COM (PG 4.2, 4.3: Auto-tuning).
func (u *Unit) tuneFreq(mhz float64) {
	khz := int(math.Round(mhz * 1000))
	switch {
	case khz >= 108000 && khz <= 117950:
		u.ctl.Set("NAV_RADIO_STANDBY_SET", u.navSel, float32(khz))
		u.setPending("NAV"+strconv.Itoa(u.navSel)+"S", float64(khz))
	case khz >= 118000 && khz <= 136990:
		u.tuneStandby(khz)
		u.setPending("COM"+strconv.Itoa(u.comSel)+"S", float64(khz))
	}
}

// nrstKeys are a nearest page's softkeys (PG 5.3, 4.2, 5.4).
func (u *Unit) nrstKeys(k *[12]softkey) {
	w := u.pageWindow()
	p := u.page()
	on := func(b int) bool { return w.cursor && w.box == b }
	key := func(label string, b int) softkey {
		if (b > 0 || p == pgNrstFreq) && u.nrstLen(w, p, b) == 0 {
			return greyKey(label)
		}
		return opt(label, on(b), func(u *Unit) { u.nrstCursor(b) })
	}
	switch p {
	case pgNrstAirports:
		k[4] = key("APT", boxApt)
		k[5] = key("RNWY", boxRwy)
		k[6] = key("FREQ", boxFreq)
		k[7] = key("APR", boxApr)
		if on(boxApr) {
			k[8] = sk("LD APR", func(u *Unit) { u.loadNrstApproach(u.pageWindow()) })
		}
	case pgNrstVOR:
		k[4] = key("VOR", 0)
		k[5] = key("FREQ", 1)
	case pgNrstFreq:
		k[4] = key("ARTCC", boxARTCC)
		k[5] = key("FSS", boxFSS)
		k[6] = key("WX", boxWX)
	case pgNrstAirspace:
		k[4] = key("ALERTS", 0)
		k[5] = key("FREQ", 1)
	}
}

// nrstMenu is a nearest page's menu: Select ... Window for each box
// (PG 5.3, 5.4).
func (u *Unit) nrstMenu() {
	var names []string
	switch u.page() {
	case pgNrstAirports:
		names = []string{"Select Airport Window", "Select Runway Window", "Select Frequency Window", "Select Approach Window"}
	case pgNrstVOR:
		names = []string{"Select VOR Window", "Select Frequency Window"}
	case pgNrstFreq:
		names = []string{"Select ARTCC Window", "Select FSS Window", "Select WX Window"}
	case pgNrstAirspace:
		names = []string{"Select Alerts Window", "Select Frequency Window"}
	}
	w := u.pageWindow()
	var items []menuItem
	for i, n := range names {
		b := i
		items = append(items, menuItem{label: n, off: b > 0 && u.nrstLen(w, u.page(), b) == 0, act: func(u *Unit) { u.nrstCursor(b) }})
	}
	u.openMenu("", items)
}

// ---- drawing ----

// nrstCol is the left column of a nearest page, beside the map.
func nrstCol(r image.Rectangle) image.Rectangle {
	return image.Rect(r.Min.X+6, r.Min.Y+30, r.Min.X+380, r.Max.Y-50)
}

// drawNearest draws a nearest page's boxes (the map is drawn beside
// them).
func (u *Unit) drawNearest(c *gfx.Canvas, w *window, r image.Rectangle, p pageID) {
	col := nrstCol(r)
	switch p {
	case pgNrstAirports:
		u.drawNrstAirports(c, w, col)
	case pgNrstFreq:
		u.drawNrstFreqs(c, w, col)
	case pgNrstAirspace:
		u.drawNrstAirspaces(c, w, col)
	default:
		u.drawNrstWpts(c, w, col, p)
	}
}

// lineH is the height of a body text row.
var lineH = gfx.LineH(fBody) + 4

// scrollTop keeps sel in a list of n rows showing vis at a time.
func scrollTop(top, sel, vis int) int {
	if sel < top {
		top = sel
	}
	if sel >= top+vis {
		top = sel - vis + 1
	}
	return max(0, top)
}

// drawWptList draws a nearest list box: the selected item with a white
// arrow (PG 5.3), its identifier, bearing and distance.
func (u *Unit) drawWptList(c *gfx.Canvas, w *window, r image.Rectangle, title string, l []navdb.Near, vis int, cursor bool) {
	box(c, r, title)
	x, y := r.Min.X+10, r.Min.Y+24
	if len(l) == 0 {
		c.TextC(r.Min.X+r.Dx()/2, y+10, "NONE WITHIN 200NM", efis.White, fBody)
		return
	}
	w.top = scrollTop(w.top, w.row, vis)
	for i := w.top; i < len(l) && i < w.top+vis; i++ {
		if i == w.row {
			efis.Tri(c, float64(x), float64(y+3), float64(x), float64(y+15), float64(x+9), float64(y+9), efis.White)
		}
		field(c, x+14, y, l[i].W.Ident, efis.Cyan, fBody, cursor && i == w.row)
		c.TextR(x+200, y, efis.Deg3(l[i].BrgTrue-u.state.MagVar), efis.White, fBody)
		c.TextR(r.Max.X-10, y, fmtNM(l[i].DistNM), efis.White, fBody)
		y += lineH
	}
	if len(l) > vis {
		c.TextR(r.Max.X-10, r.Max.Y-gfx.LineH(fSmall)-2, strconv.Itoa(w.row+1)+"/"+strconv.Itoa(len(l)), greyText, fSmall)
	}
}

// drawNrstAirports draws the Nearest Airports page's five boxes (PG 5.3,
// Figure 5-37): up to five airports, the selected one's information, one
// runway, three frequencies and three approaches, each list scrolling.
func (u *Unit) drawNrstAirports(c *gfx.Canvas, w *window, col image.Rectangle) {
	l := u.nearList(navdb.Airport)
	on := func(b int) bool { return w.cursor && w.box == b }
	y := col.Min.Y
	r := image.Rect(col.Min.X, y, col.Max.X, y+44+5*lineH)
	u.drawWptList(c, w, r, "NEAREST AIRPORTS", l, 5, on(boxApt))
	y = r.Max.Y + 18
	apt := u.nrstSel(w, pgNrstAirports)
	x := col.Min.X + 10
	// INFORMATION
	r = image.Rect(col.Min.X, y, col.Max.X, y+24+3*lineH)
	box(c, r, "INFORMATION")
	if apt != nil {
		c.Text(x, r.Min.Y+24, trunc(apt.Name, 30), efis.White, fBody)
		c.Text(x, r.Min.Y+24+lineH, trunc(apt.City, 30), efis.White, fBody)
		c.Text(x, r.Min.Y+24+2*lineH, "ELEV", efis.White, fSmall)
		c.Text(x+50, r.Min.Y+24+2*lineH, strconv.Itoa(int(math.Round(apt.ElevFt)))+"FT", efis.White, fBody)
	} else {
		c.Text(x, r.Min.Y+24, "----------------", dimText, fBody)
	}
	y = r.Max.Y + 18
	// RUNWAYS: one at a time
	r = image.Rect(col.Min.X, y, col.Max.X, y+24+lineH)
	box(c, r, "RUNWAYS")
	if apt != nil && len(apt.Runways) > 0 {
		i := min(w.sub[boxRwy], len(apt.Runways)-1)
		rw := apt.Runways[i]
		field(c, x, r.Min.Y+24, rw.Name, efis.Cyan, fBody, on(boxRwy))
		c.TextR(r.Max.X-10, r.Min.Y+24, strconv.Itoa(rw.LengthFt)+"FT x "+strconv.Itoa(rw.WidthFt)+"FT", efis.White, fBody)
		if len(apt.Runways) > 1 {
			c.Text(x+110, r.Min.Y+24, strconv.Itoa(i+1)+"/"+strconv.Itoa(len(apt.Runways)), greyText, fSmall)
		}
	} else {
		c.Text(x, r.Min.Y+24, "NO RUNWAYS", efis.White, fBody)
	}
	y = r.Max.Y + 18
	// FREQUENCIES: three at a time
	r = image.Rect(col.Min.X, y, col.Max.X, y+24+3*lineH)
	box(c, r, "FREQUENCIES")
	if apt != nil && len(apt.Freqs) > 0 {
		top := scrollTop(0, w.sub[boxFreq], 3)
		for i := top; i < len(apt.Freqs) && i < top+3; i++ {
			f := apt.Freqs[i]
			yy := r.Min.Y + 24 + (i-top)*lineH
			c.Text(x, yy, f.Type, efis.White, fBody)
			fieldR(c, r.Max.X-10, yy, strconv.FormatFloat(f.MHz, 'f', 3, 64), efis.Cyan, fBody, on(boxFreq) && i == w.sub[boxFreq])
		}
	} else {
		c.Text(x, r.Min.Y+24, "NO FREQUENCIES", efis.White, fBody)
	}
	y = r.Max.Y + 18
	// APPROACHES: three at a time
	r = image.Rect(col.Min.X, y, col.Max.X, min(col.Max.Y, y+24+3*lineH))
	box(c, r, "APPROACHES")
	if aprs := u.aptApproaches(apt); len(aprs) > 0 {
		top := scrollTop(0, w.sub[boxApr], 3)
		for i := top; i < len(aprs) && i < top+3; i++ {
			field(c, x, r.Min.Y+24+(i-top)*lineH, aprs[i].Name, efis.Cyan, fBody, on(boxApr) && i == w.sub[boxApr])
		}
	} else {
		c.Text(x, r.Min.Y+24, "NO APPROACHES", efis.White, fBody)
	}
}

// drawNrstWpts draws the Nearest Intersections, NDB, VOR and User
// Waypoints pages (PG 5.3, Figures 5-40, 5-42, 5-44, 5-46): up to eleven
// in the list, the selected one's information, and its frequency or
// reference VOR.
func (u *Unit) drawNrstWpts(c *gfx.Canvas, w *window, col image.Rectangle, p pageID) {
	k := wptKind(p)
	l := u.nearList(k)
	title := map[navdb.Kind]string{navdb.Intersection: "NEAREST INT", navdb.NDB: "NEAREST NDB",
		navdb.VOR: "NEAREST VOR", navdb.User: "NEAREST USR"}[k]
	r := image.Rect(col.Min.X, col.Min.Y, col.Max.X, col.Min.Y+44+11*lineH)
	u.drawWptList(c, w, r, title, l, 11, w.cursor && w.box == 0)
	sel := u.nrstSel(w, p)
	x := col.Min.X + 10
	y := r.Max.Y + 18
	r = image.Rect(col.Min.X, y, col.Max.X, y+24+3*lineH)
	box(c, r, "INFORMATION")
	yy := r.Min.Y + 24
	if sel == nil {
		c.Text(x, yy, "----------------", dimText, fBody)
	} else {
		if k == navdb.NDB || k == navdb.VOR || k == navdb.User {
			c.Text(x, yy, trunc(strings.TrimSpace(sel.Name+" "+sel.City), 30), efis.White, fBody)
			yy += lineH
		}
		if k == navdb.NDB || k == navdb.VOR {
			cls := sel.SubType
			if k == navdb.VOR {
				cls = strings.TrimSpace(cls + "  " + fmtMagVar(magVarOf(sel, u.state.MagVar)))
			}
			c.Text(x, yy, cls, efis.White, fBody)
			yy += lineH
		}
		c.Text(x, yy, geo.FormatLat(sel.Pos.Lat), efis.White, fBody)
		c.Text(x+170, yy, geo.FormatLon(sel.Pos.Lon), efis.White, fBody)
	}
	y = r.Max.Y + 18
	switch k {
	case navdb.NDB, navdb.VOR:
		r = image.Rect(col.Min.X, y, col.Max.X, y+24+lineH)
		box(c, r, "FREQUENCY")
		f := "----.-"
		if sel != nil && sel.FreqKHz > 0 {
			f = strconv.FormatFloat(sel.FreqKHz, 'f', 1, 64)
			if k == navdb.VOR {
				f = strconv.FormatFloat(sel.FreqKHz/1000, 'f', 2, 64)
			}
		}
		field(c, x, r.Min.Y+24, f, efis.Cyan, fBody, k == navdb.VOR && w.cursor && w.box == 1)
	case navdb.Intersection, navdb.User:
		// the reference VOR: the nearest VOR, not necessarily the one the
		// fix is defined from (PG 5.3), with the radial and distance
		title := "REFERENCE VOR"
		if k == navdb.User {
			title = "REFERENCE WAYPOINT"
		}
		r = image.Rect(col.Min.X, y, col.Max.X, y+24+2*lineH)
		box(c, r, title)
		if sel != nil && u.DB != nil {
			if vs := u.DB.Nearest(sel.Pos, navdb.VOR, 1, 200, nil); len(vs) > 0 {
				v := vs[0]
				c.Text(x, r.Min.Y+24, v.W.Ident, efis.Cyan, fBody)
				if v.W.FreqKHz > 0 {
					c.TextR(r.Max.X-10, r.Min.Y+24, strconv.FormatFloat(v.W.FreqKHz/1000, 'f', 2, 64), efis.White, fBody)
				}
				mv := v.W.MagVar
				if math.IsNaN(mv) {
					mv = u.state.MagVar
				}
				radial := geo.Norm360(geo.Bearing(v.W.Pos, sel.Pos) - mv)
				c.Text(x, r.Min.Y+24+lineH, "RAD "+efis.Deg3(radial), efis.White, fBody)
				c.TextR(r.Max.X-10, r.Min.Y+24+lineH, fmtNM(v.DistNM), efis.White, fBody)
			}
		}
	}
}

// drawNrstFreqs draws the Nearest Frequencies page (PG 4.2, Figure 4-12):
// the ARTCC, FSS and weather boxes.
func (u *Unit) drawNrstFreqs(c *gfx.Canvas, w *window, col image.Rectangle) {
	y := col.Min.Y
	x := col.Min.X + 10
	for b, title := range []string{"NEAREST ARTCC", "NEAREST FSS", "WEATHER FREQUENCIES"} {
		vis := 4
		r := image.Rect(col.Min.X, y, col.Max.X, y+26+vis*lineH)
		box(c, r, title)
		l := u.freqBoxList(b)
		if len(l) == 0 {
			c.Text(x, r.Min.Y+24, "NONE WITHIN 200NM", efis.White, fBody)
		}
		top := scrollTop(0, w.sub[b], vis)
		for i := top; i < len(l) && i < top+vis; i++ {
			f := l[i]
			yy := r.Min.Y + 24 + (i-top)*lineH
			c.Text(x, yy, f.ident, efis.White, fBody)
			c.Text(x+70, yy, f.typ, efis.White, fSmall)
			c.TextR(x+230, yy, fmtNM(f.nm), efis.White, fSmall)
			fieldR(c, r.Max.X-10, yy, strconv.FormatFloat(f.mhz, 'f', 3, 64), efis.Cyan, fBody, w.cursor && w.box == b && i == w.sub[b])
		}
		y = r.Max.Y + 18
	}
}

// drawNrstAirspaces draws the Nearest Airspaces page (PG 5.4, Figure
// 5-50): the alerts with their proximity and time to entry, the selected
// airspace's type and agency, its vertical limits and its frequency.
func (u *Unit) drawNrstAirspaces(c *gfx.Canvas, w *window, col image.Rectangle) {
	l := u.airspaceAlerts()
	x := col.Min.X + 10
	vis := 6
	r := image.Rect(col.Min.X, col.Min.Y, col.Max.X, col.Min.Y+28+vis*(2*lineH))
	box(c, r, "AIRSPACE ALERTS")
	switch {
	case u.air == nil:
		c.Text(x, r.Min.Y+24, "NO AIRSPACE DATA", efis.White, fBody)
	case len(l) == 0:
		c.Text(x, r.Min.Y+24, "NO AIRSPACE ALERTS", efis.White, fBody)
	}
	w.row = min(w.row, max(0, len(l)-1))
	w.top = scrollTop(w.top, w.row, vis)
	for i := w.top; i < len(l) && i < w.top+vis; i++ {
		a := l[i]
		yy := r.Min.Y + 24 + (i-w.top)*2*lineH
		if i == w.row {
			efis.Tri(c, float64(x), float64(yy+3), float64(x), float64(yy+15), float64(x+9), float64(yy+9), efis.White)
		}
		field(c, x+14, yy, trunc(a.A.Name, 24), efis.Cyan, fBody, w.cursor && w.box == 0 && i == w.row)
		st := a.Status.String()
		if a.ToEntry > 0 {
			st += "  " + fmtETE(a.ToEntry)
		}
		c.Text(x+24, yy+lineH, st, efis.White, fSmall)
	}
	y := r.Max.Y + 18
	var sel *airspace.Airspace
	if w.row < len(l) {
		sel = l[w.row].A
	}
	r = image.Rect(col.Min.X, y, col.Max.X, y+24+lineH)
	box(c, r, "AIRSPACE, AGENCY")
	if sel != nil {
		c.Text(x, r.Min.Y+24, sel.Class.String(), efis.White, fBody)
		c.TextR(r.Max.X-10, r.Min.Y+24, trunc(sel.Station, 18), efis.White, fBody)
	}
	y = r.Max.Y + 18
	r = image.Rect(col.Min.X, y, col.Max.X, y+24+2*lineH)
	box(c, r, "VERTICAL LIMITS")
	if sel != nil {
		c.Text(x, r.Min.Y+24, "CEILING", efis.White, fSmall)
		c.TextR(r.Max.X-10, r.Min.Y+24, sel.Ceiling.String(), efis.White, fBody)
		c.Text(x, r.Min.Y+24+lineH, "FLOOR", efis.White, fSmall)
		c.TextR(r.Max.X-10, r.Min.Y+24+lineH, sel.Floor.String(), efis.White, fBody)
	}
	y = r.Max.Y + 18
	r = image.Rect(col.Min.X, y, col.Max.X, min(col.Max.Y, y+24+lineH))
	box(c, r, "FREQUENCIES")
	if sel != nil && sel.Freq != "" {
		c.Text(x, r.Min.Y+24, trunc(sel.Station, 16), efis.White, fBody)
		fieldR(c, r.Max.X-10, r.Min.Y+24, sel.Freq, efis.Cyan, fBody, w.cursor && w.box == 1)
	} else if sel != nil {
		c.Text(x, r.Min.Y+24, "NO FREQUENCIES", efis.White, fBody)
	}
}

// nrstMapTarget is the waypoint the nearest page's map draws the dashed
// line to (PG 5.3: from the aircraft to the selected airport).
func (u *Unit) nrstMapTarget(w *window, p pageID) *navdb.Waypoint {
	return u.nrstSel(w, p)
}

// ---- the PFD's Nearest Airports window (PG 5.3, 4.2) ----

// The PFD window's items alternate: an airport's identifier, then its
// first COM frequency. ENT on an identifier shows the Airport Information
// window; ENT on a frequency loads it into the COM standby.

// pfdNrstItems is how many cursor stops the PFD window has.
func (u *Unit) pfdNrstItems() int { return 2 * len(u.nearest.List(navdb.Airport)) }

// pfdNrstFreq is the frequency the PFD window shows for an airport: its
// first COM frequency.
func pfdNrstFreq(w *navdb.Waypoint) (navdb.Frequency, bool) {
	for _, f := range w.Freqs {
		if f.MHz >= 118 && f.MHz < 137 {
			return f, true
		}
	}
	return navdb.Frequency{}, false
}

// pfdNrstKnob moves the cursor in the PFD window.
func (u *Unit) pfdNrstKnob(w *window, n int) {
	if w.info {
		return
	}
	w.row = max(0, min(u.pfdNrstItems()-1, w.row+n))
}

// pfdNrstKey is ENT, CLR, FMS_PUSH and MENU in the PFD window.
func (u *Unit) pfdNrstKey(w *window, name string) {
	l := u.nearest.List(navdb.Airport)
	switch name {
	case "ENT":
		if w.info {
			// back to the list, on the next airport (PG 5.3)
			w.info = false
			w.row = min(u.pfdNrstItems()-2, w.row+2)
			return
		}
		i := w.row / 2
		if !w.cursor || i >= len(l) {
			return
		}
		if w.row%2 == 0 {
			w.info = true
			return
		}
		if f, ok := pfdNrstFreq(l[i].W); ok {
			u.tuneFreq(f.MHz)
		}
	case "CLR":
		if w.info {
			w.info = false
			w.row = min(u.pfdNrstItems()-2, w.row+2)
			return
		}
		u.win = nil
	case "FMS_PUSH":
		w.cursor = !w.cursor
	case "MENU":
		u.openMenu("", nil)
	}
}

// drawPFDNrst draws the PFD's Nearest Airports window, or the Airport
// Information window for the airport chosen in it (PG 5.3, Figure 5-36).
func (u *Unit) drawPFDNrst(c *gfx.Canvas, w *window, r image.Rectangle) {
	l := u.nearest.List(navdb.Airport)
	x, y := r.Min.X+8, r.Min.Y+26
	if w.info && w.row/2 < len(l) {
		a := l[w.row/2].W
		box(c, r, "AIRPORT INFORMATION")
		c.Text(x, y, a.Ident, efis.Cyan, fMid)
		y += gfx.LineH(fMid) + 4
		c.Text(x, y, trunc(a.Name, 24), efis.White, fBody)
		y += lineH
		c.Text(x, y, trunc(a.City, 24), efis.White, fBody)
		y += lineH
		c.Text(x, y, geo.FormatLat(a.Pos.Lat), efis.White, fSmall)
		c.TextR(r.Max.X-8, y, geo.FormatLon(a.Pos.Lon), efis.White, fSmall)
		y += lineH
		c.Text(x, y, "ELEV "+strconv.Itoa(int(math.Round(a.ElevFt)))+"FT", efis.White, fBody)
		y += lineH + 6
		field(c, r.Max.X-60, r.Max.Y-gfx.LineH(fBody)-6, "BACK", efis.White, fBody, true)
		return
	}
	box(c, r, "NEAREST AIRPORTS")
	if len(l) == 0 {
		c.TextC(r.Min.X+r.Dx()/2, y+40, "NONE WITHIN 200NM", efis.White, fBody)
		return
	}
	row := gfx.LineH(fBody) + gfx.LineH(fSmall) + 6
	vis := max(1, (r.Max.Y-y-4)/row)
	w.top = scrollTop(w.top, w.row/2, vis)
	for i := w.top; i < len(l) && i < w.top+vis; i++ {
		a := l[i]
		field(c, x, y, a.W.Ident, efis.Cyan, fBody, w.cursor && w.row == 2*i)
		c.TextR(x+150, y, efis.Deg3(a.BrgTrue-u.state.MagVar), efis.White, fBody)
		c.TextR(r.Max.X-8, y, fmtNM(a.DistNM), efis.White, fBody)
		y += gfx.LineH(fBody) + 1
		if f, ok := pfdNrstFreq(a.W); ok {
			c.Text(x+10, y, f.Type, efis.White, fSmall)
			field(c, x+70, y, strconv.FormatFloat(f.MHz, 'f', 3, 64), efis.Cyan, fSmall, w.cursor && w.row == 2*i+1)
		}
		if rw := longestRunway(a.W); rw > 0 {
			c.TextR(r.Max.X-8, y, strconv.Itoa(rw)+"FT", efis.White, fSmall)
		}
		y += gfx.LineH(fSmall) + 5
	}
}

// longestRunway is an airport's longest runway in feet.
func longestRunway(w *navdb.Waypoint) int {
	m := 0
	for _, r := range w.Runways {
		m = max(m, r.LengthFt)
	}
	return m
}

// fmtMagVar formats a magnetic variation: "12°E", "3°W".
func fmtMagVar(v float64) string {
	d := "E"
	if v < 0 {
		d, v = "W", -v
	}
	return strconv.Itoa(int(math.Round(v))) + "°" + d
}
