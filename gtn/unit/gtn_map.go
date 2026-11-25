package unit

import (
	"image"
	"strings"

	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/gfx"
)

// ---- GTN Map Menu, Map Overlays, map user fields and Map Setup ----
//
// Laid out from the trainer (GTN 6.72, GTN 635):
//
//   - Map Menu: a window over the map with Map Overlays, Map Setup, the
//     Map User Fields group (Change User Fields, Restore Defaults) and the
//     Map Detail slider (Most at the top, Least at the bottom).
//   - Map Overlays: a window over the menu with TOPO, Terrain, Airways,
//     NEXRAD, Stormscope and Traffic.
//   - Change User Fields: the four corner fields become keys over the
//     dimmed map; each opens Select User Field (Data only).
//   - Map Setup: a page with Map, Aviation and Land tabs on the left and
//     Airspace, Traffic and Weather tabs on the right, the tab's settings
//     listed between them. A setting opens a "Select ..." list or toggles.
//
// Settings fshub does not model are shown grey, as the trainer shows the
// ones its installation lacks.

// drawValueText draws a choice such as "25 NM" with its unit smaller, as
// the trainer's lists do, or plain text.
func drawValueText(c *gfx.Canvas, x, y int, s string, col colorT) {
	if i := strings.LastIndexByte(s, ' '); i > 0 {
		switch s[i+1:] {
		case "NM", "FT", "SEC", "MN":
			drawValueUnit(c, x, y, s[:i], s[i+1:], col, gfx.Ident, 1)
			return
		}
	}
	c.TextC(x, y, s, col, gfx.Ident)
}

// Map Menu geometry (trainer, scaled)
var (
	gmmWin       = image.Rect(70, 3, 479, 245)
	gmmOverlays  = image.Rect(89, 75, 218, 140)
	gmmSetup     = image.Rect(228, 75, 357, 140)
	gmmGroup     = image.Rect(82, 158, 364, 242)
	gmmChange    = image.Rect(89, 170, 218, 235)
	gmmRestore   = image.Rect(228, 170, 357, 235)
	gmmDetailLbl = image.Rect(318, 6, 386, 63)
	gmmSlider    = image.Rect(386, 6, 462, 240)
	gmmBar       = image.Rect(393, 26, 455, 222)
	gmoWin       = image.Rect(70, 40, 478, 245)
)

// gmoKey is Map Overlays key col (0..2), row (0..1).
func gmoKey(col, row int) image.Rectangle {
	x, y := 80+col*134, 82+row*88
	return image.Rect(x, y, x+122, y+64)
}

// mapCornerKey is corner field i's key while configuring (trainer).
func mapCornerKey(i int) image.Rectangle {
	x := [2]int{69, 367}[i%2]
	y := [2]int{4, 180}[i/2]
	return image.Rect(x, y, x+110, y+60)
}

// drawMenuGTN draws the Map Menu window, and Map Overlays over it.
func (p *mapPage) drawMenuGTN(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Shade(r, shadeBehind)
	u.block(r)
	wr := gmmWin
	c.FillRound(wr, 8, black)
	c.RoundRect(wr, 8, 1, keyRim)
	c.TextC(222, wr.Min.Y+14, "Map Menu", white, gfx.Ident)
	u.bigKey(c, gmmOverlays, &softKey{label: "Map\nOverlays", fn: func() { p.overlays = true }})
	u.bigKey(c, gmmSetup, &softKey{label: "Map Setup", fn: func() {
		p.menu = false
		u.push(&mapSetupPage{})
	}})
	c.RoundRect(gmmGroup, 6, 1, keyRim)
	gl := "Map User Fields"
	gw := gfx.TextW(gl, gfx.Body)
	c.Fill(image.Rect(223-gw/2-6, gmmGroup.Min.Y-4, 223+gw/2+6, gmmGroup.Min.Y+4), black)
	c.TextC(223, gmmGroup.Min.Y-10, gl, label, gfx.Body)
	u.bigKey(c, gmmChange, &softKey{label: "Change\nUser Fields", fn: func() { p.menu, p.config = false, true }})
	u.bigKey(c, gmmRestore, &softKey{label: "Restore\nDefaults", fn: func() {
		u.mapFields = defaultMapFields
		p.menu = false
	}})
	p.drawDetail(u, c)
	if p.overlays {
		p.drawOverlays(u, c, r)
	}
}

