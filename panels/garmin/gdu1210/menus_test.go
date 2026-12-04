package gdu1210

import (
	"image"
	"sort"
	"strings"
	"testing"
	"time"
)

// menuKeyNamed returns the key labelled l in menu d (line breaks read as
// spaces).
func menuKeyNamed(t *testing.T, d *menuDef, l string) image.Rectangle {
	t.Helper()
	for _, pg := range d.pages {
		for _, k := range pg {
			if strings.ReplaceAll(k.label, "\n", " ") == l {
				return k.r
			}
		}
	}
	t.Fatalf("menu %q has no key %q", d.title, l)
	return image.Rectangle{}
}

// pilot drives a panel by touch, as on the trainer.
type pilot struct {
	t   *testing.T
	p   *Panel
	now time.Time
}

func newPilot(t *testing.T) *pilot {
	pl := &pilot{t: t, p: New(), now: time.Unix(1000, 0)}
	pl.p.now = func() time.Time { return pl.now }
	return pl
}

func (pl *pilot) tap(r image.Rectangle) { pl.p.Touch(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2) }

// key taps the key labelled l in the open menu of a pane.
func (pl *pilot) key(mfd bool, l string) {
	pl.t.Helper()
	nav, defs := pl.p.set.pm, pfdMenus
	if mfd {
		nav, defs = pl.p.set.mm, mfdMenus
	}
	d := defs[nav.menu]
	if d == nil {
		pl.t.Fatalf("no menu open (want key %q)", l)
	}
	if nav.page < len(d.pages) {
		for _, k := range d.pages[nav.page] {
			if strings.ReplaceAll(k.label, "\n", " ") == l {
				pl.tap(k.r)
				return
			}
		}
	}
	pl.t.Fatalf("menu %q page %d has no key %q", d.title, nav.page, l)
}

// pick taps choice l of the open pick list.
func (pl *pilot) pick(mfd bool, l string) {
	pl.t.Helper()
	nav, defs := pl.p.set.pm, pfdLists
	if mfd {
		nav, defs = pl.p.set.mm, mfdLists
	}
	ld := defs[nav.list]
	if ld == nil {
		pl.t.Fatalf("no pick list open (want %q)", l)
	}
	opts := ld.opts(pl.p.snapshot())
	for i := 0; i < listRows(ld.box) && nav.scroll+i < len(opts); i++ {
		if opts[nav.scroll+i] == l {
			pl.tap(listRow(ld.box, i))
			return
		}
	}
	pl.t.Fatalf("list %q shows no %q", ld.title, l)
}

// typeIn types on the open keypad and presses Enter.
func (pl *pilot) typeIn(keys ...string) {
	pl.t.Helper()
	for _, k := range keys {
		found := false
		for r := 0; r < 4 && !found; r++ {
			for c := 0; c < 3 && !found; c++ {
				x, y := kpDigit(r, c)
				if kpKeyAt(kpSpecs[pl.p.set.kp], image.Pt(x, y)) == k {
					pl.p.Touch(x, y)
					found = true
				}
			}
		}
		if !found {
			pl.t.Fatalf("no keypad key %q for %s", k, pl.p.set.kp)
		}
	}
	pl.tap(kpEnterKey)
}

func (pl *pilot) menu(want string) {
	pl.t.Helper()
	if got := pl.p.set.pm.menu; got != want {
		pl.t.Fatalf("PFD menu %q, want %q", got, want)
	}
}

