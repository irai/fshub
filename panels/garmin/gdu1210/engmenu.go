package gdu1210

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The Engine page's menu and its pages (PG 9-38 to 9-101), laid out as the
// TXi trainer shows them:
//
//	Fuel Computer        EST Fuel Remaining (a keypad with Sync From
//	                     Gauges), Calibrate FFLOW, and a table: Total Fuel
//	                     Quantity, Fuel Used, Range, Endurance, Fuel at DEST,
//	                     Endurance at DEST, Efficiency, EST Current Weight,
//	                     EST Weight at DEST; its Setup: Full and Tab
//	                     Capacity, Fuel Computer Sync, Aircraft Weight
//	Engine & Flight      Hobbs, Flight and Tach hours
//	Hours
//	Zero Fuel Weight     a keypad (needs Aircraft Weight enabled)
//	Advisories           limits that raise an advisory: High CHT, Low and
//	                     High Oil TEMP, Low and High BAT Voltage, CHT
//	                     Cooling Rate, EGT DIFF; each on/off with a value
//	Engine Temperature   Reset Lean (with a confirmation), Reset Normalize,
//	                     Display Detail, Lean Assist Alerts (two alerts,
//	                     degrees from peak, rich or lean of peak), Lean
//	                     Source, FF Peak
//
// The fuel computer works as PG 9-83 describes: it starts from the pilot's
// estimate of the fuel on board and takes off what the fuel flow burns;
// range and endurance use the ground speed, and the destination values the
// distance along the active flight plan.

// lbPerGal is the weight of a gallon of avgas.
const lbPerGal = 6.0

// advItem is an engine advisory (PG 9-100) with the trainer's default.
type advItem struct {
	name, unit string
	def        float64
	dp         int
}

var advItems = []advItem{
	{"High CHT", "°F", 390, 0}, {"Low Oil TEMP", "°F", 75, 0}, {"High Oil TEMP", "°F", 200, 0},
	{"Low BAT Voltage", "V", 12.0, 1}, {"High BAT Voltage", "V", 15.0, 1},
	{"CHT Cooling Rate", "°F/MIN", 180, 0}, {"EGT DIFF", "°F", 180, 0},
}

const (
	advHighCHT = iota
	advLowOil
	advHighOil
	advLowBat
	advHighBat
	advCHTRate
	advEGTDiff
	nAdv
)

// advMessages are the advisory texts.
var advMessages = []string{"HIGH CHT", "LOW OIL TEMP", "HIGH OIL TEMP", "LOW BAT VOLTAGE", "HIGH BAT VOLTAGE", "CHT COOLING RATE", "EGT DIFF"}

// advAvailable reports whether fshub has the data for advisory i: EGT DIFF
// needs every cylinder's EGT, and fshub has one.
func advAvailable(i int) bool { return i != advEGTDiff }

var (
	leanSrcNames = []string{"Primary EGT", "EGT - First Peak", "EGT - All Peaks"}
)

// engineComp is what the engine pages work out over time: the fuel
// computer, the hours, the CHT cooling rate, the lean alerts and the
// advisories the pilot has acknowledged.
type engineComp struct {
	est, used           float64 // gallons
	at                  time.Time
	hobbs, flight, tach float64 // hours
	chtPrev, chtRate    float64 // °F; °F per minute of cooling
	chtAt               time.Time
	peakFF              float64 // fuel flow at the EGT peak (lean assist)
	leanTxt             string  // a lean alert's delta, shown for 5 s
	leanAt              time.Time
	leanFired           [2]bool
	advAck              [nAdv]bool
}

// fuelView is the fuel computer's output; NaN is unknown.
type fuelView struct {
	est, used, total             float64 // gallons
	rangeNM, endurH              float64
	atDest, endurDest, efficient float64 // gallons, hours, NM per gallon
	curWt, destWt                float64 // pounds
}

