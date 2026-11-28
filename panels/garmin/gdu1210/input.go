package gdu1210

import (
	"image"
	"math"
	"slices"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/navbus"
)

// The GDU 1210 has two dual concentric knobs (PG section 1). The left one
// is the PFD knob: the outer ring picks its function, the inner one turns
// it, a push synchronises it. The right one is the MFD knob: the outer ring
// picks the page, the inner one the map range, a push switches the map
// between heading up and north up. Touches on the screen do the rest.
//
// Inputs (bus.Input):
//
//	Key  CDI          next CDI source: each navigator's GPS, then VLOC (PG 3-56)
//	Key  PFD_PUSH     push the PFD knob: sync the selected function
//	Key  PFD_FUNC     next PFD knob function
//	Key  MFD          next MFD page
//	Key  MFD_PUSH     push the MFD knob: heading up / north up
//	Key  MAP_ORIENT   heading up / north up
//	Key  HSI_MAP      HSI map / standard HSI (PG 4-2)
//	Key  MENU         open or close the PFD menu
//	Key  FULL         full-screen PFD / split layout (the Full and MFD keys)
//	Key  HOME, BACK   the MFD's Home page, the page before
//
// In the full layout there is no MFD: both knobs work the PFD functions.
//	Key  BARO_STD     STD BARO on or off (PG 3-39)
//	Knob PFD_OUTER    PFD knob function, ± steps
//	Knob PFD          the selected function, ± detents
//	Knob MFD_OUTER    MFD page, ± steps
//	Knob RANGE        MFD map or traffic range
//	Knob HSI_RANGE    HSI map range
//	Knob HDG ALT VS IAS CRS BARO MINS
//	                  select that function and turn it (one knob each)

// Knob functions of the PFD knob, in the order the bottom bar lists them
// (PG section 1). MINS is selected by touching the lower half of the
// altitude tape (PG 3-41).
var knobFuncs = []string{"HDG", "ALT", "VS", "IAS", "CRS", "BARO"}

// pendingFor is how long a value the panel sent is shown instead of what
// the simulator reports.
const pendingFor = 1500 * time.Millisecond

// pending is a value the panel sent and when.
type pending struct {
	v  float64
	at time.Time
}

// pendingOr returns the value last sent for name if it is recent, else
// cur.
func (p *Panel) pendingOr(name string, cur float64) float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if pv, ok := p.pend[name]; ok && p.now().Sub(pv.at) < pendingFor {
		return pv.v
	}
	return cur
}

func (p *Panel) setPending(name string, v float64) {
	p.mu.Lock()
	p.pend[name] = pending{v, p.now()}
	p.mu.Unlock()
}

// Key implements bus.Input.
func (p *Panel) Key(name string, hold bool) {
	p.expireCtl()
	p.noteInput()
	if name == "PFD_PUSH" || (name == "MFD_PUSH" && p.isFull()) {
		p.mu.Lock()
		kp := p.set.kp
		p.mu.Unlock()
		if kp != "" { // "Push Enter" (trainer)
			p.kpEnter()
			return
		}
	}
	if p.isFull() {
		switch name {
		case "MFD_PUSH":
			name = "PFD_PUSH" // the right knob works the PFD too
		case "MFD":
			return
		}
	}
	switch name {
	case "HOME":
		p.setPage(pageHome)
	case "BACK":
		p.back()
	case "CDI":
		p.cycleCDI()
	case "PFD_FUNC":
		p.stepKnobFunc(1)
	case "PFD_PUSH":
		p.sync(p.knobFunc())
	case "MFD":
		p.stepPage(1)
	case "MFD_PUSH", "MAP_ORIENT":
		p.toggle(func(s *settings) { s.northUp = !s.northUp })
	case "HSI_MAP":
		p.toggle(func(s *settings) { s.hsiMap = !s.hsiMap })
	case "MENU":
		p.toggle(func(s *settings) {
			if s.pm.menu != "" {
				s.pm = menuNav{}
				return
			}
			s.pm, s.ctl, s.kp = menuNav{menu: "pfd"}, "", ""
		})
	case "FULL":
		p.toggle(func(s *settings) { s.full = !s.full })
	case "BARO_STD":
		p.sync("BARO")
	}
}

