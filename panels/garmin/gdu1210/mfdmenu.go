package gdu1210

import (
	"image"
	"image/color"
	"strconv"

	"github.com/irai/fshub/gns/gfx"
)

// The MFD page menus (the Menu key at the foot of a page), as the TXi
// trainer shows them (PG section 5):
//
//	Map Menu      Map View (Map 1..3), Map Detail, Map Setup; the Overlays
//	              TOPO, Terrain, Airways, Airspaces, Charts, Traffic,
//	              Radar, NEXRAD
//	Map Setup     tabs Map, Aviation, Land, Traffic and Weather, each a
//	              list of keys five rows high that Up and Down scroll
//	Terrain Menu  View 360° or Arc, the Flight Plan and Legend layers,
//	              Test TAWS and TAWS Inhibit
//	Engine Menu   Fuel Computer, Engine & Flight Hours, Zero Fuel Weight,
//	              Advisories, Engine Temperature (not built: grey)
//
// The Traffic page's Menu key is grey, as on the trainer without traffic
// data. Back closes a pick list, then goes up a menu; Home closes the
// menus and shows the Home page.

// MFD foot keys of a list: Up and Down (trainer), right of Home.
var (
	upKey   = tr(623, 503, 673, 553)
	downKey = tr(677, 503, 729, 553)
)

// mfdBox is the pick list box over the Map Setup list (trainer: Map
// Orientation and Select Range).
var mfdBox = tr(494, 233, 669, 490)

// Map views, detail levels and airway levels (trainer pick lists).
var (
	mapViewNames = []string{"Map 1", "Map 2", "Map 3", "Customize"}
	detailNames  = []string{"Full", "High", "Medium", "Low"}
	airwayNames  = []string{"Off", "Low", "High", "All"}
	orientNames  = []string{"North Up", "Track Up", "Heading Up"}
	// constraints display and chart colours (PG 5-20)
	constraintNames = []string{"Next & Selected", "All", "Selected Only"}
	chartColNames   = []string{"Day", "Night"}
	// setupRanges are the Map Setup range choices. The trainer's list
	// showed 1, 2, 5 and 10 NM first; its settings used 20, 30, 50, 75 and
	// 200 NM.
	setupRanges = []float64{1, 2, 5, 10, 15, 20, 30, 50, 75, 100, 150, 200, 300, 500}
)

// Map Setup tabs.
const (
	tabMap = iota
	tabAviation
	tabLand
	tabTraffic
	tabWeather
)

var setupTabNames = []string{"Map", "Aviation", "Land", "Traffic", "Weather"}

// setupItem is a row of a Map Setup list: an on/off key, a value key, or
// both side by side (trainer).
type setupItem struct {
	tab   int
	label string
	bar   bool // an on/off key
	def   bool
	// kind is the value key: "orient", "range", "display", "chart" open a
	// pick list; "fixed" shows text fshub cannot change (grey); "" none
	kind string
	vdef int    // the default value (an index into its list)
	text string // a "fixed" key's text: "Settings", "60 SEC"...
}

