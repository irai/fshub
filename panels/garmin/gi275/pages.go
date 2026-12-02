package gi275

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
	"github.com/irai/fshub/panels/navbus"
)

// Pages and configurations (GI 275 PG 1.4, Normal Operation). The Large
// knob turns through the pages: clockwise to the right, counter-clockwise
// to the left. The page bar at the top shows the page's name and where
// it is in the ring for a few seconds after a turn.

// The pages fshub builds. The weather, Stormscope, radar altimeter and
// transponder pages need equipment no simulator reports, so they are not
// built.
const (
	pageADI     = "ADI"
	pageHSI     = "HSI"
	pageCDI     = "CDI"
	pageHSIMap  = "HSI Map"
	pageMap     = "Map"
	pageTraffic = "Traffic"
	pageTerrain = "Terrain"
	pageData    = "MFD Data"
	pageEIS     = "Main EIS"
	pageCHTEGT  = "CHT/EGT"
	pageFuel    = "Fuel"
)

// allPages are a standby ADI / MFD's pages, in the guide's order.
var allPages = []string{pageADI, pageCDI, pageHSI, pageHSIMap, pageTraffic, pageTerrain, pageMap, pageData,
	pageEIS, pageCHTEGT, pageFuel}

// Unit configurations.
const (
	unitPrimaryADI = "primary-adi" // the ADI page only
	unitPrimaryHSI = "primary-hsi" // HSI and HSI Map
	unitStandbyHSI = "standby-hsi" // HSI and HSI Map, and the ADI as a backup
	unitStandby    = "standby"     // the standby ADI / MFD: every page
)

// rolePrimaryADI is the bus role of a unit configured as the primary ADI.
// A standby unit watches for it to revert (reverted).
const rolePrimaryADI = "adi.primary"

// unitFrom reads the unit option. "primary" and "secondary" are the
// usual pair: the primary ADI and the standby ADI / MFD beside it.
func unitFrom(s string) string {
	switch strings.ToLower(s) {
	case "primary", "primary-adi", "adi":
		return unitPrimaryADI
	case "primary-hsi", "hsi":
		return unitPrimaryHSI
	case "standby-hsi":
		return unitStandbyHSI
	}
	return unitStandby
}

// unitPages are a configuration's pages.
func unitPages(unit string) []string {
	switch unit {
	case unitPrimaryADI:
		return []string{pageADI}
	case unitPrimaryHSI:
		return []string{pageHSI, pageHSIMap}
	case unitStandbyHSI:
		return []string{pageHSI, pageHSIMap, pageADI}
	}
	return allPages
}

// pagesFrom picks the listed pages that the configuration has, in the
// list's order. A list naming none of them leaves the configuration's.
func pagesFrom(s string, have []string) []string {
	var out []string
	for _, n := range strings.Split(s, ",") {
		n = strings.TrimSpace(n)
		for _, pg := range have {
			if strings.EqualFold(pg, n) && !slices.Contains(out, pg) {
				out = append(out, pg)
			}
		}
	}
	if len(out) == 0 {
		return have
	}
	return out
}

// pageBarFor is how long the page bar shows after a page change. The
// guide does not give it; three seconds reads well.
const pageBarFor = 3 * time.Second

// rapidTurn is how many detents in one turn of the Large knob count as a
// rapid counter-clockwise turn: straight to the ADI page.
const rapidTurn = 3

// stepPage is a turn of the Large knob with the menu closed.
func (p *Panel) stepPage(st state, n int) {
	if st.reverted() {
		return // reversionary: the ADI only
	}
	pages := p.in.pages
	if len(pages) == 0 {
		return
	}
	next := st.page
	switch {
	case n <= -rapidTurn && slices.Contains(pages, pageADI):
		next = pageADI
	default:
		i := max(0, slices.Index(pages, st.page))
		next = pages[((i+n)%len(pages)+len(pages))%len(pages)]
	}
	p.mu.Lock()
	p.set.page, p.set.pageAt, p.set.knob = next, p.now(), ""
	p.mu.Unlock()
}