// drawDetail is the Map Detail slider: four steps from Most (detail 0) at
// the top to Least (3) at the bottom; touching it sets the step.
func (p *mapPage) drawDetail(u *Unit, c *gfx.Canvas) {
	lr := gmmDetailLbl
	c.FillRound(lr, 4, colorRGBA(16, 20, 26))
	drawCaption(c, lr, "Map\nDetail", white, gfx.Body)
	s := gmmSlider
	c.FillRound(s, 4, colorRGBA(16, 20, 26))
	c.RoundRect(s, 4, 1, keyRim)
	top := image.Rect(s.Min.X+4, s.Min.Y+2, s.Max.X-4, s.Min.Y+18)
	c.FillRoundGrad(top, 3, colorRGBA(70, 80, 92), colorRGBA(40, 48, 58))
	c.TextC(s.Min.X+s.Dx()/2, s.Min.Y+2, "Most", white, gfx.Label)
	c.TextC(s.Min.X+s.Dx()/2, s.Max.Y-18, "Least", white, gfx.Label)
	b := gmmBar
	c.Fill(b, colorRGBA(8, 10, 14))
	step := b.Dy() / 3
	// the fill rises from the bottom to the chosen step
	y := b.Min.Y + u.mapSet.detail*step
	c.FillGrad(image.Rect(b.Min.X, y, b.Max.X, b.Max.Y), cyan, colorRGBA(20, 90, 230))
	for i := 1; i < 3; i++ {
		c.HLine(b.Min.X, b.Max.X, b.Min.Y+i*step, colorRGBA(150, 160, 170))
	}
	// the handle
	h := image.Rect(b.Min.X-4, y-8, b.Max.X+4, y+10)
	c.FillRoundGrad(h, 4, colorRGBA(120, 240, 255), colorRGBA(30, 190, 220))
	for x := h.Min.X + 10; x < h.Max.X-6; x += 9 {
		c.VLine(x, h.Min.Y+3, h.Min.Y+8, colorRGBA(20, 60, 70))
	}
	for i := 0; i < 4; i++ {
		i := i
		yy := b.Min.Y + i*step
		u.hit(image.Rect(s.Min.X, yy-step/2, s.Max.X, yy+step/2), func() { u.mapSet.detail = i })
	}
}

// drawOverlays is the Map Overlays window. TOPO, Airways, NEXRAD and
// Stormscope have no data in fshub and are grey.
func (p *mapPage) drawOverlays(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Shade(r, shadeBehind)
	u.block(r)
	wr := gmoWin
	c.FillRound(wr, 8, black)
	c.RoundRect(wr, 8, 1, keyRim)
	c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+8, "Map Overlays", white, gfx.Ident)
	u.toggleKey(c, gmoKey(0, 0), "TOPO", false, false, nil)
	u.toggleKey(c, gmoKey(1, 0), "Terrain", u.terr.onMap, u.terrain != nil, func() { u.terr.onMap = !u.terr.onMap })
	u.valueKey(c, gmoKey(2, 0), "Airways", "Off", "", false, nil)
	u.toggleKey(c, gmoKey(0, 1), "NEXRAD", false, false, nil)
	u.toggleKey(c, gmoKey(1, 1), "Stormscope", false, false, nil)
	u.toggleKey(c, gmoKey(2, 1), "Traffic", u.trfc.overlay, true, func() { u.trfc.overlay = !u.trfc.overlay })
}

// drawConfig is Change User Fields: the corner fields as keys over the
// dimmed map, "Configure User Fields" in the middle.
func (p *mapPage) drawConfig(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Shade(r, shadeBehind)
	u.block(r)
	drawCaption(c, image.Rect(r.Min.X, r.Min.Y+100, r.Max.X, r.Min.Y+140), "Configure User Fields", white, gfx.Ident)
	for i := range u.mapFields {
		kr := mapCornerKey(i)
		drawKeyFace(c, kr, false)
		f := u.mapFields[i]
		cx := kr.Min.X + kr.Dx()/2
		c.TextC(cx, kr.Min.Y+3, f.label(), cyan, gfx.Label)
		num, unit := f.value(u)
		drawValueUnit(c, cx, kr.Min.Y+20, num, unit, white, gfx.Value, 1)
		target := &u.mapFields[i]
		u.hit(kr, func() {
			cur := userField{kind: ufData, f: *target}
			u.push(newUserFieldChooser(cur, false, false, func(uf userField) { *target = uf.f }))
		})
	}
}

// ---- Map Setup ----

// msItem is one setting of a Map Setup tab.
type msItem struct {
	label string
	value func(u *Unit) string // "25 NM", "On", "Track Up"
	ic    icon
	set   func(u *Unit)        // touch: toggle, or open the "Select ..." list
	off   bool                 // not modelled: grey
	reset func(s *mapSettings) // part of the tab's Restore Defaults
}