// setupItems are the Map Setup lists, in the trainer's order, with its
// defaults.
var setupItems = []setupItem{
	{tab: tabMap, label: "Map Orientation", kind: "orient"},
	{tab: tabMap, label: "North Up\nAbove", bar: true, kind: "range", vdef: 6},
	{tab: tabMap, label: "Auto\nZoom", bar: true, kind: "fixed", text: "Settings"},
	{tab: tabMap, label: "Track Vector", bar: true, def: true, kind: "fixed", text: "Length\n60 SEC"},
	{tab: tabMap, label: "Fuel Range\nRing", bar: true, def: true, kind: "fixed", text: "Reserve Time\n45 MIN"},
	{tab: tabMap, label: "Selected ALT Range Arc", bar: true},
	{tab: tabMap, label: "Constraints", bar: true, def: true, kind: "display"},
	{tab: tabMap, label: "Enhanced Range Ring", bar: true, def: true},
	{tab: tabMap, label: "LAT / LON Lines", bar: true},
	{tab: tabMap, label: "Field of View", bar: true},
	{tab: tabMap, label: "TOPO Scale", bar: true},
	{tab: tabMap, label: "Chart Color Scheme", kind: "chart"},

	{tab: tabAviation, label: "Airspaces", bar: true, def: true, kind: "fixed", text: "Settings"},
	{tab: tabAviation, label: "TFRs", bar: true, def: true, kind: "fixed", text: "Source\nSiriusXM"},
	{tab: tabAviation, label: "Low Altitude\nAirways", bar: true, def: true, kind: "range", vdef: 7},
	{tab: tabAviation, label: "High Altitude\nAirways", bar: true, kind: "range", vdef: 8},
	{tab: tabAviation, label: "Airports", bar: true, def: true, kind: "fixed", text: "Settings"},
	{tab: tabAviation, label: "Heliports", bar: true, def: true, kind: "range", vdef: 6},
	{tab: tabAviation, label: "VORs", bar: true, def: true, kind: "fixed", text: "Settings"},
	{tab: tabAviation, label: "NDBs", bar: true, def: true, kind: "range", vdef: 2},
	{tab: tabAviation, label: "Intersections", bar: true, def: true, kind: "range", vdef: 2},
	{tab: tabAviation, label: "VRPs", bar: true, def: true, kind: "range", vdef: 2},
	{tab: tabAviation, label: "SafeTaxi", bar: true, def: true, kind: "range", vdef: 0},
	{tab: tabAviation, label: "Runway\nExtensions", bar: true, def: true, kind: "range", vdef: 2},

	{tab: tabLand, label: "Obstacles", bar: true, def: true, kind: "range", vdef: 2},
	{tab: tabLand, label: "Wires", bar: true, def: true, kind: "range", vdef: 0},
	{tab: tabLand, label: "Railroads", bar: true, def: true, kind: "range", vdef: 3},
	{tab: tabLand, label: "Rivers / Lakes", bar: true, def: true, kind: "range", vdef: 5},
	{tab: tabLand, label: "State / Province\nBorders", bar: true, def: true, kind: "range", vdef: 11},
	{tab: tabLand, label: "Roads", bar: true, def: true, kind: "fixed", text: "Settings"},
	{tab: tabLand, label: "Cities", bar: true, def: true, kind: "fixed", text: "Settings"},

	{tab: tabTraffic, label: "Traffic", bar: true, def: true, kind: "range", vdef: 5},
	{tab: tabTraffic, label: "Traffic Type", kind: "fixed", text: "All Traffic"},

	{tab: tabWeather, label: "Stormscope", bar: true, kind: "fixed", text: "Mode\nCell"},
	{tab: tabWeather, label: "Datalink Weather", kind: "fixed", text: "SiriusXM"},
	{tab: tabWeather, label: "NEXRAD", bar: true, kind: "fixed", text: "Source\nComposite"},
	{tab: tabWeather, label: "Lightning", bar: true},
	{tab: tabWeather, label: "Cell Movement", bar: true},
	{tab: tabWeather, label: "METAR", bar: true},
	{tab: tabWeather, label: "Cloud Tops", bar: true},
	{tab: tabWeather, label: "Echo Tops", bar: true},
}

// nSetup is the number of Map Setup items (the settings arrays' size).
const nSetup = 41

func init() {
	if len(setupItems) != nSetup {
		panic("gdu1210: nSetup is not len(setupItems)")
	}
}

// setupIdx returns the index of the Map Setup item with label l.
func setupIdx(l string) int {
	for i, it := range setupItems {
		if it.label == l {
			return i
		}
	}
	panic("gdu1210: no Map Setup item " + l)
}