// isFull reports whether the full layout is shown.
func (p *Panel) isFull() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.set.full
}

func (p *Panel) toggle(fn func(*settings)) {
	p.mu.Lock()
	fn(&p.set)
	p.mu.Unlock()
}

func (p *Panel) knobFunc() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.knob
}

func (p *Panel) setKnob(f string) {
	p.mu.Lock()
	p.knob = f
	p.mu.Unlock()
}

func (p *Panel) stepKnobFunc(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := slices.Index(knobFuncs, p.knob)
	if i < 0 {
		i = 0
		n = 0
	}
	p.knob = knobFuncs[((i+n)%len(knobFuncs)+len(knobFuncs))%len(knobFuncs)]
}

func (p *Panel) stepPage(n int) {
	if n == 0 {
		return
	}
	p.mu.Lock()
	i := slices.Index(mfdPages, p.set.mfdPage)
	switch {
	case i >= 0:
		i = ((i+n)%len(mfdPages) + len(mfdPages)) % len(mfdPages)
	case n > 0: // from Home: the first page, or the last
		i = 0
	default:
		i = len(mfdPages) - 1
	}
	p.mu.Unlock()
	p.setPage(mfdPages[i])
}

// sync is a push of the PFD knob on function f (PG 3-40, 3-49, 3-52):
// HDG, ALT, VS and IAS to the present value, CRS centres the CDI on a VOR,
// BARO switches STD BARO (PG 3-39), MINS switches the minimums.
func (p *Panel) sync(f string) {
	st := p.snapshot()
	switch f {
	case "HDG":
		if st.attOK {
			p.simSet("HEADING_BUG", 0, math.Round(float64(st.att.HeadingMag)))
		}
	case "ALT":
		if st.airOK && st.apOK {
			// a direct set (AP_ALT_VAR_SET_ENGLISH, altitude_dial_ft):
			// steps would be capped by the sim panel's write limit
			if want := math.Round(float64(st.air.AltIndFt)/100) * 100; want != float64(st.ap.AltitudeTarget) {
				p.simSet("AP_ALTITUDE", 0, want)
			}
		}
	case "VS":
		if st.airOK && st.apOK {
			if want := math.Round(float64(st.air.VSFPM)/100) * 100; want != float64(st.ap.VerticalHoldLock) {
				p.simSet("AP_VERTICAL_SPEED", 0, want)
			}
		}
	case "IAS":
		if st.airOK {
			v := math.Round(float64(st.air.IAS))
			p.setPending("IAS", v)
			p.simSet("AP_AIRSPEED", 0, v)
		}
	case "CRS":
		if st.nav.ok && st.nav.vloc && st.nav.brgOK {
			v := math.Round(st.nav.brg)
			p.setPending("CRS", v)
			p.simSet("NAV_OBS", 1, v)
		}
	case "BARO":
		if !st.airOK {
			return
		}
		cur := p.pendingOr("BARO", float64(st.air.BaroMB))
		v := 1013.25
		p.mu.Lock()
		if math.Abs(cur-1013.25) < 0.6 {
			v = p.prevBaro // leave STD for the pilot's setting
		} else {
			p.prevBaro = cur
		}
		p.mu.Unlock()
		p.setPending("BARO", v)
		p.simSet("BARO_SETTING_MB", 0, v)
	case "MINS":
		p.toggle(func(s *settings) { s.minsOn = !s.minsOn })
	}
}

