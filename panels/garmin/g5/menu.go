package g5

import (
	"math"
	"strconv"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The G5 has one Selection Knob, which turns and pushes, and a power
// button (PG 1.1, Table 1-1). It is not a touch screen. Inputs
// (bus.Input):
//
//	Knob KNOB        on the PFD page, the altimeter setting; on the HSI
//	                 page, the heading (or track) bug; in the menu, the
//	                 cursor, or the value being set
//	Key  PUSH        open the menu; in the menu, select the item, or
//	                 accept the value being set
//	Key  PUSH (hold) in the menu, sync the value being set (heading,
//	                 track, altitude, course) to the present one; on the
//	                 HSI page, sync the heading bug (PG 2.1.3, 2.1.5, 2.2.2)
//	Key  POWER       turn on; once on, the backlight page, and a second
//	                 press there selects Auto (PG 1.4.2)
//	Key  POWER (hold) turn off (held 5 s on the unit)
//
// Any knob name turns the Selection Knob, so a generic encoder works.

// Menu lists.
const (
	listMain     = "main"
	listSetup    = "setup"
	listMessages = "messages"
	listGPS      = "gps"
	listAbout    = "about"
)

// listTitles are the lists' titles.
var listTitles = map[string]string{listMain: "Menu", listSetup: "Setup", listMessages: "Messages",
	listGPS: "GPS Status", listAbout: "About"}

// listParents are where Back goes from a list: "" closes the menu.
var listParents = map[string]string{listMain: "", listSetup: listMain, listMessages: listMain,
	listGPS: listSetup, listAbout: listSetup}

// menuState is the menu: open or not, the list shown and the cursor, and
// whether the item under the cursor is having its value set.
type menuState struct {
	open    bool
	list    string
	sel     int
	editing bool
}

// item is a menu row.
type item struct {
	label  func(st state) string
	value  func(st state) string // shown at the right; nil for none
	act    func(p *Panel, st state)
	edit   *edit  // a value set with the knob
	open   string // a list it opens
	line   string // a line of text: not selectable
	closes bool   // accepting the value closes the menu
}

// edit is a value the knob sets once the item is selected: turn steps it,
// a push and hold syncs it to the present value.
type edit struct {
	turn func(p *Panel, st state, n int)
	sync func(p *Panel, st state)
}

func fixed(s string) func(state) string { return func(state) string { return s } }

func onOff(b bool) string {
	if b {
		return "On"
	}
	return "Off"
}

// menuItems are the rows of the list shown now: they depend on the page
// and on what the unit has (PG 1.5.2, 1.6, 2.1.3, 2.1.5, 2.2.1, 2.3.5,
// 3.5, 4.1).
func menuItems(st state) []item {
	back := item{label: fixed("Back"), act: func(p *Panel, st state) { p.back(st) }}
	switch st.menu.list {
	case listSetup:
		return []item{
			brgItem(0), brgItem(1),
			{label: fixed("Baro Units"), value: func(st state) string { return st.baroUnit },
				edit: &edit{turn: func(p *Panel, _ state, n int) {
					p.edit(func(s *settings) { s.baroUnit = cycle([]string{unitInHg, unitHPa, unitMB}, s.baroUnit, n) })
				}}},
			{label: fixed("GPS Status"), open: listGPS},
			{label: fixed("About"), open: listAbout},
			back,
		}
	case listMessages:
		var out []item
		for _, m := range st.msgs {
			out = append(out, item{line: m})
		}
		if len(out) == 0 {
			out = append(out, item{line: "No messages"})
		}
		return append(out, back)
	case listGPS:
		var out []item
		for _, l := range gpsLines(st) {
			out = append(out, item{line: l})
		}
		return append(out, back)
	case listAbout:
		return []item{{line: "G5 (fshub)"}, {line: unitName(st)}, {line: "Not for flight"}, back}
	}
	// the main menu
	var out []item
	out = append(out, headingItem())
	if st.page == pagePFD {
		out = append(out, altitudeItem())
		if st.in.hsiPage {
			out = append(out, item{label: fixed("HSI"), act: func(p *Panel, _ state) { p.showPage(pageHSI) }})
		}
	} else {
		out = append(out, item{label: fixed("PFD"), act: func(p *Panel, _ state) { p.showPage(pagePFD) }})
	}
	if _, ok := st.vlocCourse(); ok {
		out = append(out, courseItem())
	}
	if st.in.gpss {
		out = append(out, item{label: fixed("GPSS"), value: func(st state) string { return onOff(st.gpssOn) },
			act: func(p *Panel, _ state) { p.edit(func(s *settings) { s.gpssOn = !s.gpssOn }) }})
	}
	if st.page == pagePFD && st.afcsOK {
		out = append(out, item{label: fixed("ESP"), value: func(st state) string { return onOff(st.esp) },
			act: func(p *Panel, _ state) { p.edit(func(s *settings) { s.esp = !s.esp }) }})
	}
	if len(st.msgs) > 0 {
		out = append(out, item{label: fixed("Message"), open: listMessages,
			value: func(st state) string { return strconv.Itoa(len(st.msgs)) }})
	}
	return append(out, item{label: fixed("Setup"), open: listSetup}, back)
}

// headingItem is Heading, or Track without a magnetometer (PG 2.1.5,
// 2.2.2).
func headingItem() item {
	return item{label: func(st state) string {
		if _, trk, _ := st.heading(); trk {
			return "Track"
		}
		return "Heading"
	}, value: func(st state) string {
		if !st.apOK {
			return "---°"
		}
		return efis.Deg3(float64(st.ap.HeadingLock))
	}, closes: true, edit: &edit{
		turn: func(p *Panel, _ state, n int) { p.ctl().Inc("HEADING_BUG", 0, n) },
		sync: func(p *Panel, st state) { p.syncHeading(st) },
	}}
}

// altitudeItem is Altitude: the selected altitude, 100 ft a detent (PG
// 2.1.3).
func altitudeItem() item {
	return item{label: fixed("Altitude"), value: func(st state) string {
		if !st.apOK {
			return "-----"
		}
		return strconv.Itoa(int(st.ap.AltitudeTarget)) + "ft"
	}, closes: true, edit: &edit{
		turn: func(p *Panel, _ state, n int) { p.ctl().Inc("AP_ALTITUDE", 0, n) },
		sync: func(p *Panel, st state) {
			if st.airOK {
				p.ctl().Set("AP_ALTITUDE", 0, float32(round(float64(st.air.AltIndFt), 10)))
			}
		},
	}}
}

// courseItem is Course: the VOR or localizer course, shown while the G5
// receives VOR or LOC data (PG 2.3.5).
func courseItem() item {
	return item{label: fixed("Course"), value: func(st state) string {
		crs, _ := st.vlocCourse()
		return efis.Deg3(crs)
	}, closes: true, edit: &edit{
		turn: func(p *Panel, st state, n int) {
			if crs, ok := st.vlocCourse(); ok {
				p.setCourse(geo.Norm360(math.Round(crs) + float64(n)))
			}
		},
		// a push and hold centres the needle on a VOR: fshub's own, as the
		// heading and altitude syncs
		sync: func(p *Panel, st state) {
			if st.cdi.OK && st.cdi.VLOC && st.cdi.BrgOK {
				p.setCourse(math.Round(st.cdi.Brg))
			} else if !st.cdi.OK && st.nav.BrgOK {
				p.setCourse(math.Round(st.nav.Brg))
			}
		},
	}}
}

// brgItem is Bearing Pointer i+1: None, GPS or VLOC (PG 2.2.1.1).
func brgItem(i int) item {
	return item{label: fixed("Bearing Pointer " + strconv.Itoa(i+1)), value: func(st state) string { return st.brg[i] },
		edit: &edit{turn: func(p *Panel, _ state, n int) {
			p.edit(func(s *settings) { s.brg[i] = cycle([]string{brgNone, brgGPS, brgVLOC}, s.brg[i], n) })
		}}}
}

// cycle steps n places on from cur in opts, round the end.
func cycle(opts []string, cur string, n int) string {
	i := 0
	for j, o := range opts {
		if o == cur {
			i = j
		}
	}
	return opts[((i+n)%len(opts)+len(opts))%len(opts)]
}

// gpsLines are the GPS Status page: the fix, the position and the GPS
// altitude.
func gpsLines(st state) []string {
	if !st.gpsOK {
		return []string{"No GPS fix"}
	}
	ns, ew := "N", "E"
	lat, lon := st.gps.Lat, st.gps.Lon
	if lat < 0 {
		ns, lat = "S", -lat
	}
	if lon < 0 {
		ew, lon = "W", -lon
	}
	dm := func(v float64, w int) string {
		d := int(v)
		m := (v - float64(d)) * 60
		s := strconv.Itoa(d)
		for len(s) < w {
			s = "0" + s
		}
		return s + "°" + strconv.FormatFloat(m, 'f', 2, 64) + "'"
	}
	return []string{"3D fix", ns + dm(lat, 2), ew + dm(lon, 3), "GPS ALT " + strconv.Itoa(int(math.Round(float64(st.gps.AltFt)))) + "ft"}
}

// unitName is how the unit is installed.
func unitName(st state) string {
	if st.typ == TypeHSI {
		return "HSI"
	}
	return "Attitude indicator"
}

// selectable reports whether a row can take the cursor.
func (it item) selectable() bool { return it.line == "" }

// selected returns the row under the cursor.
func (st state) selected() (item, bool) {
	its := menuItems(st)
	if st.menu.sel < 0 || st.menu.sel >= len(its) || !its[st.menu.sel].selectable() {
		return item{}, false
	}
	return its[st.menu.sel], true
}

// firstSelectable is the first row the cursor can take.
func firstSelectable(its []item) int {
	for i, it := range its {
		if it.selectable() {
			return i
		}
	}
	return 0
}

// openList shows a menu list with the cursor on its first row (Back on a
// page of text), as it is for st; "" closes the menu.
func (p *Panel) openList(st state, list string) {
	m := menuState{}
	if list != "" {
		m = menuState{open: true, list: list}
		st.menu = m
		m.sel = firstSelectable(menuItems(st))
	}
	p.mu.Lock()
	p.menu = m
	p.mu.Unlock()
}

// closeMenu closes the menu.
func (p *Panel) closeMenu() { p.openList(state{}, "") }

// back is the Back row: the list above, with the row that opened this one
// under the cursor, or the menu closed.
func (p *Panel) back(st state) {
	up := listParents[st.menu.list]
	if up == "" {
		p.closeMenu()
		return
	}
	from := st.menu.list
	st.menu = menuState{open: true, list: up}
	for i, it := range menuItems(st) {
		if it.open == from {
			st.menu.sel = i
		}
	}
	p.mu.Lock()
	p.menu = st.menu
	p.mu.Unlock()
}

// moveSel moves the cursor n selectable rows, within the list.
func (p *Panel) moveSel(st state, n int) {
	its := menuItems(st)
	sel := st.menu.sel
	for n != 0 {
		step := 1
		if n < 0 {
			step = -1
		}
		next := sel + step
		for next >= 0 && next < len(its) && !its[next].selectable() {
			next += step
		}
		if next < 0 || next >= len(its) {
			break
		}
		sel = next
		n -= step
	}
	p.mu.Lock()
	p.menu.sel = sel
	p.mu.Unlock()
}

// showPage shows a page and closes the menu.
func (p *Panel) showPage(page string) {
	p.edit(func(s *settings) { s.page = page })
	p.closeMenu()
}

// Key implements bus.Input.
func (p *Panel) Key(name string, hold bool) {
	if name == "POWER" {
		if hold {
			p.holdPower()
		} else {
			p.pressPower()
		}
		return
	}
	if name != "PUSH" {
		return
	}
	st := p.snapshot()
	if !st.power.on {
		return
	}
	if st.power.backlightOpen {
		p.mu.Lock()
		p.power.backlightOpen = false // a push closes the backlight page (PG 1.4.2)
		p.mu.Unlock()
		return
	}
	if !st.menu.open {
		if hold && st.page == pageHSI {
			p.syncHeading(st) // PG 2.2.2
			return
		}
		p.openList(st, listMain)
		return
	}
	it, ok := st.selected()
	if !ok {
		return
	}
	if st.menu.editing {
		switch {
		case hold && it.edit.sync != nil:
			it.edit.sync(p, st)
		case it.closes:
			p.closeMenu()
		default:
			p.mu.Lock()
			p.menu.editing = false
			p.mu.Unlock()
		}
		return
	}
	switch {
	case it.edit != nil:
		p.mu.Lock()
		p.menu.editing = true
		p.mu.Unlock()
		if hold && it.edit.sync != nil {
			it.edit.sync(p, st) // select and hold: sync at once (PG 2.1.3)
		}
	case it.open != "":
		p.openList(st, it.open)
	case it.act != nil:
		it.act(p, st)
	}
}

// Knob implements bus.Input.
func (p *Panel) Knob(name string, n int) {
	if n == 0 {
		return
	}
	st := p.snapshot()
	switch {
	case !st.power.on:
	case st.power.backlightOpen:
		p.turnBacklight(n)
	case !st.menu.open && st.page == pagePFD:
		p.turnBaro(st, n)
	case !st.menu.open:
		p.ctl().Inc("HEADING_BUG", 0, n) // PG 2.2.2
	case st.menu.editing:
		if it, ok := st.selected(); ok && it.edit != nil {
			it.edit.turn(p, st, n)
		}
	default:
		p.moveSel(st, n)
	}
}

// Touch implements bus.Input: the G5 has no touch screen.
func (p *Panel) Touch(x, y int) {}

// Drag implements bus.Input: the G5 has no touch screen.
func (p *Panel) Drag(x, y, dx, dy int) {}

// turnBaro steps the altimeter setting, 1 hPa a detent: the bus carries
// it in whole hectopascals (PG 2.1.3.1).
func (p *Panel) turnBaro(st state, n int) {
	if !st.airOK {
		return
	}
	v := math.Max(946, math.Min(1084, math.Round(st.baroMB)+float64(n)))
	p.setPending("BARO", v)
	p.ctl().Set("BARO_SETTING_MB", 0, float32(v))
}

// syncHeading sets the heading (or track) bug to the present heading or
// track (PG 2.1.5, 2.2.2).
func (p *Panel) syncHeading(st state) {
	if hdg, _, ok := st.heading(); ok {
		p.ctl().Set("HEADING_BUG", 0, float32(math.Round(hdg)))
	}
}

// setCourse sets NAV 1's course.
func (p *Panel) setCourse(v float64) {
	p.setPending("CRS", v)
	p.ctl().Set("NAV_OBS", 1, float32(v))
}