// mapSetupPage is Map Setup (trainer; PG 8.1.2.2).
type mapSetupPage struct {
	tab    int
	top    int
	scroll dragScroll
}

func (p *mapSetupPage) title() string { return "Map Setup" }

func (p *mapSetupPage) keys(u *Unit) frameKeys {
	n := len(mapSetupTabs[p.tab].items) + 1
	return frameKeys{right: []*softKey{
		{label: "Up", icon: iconUp, disabled: p.top == 0, fn: func() { p.top = max(0, p.top-2) }},
		{label: "Down", icon: iconDown, disabled: p.top+3 >= n, fn: func() { p.top = min(n-3, p.top+2) }},
	}}
}

func (p *mapSetupPage) knob(u *Unit, k Knob, n int) {
	p.top = clamp(p.top+n, 0, max(0, len(mapSetupTabs[p.tab].items)+1-3))
}

func (p *mapSetupPage) drag(u *Unit, x, y, dx, dy int) {
	p.top = clamp(p.top-p.scroll.add(dy, msPitch), 0, max(0, len(mapSetupTabs[p.tab].items)+1-3))
}

// Map Setup geometry (trainer, scaled)
const msPitch = 68

var (
	msFrame = image.Rect(165, 26, 385, 241)
	msRow   = image.Rect(171, 33, 372, 97)
	msTabs  = [6]image.Rectangle{
		image.Rect(75, 28, 160, 90), image.Rect(75, 99, 160, 165), image.Rect(75, 174, 160, 239),
		image.Rect(390, 28, 475, 90), image.Rect(390, 99, 475, 165), image.Rect(390, 174, 475, 239),
	}
)

// rangeSetting is a setting chosen from a list of ranges (0 = Off).
func rangeSetting(lbl, heading string, ic icon, get func(s *mapSettings) *float64, choices []float64, def float64) msItem {
	return msItem{
		label: lbl, ic: ic,
		value: func(u *Unit) string { return fmtFeatureRange(*get(&u.mapSet)) },
		set: func(u *Unit) {
			v := get(&u.mapSet)
			l := &listPage{heading: heading, sel: -1}
			for i, c := range choices {
				c := c
				if c == *v {
					l.sel = i
				}
				l.items = append(l.items, listItem{text: fmtFeatureRange(c), fn: func() { *v = c }})
			}
			l.top = max(0, l.sel-1)
			u.push(l)
		},
		reset: func(s *mapSettings) { *get(s) = def },
	}
}

// fixedSetting is a setting fshub does not model: its trainer default,
// grey.
func fixedSetting(lbl, value string, ic icon) msItem {
	return msItem{label: lbl, ic: ic, off: true, value: func(*Unit) string { return value }}
}

var navRanges = []float64{0, 0.5, 0.75, 1, 1.5, 2.5, 4, 5, 7.5, 10, 15, 25, 40, 50, 75, 100, 150}