// goPage shows a page, from a touch (an alert banner, an engine gauge).
func (p *Panel) goPage(page string) {
	if !slices.Contains(p.in.pages, page) {
		return
	}
	p.mu.Lock()
	p.set.page, p.set.pageAt, p.set.knob = page, p.now(), ""
	p.mu.Unlock()
}

// shown is the page on the screen: the ADI while the unit is reverted.
func (st state) shown() string {
	if st.reverted() {
		return pageADI
	}
	return st.page
}

// reverted reports whether a standby unit behaves as the primary ADI: it
// saw a unit configured as the primary ADI on the bus and that unit has
// gone (GI 275 PG 1.4, Reversionary Operation).
func (st state) reverted() bool { return st.primaryLost }

// watchPrimary follows the primary ADI on the bus for a standby unit.
type watchPrimary struct {
	seen bool
}

// lost reports whether the primary ADI, once seen, is gone.
func (w *watchPrimary) lost(d bus.Directory) bool {
	if d == nil {
		return false
	}
	if len(d.ByRole(rolePrimaryADI)) > 0 {
		w.seen = true
		return false
	}
	return w.seen
}

// Knob functions: what the Small knob sets.
const (
	knobBaro  = "BARO"
	knobHdg   = "HDG"
	knobAlt   = "ALT"
	knobSpd   = "SPD"
	knobCrs   = "CRS"
	knobRange = "RANGE"
)

// knobFor is how long a touch button keeps the Small knob. The guide
// does not give it; ten seconds, then the page's own use returns.
const knobFor = 10 * time.Second

// knob is what the Small knob sets now: the function a touch button
// picked, or the page's own.
func (st state) knobFn() string {
	if st.knob != "" && st.now.Sub(st.knobAt) < knobFor {
		return st.knob
	}
	switch st.shown() {
	case pageADI:
		return knobBaro
	case pageHSI:
		return knobHdg
	case pageCDI:
		return knobCrs
	case pageHSIMap, pageMap, pageTraffic, pageTerrain:
		return knobRange
	}
	return ""
}

// pick gives the Small knob to f, as a touch on its button does. A touch
// on the button that has it gives it back.
func (p *Panel) pick(st state, f string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if st.knobFn() == f && st.knob == f {
		p.set.knob = ""
		return
	}
	p.set.knob, p.set.knobAt = f, p.now()
}

// turn is a turn of the Small knob with the menu closed.
func (p *Panel) turn(st state, n int) {
	f := st.knobFn()
	if f != "" && f == st.knob {
		p.mu.Lock()
		p.set.knobAt = p.now() // a turn keeps the knob
		p.mu.Unlock()
	}
	switch f {
	case knobBaro:
		p.turnBaro(st, n)
		p.mu.Lock()
		p.menu.entry = "" // the knob's setting replaces what was typed
		p.mu.Unlock()
	case knobHdg:
		p.simInc("HEADING_BUG", 0, float64(n))
	case knobAlt:
		p.simInc("AP_ALTITUDE", 0, float64(n)) // 100 ft per detent
	case knobSpd:
		cur := st.selIAS
		if cur <= 0 && st.airOK {
			cur = math.Round(float64(st.air.IAS))
		}
		v := math.Max(0, cur+float64(n))
		p.setPending("IAS", v)
		p.simSet("AP_AIRSPEED", 0, v)
	case knobCrs:
		p.turnCRS(st, n)
	case knobRange:
		p.turnRange(st, n)
	}
}

