package unit

import (
	"fmt"
	"image"
	"math"

	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- Map Setup (pilot guide section 2, "Setup Map?") ----

// mapClass is a Map Setup > Waypoint group feature.
type mapClass int

const (
	mcActiveFPL mapClass = iota
	mcLargeApt
	mcMediumApt
	mcSmallApt
	mcInt
	mcNDB
	mcVOR
	mcUser
	mcCount
)

var mapClassNames = [mcCount]string{"ACTIVE FPL", "LARGE APT", "MEDIUM APT", "SMALL APT", "INT", "NDB", "VOR", "USER"}

// Trainer defaults read from its Map Setup > Waypoint page.
var mapClassDefaults = [mcCount]float64{2000, 150, 50, 20, 10, 10, 150, 150}

const (
	orientNorthUp = iota
	orientTrackUp
	orientDTKUp
)

var orientNames = []string{"North up", "Track up", "DTK up"}

type mapSettings struct {
	orient   int
	autoZoom bool // trainer default Off
	aviation bool // Jeppesen/aviation data On
	rng      [mcCount]float64
}

func defaultMapSettings() mapSettings {
	return mapSettings{aviation: true, rng: mapClassDefaults}
}

func classOf(w *navdb.Waypoint) mapClass {
	switch w.Kind {
	case navdb.Airport:
		switch w.SubType {
		case "large_airport":
			return mcLargeApt
		case "medium_airport":
			return mcMediumApt
		}
		return mcSmallApt // small, heliport, seaplane base
	case navdb.Intersection:
		return mcInt
	case navdb.NDB:
		return mcNDB
	case navdb.VOR:
		return mcVOR
	}
	return mcUser
}

// maxRangeNM is the largest map range at which w is drawn (0 = off).
func (u *Unit) maxRangeNM(w *navdb.Waypoint) float64 {
	if !u.mapSet.aviation {
		return 0
	}
	return u.mapSet.rng[classOf(w)]
}

// mapRotation returns the map's top direction (degrees true) and label.
func (u *Unit) mapRotation() (float64, string) {
	switch u.mapSet.orient {
	case orientTrackUp:
		return u.state.TrackTrue, "TRACK UP"
	case orientDTKUp:
		if u.sol.Active {
			return geo.Norm360(u.sol.DTKMag + u.state.MagVar), "DTK UP"
		}
		return u.state.TrackTrue, "TRACK UP"
	}
	return 0, "NORTH UP"
}

// autoZoomIndex picks the smallest range in ranges that keeps the active
// waypoint on screen (about 1.2x its distance), not below min.
func autoZoomIndex(ranges []float64, dis, min float64) int {
	want := math.Max(min, dis*1.2)
	for i, r := range ranges {
		if r >= want {
			return i
		}
	}
	return len(ranges) - 1
}

// ---- Map page ----

type mapPage struct {
	dataFields bool
	fields     [5]dataItem
	changing   bool
	sel        int

	pointer bool       // panning pointer shown (cursor on)
	ptr     geo.LatLon // pointer position
	measure bool       // Measure Dist: bearing/distance from ref
	ref     geo.LatLon

	zoomTo string // destination ident auto zoom follows; RNG pauses it until it changes
	paused bool
}

var defaultMapFields = [5]dataItem{itemWPT, itemDTK, itemTRK, itemDIS, itemGS}

func newMapPage() *mapPage { return &mapPage{fields: defaultMapFields} }

func (p *mapPage) title() string { return "MAP" }

// cursorOn shows the panning pointer at the present position (QRH: "Press
// the small right knob to display a panning pointer"), or the field cursor
// when changing data fields.
func (p *mapPage) cursorOn(u *Unit) bool {
	if p.changing {
		return true
	}
	if !u.state.Valid {
		return false
	}
	p.pointer, p.ptr = true, u.state.Pos
	return true
}

func (p *mapPage) mapRect(r image.Rectangle) image.Rectangle {
	if p.dataFields {
		r.Max.X -= 64
	}
	return r
}

func (p *mapPage) turn(u *Unit, k Knob, n int) {
	if p.changing {
		if k == RightOuter {
			p.sel = clamp(p.sel+n, 0, len(p.fields)-1)
			return
		}
		p.fields[p.sel] = dataItem(((int(p.fields[p.sel])+n)%int(itemCount) + int(itemCount)) % int(itemCount))
		return
	}
	if !p.pointer {
		return
	}
	// small knob moves the pointer up/down, large knob left/right, in
	// screen terms; a click is 1/16 of the range
	step := mapRanges[u.mapRange] / 16 * float64(n)
	rot, _ := u.mapRotation()
	dir := rot // up
	if k == RightOuter {
		dir = rot + 90 // right
	}
	p.ptr = geo.Destination(p.ptr, dir, step)
}

func (p *mapPage) rangeKey(u *Unit, d int) {
	u.mapRange = clamp(u.mapRange+d, 0, len(mapRanges)-1)
	if u.mapSet.autoZoom {
		p.paused = true
	}
}

// pointed returns the waypoint under the pointer (within 6 screen pixels).
func (p *mapPage) pointed(u *Unit) *navdb.Waypoint {
	if !p.pointer {
		return nil
	}
	rng := mapRanges[u.mapRange]
	pxPerNM := float64(gpsRect.Dy()) / rng
	var best *navdb.Waypoint
	bestD := 6 / pxPerNM
	for _, w := range u.mapWaypoints(p.ptr, math.Max(bestD*2, 0.5)) {
		if d := geo.Distance(w.Pos, p.ptr); d <= bestD {
			best, bestD = w, d
		}
	}
	return best
}

// pointedAirspace returns the smallest airspace drawn at the current
// declutter level that contains the pointer, or nil.
func (p *mapPage) pointedAirspace(u *Unit) *airspace.Airspace {
	if !p.pointer || u.airspace == nil {
		return nil
	}
	for _, a := range u.airspace.At(p.ptr) {
		if !declutterHidesAirspace(u.declutter, a.Class) {
			return a
		}
	}
	return nil
}

// selected is what Direct-To offers: the pointed waypoint, else a "+MAP"
// user waypoint at the pointer (QRH: "create a waypoint at the pointer
// location (named +MAP) and navigate to it").
func (p *mapPage) selected(u *Unit) *navdb.Waypoint {
	if !p.pointer {
		return nil
	}
	if w := p.pointed(u); w != nil {
		return w
	}
	return &navdb.Waypoint{Ident: "+MAP", Kind: navdb.User, Pos: p.ptr, MagVar: math.NaN()}
}

func (p *mapPage) key(u *Unit, k Key) bool {
	switch k {
	case KeyCLR:
		if p.pointer {
			return true
		}
		// declutter (QRH: "Press the CLR key momentarily to change the amount of map detail")
		u.declutter = (u.declutter + 1) % 4
		return true
	case KeyRightPush:
		p.pointer, p.measure, p.changing = false, false, false
		return true
	case KeyENT:
		if p.changing {
			p.changing = false
			u.cursor = false
			return true
		}
		if p.measure {
			p.ref = p.ptr // measure FROM here; move the pointer to measure TO
			return true
		}
		// guide (Airspace Information on the Map): pointer on an open area
		// within an airspace, ENT shows the Page Menu with "Review Airspace?"
		if a := p.pointedAirspace(u); a != nil && p.pointed(u) == nil {
			u.openMenu(pageMenu, menuItem{label: "Review Airspace?", fn: func() {
				u.setOverlay(newReviewAirspacePage(a))
			}})
		}
		return p.pointer
	case KeyMENU:
		df := menuItem{label: "Data Fields On?", fn: func() { p.dataFields = true }}
		if p.dataFields {
			df = menuItem{label: "Data Fields Off?", fn: func() { p.dataFields = false }}
		}
		items := []menuItem{
			{label: "Setup Map?", fn: func() { u.setOverlay(&mapSetupPage{}) }},
			{label: "Measure Dist?", fn: func() {
				if u.state.Valid {
					p.pointer, p.measure, p.ptr, p.ref = true, true, u.state.Pos, u.state.Pos
					u.cursor = true
				}
			}},
			df,
		}
		if p.dataFields {
			items = append(items, menuItem{label: "Change Fields?", fn: func() { p.changing, p.sel = true, 0; u.cursor = true }})
		}
		items = append(items, menuItem{label: "Restore Defaults?", fn: func() { p.fields = defaultMapFields }})
		u.openMenu(pageMenu, items...)
		return true
	}
	return false
}

func (p *mapPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	if !u.cursor {
		p.pointer, p.measure, p.changing = false, false, false
	}
	// auto zoom (Map Setup): from 2000 NM down to 1 NM approaching the
	// active waypoint; a manual RNG press pauses it until the waypoint changes
	if u.mapSet.autoZoom && u.sol.Active {
		if u.sol.ToIdent != p.zoomTo {
			p.zoomTo, p.paused = u.sol.ToIdent, false
		}
		if !p.paused {
			u.mapRange = autoZoomIndex(mapRanges, u.sol.DISNM, 1)
		}
	}
	mr := p.mapRect(r)
	rng := mapRanges[u.mapRange]
	rot, orient := u.mapRotation()
	v := mapView{r: mr, acft: image.Pt(mr.Min.X+mr.Dx()/2, mr.Min.Y+mr.Dy()/2),
		pxPerNM: float64(mr.Dy()) / rng, rotation: rot, pos: u.state.Pos}
	sub := c.Sub(mr)
	u.drawMap(sub, v, true, u.declutter)
	label := fmtRange(rng)
	if u.declutter > 0 {
		label += fmt.Sprintf(" -%d", u.declutter)
	}
	c.Text(mr.Min.X+2, mr.Max.Y-gfx.CharH-1, label, gfx.White, gfx.Small)
	if u.mapSet.autoZoom {
		c.Text(mr.Min.X+2, mr.Max.Y-2*gfx.CharH, "AUTO", gfx.Cyan, gfx.Small)
	}
	c.TextR(mr.Max.X-2, mr.Min.Y+2, orient, gfx.Cyan, gfx.Small)
	if p.pointer {
		p.drawPointer(u, sub, v)
	}
	if p.dataFields {
		p.drawFields(u, c, image.Rect(mr.Max.X, r.Min.Y, r.Max.X, r.Max.Y))
	}
}

func (p *mapPage) drawPointer(u *Unit, c *gfx.Canvas, v mapView) {
	pt := v.project(p.ptr)
	from := u.state.Pos
	if p.measure {
		from = p.ref
		a := v.project(p.ref)
		c.Line(a.X, a.Y, pt.X, pt.Y, gfx.White)
	}
	// arrow pointer
	for i := 0; i < 8; i++ {
		c.HLine(pt.X, pt.X+i/2, pt.Y+i, gfx.White)
	}
	c.Line(pt.X+3, pt.Y+6, pt.X+7, pt.Y+11, gfx.White)
	// bearing / distance (and ident) at the top of the map
	d := geo.Distance(from, p.ptr)
	brg := u.fmtBrg(geo.Bearing(from, p.ptr), d)
	box := image.Rect(v.r.Min.X+1, v.r.Min.Y+1, v.r.Max.X-60, v.r.Min.Y+gfx.CharH+3)
	c.Fill(box, gfx.Black)
	c.Rect(box, gfx.Cyan)
	txt := fmt.Sprintf("%s %s", brg, fmtNM(d))
	if w := p.pointed(u); w != nil && !p.measure {
		txt = w.Ident + "  " + txt
		c.Rect(image.Rect(pt.X-7, pt.Y-7, pt.X+8, pt.Y+8), gfx.Cyan)
	}
	c.Text(box.Min.X+3, box.Min.Y+2, txt, gfx.Green, gfx.Normal)
}

func (p *mapPage) drawFields(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, gfx.Black)
	c.VLine(r.Min.X, r.Min.Y, r.Max.Y-1, gfx.Cyan)
	h := r.Dy() / len(p.fields)
	for i, f := range p.fields {
		y := r.Min.Y + i*h + 2
		if i > 0 {
			c.HLine(r.Min.X, r.Max.X-1, r.Min.Y+i*h, gfx.Cyan)
		}
		lbl := f.label()
		if p.changing && u.cursor && p.sel == i {
			c.TextInv(r.Min.X+4, y, lbl, gfx.Cyan, gfx.Small)
		} else {
			c.Text(r.Min.X+4, y, lbl, gfx.Cyan, gfx.Small)
		}
		num, top, bottom := splitUnit(u.itemValue(f))
		c.ValueUnit(r.Max.X-3, y+12, num, top, bottom, gfx.Green, gfx.Normal, 2)
	}
}

