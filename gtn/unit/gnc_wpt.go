package unit

import (
	"fmt"
	"image"
	"strings"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- GNC 355 Waypoint Info (PG 3-55 to 3-58) ----
//
// As on the trainer, a waypoint's page has its identifier key, distance and
// bearing and, for an airport, eight keys. Each key opens a full page
// titled with the identifier: Info, PROC, Runways, FREQ, Preview, WX Data
// and NOTAMs (VRPs is not in fshub's data). Touching a frequency on FREQ
// loads it into the COM standby. Intersections, VORs, NDBs and user
// waypoints show their position, the nearest VOR or airport, and Preview.

// barIconer is a page that puts an icon before its title in the bar.
type barIconer interface{ barIcon() icon }

// wptInfoPage opens waypoint w's info page for the unit's model.
func (u *Unit) wptInfoPage(w *navdb.Waypoint) page {
	if u.model == GNC355 {
		return newGNCWpt(u, w.Kind, w)
	}
	return newWptInfo(u, w)
}

// gncWpt is the waypoint page of one type.
type gncWpt struct {
	kind navdb.Kind
	w    *navdb.Waypoint
}

func newGNCWpt(u *Unit, k navdb.Kind, w *navdb.Waypoint) *gncWpt {
	if w != nil {
		k = w.Kind
		u.wptSel[k] = w
	}
	return &gncWpt{kind: k, w: w}
}

// gncWptKindTitle is the bar title of each type's page (trainer).
var gncWptKindTitle = map[navdb.Kind]string{navdb.Airport: "APT Info", navdb.Intersection: "INT Info",
	navdb.VOR: "VOR Info", navdb.NDB: "NDB Info", navdb.User: "User WPT Info"}

func (p *gncWpt) title() string { return gncWptKindTitle[p.kind] }
func (p *gncWpt) barIcon() icon { return kindIcon(p.kind) }
func (p *gncWpt) keys(u *Unit) frameKeys {
	if w := p.w; w != nil && w.Kind == navdb.User {
		return frameKeys{menu: &softKey{label: "Delete", icon: iconRemove, fn: func() {
			if u.deleteUserWpt(w) {
				p.w = u.wptDefault(navdb.User)
			}
		}}}
	}
	return frameKeys{}
}

// directTarget is what the Direct-To key offers on this page.
func (p *gncWpt) directTarget() *navdb.Waypoint { return p.w }

func (p *gncWpt) set(u *Unit, w *navdb.Waypoint) {
	p.w, p.kind = w, w.Kind
	u.wptSel[w.Kind] = w
}

// geometry (trainer, scaled)
var (
	gwIdent   = image.Rect(78, 4, 272, 56)
	gwAptKeys = [8]image.Rectangle{
		image.Rect(81, 62, 169, 114), image.Rect(181, 62, 269, 114), image.Rect(281, 62, 369, 114), image.Rect(381, 62, 469, 114),
		image.Rect(81, 120, 169, 172), image.Rect(181, 120, 269, 172), image.Rect(281, 120, 369, 172), image.Rect(381, 120, 469, 172),
	}
	gwPreview = image.Rect(80, 116, 172, 172)
)

func (p *gncWpt) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	p.drawIdent(u, c)
	w := p.w
	if w == nil {
		return
	}
	if w.Kind == navdb.Airport {
		p.drawDisBrg(u, c, 348, 476, 4)
		p.drawAirportKeys(u, c)
		return
	}
	p.drawNavaid(u, c)
}