// TestPFDMenuTree walks the PFD menu and every inner menu by touch (PG 3-2
// to 3-7, trainer), checking each setting changes and Back returns.
func TestPFDMenuTree(t *testing.T) {
	pl := newPilot(t)
	p := pl.p
	back := func() { pl.tap(menuKey) }

	p.Key("MENU", false)
	pl.menu("pfd")

	// Airspeeds: on/off keys, the speed keypad, Restore All Defaults
	pl.key(false, "Airspeeds")
	pl.menu("airspeeds")
	pl.key(false, "Glide")
	if !p.set.vsOn[0] {
		t.Error("Glide bug not on")
	}
	pl.tap(airspeedKeys()[1].r) // the Glide speed
	if p.set.kp != "GLIDE" {
		t.Fatalf("Glide speed key: keypad %q", p.set.kp)
	}
	pl.typeIn("9", "5")
	if p.set.vsKt[0] != 95 || p.set.kp != "" {
		t.Errorf("Glide %v, keypad %q; want 95, closed", p.set.vsKt[0], p.set.kp)
	}
	pl.menu("airspeeds") // Enter leaves the menu open
	pl.key(false, "Restore All Defaults")
	if p.set.vsKt[0] != 0 {
		t.Error("Restore All Defaults kept 95 kt")
	}
	back()
	pl.menu("pfd")

	// Minimums: the keypad straight away, with its source list
	pl.key(false, "Minimums")
	if p.set.kp != "MINS" || p.set.kpIn.Text != "" {
		t.Fatalf("Minimums: keypad %q text %q; want MINS, empty", p.set.kp, p.set.kpIn.Text)
	}
	pl.typeIn("6", "5", "0")
	if !p.set.minsOn || p.set.minsFt != 650 {
		t.Errorf("minimums %v %v, want on 650", p.set.minsOn, p.set.minsFt)
	}
	pl.key(false, "Minimums") // again, then the source key
	pl.tap(minsSrcKey)
	if p.set.pm.list != "minsrc" {
		t.Fatalf("source key: list %q", p.set.pm.list)
	}
	pl.pick(false, "OFF")
	if p.set.minsSrc != minsOff || p.set.minsOn {
		t.Errorf("source OFF: src %d, on %v", p.set.minsSrc, p.set.minsOn)
	}
	pl.tap(kpBackKey)
	pl.menu("pfd")

	// HSI Setup: Bearing Pointers only on the standard HSI
	pl.key(false, "HSI Setup")
	pl.key(false, "Bearing Pointers")
	pl.menu("hsi") // grey with the HSI map on
	pl.key(false, "Overlays")
	pl.menu("overlays")
	pl.key(false, "TOPO")
	if p.set.hsiTopo {
		t.Error("HSI TOPO still on")
	}
	back()
	pl.key(false, "Wx Datalink")
	pl.pick(false, "FIS-B")
	if p.set.wxSrc != 1 {
		t.Errorf("Wx Datalink %d, want FIS-B", p.set.wxSrc)
	}
	pl.key(false, "HSI Map")
	if p.set.hsiMap {
		t.Fatal("HSI Map still on")
	}
	pl.key(false, "Bearing Pointers")
	pl.menu("brg")
	keys := bearingKeys()
	pl.tap(keys[0].r) // pointer 1 on
	pl.tap(keys[3].r) // NAV1
	if !p.set.brgOn[0] || p.set.bearing1 != "NAV1" {
		t.Errorf("pointer 1: on %v source %q; want on NAV1", p.set.brgOn[0], p.set.bearing1)
	}
	pl.tap(keys[6].r) // pointer 2's GPS2: grey with one navigator
	if p.set.bearing2 != "GPS2" {
		t.Errorf("pointer 2 source %q", p.set.bearing2)
	}
	back()
	back()
	pl.menu("pfd")

	// TAWS-B / SVT and its Settings over it
	pl.key(false, "TAWS-B SVT")
	pl.key(false, "Synthetic Terrain")
	if p.set.svt {
		t.Error("SVT still on")
	}
	pl.key(false, "TAWS Inhibit")
	if !p.set.tawsInh {
		t.Error("TAWS not inhibited")
	}
	pl.key(false, "Settings")
	pl.menu("svtset")
	pl.key(false, "Horizon Headings")
	if !p.set.svtHorizon {
		t.Error("Horizon Headings not on")
	}
	back()
	pl.menu("svt")
	back()

	// PFD Setup: two pages; Back from an inner menu returns to its page
	pl.key(false, "PFD Setup")
	pl.menu("setup")
	p.Drag(300, 600, -120, 0)
	if p.set.pm.page != 1 {
		t.Fatalf("swipe: page %d, want 2 of 2", p.set.pm.page)
	}
	pl.key(false, "AGL Field")
	if p.set.aglOn {
		t.Error("AGL Field still on")
	}
	pl.key(false, "G-Meter")
	pl.menu("gmeter")
	pl.key(false, "Style") // a toggle (trainer)
	if !p.set.gGauge || p.set.pm.list != "" {
		t.Error("G-meter style not Gauge")
	}
	back()
	if p.set.pm.menu != "setup" || p.set.pm.page != 1 {
		t.Fatalf("Back from G-Meter: %q page %d; want setup page 2", p.set.pm.menu, p.set.pm.page)
	}
	pl.key(false, "Altitude Setup")
	pl.key(false, "Transition Altitude")
	pl.typeIn("1", "0", "0", "0", "0")
	if p.set.transAlt != 10000 {
		t.Errorf("transition altitude %v", p.set.transAlt)
	}
	back()
	p.Drag(100, 600, 120, 0)
	if p.set.pm.page != 0 {
		t.Fatalf("swipe back: page %d", p.set.pm.page)
	}
	pl.key(false, "Clock/ Timer")
	pl.key(false, "Local Offset") // grey on UTC
	if p.set.kp != "" {
		t.Error("Local Offset opened on UTC")
	}
	pl.key(false, "Time Format")
	pl.pick(false, "Local 24 hour")
	pl.key(false, "Local Offset")
	pl.typeIn("1", "1", "0", "0")
	if p.set.timeFmt != time24 || p.set.localOff != 11 {
		t.Errorf("clock: format %d offset %v; want 24 hour +11", p.set.timeFmt, p.set.localOff)
	}
	back()
	pl.key(false, "TEMP/ DALT")
	pl.key(false, "Density Altitude")
	pl.key(false, "TEMP Units") // a toggle (trainer)
	if !p.set.dalt || !p.set.tempF {
		t.Errorf("temperature: dalt %v °F %v", p.set.dalt, p.set.tempF)
	}
	back()
	pl.key(false, "Wind Field")
	if p.set.windOn {
		t.Error("Wind Field still on")
	}
	pl.key(false, "Menu Timeout")
	pl.typeIn("4", "5")
	if p.set.menuTimeout != 45 {
		t.Errorf("menu timeout %d", p.set.menuTimeout)
	}

	// the menus close by themselves after the Menu Timeout
	pl.now = pl.now.Add(44 * time.Second)
	p.Draw()
	pl.menu("setup")
	pl.now = pl.now.Add(2 * time.Second)
	p.Draw()
	pl.menu("")
}