// updateEngine advances the fuel computer, the hours, the CHT cooling
// rate, the lean alerts and the advisories, and copies them to st. It is
// called with p.mu held.
func (p *Panel) updateEngine(st *state) {
	e := &p.engc
	now := st.now
	dt := 0.0
	if !e.at.IsZero() {
		dt = math.Min(5, now.Sub(e.at).Seconds()) // a stalled display does not burn fuel
	}
	e.at = now
	eng := unknownEngine()
	if st.engOK {
		eng = st.eng[0]
	}
	if dt > 0 && !math.IsNaN(eng.FFGPH) && eng.FFGPH > 0 {
		burn := eng.FFGPH * dt / 3600
		e.est, e.used = math.Max(0, e.est-burn), e.used+burn
	}
	if dt > 0 && !math.IsNaN(eng.RPM) && eng.RPM > 100 {
		e.hobbs += dt / 3600
		e.tach += dt / 3600 * eng.RPM / tachRPM(st.profile)
		if st.airOK && st.air.IAS > 50 {
			e.flight += dt / 3600
		}
	}
	// CHT cooling rate, sampled every 10 s
	if !math.IsNaN(eng.CHTF) {
		if e.chtAt.IsZero() {
			e.chtPrev, e.chtAt = eng.CHTF, now
		} else if m := now.Sub(e.chtAt).Minutes(); m >= 10.0/60 {
			e.chtRate = (e.chtPrev - eng.CHTF) / m
			e.chtPrev, e.chtAt = eng.CHTF, now
		}
	}
	// lean assist alerts (PG 9-39): degrees below the peak on the rich or
	// lean side, told apart by the fuel flow at the peak
	if st.leanOn && !math.IsNaN(eng.EGTF) {
		if eng.EGTF >= p.lean.peak-0.5 && !math.IsNaN(eng.FFGPH) {
			e.peakFF = eng.FFGPH
		}
		delta := p.lean.peak - eng.EGTF
		rich := !math.IsNaN(eng.FFGPH) && eng.FFGPH > e.peakFF
		for i := 0; i < 2; i++ {
			deg := p.set.leanAlertDeg[i]
			switch {
			case !p.set.leanAlertOn[i] || deg <= 0 || !p.lean.peaked:
			case delta < deg-5:
				e.leanFired[i] = false
			case delta >= deg && rich != p.set.leanAlertLOP[i] && !e.leanFired[i]:
				e.leanFired[i] = true
				side := "ROP"
				if p.set.leanAlertLOP[i] {
					side = "LOP"
				}
				e.leanTxt, e.leanAt = fmt.Sprintf("%.0f°F %s", delta, side), now
			}
		}
	}
	// advisories: an acknowledged one comes back when it clears and
	// recurs
	for i := 0; i < nAdv; i++ {
		if !advExceeded(st, e, i, p.set.advVal[i]) || !p.set.advOn[i] {
			e.advAck[i] = false
			st.advTrig[i] = false
			continue
		}
		st.advTrig[i] = true
	}
	st.advAck = e.advAck
	st.hobbs, st.flightH, st.tachH = e.hobbs, e.flight, e.tach
	if now.Sub(e.leanAt) < 5*time.Second {
		st.leanTxt = e.leanTxt
	}
	st.fuel = fuelOf(*st, e.est, e.used)
}

// tachRPM is the RPM at which the tach counts real time: the top of the
// green arc.
func tachRPM(pr profile) float64 {
	top := 0.0
	for _, b := range pr.RPMRange.Bands {
		if b.Col == green {
			top = math.Max(top, b.To)
		}
	}
	if top <= 0 {
		return 2400
	}
	return top
}

// advExceeded reports whether advisory i's reading is past its limit.
func advExceeded(st *state, e *engineComp, i int, limit float64) bool {
	eng := unknownEngine()
	if st.engOK {
		eng = st.eng[0]
	}
	gt := func(v float64) bool { return !math.IsNaN(v) && v > limit }
	lt := func(v float64) bool { return !math.IsNaN(v) && v < limit }
	volts := math.NaN()
	if st.afrOK {
		volts = float64(st.afr.BusVolts)
	}
	switch i {
	case advHighCHT:
		return gt(eng.CHTF)
	case advLowOil:
		return lt(eng.OilF)
	case advHighOil:
		return gt(eng.OilF)
	case advLowBat:
		return volts > 0 && lt(volts)
	case advHighBat:
		return gt(volts)
	case advCHTRate:
		return gt(e.chtRate)
	}
	return false
}

// fuelOf works out the fuel computer's values (PG 9-83).
func fuelOf(st state, est, used float64) fuelView {
	n := math.NaN()
	f := fuelView{est: est, used: used, total: n, rangeNM: n, endurH: n, atDest: n, endurDest: n, efficient: n, curWt: n, destWt: n}
	if st.afrOK {
		t := 0.0
		for _, tk := range st.profile.Tanks {
			t += efis.TankGal(st.afr, tk.Which)
		}
		f.total = t
	}
	ff := n
	if st.engOK {
		ff = st.eng[0].FFGPH
	}
	gs := n
	if st.gpsOK && st.gps.GSKt >= 30 {
		gs = float64(st.gps.GSKt)
	}
	if ff > 0.5 {
		f.endurH = est / ff
		if !math.IsNaN(gs) {
			f.rangeNM, f.efficient = f.endurH*gs, gs/ff
			if d, ok := destDistNM(st); ok {
				f.atDest = est - ff*d/gs
				f.endurDest = f.atDest / ff
			}
		}
	}
	if st.acWeight && st.zfw > 0 {
		f.curWt = st.zfw + est*lbPerGal
		if !math.IsNaN(f.atDest) {
			f.destWt = st.zfw + f.atDest*lbPerGal
		}
	}
	return f
}