// mapSetupTabs are the tabs in the trainer's order with its settings and
// defaults.
var mapSetupTabs = [6]struct {
	name  string
	items []msItem
}{
	{"Map", []msItem{
		{label: "Orientation", ic: iconNone,
			value: func(u *Unit) string { return [...]string{"Track Up", "North Up"}[u.mapOrient] },
			set: func(u *Unit) {
				l := &listPage{heading: "Select Map Orientation", sel: 1 - u.mapOrient, items: []listItem{
					{text: "North Up", fn: func() { u.mapOrient = orientNorthUp }},
					{text: "Track Up", fn: func() { u.mapOrient = orientTrackUp }},
					{text: "Heading Up", off: true}, // no heading input
				}}
				u.push(l)
			}},
		rangeSetting("North Up Above", "Select North Up Above Range", iconNone,
			func(s *mapSettings) *float64 { return &s.northUpAbove }, append([]float64{0}, mapRanges[16:]...), 40),
		fixedSetting("Visual APPR Selector", "10 NM", iconNone),
		fixedSetting("Auto Zoom", "On", iconNone),
		fixedSetting("Auto Zoom Min", "1.5 NM", iconNone),
		fixedSetting("Auto Zoom Max", "25 NM", iconNone),
		fixedSetting("Track Vector Length", "60 SEC", iconNone),
		fixedSetting("Altitude Constraints", "Selected & Active", iconNone),
		{label: "NAV Range Ring", ic: iconNone,
			value: func(u *Unit) string { return onOff(!u.mapSet.noRing) },
			set:   func(u *Unit) { u.mapSet.noRing = !u.mapSet.noRing },
			reset: func(s *mapSettings) { s.noRing = false }},
		fixedSetting("Fuel Range Ring", "Off", iconNone),
		fixedSetting("Fuel Reserve Time", "45 MN", iconNone),
		fixedSetting("TOPO Scale", "Off", iconNone),
		fixedSetting("Point Obstacle Range", "5 NM", iconNone),
		fixedSetting("HOT Line Range", "1.5 NM", iconNone),
		fixedSetting("Selected ALT Range Arc", "On", iconNone),
	}},
	{"Aviation", []msItem{
		rangeSetting("Airport Range", "Select Airport Display Range", iconAirport,
			func(s *mapSettings) *float64 { return &s.rng[mfAirport] }, mfChoices[mfAirport], 25),
		{label: "Heliports", ic: iconNone,
			value: func(u *Unit) string { return onOff(u.mapSet.heliports) },
			set:   func(u *Unit) { u.mapSet.heliports = !u.mapSet.heliports },
			reset: func(s *mapSettings) { s.heliports = true }},
		fixedSetting("SafeTaxi Diagrams", "1 NM", iconNone),
		fixedSetting("Runway Extensions", "5 NM", iconNone),
		rangeSetting("Intersection Range", "Select Intersection Display Range", iconInt,
			func(s *mapSettings) *float64 { return &s.rng[mfInt] }, mfChoices[mfInt], 4),
		rangeSetting("NDB Range", "Select NDB Display Range", iconNDB,
			func(s *mapSettings) *float64 { return &s.rng[mfNDB] }, mfChoices[mfNDB], 5),
		rangeSetting("VOR Range", "Select VOR Display Range", iconVOR,
			func(s *mapSettings) *float64 { return &s.rng[mfVOR] }, mfChoices[mfVOR], 10),
		fixedSetting("VRP Range", "4 NM", iconNone),
		rangeSetting("User Waypoint Range", "Select User Waypoint Display Range", iconUser,
			func(s *mapSettings) *float64 { return &s.rng[mfUser] }, mfChoices[mfUser], 5),
		fixedSetting("Airway Range", "25 NM", iconNone),
		fixedSetting("TFR", "Off", iconNone),
	}},
	{"Land", []msItem{
		fixedSetting("Road Detail", "Normal", iconNone),
		fixedSetting("City Detail", "Normal", iconNone),
		fixedSetting("State / Province Names", "On", iconNone),
		fixedSetting("River / Lake Detail", "Normal", iconNone),
	}},
	{"Airspace", []msItem{
		fixedSetting("Airspace Label Range", "25 NM", iconNone),
		fixedSetting("Smart Airspace", "Off", iconNone),
		{label: "Show Airspaces", ic: iconNone,
			value: func(u *Unit) string { return showAirspaceNames[u.mapSet.showBelow] },
			set: func(u *Unit) {
				l := &listPage{heading: "Select Airspaces to Show", sel: u.mapSet.showBelow}
				for i, n := range showAirspaceNames {
					i := i
					l.items = append(l.items, listItem{text: n, fn: func() { u.mapSet.showBelow = i }})
				}
				l.top = max(0, l.sel-1)
				u.push(l)
			},
			reset: func(s *mapSettings) { s.showBelow = 0 }},
		asRange("CL B/TMA/AWY Range", 0, 150),
		asRange("CL C/CTA Range", 1, 150),
		asRange("CL A/D Range", 2, 150),
		asRange("Restricted Range", 3, 150),
		asRange("MOA (Military) Range", 4, 40),
		asRange("Other Range", 5, 150),
	}},
	{"Traffic", []msItem{
		fixedSetting("Traffic Range", "25 NM", iconNone),
		fixedSetting("Traffic Type", "All Traffic", iconNone),
	}},
	{"Weather", []msItem{
		fixedSetting("Weather Source", "SiriusXM", iconNone),
		fixedSetting("Cell Movement", "Off", iconNone),
		fixedSetting("METAR", "Off", iconNone),
		fixedSetting("Cloud Tops", "Off", iconNone),
		fixedSetting("Echo Tops", "Off", iconNone),
		fixedSetting("Lightning", "Off", iconNone),
	}},
}

// asRange is an airspace class group's map range (Airspace tab).
func asRange(lbl string, group int, def float64) msItem {
	return rangeSetting(lbl, "Select "+strings.TrimSuffix(lbl, " Range")+" Display Range", iconNone,
		func(s *mapSettings) *float64 { return &s.asRng[group] }, []float64{0, 2.5, 4, 5, 7.5, 10, 15, 25, 40, 50, 75, 100, 150, 250, 400, 500}, def)
}