// drawIdent is the identifier key: touch it to choose another waypoint.
func (p *gncWpt) drawIdent(u *Unit, c *gfx.Canvas) {
	kr := gwIdent
	c.FillRound(kr, 5, black)
	c.RoundRect(kr, 5, 1, keyRim)
	u.hit(kr, func() { u.push(newKeypad(p.w, func(w *navdb.Waypoint) { p.set(u, w) })) })
	w := p.w
	if w == nil {
		drawCaption(c, kr, "Select "+kindNames[p.kind], white, gfx.Ident)
		return
	}
	c.Text(kr.Min.X+6, kr.Min.Y+1, w.Ident, cyan, gfx.Value)
	drawIcon(c, kindIcon(w.Kind), image.Rect(kr.Max.X-24, kr.Min.Y+5, kr.Max.X-6, kr.Min.Y+23), false)
	if t := typeName(w); t != "" && w.Kind != navdb.Intersection {
		tx := kr.Min.X + 14 + gfx.TextW(w.Ident, gfx.Value)
		c.Text(tx, kr.Min.Y+6, truncate(t, gfx.Body, kr.Max.X-28-tx), white, gfx.Body)
	}
	if w.Kind != navdb.Intersection {
		c.Text(kr.Min.X+6, kr.Min.Y+31, truncate(titleCase(w.Name), gfx.Body, kr.Dx()-12), white, gfx.Body)
	}
}

// drawDisBrg is distance and bearing from the aircraft, labels at x0 and
// values ending at x1.
func (p *gncWpt) drawDisBrg(u *Unit, c *gfx.Canvas, x0, x1, y int) {
	w := p.w
	c.Text(x0, y+4, "DIS:", label, gfx.Body)
	c.Text(x0, y+28, "BRG:", label, gfx.Body)
	dis, brg := "__._", "___"
	if u.state.Valid {
		dis = u.fmtDist(geo.Distance(u.state.Pos, w.Pos))
		b := geo.Bearing(u.state.Pos, w.Pos)
		brg = u.fmtAngle(b, u.state.MagVar)
		drawBearingArrow(c, x0+50, y+38, b-u.state.TrackTrue, cyan)
	}
	drawValueUnit(c, x1, y, dis, u.distU(), white, gfx.Ident, 2)
	drawValueUnit(c, x1, y+24, brg, u.angleU(), white, gfx.Ident, 2)
}

// ---- airport ----

func (p *gncWpt) drawAirportKeys(u *Unit, c *gfx.Canvas) {
	w := p.w
	hasProcs := len(airportProcs(u, w)) > 0
	keys := []struct {
		s  string
		ic icon
		on bool
		pg func() page
	}{
		{"Info", iconAirport, true, func() page { return &gwInfoPage{w: w} }},
		{"PROC", iconProc, hasProcs, func() page { return &gwProcPage{w: w} }},
		{"Runways", iconRunway, len(w.Runways) > 0, func() page { return &gwRunwayPage{w: w, prev: gwMap{w: w, rng: defaultPreviewRange(w)}} }},
		{"FREQ", iconFreq, len(w.Freqs) > 0, func() page { return &gwFreqPage{w: w, info: -1} }},
		{"Preview", iconMap, true, func() page { return &gwPreviewPage{gwMap: gwMap{w: w, rng: defaultPreviewRange(w)}} }},
		{"WX Data", iconWeather, true, func() page { return &gwTextPage{w: w, ic: iconWeather, text: "No Weather Data Available"} }},
		{"NOTAMs", iconNotam, true, func() page { return &gwTextPage{w: w, ic: iconNotam, text: "No NOTAMs Found"} }},
		{"VRPs", iconUser, false, nil},
	}
	for i, k := range keys {
		pg := k.pg
		u.drawKey(c, gwAptKeys[i], &softKey{label: k.s, icon: k.ic, disabled: !k.on, fn: func() { u.push(pg()) }})
	}
}

// airportProcs are the airport's procedures, approaches first (trainer).
func airportProcs(u *Unit, w *navdb.Waypoint) []*navdb.Procedure {
	ap := u.Procs.Airport(w.Ident)
	var out []*navdb.Procedure
	for _, k := range []navdb.ProcKind{navdb.Approach, navdb.Arrival, navdb.Departure} {
		out = append(out, ap.List(k)...)
	}
	return out
}