// destDistNM is the distance to the flight plan's destination along the
// plan: to the active waypoint, then the legs after it.
func destDistNM(st state) (float64, bool) {
	if !st.hasPlan || !st.gpsOK {
		return 0, false
	}
	legs := planLegs(st.plan)
	if len(legs) == 0 {
		return 0, false
	}
	here := geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}
	i := activeIndex(st)
	if i < 0 {
		if st.plan.Direct != nil {
			d := st.plan.Direct
			return geo.Distance(here, geo.LatLon{Lat: d.Lat, Lon: d.Lon}), true
		}
		i = 0
	}
	d := 0.0
	prev := here
	for _, w := range legs[i:] {
		p := geo.LatLon{Lat: w.Lat, Lon: w.Lon}
		d += geo.Distance(prev, p)
		prev = p
	}
	return d, true
}

// Value formats of the fuel computer (trainer): whole gallons, endurance
// as hours+minutes, dashes when unknown.
func galText(v float64) string {
	if math.IsNaN(v) {
		return "____"
	}
	return strconv.Itoa(int(math.Round(v))) + " GAL"
}

func hoursText(h float64) string {
	if math.IsNaN(h) || h < 0 {
		return "____"
	}
	m := int(h * 60)
	return fmt.Sprintf("%d+%02d", m/60, m%60)
}

func numText(v float64, unit string) string {
	if math.IsNaN(v) {
		return "____"
	}
	return strconv.Itoa(int(math.Round(v))) + " " + unit
}

// fuelRows are the Fuel Computer table's rows (trainer order).
var fuelRows = []struct {
	label string
	val   func(f fuelView) string
}{
	{"Total Fuel Quantity", func(f fuelView) string { return galText(f.total) }},
	{"Fuel Used", func(f fuelView) string { return galText(f.used) }},
	{"Range", func(f fuelView) string { return numText(f.rangeNM, "NM") }},
	{"Endurance (HH+MM)", func(f fuelView) string { return hoursText(f.endurH) }},
	{"Fuel at DEST", func(f fuelView) string { return galText(f.atDest) }},
	{"Endurance at DEST", func(f fuelView) string { return hoursText(f.endurDest) }},
	{"Efficiency", func(f fuelView) string {
		if math.IsNaN(f.efficient) {
			return "____"
		}
		return strconv.FormatFloat(f.efficient, 'f', 1, 64) + " NM/GAL"
	}},
	{"EST Current Weight", func(f fuelView) string { return numText(f.curWt, "LB") }},
	{"EST Weight at DEST", func(f fuelView) string { return numText(f.destWt, "LB") }},
}

const fuelRowsShown = 6

// Engine page geometry (trainer screen pixels, scaled).
var (
	engPanel    = tr(370, 256, 729, 500)
	fuelEstKey  = tr(391, 276, 547, 322)
	fuelCalKey  = tr(555, 276, 711, 322)
	setupKey    = mapMenuKey // the Setup key takes the Menu key's place
	enterKey    = tr(651, 503, 717, 553)
	advKey      = tr(494, 503, 546, 553)
	confirmBox  = tr(400, 125, 698, 377)
	confirmOK   = tr(502, 299, 596, 349)
	mkpValueBox = tr(379, 285, 489, 309)
	mkpBksp     = tr(383, 313, 489, 355)
	mkpSyncKey  = tr(383, 410, 489, 460)
)

// tableRow is row r of a page table that starts at top with rows h high
// every pitch.
func tableRow(top, h, pitch, r int) image.Rectangle {
	return tr(374, top+r*pitch, 722, top+r*pitch+h)
}

// drawTableRow draws a framed row: the label on the left, a divider, the
// value right-aligned (trainer).
func drawTableRow(c *gfx.Canvas, r image.Rectangle, label, val string, size int, divX int) {
	c.RoundRect(r, 4, 1, frameCol)
	y := r.Min.Y + (r.Dy()-gfx.LineH(body))/2
	c.Text(r.Min.X+8, y, label, white, body)
	c.VLine(divX, r.Min.Y+5, r.Max.Y-5, frameCol)
	num, unit := val, ""
	if i := strings.LastIndexByte(val, ' '); i > 0 {
		num, unit = val[:i], val[i+1:]
	}
	x := r.Max.X - 8
	if unit != "" {
		x -= gfx.TextW(unit, small)
		c.Text(x, r.Min.Y+(r.Dy()+gfx.LineH(size))/2-gfx.LineH(small)-1, unit, white, small)
		x -= 3
	}
	c.TextR(x, r.Min.Y+(r.Dy()-gfx.LineH(size))/2, num, white, size)
}