// push is a push of the Small knob with the menu closed: the function
// syncs. HDG to the heading, ALT to the altitude, SPD to the airspeed,
// CRS centres the needle on a VOR, BARO switches STD BARO.
func (p *Panel) push(st state) {
	switch st.knobFn() {
	case knobBaro:
		p.pushBaro(st)
	case knobHdg:
		if hdg, _, ok := st.heading(); ok {
			p.simSet("HEADING_BUG", 0, math.Round(hdg))
		}
	case knobAlt:
		if st.airOK {
			p.simSet("AP_ALTITUDE", 0, math.Round(float64(st.air.AltIndFt)/100)*100)
		}
	case knobSpd:
		if st.airOK {
			v := math.Round(float64(st.air.IAS))
			p.setPending("IAS", v)
			p.simSet("AP_AIRSPEED", 0, v)
		}
	case knobCrs:
		if st.cdi.OK && st.cdi.VLOC && st.cdi.BrgOK {
			v := math.Round(st.cdi.Brg)
			p.setPending("CRS", v)
			p.simSet("NAV_OBS", 1, v)
		}
	case knobRange:
		if st.panN != 0 || st.panE != 0 {
			p.edit(func(s *settings) { s.panN, s.panE = 0, 0 }) // back over the aircraft
		}
	}
}

// turnCRS steps the course: on VLOC the selected course, on GPS (whose
// course is automatic) NAV 1's OBS, ready for VLOC.
func (p *Panel) turnCRS(st state, n int) {
	cur, ok := st.cdi.Crs, st.cdi.OK
	if !st.cdi.VLOC {
		cur, ok = st.cdi.Preset, st.cdi.PresetOK
	}
	if !st.cdi.OK && st.navOK {
		cur, ok = st.nav.Crs, true // no CDI source: the NAV receiver's
	}
	if !ok {
		return
	}
	v := efis.NormDeg(math.Round(cur) + float64(n))
	p.setPending("CRS", v)
	p.simSet("NAV_OBS", 1, v)
}

// Ranges, NM. The map's are the shared ones; the guide does not list the
// traffic and terrain pages' ranges, so these are the usual steps.
var (
	trafficRanges = []float64{2, 6, 12, 24}
	terrainRanges = []float64{1, 2, 5, 10, 20, 50, 100}
)

// turnRange steps the page's range: clockwise zooms in.
func (p *Panel) turnRange(st state, n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := &p.set
	switch st.shown() {
	case pageHSIMap:
		s.hsiRange = efis.StepRange(efis.MapRanges, s.hsiRange, -n)
	case pageMap:
		s.mapRange = efis.StepRange(efis.MapRanges, s.mapRange, -n)
	case pageTraffic:
		s.trfcRange = efis.StepRange(trafficRanges, s.trfcRange, -n)
	case pageTerrain:
		s.terrRange = efis.StepRange(terrainRanges, s.terrRange, -n)
	}
}

// cycleCDI selects the next CDI source: each navigator's GPS, then VLOC
// (the CDI button). The sim panel keeps the choice (NAV_SOURCE_SELECT),
// so every display shows the same.
func (p *Panel) cycleCDI(st state) {
	p.mu.Lock()
	port := p.port
	p.mu.Unlock()
	if port == nil {
		return
	}
	srcs := navbus.NavSources(port.Directory())
	type opt struct {
		addr bus.Addr
		vloc bool
	}
	var opts []opt
	for _, s := range srcs {
		opts = append(opts, opt{s.Addr, false})
	}
	if len(srcs) > 0 {
		opts = append(opts, opt{srcs[0].Addr, true})
	}
	if len(opts) == 0 {
		return
	}
	next := 0
	for i, o := range opts {
		if st.cdi.OK && o.addr == st.cdi.Src && o.vloc == st.cdi.VLOC {
			next = (i + 1) % len(opts)
		}
	}
	o := opts[next]
	p.send(bus.ToRole("sim"), labels.CmdNavSourceSelect, labels.NavSourceSelectCmd{HSI: 1, Src: uint8(o.addr), VLOC: o.vloc}.Append(nil))
}