// showAirspaceNames are the Show Airspaces choices (trainer); index 0 is
// All, the others hide airspace whose floor is at or above the altitude.
var showAirspaceNames = []string{"All", "Below 18000 FT", "Below 15000 FT", "Below 12000 FT", "Below 9000 FT"}

var showAirspaceFt = []float64{0, 18000, 15000, 12000, 9000}

// airspaceShown reports whether a's class and floor are shown at map range
// ring (Map Setup Airspace tab).
func (u *Unit) airspaceShown(a *airspace.Airspace, ring float64) bool {
	s := u.mapSet
	if b := s.showBelow; b > 0 && a.Floor.FeetOver(false, airspace.Ground{}) >= showAirspaceFt[b] {
		return false
	}
	g := 5
	switch a.Class {
	case airspace.ClassB, airspace.ClassTMA:
		g = 0
	case airspace.ClassC, airspace.ClassCTA:
		g = 1
	case airspace.ClassA, airspace.ClassD, airspace.ClassCTR:
		g = 2
	case airspace.ClassRestricted, airspace.ClassProhibited, airspace.ClassDanger:
		g = 3
	case airspace.ClassMOA:
		g = 4
	}
	return s.asRng[g] > 0 && ring <= s.asRng[g]
}

func onOff(b bool) string {
	if b {
		return "On"
	}
	return "Off"
}

func (p *mapSetupPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+4, "Map Setup", white, gfx.Body)
	pale := colorRGBA(214, 236, 250)
	c.FillRound(msFrame, 8, pale)
	c.FillRound(image.Rect(msFrame.Min.X+3, msFrame.Min.Y+3, msFrame.Max.X-3, msFrame.Max.Y-3), 8, black)
	for t, tr := range msTabs {
		name := mapSetupTabs[t].name
		ty := tr.Min.Y + (tr.Dy()-gfx.LineH(gfx.Body))/2
		if t == p.tab {
			// the open tab joins the list's frame
			jr := image.Rect(tr.Min.X, tr.Min.Y, msFrame.Min.X+4, tr.Max.Y)
			if t >= 3 {
				jr = image.Rect(msFrame.Max.X-4, tr.Min.Y, tr.Max.X, tr.Max.Y)
			}
			c.FillRound(jr, 6, pale)
			c.TextC(tr.Min.X+tr.Dx()/2, ty, name, black, gfx.Body)
			continue
		}
		c.FillRoundGrad(tr, 6, colorRGBA(170, 196, 220), colorRGBA(84, 110, 140))
		c.TextC(tr.Min.X+tr.Dx()/2, ty, name, colorRGBA(16, 24, 32), gfx.Body)
		t := t
		u.hit(tr, func() { p.tab, p.top = t, 0 })
	}
	items := mapSetupTabs[p.tab].items
	n := len(items) + 1 // and Restore Defaults
	p.top = clamp(p.top, 0, max(0, n-3))
	for row := 0; row < 3 && p.top+row < n; row++ {
		i := p.top + row
		kr := msRow.Add(image.Pt(0, row*msPitch))
		if i == len(items) {
			u.bigKey(c, kr, &softKey{label: "Restore Defaults", fn: func() {
				for _, it := range items {
					if it.reset != nil {
						it.reset(&u.mapSet)
					}
				}
				if p.tab == 0 {
					u.mapOrient = orientTrackUp
				}
			}})
			continue
		}
		it := items[i]
		drawKeyFace(c, kr, false)
		lc, vc := colorT(label), colorT(cyan)
		if it.off {
			lc, vc = dim, colorRGBA(30, 110, 125)
		}
		cx := kr.Min.X + kr.Dx()/2
		c.TextC(cx, kr.Min.Y+3, it.label, lc, gfx.Body)
		drawValueText(c, cx, kr.Min.Y+27, it.value(u), vc)
		if it.ic != iconNone {
			drawIcon(c, it.ic, image.Rect(kr.Min.X+5, kr.Max.Y-22, kr.Min.X+23, kr.Max.Y-4), it.off)
		}
		if !it.off && it.set != nil {
			set := it.set
			u.hit(kr, func() { set(u) })
		}
	}
	// scroll bar inside the frame
	track := image.Rect(msRow.Max.X+3, msRow.Min.Y, msRow.Max.X+6, msRow.Min.Y+3*msPitch-6)
	c.Fill(track, colorRGBA(60, 70, 80))
	h := max(8, track.Dy()*3/n)
	y := track.Min.Y + (track.Dy()-h)*p.top/max(1, n-3)
	c.Fill(image.Rect(track.Min.X, y, track.Max.X, y+h), label)
}