// drawFuelTable draws the Fuel Computer's table (the rows scroll).
func drawFuelTable(c *gfx.Canvas, st state) {
	frame := tr(372, 333, 726, 499)
	c.RoundRect(frame, 5, 1, frameCol)
	for r := 0; r < fuelRowsShown && st.fcScroll+r < len(fuelRows); r++ {
		row := fuelRows[st.fcScroll+r]
		drawTableRow(c, tableRow(337, 25, 27, r), row.label, row.val(st.fuel), mid, trv(268+367))
	}
}

// drawHoursTable draws the Engine and Flight Hours table.
func drawHoursTable(c *gfx.Canvas, st state) {
	c.RoundRect(tr(372, 276, 726, 498), 5, 1, frameCol)
	for r, row := range []struct {
		label string
		h     float64
	}{{"Hobbs Hours", st.hobbs}, {"Flight Hours", st.flightH}, {"Tach Hours", st.tachH}} {
		drawTableRow(c, tableRow(278, 42, 45, r), row.label, strconv.FormatFloat(row.h, 'f', 1, 64), mid, trv(267+367))
	}
}

// drawFuelTotal draws the Fuel Computer Setup's Total Fuel Quantity.
func drawFuelTotal(c *gfx.Canvas, st state) {
	f := mframe{title: "Total Fuel Quantity", r: tr(554, 334, 700, 394)}
	c.RoundRect(f.r, 6, 1, frameCol)
	cx := f.r.Min.X + f.r.Dx()/2
	c.TextC(cx, f.r.Min.Y+3, f.title, white, small)
	drawValue(c, cx, f.r.Min.Y+3+gfx.LineH(small), galText(st.fuel.total), white, body)
	c.TextC(cx, f.r.Max.Y-gfx.LineH(small)-3, "Avgas", white, small)
}

// advKeys are the Advisories rows on show: each limit's on/off key and its
// value key, three rows that Up and Down scroll (trainer).
func advKeys(st state) []mkey {
	var keys []mkey
	for r := 0; r < 3 && st.advScroll+r < nAdv; r++ {
		i := st.advScroll + r
		it := advItems[i]
		y := 280 + r*61
		ok := func(state) bool { return advAvailable(i) }
		keys = append(keys,
			mkey{label: it.name, r: tr(393, y, 545, y+50), ok: ok, on: func(s *settings) *bool { return &s.advOn[i] }},
			mkey{r: tr(550, y, 702, y+50), ok: ok, tap: mfdKeypad("ADV" + strconv.Itoa(i)),
				val: func(st state) string { return strconv.FormatFloat(st.advVal[i], 'f', it.dp, 64) + " " + it.unit }})
	}
	return keys
}

func drawAdvisories(c *gfx.Canvas, st state) {
	c.RoundRect(tr(388, 275, 714, 458), 5, 1, frameCol)
	for _, k := range advKeys(st) {
		drawMKey(c, k, st)
	}
}

func touchAdvisories(p *Panel, pt image.Point, st state) bool {
	return touchKeys(p, advKeys(st), pt, st)
}