// gwSub is what the airport's pages share: the title is the identifier,
// with the page's icon in the bar.
type gwSub struct {
	w  *navdb.Waypoint
	ic icon
}

func (s *gwSub) title() string        { return s.w.Ident }
func (s *gwSub) barIcon() icon        { return s.ic }
func (s *gwSub) keys(*Unit) frameKeys { return frameKeys{} }

// gwInfoPage is Info: name, place, type, elevation and position (trainer).
type gwInfoPage struct{ w *navdb.Waypoint }

func (p *gwInfoPage) title() string        { return p.w.Ident }
func (p *gwInfoPage) barIcon() icon        { return iconAirport }
func (p *gwInfoPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *gwInfoPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	w := p.w
	fr := image.Rect(r.Min.X+4, r.Min.Y+3, r.Max.X-4, r.Max.Y-3)
	c.FillRound(fr, 6, black)
	c.RoundRect(fr, 6, 1, keyRim)
	c.TextC(fr.Min.X+fr.Dx()/2, fr.Min.Y+1, w.Ident, white, gfx.Ident)
	x, y := fr.Min.X+10, fr.Min.Y+26
	for _, s := range []string{titleCase(w.Name), titleCase(w.City), w.Region} {
		if s != "" {
			c.Text(x, y, truncate(s, gfx.Body, 210), white, gfx.Body)
			y += gfx.LineH(gfx.Body) + 2
		}
	}
	tx := fr.Min.X + 250
	drawIcon(c, kindIcon(w.Kind), image.Rect(tx, fr.Min.Y+46, tx+18, fr.Min.Y+64), false)
	c.Text(tx+24, fr.Min.Y+46, typeName(w), white, gfx.Body)
	y = fr.Max.Y - 54
	mid := fr.Min.X + 210
	c.VLine(mid, y, fr.Max.Y-8, keyRim)
	c.Text(x, y+4, "Elevation:", label, gfx.Body)
	drawValueUnit(c, mid-8, y, fmt.Sprintf("%.0f", w.ElevFt), "FT", white, gfx.Ident, 2)
	c.TextC((mid+fr.Max.X)/2, y, geo.FormatLat(w.Pos.Lat), white, gfx.Ident)
	c.TextC((mid+fr.Max.X)/2, y+24, geo.FormatLon(w.Pos.Lon), white, gfx.Ident)
}

// gwList is a scrolling list of three rows, as on the trainer's PROC and
// FREQ pages.
type gwList struct {
	top    int
	scroll dragScroll
}

const gwRows, gwPitch = 3, 58

func (l *gwList) rowRect(r image.Rectangle, i int) image.Rectangle {
	y := r.Min.Y + 2 + i*gwPitch
	return image.Rect(r.Min.X+6, y, r.Max.X-10, y+gwPitch-4)
}

func (l *gwList) clampTop(n int) { l.top = clamp(l.top, 0, max(0, n-gwRows)) }

func (l *gwList) bar(c *gfx.Canvas, r image.Rectangle, n int) {
	if n <= gwRows {
		return
	}
	track := image.Rect(r.Max.X-6, r.Min.Y+4, r.Max.X-4, r.Max.Y-4)
	c.Fill(track, colorRGBA(60, 70, 80))
	h := track.Dy() * gwRows / n
	y := track.Min.Y + (track.Dy()-h)*l.top/max(1, n-gwRows)
	c.Fill(image.Rect(track.Min.X, y, track.Max.X, y+h), label)
}

// gwProcPage is PROC: the airport's procedures; touching one opens its PROC
// page with it chosen.
type gwProcPage struct {
	w *navdb.Waypoint
	gwList
}

func (p *gwProcPage) title() string        { return p.w.Ident }
func (p *gwProcPage) barIcon() icon        { return iconProc }
func (p *gwProcPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *gwProcPage) knob(u *Unit, k Knob, n int) {
	p.top += n
	p.clampTop(len(airportProcs(u, p.w)))
}