// ---- Map Setup page ----

type mapSetupPage struct {
	group int // 0 Map, 1 Waypoint
	f     int // field: 0 group, then the group's fields
}

func (p *mapSetupPage) title() string { return "MAP SETUP" }

func (p *mapSetupPage) cursorOn(u *Unit) bool {
	p.f = 0
	return true
}

func (p *mapSetupPage) fields() int {
	if p.group == 0 {
		return 3 // orientation, auto zoom, aviation data
	}
	return int(mcCount)
}

func (p *mapSetupPage) turn(u *Unit, k Knob, n int) {
	if k == RightOuter {
		p.f = clamp(p.f+n, 0, p.fields())
		return
	}
	ms := &u.mapSet
	if p.f == 0 {
		p.group = ((p.group+n)%2 + 2) % 2
		return
	}
	if p.group == 0 {
		switch p.f {
		case 1:
			ms.orient = ((ms.orient+n)%3 + 3) % 3
		case 2:
			ms.autoZoom = !ms.autoZoom
		case 3:
			ms.aviation = !ms.aviation
		}
		return
	}
	// range choices: Off, then the map ranges from 1 NM up
	choices := []float64{0}
	for _, r := range mapRanges {
		if r >= 1 {
			choices = append(choices, r)
		}
	}
	cur := 0
	for i, r := range choices {
		if r <= ms.rng[p.f-1] {
			cur = i
		}
	}
	ms.rng[p.f-1] = choices[clamp(cur+n, 0, len(choices)-1)]
}