// Map Setup items the map draws.
var (
	siNorthUpAbove = setupIdx("North Up\nAbove")
	siTrackVector  = setupIdx("Track Vector")
	siAltArc       = setupIdx("Selected ALT Range Arc")
	siAirspaces    = setupIdx("Airspaces")
	siAirports     = setupIdx("Airports")
	siVORs         = setupIdx("VORs")
	siNDBs         = setupIdx("NDBs")
	siIntersection = setupIdx("Intersections")
	siTraffic      = setupIdx("Traffic")
	siConstraints  = setupIdx("Constraints")
	siChartCol     = setupIdx("Chart Color Scheme")
)

// tabItems returns the indices of a tab's items.
func tabItems(tab int) []int {
	var out []int
	for i, it := range setupItems {
		if it.tab == tab {
			out = append(out, i)
		}
	}
	return out
}

// setupLive reports whether fshub uses a Map Setup on/off item: the rest
// are kept but change nothing, and are drawn grey.
func setupLive(i int) bool {
	switch i {
	case siNorthUpAbove, siTrackVector, siAltArc, siAirspaces, siAirports, siVORs, siNDBs, siIntersection, siTraffic:
		return true
	}
	return false
}

// setupRange is item i's range setting in NM.
func (s settings) setupRange(i int) float64 {
	v := s.setupVal[i]
	if v < 0 || v >= len(setupRanges) {
		return setupRanges[0]
	}
	return setupRanges[v]
}

// Map Setup geometry (trainer).
var (
	setupPanel = tr(369, 196, 729, 500)
	setupFrame = tr(492, 224, 673, 495)
)

func setupTabRect(i int) image.Rectangle { return tr(421, 222+i*53, 486, 268+i*53) }

// setupRowRects returns row r's keys: the on/off key and the value key,
// or one wide key (wide).
func setupRowRects(r int) (main, val, wide image.Rectangle) {
	y := 230 + r*53
	return tr(498, y, 596, y+47), tr(602, y, 666, y+47), tr(498, y, 666, y+47)
}

const setupRows = 5

// setupKeys returns the keys of the Map Setup list's visible rows.
func setupKeys(st state) []mkey {
	items := tabItems(st.setupTab)
	var keys []mkey
	for r := 0; r < setupRows && st.setupScroll+r < len(items); r++ {
		i := items[st.setupScroll+r]
		it := setupItems[i]
		main, val, wide := setupRowRects(r)
		live := func(state) bool { return setupLive(i) }
		switch {
		case it.kind == "":
			keys = append(keys, mkey{label: it.label, r: wide, ok: live, on: func(s *settings) *bool { return &s.setupOn[i] }})
		case !it.bar:
			keys = append(keys, setupValueKey(i, it.label, wide))
		default:
			keys = append(keys, mkey{label: it.label, r: main, ok: live, on: func(s *settings) *bool { return &s.setupOn[i] }})
			keys = append(keys, setupValueKey(i, "", val))
		}
	}
	return keys
}

// setupValueKey is item i's value key.
func setupValueKey(i int, label string, r image.Rectangle) mkey {
	it := setupItems[i]
	k := mkey{label: label, r: r}
	switch it.kind {
	case "orient":
		k.val = func(st state) string { return orientNames[orientIndex(st.settings)] }
		k.tap = func(p *Panel, st state) { p.openList(true, "orient", st) }
	case "range":
		k.label = "Range"
		k.val = func(st state) string { return strconv.FormatFloat(st.setupRange(i), 'f', -1, 64) + " NM" }
		k.tap = func(p *Panel, st state) {
			p.toggle(func(s *settings) { s.setupList = i })
			p.openList(true, "range", p.snapshot())
		}
	case "display":
		k.label = "Display"
		k.val = func(st state) string { return constraintNames[st.setupVal[i]] }
		k.tap = func(p *Panel, st state) { p.openList(true, "constraints", st) }
	case "chart":
		k.val = func(st state) string { return chartColNames[st.setupVal[i]] }
		k.tap = func(p *Panel, st state) { p.openList(true, "chartcol", st) }
	case "fixed":
		// a choice fshub has no use for: shown as the trainer showed it
		lines := splitLines(it.text)
		if label == "" && len(lines) == 2 {
			k.label, k.val = lines[0], func(state) string { return lines[1] }
		} else if label == "" {
			k.label = it.text
		} else {
			k.val = func(state) string { return it.text }
		}
		k.ok = never
	}
	return k
}