func (p *gwProcPage) drag(u *Unit, x, y, dx, dy int) {
	p.top -= p.scroll.add(dy, gwPitch)
	p.clampTop(len(airportProcs(u, p.w)))
}

func (p *gwProcPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	procs := airportProcs(u, p.w)
	p.clampTop(len(procs))
	for i := 0; i < gwRows && p.top+i < len(procs); i++ {
		pr := procs[p.top+i]
		kr := p.rowRect(r, i)
		drawKeyFace(c, kr, false)
		c.Text(kr.Min.X+30, kr.Min.Y+2, procKindNames[pr.Kind], label, gfx.Body)
		drawProcName(c, kr.Min.X+kr.Dx()/2, kr.Min.Y+24, pr, false, white, gfx.Ident, kr.Dx()-10)
		u.hit(kr, func() {
			s := &procSelPage{kind: pr.Kind, apt: pr.Airport}
			s.choose(pr)
			u.push(s)
		})
	}
	p.bar(c, r, len(procs))
}

// gwFreqPage is FREQ: each frequency's name and, on a key of its own, the
// frequency. Touching the frequency loads it into the COM standby (only
// COM frequencies: the GNC has no NAV radio). Touching the name shows the
// frequency's details.
type gwFreqPage struct {
	w *navdb.Waypoint
	gwList
	info int // frequency whose details are shown, -1 none
}

func (p *gwFreqPage) title() string        { return p.w.Ident }
func (p *gwFreqPage) barIcon() icon        { return iconFreq }
func (p *gwFreqPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *gwFreqPage) knob(u *Unit, k Knob, n int) {
	p.top += n
	p.clampTop(len(p.w.Freqs))
}

func (p *gwFreqPage) drag(u *Unit, x, y, dx, dy int) {
	p.top -= p.scroll.add(dy, gwPitch)
	p.clampTop(len(p.w.Freqs))
}

// comKHz is a frequency's kHz if it is a COM channel, else 0.
func comKHz(mhz float64) int {
	k := int(mhz*1000 + 0.5)
	if k < comLoKHz || k > comHiKHz+15 {
		return 0
	}
	return k
}

// gwFreqKey is the frequency key of row kr.
func gwFreqKey(kr image.Rectangle) image.Rectangle {
	return image.Rect(kr.Max.X-118, kr.Min.Y, kr.Max.X, kr.Max.Y)
}

func (p *gwFreqPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	fs := p.w.Freqs
	p.clampTop(len(fs))
	for i := 0; i < gwRows && p.top+i < len(fs); i++ {
		idx := p.top + i
		f := fs[idx]
		rr := p.rowRect(r, i)
		fk := gwFreqKey(rr)
		nk := image.Rect(rr.Min.X, rr.Min.Y, fk.Min.X-4, rr.Max.Y)
		drawKeyFace(c, nk, false)
		c.Text(nk.Min.X+10, nk.Min.Y+3, freqName(f.Type), white, gfx.Ident)
		c.Text(nk.Min.X+10, nk.Min.Y+29, "More Information", label, gfx.Body)
		u.hit(nk, func() { p.info = idx })
		khz := comKHz(f.MHz)
		drawKeyFace(c, fk, false)
		col := colorT(white)
		if khz == 0 {
			col = dim
		}
		c.TextC(fk.Min.X+fk.Dx()/2, fk.Min.Y+(fk.Dy()-gfx.LineH(gfx.Ident))/2, fmtMHz(f.MHz), col, gfx.Ident)
		if khz != 0 {
			u.hit(fk, func() { u.setStby(khz) })
		}
	}
	p.bar(c, r, len(fs))
	if p.info >= 0 && p.info < len(fs) {
		f := fs[p.info]
		wr := image.Rect(r.Min.X+40, r.Min.Y+20, r.Max.X-40, r.Max.Y-20)
		c.FillRound(wr, 6, slateDk)
		c.RoundRect(wr, 6, 1, keyRim)
		u.block(wr)
		c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+4, freqName(f.Type)+"  "+fmtMHz(f.MHz), white, gfx.Ident)
		desc := f.Desc
		if desc == "" {
			desc = "No more information"
		}
		for i, l := range wrapText(desc, gfx.Body, wr.Dx()-20) {
			if i == 3 {
				break
			}
			c.Text(wr.Min.X+10, wr.Min.Y+32+i*gfx.LineH(gfx.Body), l, label, gfx.Body)
		}
		u.drawKey(c, image.Rect(wr.Max.X-90, wr.Max.Y-40, wr.Max.X-8, wr.Max.Y-6), &softKey{label: "Close", fn: func() { p.info = -1 }})
	}
}