func (p *mapSetupPage) key(u *Unit, k Key) bool {
	switch k {
	case KeyENT:
		p.f = clamp(p.f+1, 0, p.fields())
		return true
	case KeyCLR:
		u.closeOverlay()
		return true
	case KeyMENU:
		u.openMenu(pageMenu, menuItem{label: "Restore Defaults?", fn: func() { u.mapSet = defaultMapSettings() }})
		return true
	}
	return false
}

func (p *mapSetupPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 6
	y := r.Min.Y + 2
	sel := func(f int) bool { return u.cursor && p.f == f }
	c.TextC(r.Min.X+r.Dx()/2, y, "MAP SETUP", gfx.White, gfx.Normal)
	y += gfx.CharH + 6
	c.Text(x, y, "GROUP", gfx.Cyan, gfx.Small)
	field(c, x+80, y, []string{"Map", "Waypoint"}[p.group], sel(0))
	y += gfx.CharH + 8
	onoff := func(b bool) string {
		if b {
			return "On"
		}
		return "Off"
	}
	ms := u.mapSet
	if p.group == 0 {
		for i, l := range [][2]string{
			{"ORIENTATION", orientNames[ms.orient]},
			{"AUTO ZOOM", onoff(ms.autoZoom)},
			{"AVIATION DATA", onoff(ms.aviation)},
		} {
			c.Text(x, y, l[0], gfx.Cyan, gfx.Small)
			field(c, x+110, y, l[1], sel(i+1))
			y += gfx.CharH + 4
		}
		return
	}
	c.TextR(r.Max.X-8, y-gfx.CharH-2, "RNG", gfx.Cyan, gfx.Small)
	for i := 0; i < int(mcCount); i++ {
		c.Text(x, y, mapClassNames[i], gfx.Cyan, gfx.Small)
		v := "Off"
		if ms.rng[i] > 0 {
			v = fmtRange(ms.rng[i])
		}
		w := gfx.TextW(v, gfx.Normal)
		field(c, r.Max.X-8-w, y, v, sel(i+1))
		y += gfx.CharH + 2
	}
}