// TestMFDMenuTree walks the Map, Terrain, Engine and Traffic page menus.
func TestMFDMenuTree(t *testing.T) {
	pl := newPilot(t)
	p := pl.p
	p.setPage(pageMap)
	pl.tap(mapMenuKey)
	if p.set.mm.menu != pageMap {
		t.Fatal("Map Menu not open")
	}
	pl.key(true, "Map View")
	pl.pick(true, "Map 2")
	pl.key(true, "Map Detail")
	pl.pick(true, "Low")
	if p.set.mapView != 1 || p.set.mapDetail != 3 {
		t.Errorf("view %d detail %d", p.set.mapView, p.set.mapDetail)
	}
	pl.key(true, "Airways") // no airway data: grey
	if p.set.mm.list != "" {
		t.Error("Airways opened its list")
	}
	pl.key(true, "Map Setup")
	if p.set.mm.menu != "mapsetup" {
		t.Fatal("Map Setup not open")
	}
	// Map tab: orientation
	_, _, wide := setupRowRects(0)
	pl.tap(wide)
	pl.pick(true, "Track Up")
	if !p.set.trackUp || p.set.northUp {
		t.Errorf("orientation: track %v north %v", p.set.trackUp, p.set.northUp)
	}
	pl.tap(downKey)
	if p.set.setupScroll != 4 {
		t.Errorf("Down: first row %d, want 4", p.set.setupScroll)
	}
	pl.tap(downKey)
	pl.tap(downKey)
	if p.set.setupScroll != 7 {
		t.Errorf("Down to the end: first row %d, want 7", p.set.setupScroll)
	}
	// Aviation tab: NDBs off, their range
	pl.tap(setupTabRect(tabAviation))
	pl.tap(downKey)
	if p.set.setupScroll != 4 {
		t.Fatalf("Aviation Down: %d", p.set.setupScroll)
	}
	main, val, _ := setupRowRects(3) // NDBs
	pl.tap(main)
	if p.set.setupOn[siNDBs] {
		t.Error("NDBs still on")
	}
	pl.tap(val)
	if p.set.mm.list != "setup" || p.set.setupList != siNDBs {
		t.Fatalf("range key: list %q item %d", p.set.mm.list, p.set.setupList)
	}
	// the NDB list is 1 to 50 NM (trainer): four rows, Down scrolls three
	pl.tap(downKey)
	if p.set.mm.scroll != 3 {
		t.Errorf("list Down: first row %d, want 3", p.set.mm.scroll)
	}
	pl.pick(true, "50 NM")
	if p.set.setupRange(siNDBs) != 50 {
		t.Errorf("NDB range %v", p.set.setupRange(siNDBs))
	}
	pl.tap(backKey) // Map Setup to Map Menu
	if p.set.mm.menu != pageMap {
		t.Fatalf("Back from Map Setup: %q", p.set.mm.menu)
	}
	pl.tap(backKey)
	if p.set.mm.menu != "" || p.set.mfdPage != pageMap {
		t.Fatalf("Back from Map Menu: %q on %s", p.set.mm.menu, p.set.mfdPage)
	}

	p.setPage(pageTerr)
	pl.tap(mapMenuKey)
	pl.key(true, "Arc")
	pl.key(true, "Legend")
	pl.key(true, "Flight Plan")
	if !p.set.terrArc || !p.set.terrLegend || !p.set.terrPlan {
		t.Errorf("terrain: arc %v legend %v plan %v", p.set.terrArc, p.set.terrLegend, p.set.terrPlan)
	}
	pl.tap(homeKey)
	if p.set.mfdPage != pageHome || p.set.mm.menu != "" {
		t.Errorf("Home: page %s menu %q", p.set.mfdPage, p.set.mm.menu)
	}

	p.setPage(pageTrfc)
	pl.tap(mapMenuKey) // grey
	if p.set.mm.menu != "" {
		t.Error("the Traffic page's grey Menu key opened a menu")
	}
	p.setPage(pageEng)
	pl.tap(mapMenuKey)
	if p.set.mm.menu != pageEng {
		t.Error("Engine Menu not open")
	}
}