// Knob implements bus.Input.
func (p *Panel) Knob(name string, n int) {
	p.expireCtl()
	p.noteInput()
	if p.isFull() {
		switch name { // the right knob works the PFD too
		case "MFD_OUTER":
			name = "PFD_OUTER"
		case "RANGE":
			name = "PFD"
		}
	}
	switch name {
	case "PFD_OUTER":
		p.stepKnobFunc(n)
		return
	case "MFD_OUTER":
		p.stepPage(n)
		return
	case "RANGE":
		p.mu.Lock()
		if p.set.mfdPage == pageTrfc {
			p.set.trfcRangeNM = stepRange(trafficRanges, p.set.trfcRangeNM, n)
		} else {
			p.set.rangeNM = stepRange(mapRanges, p.set.rangeNM, n)
		}
		p.mu.Unlock()
		return
	case "HSI_RANGE":
		p.mu.Lock()
		p.set.hsiRangeNM = stepRange(mapRanges, p.set.hsiRangeNM, n)
		p.mu.Unlock()
		return
	case "PFD":
		name = p.knobFunc()
		p.mu.Lock()
		p.set.kp = "" // turning leaves the keypad
		p.mu.Unlock()
	default:
		if slices.Contains(knobFuncs, name) || name == "MINS" {
			p.setKnob(name)
		}
	}
	p.turn(name, n)
}

// turn adjusts function f by n detents.
func (p *Panel) turn(f string, n int) {
	if n == 0 {
		return
	}
	switch f {
	case "HDG":
		p.simInc("HEADING_BUG", 0, float64(n))
	case "ALT":
		p.simInc("AP_ALTITUDE", 0, float64(n)) // 100 ft per detent (PG 3-40)
	case "VS":
		p.simInc("AP_VERTICAL_SPEED", 0, float64(n))
	case "IAS":
		st := p.snapshot()
		cur := float64(st.ap.AirspeedTarget)
		if cur <= 0 && st.airOK {
			cur = math.Round(float64(st.air.IAS))
		}
		v := math.Max(0, p.pendingOr("IAS", cur)+float64(n))
		p.setPending("IAS", v)
		p.simSet("AP_AIRSPEED", 0, v)
	case "BARO":
		// 1 hPa per detent: the simulators report the setting in whole hPa
		st := p.snapshot()
		if !st.airOK {
			return
		}
		v := math.Max(946, math.Min(1084, math.Round(p.pendingOr("BARO", float64(st.air.BaroMB)))+float64(n)))
		p.setPending("BARO", v)
		p.simSet("BARO_SETTING_MB", 0, v)
	case "CRS":
		// on VLOC the selected course; on GPS, whose course is automatic,
		// the VOR1 preset (PG 3-62)
		st := p.snapshot()
		cur, ok := st.nav.crs, st.nav.ok
		if !st.nav.vloc {
			cur, ok = st.nav.preset, st.nav.presetOK
		}
		if ok {
			v := normDeg(math.Round(cur) + float64(n))
			p.setPending("CRS", v)
			p.simSet("NAV_OBS", 1, v)
		}
	case "MINS":
		p.toggle(func(s *settings) {
			s.minsOn = true
			s.minsFt = math.Max(0, math.Min(20000, s.minsFt+10*float64(n)))
		})
	}
}