// gwMap is a north-up map around a waypoint: range with the inner knob,
// pan with a finger.
type gwMap struct {
	w      *navdb.Waypoint
	rng    int
	panned bool
	pan    geo.LatLon
}

func (m *gwMap) view(mr image.Rectangle) mapView {
	v := mapView{r: mr, centre: image.Pt(mr.Min.X+mr.Dx()/2, mr.Min.Y+mr.Dy()/2),
		pxPerNM: float64(mr.Dy()/2) / mapRanges[m.rng], pos: m.w.Pos}
	if m.panned {
		v.pos = m.pan
	}
	return v
}

func (m *gwMap) zoom(n int) { m.rng = clamp(m.rng-n, 0, len(mapRanges)-1) }

func (m *gwMap) move(mr image.Rectangle, dx, dy int) {
	v := m.view(mr)
	if !m.panned {
		m.panned, m.pan = true, m.w.Pos
		v.pos = m.pan
	}
	m.pan = v.unproject(image.Pt(v.centre.X-dx, v.centre.Y-dy))
}

func (m *gwMap) draw(u *Unit, c *gfx.Canvas, mr image.Rectangle) {
	sub := c.Sub(mr)
	sub.Fill(mr, black)
	v := m.view(mr)
	u.drawMap(sub, v, mapRanges[m.rng])
	pt := v.project(m.w.Pos)
	drawWaypointSymbol(sub, pt, m.w)
	if u.state.Valid {
		if a := v.project(u.state.Pos); a.In(mr) {
			drawAircraft(sub, a, u.state.TrackTrue)
		}
	}
	nx, ny := float64(mr.Min.X+18), float64(mr.Min.Y+8)
	sub.FillPoly([][2]float64{{nx, ny}, {nx + 8, ny + 20}, {nx - 8, ny + 20}}, white)
	sub.TextC(int(nx), int(ny)+8, "N", black, gfx.Label)
	num, unit := u.mapRangeLabel(mapRanges[m.rng])
	drawValueUnit(sub, mr.Max.X-8, mr.Max.Y-20, num, unit, white, gfx.Label, 2)
	sub.RoundRect(mr, 6, 2, colorRGBA(170, 200, 220))
}

// gwPreviewPage is Preview: the map over the whole page.
type gwPreviewPage struct{ gwMap }

func (p *gwPreviewPage) title() string        { return "Preview" }
func (p *gwPreviewPage) barIcon() icon        { return iconMap }
func (p *gwPreviewPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *gwPreviewPage) rect(r image.Rectangle) image.Rectangle {
	return image.Rect(r.Min.X+4, r.Min.Y+2, r.Max.X-4, r.Max.Y-2)
}

func (p *gwPreviewPage) knob(u *Unit, k Knob, n int) {
	if k == Small {
		p.zoom(n)
	}
}

func (p *gwPreviewPage) drag(u *Unit, x, y, dx, dy int) { p.move(p.rect(u.g.main), dx, dy) }

func (p *gwPreviewPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	p.gwMap.draw(u, c, p.rect(r))
}

// gwRunwayPage is Runways: the runway (touch to choose another), its size,
// surface and lighting, beside a map of the airport (trainer).
type gwRunwayPage struct {
	w    *navdb.Waypoint
	rwy  int
	prev gwMap
}