// TestMenuScreens renders every menu and pick list (GDU_SCREENSHOTS saves
// them) and checks each key fits its menu's panel.
func TestMenuScreens(t *testing.T) {
	names := func(m map[string]*menuDef) []string {
		var out []string
		for k := range m {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	for _, id := range names(pfdMenus) {
		d := pfdMenus[id]
		for page := range max(1, len(d.pages)) {
			st := cruise()
			st.hsiMap = id != "brg"
			st.pm = menuNav{menu: id, page: page}
			savePNG(t, "gdu1210-pfdmenu-"+id+"-"+itoaInt(page+1)+".png", draw(st))
			for _, pg := range d.pages {
				for _, k := range pg {
					if !k.r.In(d.panel) {
						t.Errorf("PFD menu %s: key %q %v outside the panel %v", id, k.label, k.r, d.panel)
					}
				}
			}
		}
	}
	for id := range pfdLists {
		st := cruise()
		st.pm = menuNav{menu: "pfd", list: id}
		savePNG(t, "gdu1210-pfdlist-"+id+".png", draw(st))
	}
	for _, id := range names(mfdMenus) {
		st := cruise()
		st.mfdPage = id
		if id == "mapsetup" {
			st.mfdPage = pageMap
		}
		st.mm = menuNav{menu: id}
		savePNG(t, "gdu1210-mfdmenu-"+id+".png", draw(st))
		if id == "mapsetup" {
			for tab := range setupTabNames {
				st.setupTab = tab
				savePNG(t, "gdu1210-mapsetup-"+setupTabNames[tab]+".png", draw(st))
			}
		}
	}
	for id := range mfdLists {
		st := cruise()
		st.mfdPage = pageMap
		st.mm = menuNav{menu: "mapsetup", list: id}
		st.setupList = siTrackVector
		savePNG(t, "gdu1210-mfdlist-"+id+".png", draw(st))
	}
	// the minimums keypad with its source key
	st := cruise()
	st.pm, st.kp = menuNav{menu: "pfd"}, "MINS"
	savePNG(t, "gdu1210-mins-keypad.png", draw(st))
}

// TestSetupSettingsShow checks the PFD Setup choices change the PFD:
// temperature field, clock, G-meter and wind field, and the BARO alert.
func TestSetupSettingsShow(t *testing.T) {
	st := cruise()
	if l, v := tempField(st); l != "SAT" || v != "5°C" {
		t.Errorf("SAT field %q %q", l, v)
	}
	st.tempRef = tempISA
	st.air.OATC = 15 // ISA at 5300 ft is 4.5°C
	if l, v := tempField(st); l != "ISA" || v != "+10°C" {
		t.Errorf("ISA field %q %q", l, v)
	}
	st.dalt = true
	if l, v := tempField(st); l != "DALT" || !strings.HasSuffix(v, "FT") {
		t.Errorf("DALT field %q %q", l, v)
	}
	st = cruise()
	st.timeFmt, st.localOff = time12, 11
	if s, suf := clockText(st, false); s != "05:35" || suf != "PM" {
		t.Errorf("12 hour clock %q %q, want 05:35 PM", s, suf)
	}
	// the BARO alert: above the transition altitude without STD BARO
	st = cruise()
	st.transAlt = 5000
	st.baroMB = 1009
	if !baroAlerting(st) {
		t.Error("no BARO alert at 5300 ft above a 5000 ft transition altitude")
	}
	st.baroMB = 1013.25
	if baroAlerting(st) {
		t.Error("BARO alert with STD BARO above the transition altitude")
	}
	st.baroAlert = false
	st.baroMB = 1009
	if baroAlerting(st) {
		t.Error("BARO alert while off")
	}
}