// button is a touch button on a page: its rectangle, what it shows and
// what a touch does.
type button struct {
	r     image.Rectangle
	label string
	value func(st state) (string, color.Color)
	knob  string // the knob function it picks, or ""
	tap   func(p *Panel, st state)
}

// The buttons at the foot of the HSI, CDI and HSI Map pages.
var (
	footLeft  = image.Rect(108, 404, 190, 444)
	footMid   = image.Rect(199, 404, 281, 444)
	footRight = image.Rect(290, 404, 372, 444)
)

func hdgValue(st state) (string, color.Color) {
	if !st.apOK {
		return "---°", cyan
	}
	return efis.Deg3(float64(st.ap.HeadingLock)), cyan
}

func crsValue(st state) (string, color.Color) {
	switch {
	case st.cdi.OK:
		return efis.Deg3(st.cdi.Crs), efis.NavColour(st.cdi)
	case st.navOK:
		return efis.Deg3(st.nav.Crs), green
	}
	return "---°", grey
}

func cdiValue(st state) (string, color.Color) {
	if !st.cdi.OK {
		return "----", grey
	}
	return st.cdi.Name, efis.NavColour(st.cdi)
}

func rangeValue(nm float64) func(state) (string, color.Color) {
	return func(state) (string, color.Color) { return efis.RangeText(nm), white }
}

var (
	hdgButton = button{r: footLeft, label: "HDG", value: hdgValue, knob: knobHdg}
	cdiButton = button{r: footMid, label: "CDI", value: cdiValue, tap: func(p *Panel, st state) { p.cycleCDI(st) }}
	crsButton = button{r: footRight, label: "CRS", value: crsValue, knob: knobCrs}
)

// pageButtons are the touch buttons of the page shown.
func pageButtons(st state) []button {
	l := layoutFor(st.in)
	switch st.shown() {
	case pageADI:
		if st.unusual() {
			return nil
		}
		bs := []button{
			{r: l.spdBug, label: "SPD", value: func(st state) (string, color.Color) {
				if st.selIAS <= 0 {
					return "---", cyan
				}
				return efis.Itoa(st.selIAS, 1), cyan
			}, knob: knobSpd},
			{r: l.altBug, label: "ALT", value: func(st state) (string, color.Color) {
				if !st.apOK {
					return "-----", cyan
				}
				return efis.Itoa(float64(st.ap.AltitudeTarget), 1), cyan
			}, knob: knobAlt},
		}
		if st.in.heading {
			bs = append(bs, button{r: l.hdgBug, label: "HDG", value: hdgValue, knob: knobHdg})
		}
		return bs
	case pageHSI, pageHSIMap:
		return []button{hdgButton, cdiButton, crsButton}
	case pageCDI:
		return []button{cdiButton, {r: footRight, label: "CRS", value: crsValue, knob: knobCrs}}
	case pageMap:
		return []button{{r: footMid, label: "Range", value: rangeValue(st.mapRange), knob: knobRange}}
	case pageTraffic:
		return []button{{r: footMid, label: "Range", value: rangeValue(st.trfcRange), knob: knobRange}}
	case pageTerrain:
		return []button{{r: footMid, label: "Range", value: rangeValue(st.terrRange), knob: knobRange}}
	}
	return nil
}