// touchKeys handles a touch on a list of keys.
func touchKeys(p *Panel, keys []mkey, pt image.Point, st state) bool {
	for _, k := range keys {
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

// leanAlertKeys are the Lean Assist Alerts rows: the alert's on/off key
// (available once its degrees are set), Degrees and Type (PG 9-40).
func leanAlertKeys() []mkey {
	var keys []mkey
	for i := 0; i < 2; i++ {
		y := 281 + i*64
		keys = append(keys,
			mkey{label: "Alert " + strconv.Itoa(i+1), r: tr(393, y, 495, y+52),
				ok: func(st state) bool { return st.leanAlertDeg[i] > 0 }, on: func(s *settings) *bool { return &s.leanAlertOn[i] }},
			mkey{label: "Degrees", r: tr(500, y, 602, y+52), tap: mfdKeypad("LA" + strconv.Itoa(i)),
				val: func(st state) string {
					if st.leanAlertDeg[i] <= 0 {
						return "___ °F"
					}
					return strconv.Itoa(int(st.leanAlertDeg[i])) + " °F"
				}},
			// Type toggles (trainer)
			mkey{label: "Type", r: tr(607, y, 709, y+52),
				tap: func(p *Panel, st state) { p.toggle(func(s *settings) { s.leanAlertLOP[i] = !s.leanAlertLOP[i] }) },
				val: func(st state) string {
					if st.leanAlertLOP[i] {
						return "Lean of Peak"
					}
					return "Rich of Peak"
				}})
	}
	return keys
}

// addEngineMenus adds the Engine page's menus; the MFD menus' init calls it.
func addEngineMenus() {
	mfdMenus[pageEng].pages = [][]mkey{{
		{label: "Fuel Computer", r: tr(388, 280, 546, 330), tap: mfdSubmenu("fuelcomp")},
		{label: "Engine & Flight\nHours", r: tr(556, 280, 714, 330), tap: mfdSubmenu("hours")},
		{label: "Zero Fuel Weight", r: tr(388, 341, 546, 391), tap: mfdKeypad("ZFW"),
			ok: func(st state) bool { return st.acWeight },
			val: func(st state) string {
				if st.zfw <= 0 {
					return "_____ LB"
				}
				return strconv.Itoa(int(st.zfw)) + " LB"
			}},
		{label: "Advisories", r: tr(556, 341, 714, 391), tap: mfdSubmenu("advisories")},
		{label: "Engine Temperature", r: tr(471, 401, 630, 451), tap: mfdSubmenu("engtemp")},
	}}
	mfdMenus["fuelcomp"] = &menuDef{title: "Fuel Computer", panel: engPanel, parent: pageEng, draw: drawFuelTable,
		pages: [][]mkey{{
			{label: "EST Fuel Remaining", r: fuelEstKey, tap: mfdKeypad("EST"), val: func(st state) string { return galText(st.fuel.est) }},
			// opens the fuel flow calibration, not built
			{label: "Calibrate FFLOW", r: fuelCalKey, ok: never},
		}}}
	mfdMenus["fuelsetup"] = &menuDef{title: "Fuel Computer Setup", panel: engPanel, parent: "fuelcomp", extra: drawFuelTotal,
		pages: [][]mkey{{
			{label: "Full Capacity", r: tr(402, 280, 528, 330), tap: mfdKeypad("FULL"),
				val: func(st state) string { return capText(st.fullCap) }},
			{label: "Tab Capacity", r: tr(554, 280, 672, 330), tap: mfdKeypad("TAB"),
				val: func(st state) string { return capText(st.tabCap) }},
			{label: "Fuel Computer Sync", r: tr(402, 338, 542, 388),
				tap: func(p *Panel, st state) { p.toggle(func(s *settings) { s.fuelSync = !s.fuelSync }) },
				val: func(st state) string {
					if st.fuelSync {
						return "Pilot Control"
					}
					return "Disabled"
				}},
			{label: "Aircraft Weight", r: tr(478, 396, 623, 446),
				tap: func(p *Panel, st state) { p.toggle(func(s *settings) { s.acWeight = !s.acWeight }) },
				val: func(st state) string {
					if st.acWeight {
						return "Enabled"
					}
					return "Disabled"
				}},
		}}}
	mfdMenus["hours"] = &menuDef{title: "Engine and Flight Hours", panel: engPanel, parent: pageEng, draw: drawHoursTable}
	mfdMenus["advisories"] = &menuDef{title: "Advisories", panel: engPanel, parent: pageEng, draw: drawAdvisories, touch: touchAdvisories}
	mfdMenus["engtemp"] = &menuDef{title: "Engine Temperature Menu", panel: engPanel, parent: pageEng, pages: [][]mkey{{
		{label: "Reset Lean", r: tr(387, 281, 547, 331), ok: func(st state) bool { return st.leanOn },
			tap: func(p *Panel, st state) { p.toggle(func(s *settings) { s.mconfirm = "lean" }) }},
		// fshub has one EGT and CHT and no normalized view: these are kept
		// but change nothing
		{label: "Reset Normalize", r: tr(555, 281, 715, 331), ok: never},
		{label: "Display Detail", r: tr(387, 341, 547, 391), ok: never,
			val: func(st state) string { return "Show Hottest" }},
		{label: "Lean Assist Alerts", r: tr(555, 341, 715, 391), tap: mfdSubmenu("leanalerts")},
		{label: "Lean Source", r: tr(387, 401, 547, 451), ok: never,
			val: func(st state) string { return leanSrcNames[2] }},
		{label: "FF Peak", r: tr(555, 401, 715, 451), ok: never, on: func(s *settings) *bool { return &s.ffPeak }},
	}}}
	mfdMenus["leanalerts"] = &menuDef{title: "Lean Assist Alerts", panel: engPanel, parent: "engtemp",
		frames: []mframe{{r: tr(387, 276, 715, 497)}}, pages: [][]mkey{leanAlertKeys()}}
}

func capText(v float64) string {
	if v <= 0 {
		return "_____"
	}
	return strconv.Itoa(int(v)) + " GAL"
}

// MFD keypads (trainer): the title and value at the upper left, Backspace
// under them, the digits to the right, Cancel in the Back key's place and
// Enter at the right of the foot.
type mkpSpec struct {
	title, unit string
	maxLen      int
	dot         bool
}

func mkpSpecOf(f string) mkpSpec {
	switch {
	case f == "EST":
		return mkpSpec{"Fuel Remaining", "GAL", 4, false}
	case f == "ZFW":
		return mkpSpec{"Enter Value", "LB", 5, false}
	case f == "FULL", f == "TAB":
		return mkpSpec{"Enter Value", "GAL", 4, false}
	case strings.HasPrefix(f, "ADV"):
		it := advItems[f[3]-'0']
		return mkpSpec{"Enter Value", it.unit, 4, it.dp > 0}
	case strings.HasPrefix(f, "LA"):
		return mkpSpec{"Enter Value", "°F", 3, false}
	}
	return mkpSpec{"Enter Value", "", 4, false}
}

// mkpDigit is the centre of MFD keypad key r (rows 0..3), k (0..2).
func mkpDigit(r, k int) (int, int) { return trv(525 + k*50), trv(285 + r*50) }

var mkpR = trv(22)

func mkpKeyAt(spec mkpSpec, pt image.Point) string {
	for r := 0; r < 4; r++ {
		for k := 0; k < 3; k++ {
			x, y := mkpDigit(r, k)
			if (pt.X-x)*(pt.X-x)+(pt.Y-y)*(pt.Y-y) > mkpR*mkpR {
				continue
			}
			if r < 3 {
				return strconv.Itoa(r*3 + k + 1)
			}
			switch k {
			case 0:
				if spec.dot {
					return "."
				}
			case 1:
				return "0"
			}
		}
	}
	return ""
}

// mkpValue is the value an MFD keypad starts from.
func mkpValue(st state, f string) string {
	switch {
	case f == "EST":
		return strconv.Itoa(int(math.Round(st.fuel.est)))
	case f == "ZFW":
		return strconv.Itoa(int(st.zfw))
	case f == "FULL":
		return strconv.Itoa(int(st.fullCap))
	case f == "TAB":
		return strconv.Itoa(int(st.tabCap))
	case strings.HasPrefix(f, "ADV"):
		i := f[3] - '0'
		return strconv.FormatFloat(st.advVal[i], 'f', advItems[i].dp, 64)
	case strings.HasPrefix(f, "LA"):
		v := st.leanAlertDeg[f[2]-'0']
		if v <= 0 {
			return "-1" // the trainer shows -1 while unset
		}
		return strconv.Itoa(int(v))
	}
	return ""
}

// mfdKeypad opens an MFD keypad for f.
func mfdKeypad(f string) func(p *Panel, st state) {
	return func(p *Panel, st state) {
		t := mkpValue(st, f)
		p.toggle(func(s *settings) { s.mkp, s.mkpText, s.mkpFresh = f, t, true })
	}
}

// mkpPress handles an MFD keypad key.
func (p *Panel) mkpPress(k string) {
	p.toggle(func(s *settings) {
		spec := mkpSpecOf(s.mkp)
		t := s.mkpText
		if s.mkpFresh {
			t = ""
		}
		s.mkpFresh = false
		switch k {
		case "BKSP":
			if t != "" {
				t = t[:len(t)-1]
			}
		case ".":
			if !strings.Contains(t, ".") {
				t += "."
			}
		default:
			if len(strings.ReplaceAll(t, ".", "")) < spec.maxLen {
				if t == "0" {
					t = ""
				}
				t += k
			}
		}
		s.mkpText = t
	})
}

// mkpEnter sets the MFD keypad's value and closes it; a value out of range
// leaves it open.
func (p *Panel) mkpEnter() {
	p.mu.Lock()
	f, t := p.set.mkp, p.set.mkpText
	p.mu.Unlock()
	v, err := strconv.ParseFloat(t, 64)
	if err != nil || v < 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case f == "EST":
		if v > 9999 {
			return
		}
		p.engc.est = v
	case f == "ZFW":
		if v > 99999 {
			return
		}
		p.set.zfw = v
	case f == "FULL":
		p.set.fullCap = v
	case f == "TAB":
		p.set.tabCap = v
	case strings.HasPrefix(f, "ADV"):
		p.set.advVal[f[3]-'0'] = v
	case strings.HasPrefix(f, "LA"):
		if v < 1 || v > 500 {
			return
		}
		i := f[2] - '0'
		p.set.leanAlertDeg[i], p.set.leanAlertOn[i] = v, true // entering degrees enables the alert (PG 9-40)
	}
	p.set.mkp = ""
}

// drawMKeypad draws the open MFD keypad over the menu.
func drawMKeypad(c *gfx.Canvas, st state) {
	spec := mkpSpecOf(st.mkp)
	c.FillRoundGrad(engPanel, 8, menuBgTop, menuBgBot)
	c.RoundRect(engPanel, 8, 1, menuRim)
	vb := mkpValueBox
	c.Text(vb.Min.X+4, vb.Min.Y-gfx.LineH(body)-2, spec.title, white, body)
	c.FillRound(vb, 3, color.RGBA{0x50, 0x54, 0x5a, 0xff})
	text := st.mkpText
	tw := gfx.TextW(text, mid) + 2 + gfx.TextW(spec.unit, small)
	x, y := vb.Min.X+6, vb.Min.Y+(vb.Dy()-gfx.LineH(mid))/2
	col := color.Color(cyan)
	if st.mkpFresh {
		c.Fill(image.Rect(x-2, vb.Min.Y+2, x+tw+2, vb.Max.Y-2), cyan)
		col = black
	}
	c.Text(x, y, text, col, mid)
	c.Text(x+gfx.TextW(text, mid)+2, y+gfx.LineH(mid)-gfx.LineH(small)-2, spec.unit, col, small)
	keyBox(c, mkpBksp)
	bx := mkpBksp.Min.X + mkpBksp.Dx()/2
	c.TextC(bx, mkpBksp.Min.Y+4, "Backspace", white, body)
	by := mkpBksp.Max.Y - 12
	c.ThickLine(bx-12, by, bx+18, by, 2, white)
	tri(c, float64(bx-20), float64(by), float64(bx-11), float64(by-5), float64(bx-11), float64(by+5), white)
	if st.mkp == "EST" { // Sync From Gauges (PG 9-86)
		k := mkey{label: "Sync From\nGauges", r: mkpSyncKey, ok: func(st state) bool { return st.fuelSync && st.afrOK },
			val: func(st state) string { return galText(st.fuel.total) }}
		drawMKey(c, k, st)
	}
	for r := 0; r < 4; r++ {
		for k := 0; k < 3; k++ {
			label := ""
			switch {
			case r < 3:
				label = strconv.Itoa(r*3 + k + 1)
			case k == 1:
				label = "0"
			case k == 0 && spec.dot:
				label = "."
			}
			if label == "" {
				continue
			}
			cx, cy := mkpDigit(r, k)
			d := image.Rect(cx-mkpR, cy-mkpR, cx+mkpR, cy+mkpR)
			c.FillRound(d, mkpR, keyRim)
			c.FillRoundGrad(d.Inset(1), mkpR-1, keyTop, black)
			c.TextC(cx, cy-gfx.LineH(big)/2, label, white, big)
		}
	}
}

// touchMKeypad handles a touch while an MFD keypad is open.
func (p *Panel) touchMKeypad(pt image.Point, st state) {
	switch {
	case pt.In(backKey): // Cancel
		p.toggle(func(s *settings) { s.mkp = "" })
	case pt.In(enterKey):
		p.mkpEnter()
	case pt.In(mkpBksp):
		p.mkpPress("BKSP")
	case st.mkp == "EST" && pt.In(mkpSyncKey):
		if st.fuelSync && st.afrOK {
			t := strconv.Itoa(int(math.Round(st.fuel.total)))
			p.toggle(func(s *settings) { s.mkpText, s.mkpFresh = t, false })
		}
	case st.mkp == "EST" && pt.In(setupKey):
		p.toggle(func(s *settings) { s.mkp = "" })
		p.openMenu(true, "fuelsetup")
	default:
		if k := mkpKeyAt(mkpSpecOf(st.mkp), pt); k != "" {
			p.mkpPress(k)
		}
	}
}

// drawConfirm draws a confirmation box (Reset Lean): its title, the
// question and OK; Cancel is in the Back key's place (trainer).
func drawConfirm(c *gfx.Canvas, st state) {
	if d := mfdMenus[st.mm.menu]; d != nil {
		c.FillRound(d.panel, 8, dimCol)
	}
	b := confirmBox
	c.FillRoundGrad(b, 8, menuBgTop, menuBgBot)
	c.RoundRect(b, 8, 2, frameCol)
	c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+8, "Reset Lean", white, body)
	c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+70, "Reset and start a new", white, body)
	c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+70+gfx.LineH(body), "Lean Assist process?", white, body)
	drawMKey(c, mkey{label: "OK", r: confirmOK}, st)
}