func (p *gwRunwayPage) title() string        { return p.w.Ident }
func (p *gwRunwayPage) barIcon() icon        { return iconRunway }
func (p *gwRunwayPage) keys(*Unit) frameKeys { return frameKeys{} }

var gwRwyMap = image.Rect(250, 4, 478, 172)

func (p *gwRunwayPage) knob(u *Unit, k Knob, n int) {
	if k == Small {
		p.prev.zoom(n)
	}
}

func (p *gwRunwayPage) drag(u *Unit, x, y, dx, dy int) {
	if image.Pt(x, y).In(gwRwyMap) {
		p.prev.move(gwRwyMap, dx, dy)
	}
}

func (p *gwRunwayPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	w := p.w
	if len(w.Runways) == 0 {
		return
	}
	p.rwy = clamp(p.rwy, 0, len(w.Runways)-1)
	rw := w.Runways[p.rwy]
	kr := image.Rect(r.Min.X+30, r.Min.Y+4, r.Min.X+150, r.Min.Y+54)
	drawKeyFace(c, kr, false)
	c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+3, "Runway", label, gfx.Body)
	c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+24, strings.ReplaceAll(rw.Name, "/", " / "), cyan, gfx.Ident)
	u.hit(kr, func() {
		var names []string
		for _, x := range w.Runways {
			names = append(names, x.Name)
		}
		u.push(&choicePage{heading: w.Ident + " Runways", choices: names, sel: p.rwy, set: func(i int) { p.rwy = i }})
	})
	cx := r.Min.X + 90
	y := kr.Max.Y + 6
	size := fmt.Sprintf("%d FT x %d FT", rw.LengthFt, rw.WidthFt)
	if rw.WidthFt == 0 {
		size = fmt.Sprintf("%d FT", rw.LengthFt)
	}
	surf := "Soft Surface"
	if rw.Hard {
		surf = "Hard Surface"
	}
	lines := []string{size, surf}
	if rw.Lighted {
		lines = append(lines, "Lighted")
	}
	for _, s := range lines {
		c.TextC(cx, y, s, white, gfx.Body)
		y += gfx.LineH(gfx.Body) + 2
	}
	p.prev.draw(u, c, gwRwyMap)
}

// gwTextPage is a page with one message: WX Data and NOTAMs, which fshub
// has no source for.
type gwTextPage struct {
	w    *navdb.Waypoint
	ic   icon
	text string
}

func (p *gwTextPage) title() string        { return p.w.Ident }
func (p *gwTextPage) barIcon() icon        { return p.ic }
func (p *gwTextPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *gwTextPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+40, p.text, white, gfx.Ident)
}

// ---- intersections, VORs, NDBs, user waypoints (trainer layout) ----