// drawButtons draws the page's touch buttons; the one that has the Small
// knob has a cyan rim.
func drawButtons(c *gfx.Canvas, st state) {
	f := st.knobFn()
	for _, b := range pageButtons(st) {
		v, col := "", color.Color(white)
		if b.value != nil {
			v, col = b.value(st)
		}
		c.FillRound(b.r, 5, color.RGBA{0x10, 0x14, 0x1a, 0xe8})
		if b.knob != "" && b.knob == f && (st.knob == f || st.shown() != pageADI) {
			c.RoundRect(b.r, 5, 2, cyan)
		} else {
			c.RoundRect(b.r, 5, 1, color.RGBA{0x62, 0x6f, 0x7b, 0xff})
		}
		if b.r.Dy() < 34 {
			// a short button: the label and the value on one line
			c.Text(b.r.Min.X+5, b.r.Min.Y+(b.r.Dy()-gfx.LineH(small))/2, b.label, grey, small)
			c.TextR(b.r.Max.X-5, b.r.Min.Y+(b.r.Dy()-gfx.LineH(body))/2, v, col, body)
			continue
		}
		c.TextC(b.r.Min.X+b.r.Dx()/2, b.r.Min.Y+1, b.label, grey, small)
		c.TextC(b.r.Min.X+b.r.Dx()/2, b.r.Max.Y-gfx.LineH(body)-2, v, col, body)
	}
}

// touchButtons handles a touch on a page button; false when none is
// there.
func (p *Panel) touchButtons(st state, pt image.Point) bool {
	for _, b := range pageButtons(st) {
		if !pt.In(b.r.Inset(-4)) {
			continue
		}
		switch {
		case b.tap != nil:
			b.tap(p, st)
		case b.knob != "":
			p.pick(st, b.knob)
		}
		return true
	}
	return false
}

// drawPageBar draws the page bar after a page change: the page's name
// and a dot for each page, the page shown filled.
func drawPageBar(c *gfx.Canvas, st state) {
	if st.pageAt.IsZero() || st.now.Sub(st.pageAt) >= pageBarFor || len(st.in.pages) < 2 {
		return
	}
	bar := image.Rect(cx-118, 14, cx+118, 72)
	c.FillRound(bar, 8, color.RGBA{0x10, 0x14, 0x1a, 0xff})
	c.RoundRect(bar, 8, 1, grey)
	c.TextC(cx, bar.Min.Y+4, st.shown(), white, mid)
	n := len(st.in.pages)
	gap := min(16, 200/n)
	x0 := cx - (n-1)*gap/2
	for i, pg := range st.in.pages {
		x := x0 + i*gap
		if pg == st.shown() {
			c.Disc(x, bar.Max.Y-12, 5, white)
		} else {
			c.Ring(x, bar.Max.Y-12, 4, 1, grey)
		}
	}
}

// alertBanner is where a traffic or terrain alert shows on the other
// pages; a touch on it goes to the page.
var alertBanner = image.Rect(cx-80, 78, cx+80, 106)

// alert is the alert to show on the page shown, if any: terrain before
// traffic.
func (st state) alert() (text string, col color.Color, page string, ok bool) {
	switch {
	case st.terrLevel == efis.TerrainWarning && st.shown() != pageTerrain:
		return "TERRAIN", red, pageTerrain, true
	case st.terrLevel == efis.TerrainCaution && st.shown() != pageTerrain:
		return "TERRAIN", yellow, pageTerrain, true
	case st.tas > 0 && st.shown() != pageTraffic:
		return "TRAFFIC", yellow, pageTraffic, true
	}
	return "", nil, "", false
}

// drawAlert draws the alert banner. On a standby unit with the page it
// is a pop-up that leads to it; elsewhere the "TER" or "TFC"
// annunciation (GI 275 PG section 4, Terrain and Traffic Alerts).
func drawAlert(c *gfx.Canvas, st state) {
	text, col, page, ok := st.alert()
	if !ok {
		return
	}
	if !slices.Contains(st.in.pages, page) || st.reverted() {
		text = map[string]string{pageTerrain: "TER", pageTraffic: "TFC"}[page]
	}
	r := alertBanner
	fg, bg := color.Color(black), col
	if st.now.UnixMilli()%1000 >= 500 {
		fg, bg = col, color.Color(black)
	}
	c.FillRound(r, 5, bg)
	c.RoundRect(r, 5, 2, col)
	c.TextC(cx, r.Min.Y+(r.Dy()-gfx.LineH(body))/2, text, fg, body)
}