func splitLines(s string) []string {
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			return []string{s[:i], s[i+1:]}
		}
	}
	return []string{s}
}

// orientIndex is the map orientation's index in orientNames.
func orientIndex(s settings) int {
	switch {
	case s.northUp:
		return 0
	case s.trackUp:
		return 1
	}
	return 2
}

// drawSetup draws Map Setup's tabs and list frame.
func drawSetup(c *gfx.Canvas, st state) {
	for i, name := range setupTabNames {
		r := setupTabRect(i)
		if i == st.setupTab {
			c.FillRound(r, 5, color.RGBA{0xe8, 0xf0, 0xf6, 0xff})
			c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+(r.Dy()-gfx.LineH(body))/2, name, black, body)
			continue
		}
		c.FillRoundGrad(r, 5, color.RGBA{0x9c, 0xac, 0xc0, 0xff}, color.RGBA{0x4c, 0x58, 0x6a, 0xff})
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+(r.Dy()-gfx.LineH(body))/2, name, white, body)
	}
	c.RoundRect(setupFrame, 6, 2, color.RGBA{0xa8, 0xd4, 0xf4, 0xff})
	// the scroll bar's thumb at the frame's right edge
	n := len(tabItems(st.setupTab))
	if n > setupRows {
		h := setupFrame.Dy() - 16
		th := h * setupRows / n
		ty := setupFrame.Min.Y + 8 + (h-th)*st.setupScroll/(n-setupRows)
		c.Fill(image.Rect(setupFrame.Max.X-6, ty, setupFrame.Max.X-3, ty+th), white)
	}
	for _, k := range setupKeys(st) {
		drawMKey(c, k, st)
	}
}

// touchSetup handles touches on Map Setup's tabs and rows.
func touchSetup(p *Panel, pt image.Point, st state) bool {
	for i := range setupTabNames {
		if pt.In(setupTabRect(i)) {
			p.toggle(func(s *settings) { s.setupTab, s.setupScroll = i, 0 })
			return true
		}
	}
	for _, k := range setupKeys(st) {
		if !pt.In(k.r) {
			continue
		}
		if k.avail(st) {
			switch {
			case k.tap != nil:
				k.tap(p, st)
			case k.on != nil:
				on := k.on
				p.toggle(func(s *settings) { b := on(s); *b = !*b })
			}
		}
		return true
	}
	return false
}

// mfdScroll is the Up and Down keys and a swipe: an open pick list
// scrolls a row; the Map Setup list up to four rows, as far as its end
// (trainer).
func (p *Panel) mfdScroll(n int, st state) {
	if st.mm.list != "" {
		p.scrollList(true, n, st)
		return
	}
	if st.mm.menu != "mapsetup" {
		return
	}
	last := max(0, len(tabItems(st.setupTab))-setupRows)
	p.toggle(func(s *settings) { s.setupScroll = max(0, min(last, s.setupScroll+n*(setupRows-1))) })
}

// canScroll reports whether Up (n < 0) or Down (n > 0) does anything.
func canScroll(st state, n int) bool {
	first, total, rows := st.setupScroll, len(tabItems(st.setupTab)), setupRows
	if l := mfdLists[st.mm.list]; l != nil {
		first, total, rows = st.mm.scroll, len(l.opts(st)), listRows(l.box)
	} else if st.mm.menu != "mapsetup" {
		return false
	}
	if n < 0 {
		return first > 0
	}
	return first+rows < total
}