// Touch implements bus.Input: the keypad and control menu when open, the
// PFD menu when it is open, the on-screen keys, the controls (touching one
// gives it the knob and opens its menu, PG 3-13), and the knob function
// bar.
func (p *Panel) Touch(x, y int) {
	p.expireCtl()
	p.noteInput()
	pt := image.Pt(x, y)
	st := p.snapshot()
	full := st.full
	if !full && st.mm.list != "" && image.Pt(x, y).In(mfdRect) {
		switch q := image.Pt(x, y); {
		case q.In(upKey): // Up and Down scroll the list (trainer)
			p.mfdScroll(-1, st)
		case q.In(downKey):
			p.mfdScroll(1, st)
		case q.In(homeKey):
			p.setPage(pageHome)
		default: // a choice picks it; anywhere else, Back included, closes it
			p.touchList(true, q, st)
		}
		return
	}
	if full {
		if image.Pt(x, y).In(mfdKey) && st.ctl == "" && st.kp == "" && st.pm.menu == "" {
			p.Key("FULL", false) // back to the split layout
			return
		}
		// the PFD is drawn shifted right in the full layout
		pt.X -= fullShift
	}
	if st.pm.list != "" && (full || pt.In(pfdRect)) {
		p.touchList(false, pt, st)
		return
	}
	if (st.ctl != "" || st.kp != "") && p.touchCtl(pt, st) {
		return
	}
	if st.pm.menu != "" && p.touchPFDMenu(pt, st) {
		return
	}
	if !full && !(p.page() == pageEng && image.Pt(x, y).In(leanKey)) && p.touchMFD(image.Pt(x, y), st) {
		return
	}
	switch {
	case !full && image.Pt(x, y).In(leanKey) && p.page() == pageEng:
		p.toggle(func(s *settings) { s.leanOn = !s.leanOn })
		p.mu.Lock()
		p.lean = leanState{} // a new search for the peak
		p.mu.Unlock()
	case pt.In(cdiKey):
		p.Key("CDI", false)
	case pt.In(menuKey):
		p.Key("MENU", false)
	case !full && pt.In(fullKey):
		p.Key("FULL", false)
	case pt.In(hdgCtl):
		p.openCtl("HDG")
	case pt.In(crsCtl):
		p.openCtl("CRS")
	case pt.In(vsCtl):
		p.openCtl("VS")
	case pt.In(selAltBox):
		p.openCtl("ALT")
	case pt.In(selSpdBox):
		p.openCtl("IAS")
	case pt.In(spdTape):
		p.setKnob("IAS")
	case pt.In(baroBox):
		p.openCtl("BARO")
	case pt.In(image.Rect(altTape.Min.X, attCY, altTape.Max.X, altTape.Max.Y)):
		// the lower half of the altitude tape: the MINS keypad (PG 3-41)
		p.setKnob("MINS")
		p.openKeypad("MINS", st)
	case image.Pt(x, y).In(barRect):
		pfd, mfd := barLayout(full)
		for _, k := range pfd {
			if image.Pt(x, y).In(k.r) {
				p.setKnob(k.name)
			}
		}
		for _, k := range mfd {
			switch {
			case !image.Pt(x, y).In(k.r):
			case full:
				p.setKnob(k.name)
			case slices.Contains(mfdPages, k.name):
				p.setPage(k.name)
			}
		}
	}
}

// trafficRanges are the traffic page's outer ring radii (PG section 7).
var trafficRanges = []float64{2, 6, 12, 24}

// Drag implements bus.Input. A sideways swipe turns a PFD menu's page
// (PFD Setup, trainer); an up or down swipe scrolls an MFD list.
func (p *Panel) Drag(x, y, dx, dy int) {
	p.noteInput()
	st := p.snapshot()
	horiz := abs(dx) > 40 && abs(dx) > abs(dy)
	vert := abs(dy) > 30 && abs(dy) > abs(dx)
	switch {
	case horiz && st.pm.menu != "" && st.pm.list == "":
		n := 1
		if dx > 0 {
			n = -1
		}
		p.turnPage(false, n)
	case vert && !st.full && image.Pt(x, y).In(mfdRect):
		n := 1
		if dy > 0 {
			n = -1
		}
		p.mfdScroll(n, st)
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// cycleCDI selects the next nav source for HSI 1: each navigator's GPS,
// then the first navigator's VLOC.
func (p *Panel) cycleCDI() {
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
	cur, _ := p.cdiSource()
	next := 0
	for i, o := range opts {
		if o.addr == bus.Addr(cur.Src) && o.vloc == cur.VLOC {
			next = (i + 1) % len(opts)
		}
	}
	o := opts[next]
	p.send(bus.ToRole("sim"), labels.CmdNavSourceSelect, labels.NavSourceSelectCmd{HSI: 1, Src: uint8(o.addr), VLOC: o.vloc}.Append(nil))
}

// page is the MFD page shown.
func (p *Panel) page() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.set.mfdPage
}