func (p *gncWpt) drawNavaid(u *Unit, c *gfx.Canvas) {
	w := p.w
	x, y := gwIdent.Min.X+6, gwIdent.Max.Y+4
	loc := []string{titleCase(w.City), w.Region}
	if w.Kind == navdb.Intersection || w.Kind == navdb.User {
		loc = []string{w.Region}
	}
	for _, s := range loc {
		if s != "" {
			c.Text(x, y, truncate(s, gfx.Ident, 250), white, gfx.Ident)
			y += gfx.LineH(gfx.Ident)
		}
	}
	mw := p
	u.drawKey(c, gwPreview, &softKey{label: "Preview", icon: iconMap, fn: func() {
		u.push(&gwPreviewPage{gwMap: gwMap{w: mw.w, rng: defaultPreviewRange(mw.w)}})
	}})
	// details beside Preview: VOR declination and frequency, NDB frequency
	var rows [][2]string
	if (w.Kind == navdb.VOR || w.Kind == navdb.NDB) && w.HasMagVar() {
		if w.Kind == navdb.VOR {
			rows = append(rows, [2]string{"Declination:", fmtVar(w.MagVar)})
		}
	}
	if f := navFreq(w); f != "" {
		lbl := "FREQ:"
		if w.Kind == navdb.NDB {
			lbl = "Frequency:"
		}
		rows = append(rows, [2]string{lbl, f})
	}
	ry := gwPreview.Max.Y - len(rows)*20 - 2
	for _, rw := range rows {
		c.Text(gwPreview.Max.X+8, ry, rw[0], label, gfx.Body)
		c.TextR(334, ry, rw[1], white, gfx.Body)
		ry += 20
	}

	// right column: distance and bearing, position, nearest VOR or airport
	rx0, rx1 := 340, 478
	cx := (rx0 + rx1) / 2
	p.drawDisBrg(u, c, rx0, rx1-2, 2)
	c.HLine(rx0-4, rx1, 52, keyRim)
	c.TextC(cx, 54, geo.FormatLat(w.Pos.Lat), white, gfx.Ident)
	c.TextC(cx, 76, geo.FormatLon(w.Pos.Lon), white, gfx.Ident)
	c.HLine(rx0-4, rx1, 101, keyRim)
	ref, lbl := navdb.Airport, "Nearest Airport"
	if w.Kind == navdb.Intersection || w.Kind == navdb.User {
		ref, lbl = navdb.VOR, "Nearest VOR:"
	}
	c.TextC(cx, 103, lbl, label, gfx.Body)
	for _, n := range u.DB.Nearest(w.Pos, ref, 2, 300, nil) {
		if n.W == w {
			continue
		}
		c.TextC(cx-14, 122, n.W.Ident, white, gfx.Ident)
		iw := gfx.TextW(n.W.Ident, gfx.Ident)
		drawIcon(c, kindIcon(ref), image.Rect(cx-14+iw/2+6, 125, cx-14+iw/2+22, 141), false)
		// from a VOR: the radial the waypoint is on; else the bearing to the airport
		brg := geo.Bearing(w.Pos, n.W.Pos)
		if ref == navdb.VOR {
			brg = geo.Bearing(n.W.Pos, w.Pos)
		}
		drawValueUnit(c, cx-30, 148, u.fmtDist(n.DistNM), u.distU(), white, gfx.Body, 1)
		drawValueUnit(c, cx+38, 148, u.fmtAngle(brg, magVar(u, n.W)), u.angleU(), white, gfx.Body, 1)
		break
	}
}

// ---- User WPT with none defined (trainer) ----

// noUserWptPage asks to create a user waypoint when there is none.
type noUserWptPage struct{}

func (p *noUserWptPage) title() string { return "WPT Info" }
func (p *noUserWptPage) keys(u *Unit) frameKeys {
	return frameKeys{back: &softKey{label: "Cancel", icon: iconCancel, fn: u.back}, hint: "Push OK"}
}

func (p *noUserWptPage) ok(u *Unit) {
	u.back()
	u.push(newUserWptPage(u, u.state.Pos))
}

func (p *noUserWptPage) push(u *Unit) { p.ok(u) }

func (p *noUserWptPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	wr := image.Rect(r.Min.X+4, r.Min.Y+4, r.Max.X-4, r.Max.Y-4)
	c.FillRound(wr, 6, black)
	c.RoundRect(wr, 6, 2, keyRim)
	c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+6, "User Waypoint Info", white, gfx.Body)
	c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+28, "No User Waypoints exist. Create User", white, gfx.Body)
	c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+48, "Waypoint?", white, gfx.Body)
	u.drawKey(c, image.Rect(wr.Min.X+wr.Dx()/2-50, wr.Min.Y+90, wr.Min.X+wr.Dx()/2+50, wr.Min.Y+140), &softKey{label: "OK", fn: func() { p.ok(u) }})
}

// gncUserWptOpen is the User WPT tile: the last user waypoint, or the
// question when there is none (trainer).
func gncUserWptOpen(u *Unit) page {
	if w := u.wptDefault(navdb.User); w != nil {
		return newGNCWpt(u, navdb.User, w)
	}
	return &noUserWptPage{}
}