func mfdSubmenu(id string) func(p *Panel, st state) {
	return func(p *Panel, st state) { p.openMenu(true, id) }
}

func mfdPick(id string) func(p *Panel, st state) {
	return func(p *Panel, st state) { p.openList(true, id, st) }
}

// mfdMenus are the MFD page menus by name; each page's first is its
// page name.
var mfdMenus map[string]*menuDef

// mfdLists are the MFD's pick lists.
var mfdLists map[string]*listDef

func init() {
	overlay := func(label string, x, y int, on func(s *settings) *bool) mkey {
		return mkey{label: label, r: tr(x, y, x+110, y+50), on: on}
	}
	noData := func(label string, x, y int) mkey { // overlays fshub has no data for
		return mkey{label: label, r: tr(x, y, x+110, y+50), ok: never, on: func(s *settings) *bool { return new(bool) }}
	}
	mfdMenus = map[string]*menuDef{
		pageMap: {title: "Map Menu", panel: tr(370, 228, 729, 500),
			frames: []mframe{{title: "Overlays", r: tr(483, 252, 725, 495)}},
			pages: [][]mkey{{
				{label: "Map View", r: tr(377, 263, 474, 313), tap: mfdPick("mapview"),
					val: func(st state) string { return mapViewNames[st.mapView] }},
				{label: "Map Detail", r: tr(377, 323, 474, 373), tap: mfdPick("detail"),
					val: func(st state) string { return detailNames[st.mapDetail] }},
				{label: "Map Setup", r: tr(377, 382, 474, 432), tap: mfdSubmenu("mapsetup")},
				overlay("TOPO", 489, 263, func(s *settings) *bool { return &s.mapTopo }),
				overlay("Terrain", 607, 263, func(s *settings) *bool { return &s.mapTerrain }),
				// no airway data in fshub
				{label: "Airways", r: tr(489, 323, 599, 373), ok: never, tap: mfdPick("airways"),
					val: func(st state) string { return airwayNames[st.airways] }},
				overlay("Airspaces", 607, 323, func(s *settings) *bool { return &s.mapAirspace }),
				noData("Charts", 489, 382),
				overlay("Traffic", 607, 382, func(s *settings) *bool { return &s.mapTraffic }),
				noData("Radar", 489, 441),
				noData("NEXRAD", 607, 441),
			}}},
		"mapsetup": {title: "Map Setup", panel: setupPanel, parent: pageMap, draw: drawSetup, touch: touchSetup},
		pageTerr: {title: "Terrain Menu", panel: tr(370, 323, 729, 500),
			frames: []mframe{{title: "View", r: tr(399, 349, 545, 413)}, {title: "Layers", r: tr(559, 349, 701, 413)},
				{title: "TAWS-B", r: tr(478, 420, 624, 486)}},
			pages: [][]mkey{{
				{label: "360°", r: tr(405, 358, 467, 408), lit: func(st state) bool { return !st.terrArc },
					tap: func(p *Panel, st state) { p.toggle(func(s *settings) { s.terrArc = false }) }},
				{label: "Arc", r: tr(473, 358, 539, 408), lit: func(st state) bool { return st.terrArc },
					tap: func(p *Panel, st state) { p.toggle(func(s *settings) { s.terrArc = true }) }},
				{label: "Flight\nPlan", r: tr(563, 358, 627, 408), on: func(s *settings) *bool { return &s.terrPlan }},
				{label: "Legend", r: tr(631, 358, 697, 408), on: func(s *settings) *bool { return &s.terrLegend }},
				{label: "Test\nTAWS", r: tr(482, 428, 546, 480), ok: never},
				{label: "TAWS\nInhibit", r: tr(550, 428, 618, 480), on: func(s *settings) *bool { return &s.tawsInh }},
			}}},
		pageEng: {title: "Engine Menu", panel: tr(370, 256, 729, 500), pages: [][]mkey{{
			{label: "Fuel Computer", r: tr(388, 280, 546, 330), ok: never},
			{label: "Engine & Flight\nHours", r: tr(556, 280, 714, 330), ok: never},
			{label: "Zero Fuel Weight", r: tr(388, 341, 546, 391), ok: never, val: func(state) string { return "_____ LB" }},
			{label: "Advisories", r: tr(556, 341, 714, 391), ok: never},
			{label: "Engine Temperature", r: tr(471, 401, 630, 451), ok: never},
		}}},
	}
	fixed := func(names []string) func(state) []string { return func(state) []string { return names } }
	mfdLists = map[string]*listDef{
		"mapview": {title: "Select a View", box: tr(370, 162, 548, 410), opts: fixed(mapViewNames),
			cur: func(st state) int { return st.mapView },
			ok:  func(st state, i int) bool { return i < 3 }, // Customize is not built
			pick: func(p *Panel, st state, i int) {
				if i < 3 {
					p.toggle(func(s *settings) { s.mapView = i })
				}
			}},
		"detail": {title: "Select Detail Level", box: tr(371, 222, 547, 466), opts: fixed(detailNames),
			cur:  func(st state) int { return st.mapDetail },
			pick: func(p *Panel, st state, i int) { p.toggle(func(s *settings) { s.mapDetail = i }) }},
		"airways": {title: "Select Airway Levels", box: tr(456, 222, 633, 466), opts: fixed(airwayNames),
			cur:  func(st state) int { return st.airways },
			pick: func(p *Panel, st state, i int) { p.toggle(func(s *settings) { s.airways = i }) }},
		"orient": {title: "Map Orientation", box: mfdBox, opts: fixed(orientNames),
			cur: func(st state) int { return orientIndex(st.settings) },
			pick: func(p *Panel, st state, i int) {
				p.toggle(func(s *settings) { s.northUp, s.trackUp = i == 0, i == 1 })
			}},
		"range": {title: "Select Range", box: mfdBox,
			opts: func(state) []string {
				var o []string
				for _, r := range setupRanges {
					o = append(o, strconv.FormatFloat(r, 'f', -1, 64)+" NM")
				}
				return o
			},
			cur: func(st state) int { return st.setupVal[st.setupList] },
			pick: func(p *Panel, st state, i int) {
				p.toggle(func(s *settings) { s.setupVal[st.setupList] = i })
			}},
		"constraints": {title: "Display", box: mfdBox, opts: fixed(constraintNames),
			cur:  func(st state) int { return st.setupVal[siConstraints] },
			pick: func(p *Panel, st state, i int) { p.toggle(func(s *settings) { s.setupVal[siConstraints] = i }) }},
		"chartcol": {title: "Chart Color Scheme", box: mfdBox, opts: fixed(chartColNames),
			cur:  func(st state) int { return st.setupVal[siChartCol] },
			pick: func(p *Panel, st state, i int) { p.toggle(func(s *settings) { s.setupVal[siChartCol] = i }) }},
	}
}

// pageHasMenu reports whether page has a Menu key, and whether it is
// available (the Traffic page's is grey, as on the trainer without data).
func pageHasMenu(page string) (shown, ok bool) {
	switch page {
	case pageMap, pageTerr, pageEng:
		return true, true
	case pageTrfc:
		return true, false
	}
	return false, false
}

// drawMFDMenus draws the open MFD menu and pick list.
func drawMFDMenus(c *gfx.Canvas, st state) {
	if st.mm.menu != "" {
		drawMenuDef(c, mfdMenus, st.mm.menu, st.mm.page, st)
	}
	if l := mfdLists[st.mm.list]; l != nil {
		if d := mfdMenus[st.mm.menu]; d != nil {
			c.FillRound(d.panel, 8, dimCol) // the menu behind is dimmed (trainer)
		}
		drawList(c, l, st.mm.scroll, st)
	}
}