// touchConfirm handles a touch while the confirmation box is open.
func (p *Panel) touchConfirm(pt image.Point) {
	switch {
	case pt.In(confirmOK):
		p.mu.Lock()
		p.lean, p.engc.leanFired, p.engc.peakFF = leanState{}, [2]bool{}, 0
		p.set.mconfirm = ""
		p.mu.Unlock()
	case pt.In(backKey):
		p.toggle(func(s *settings) { s.mconfirm = "" })
	}
}

// anyAdvisory reports whether an engine advisory is active, and whether
// one is not yet acknowledged.
func anyAdvisory(st state) (active, fresh bool) {
	for i := 0; i < nAdv; i++ {
		if st.advTrig[i] {
			active = true
			if !st.advAck[i] {
				fresh = true
			}
		}
	}
	return active, fresh
}

// drawAdvisoryKey draws the Advisory key at the MFD's foot while an engine
// advisory is active (trainer); it flashes until the pilot looks at the
// list (PG 9-100: acknowledged as system advisories are).
func drawAdvisoryKey(c *gfx.Canvas, st state) {
	active, fresh := anyAdvisory(st)
	if !active {
		return
	}
	k := mkey{label: "Advisory", r: advKey}
	if fresh && flashOn(st.now) {
		k.sel = func(state) bool { return true }
	}
	drawMKey(c, k, st)
	if !st.advList {
		return
	}
	// the list of active advisories
	c.FillRoundGrad(engPanel, 8, menuBgTop, menuBgBot)
	c.RoundRect(engPanel, 8, 1, menuRim)
	c.TextC(engPanel.Min.X+engPanel.Dx()/2, engPanel.Min.Y+4, "Engine Advisories", white, body)
	y := engPanel.Min.Y + 40
	for i := 0; i < nAdv; i++ {
		if st.advTrig[i] {
			c.Text(engPanel.Min.X+20, y, advMessages[i], white, body)
			y += gfx.LineH(body) + 8
		}
	}
}

// touchAdvisoryKey opens the advisory list and acknowledges them all.
func (p *Panel) touchAdvisoryKey(st state) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.set.advList = !p.set.advList
	for i := 0; i < nAdv; i++ {
		if st.advTrig[i] {
			p.engc.advAck[i] = true
		}
	}
}

// engScroll reports a scrolling engine list: its first row, its length,
// how many show and how to set the first row.
func engScroll(st state) (first, total, rows int, set func(s *settings, v int), ok bool) {
	switch {
	case st.mkp != "":
	case st.mm.menu == "fuelcomp":
		return st.fcScroll, len(fuelRows), fuelRowsShown, func(s *settings, v int) { s.fcScroll = v }, true
	case st.mm.menu == "advisories":
		return st.advScroll, nAdv, 3, func(s *settings, v int) { s.advScroll = v }, true
	case st.mm.menu == "hours":
		return 0, 3, 3, func(*settings, int) {}, true
	}
	return 0, 0, 0, nil, false
}

// drawFuelRangeRing draws the fuel range rings (Map Setup, PG 9-84): a
// yellow ring at the endurance range and a dashed green ring at the range
// with the reserve still on board.
func (v mapView) fuelRangeRing(st state) {
	f := st.fuel
	if math.IsNaN(f.rangeNM) || f.rangeNM <= 0 || !st.engOK {
		return
	}
	ff := st.eng[0].FFGPH
	gs := float64(st.gps.GSKt)
	reserveH := st.setupValue(siFuelRing) / 3600
	cx, cy := float64(v.AC.X), float64(v.AC.Y)
	ring := func(nm float64, dash bool, col color.Color) {
		r := nm * v.PxPerNM
		step := 3.0
		for a := 0.0; a < 360; a += step {
			if dash && int(a/step)%4 >= 2 {
				continue
			}
			x0, y0 := polar(cx, cy, r, a)
			x1, y1 := polar(cx, cy, r, a+step)
			if v.inside(x0, y0, 0) && v.inside(x1, y1, 0) {
				v.C.ThickLine(int(x0), int(y0), int(x1), int(y1), 2, col)
			}
		}
	}
	ring(f.rangeNM, false, yellow)
	if res := (f.est - ff*reserveH) / ff * gs; res > 0 {
		ring(res, true, green)
	}
}
