package gdu1210

import (
	"image"
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/panels/garmin/efis"
)

// mtype types on the open MFD keypad and presses Enter.
func (pl *pilot) mtype(keys ...string) {
	pl.t.Helper()
	spec := mkpSpecOf(pl.p.set.mkp)
	for _, k := range keys {
		found := false
		for r := 0; r < 4 && !found; r++ {
			for c := 0; c < 3 && !found; c++ {
				x, y := mkpDigit(r, c)
				if mkpKeyAt(spec, image.Pt(x, y)) == k {
					pl.p.Touch(x, y)
					found = true
				}
			}
		}
		if !found {
			pl.t.Fatalf("no MFD keypad key %q for %s", k, pl.p.set.mkp)
		}
	}
	pl.tap(enterKey)
}

// TestEngineMenuTree walks the Engine Menu's pages by touch (trainer).
func TestEngineMenuTree(t *testing.T) {
	pl := newPilot(t)
	p := pl.p
	p.setPage(pageEng)
	pl.tap(mapMenuKey)
	if p.set.mm.menu != pageEng {
		t.Fatal("Engine Menu not open")
	}

	// Fuel Computer: EST Fuel Remaining by keypad, the Setup, the table
	pl.key(true, "Fuel Computer")
	pl.key(true, "EST Fuel Remaining")
	if p.set.mkp != "EST" {
		t.Fatalf("EST key: keypad %q", p.set.mkp)
	}
	pl.mtype("4", "0")
	if p.engc.est != 40 || p.set.mkp != "" {
		t.Errorf("EST %v, keypad %q; want 40, closed", p.engc.est, p.set.mkp)
	}
	pl.tap(downKey)
	if p.set.fcScroll != 3 {
		t.Errorf("Down: first row %d, want 3 (the end)", p.set.fcScroll)
	}
	pl.tap(setupKey)
	if p.set.mm.menu != "fuelsetup" {
		t.Fatalf("Setup: menu %q", p.set.mm.menu)
	}
	pl.key(true, "Full Capacity")
	pl.mtype("5", "0")
	pl.key(true, "Aircraft Weight")
	if p.set.fullCap != 50 || p.set.acWeight {
		t.Errorf("setup: full %v weight %v", p.set.fullCap, p.set.acWeight)
	}
	pl.key(true, "Aircraft Weight")
	pl.tap(backKey)
	if p.set.mm.menu != "fuelcomp" || p.set.fcScroll != 0 {
		t.Errorf("Back from Setup: %q row %d", p.set.mm.menu, p.set.fcScroll)
	}
	// the keypad's Cancel keeps the old value
	pl.key(true, "EST Fuel Remaining")
	pl.tap(backKey)
	if p.set.mkp != "" || p.engc.est != 40 {
		t.Errorf("Cancel: keypad %q est %v", p.set.mkp, p.engc.est)
	}
	pl.tap(backKey)

	// Zero Fuel Weight
	pl.key(true, "Zero Fuel Weight")
	pl.mtype("1", "8", "0", "0")
	if p.set.zfw != 1800 {
		t.Errorf("ZFW %v", p.set.zfw)
	}

	// Engine & Flight Hours
	pl.key(true, "Engine & Flight Hours")
	if p.set.mm.menu != "hours" {
		t.Fatalf("hours: %q", p.set.mm.menu)
	}
	pl.tap(backKey)

	// Advisories: on/off, a limit, the scroll
	pl.key(true, "Advisories")
	keys := advKeys(p.snapshot())
	pl.tap(keys[0].r) // High CHT on
	pl.tap(keys[1].r) // its limit
	if p.set.mkp != "ADV0" {
		t.Fatalf("limit key: keypad %q", p.set.mkp)
	}
	pl.mtype("3", "8", "0")
	if !p.set.advOn[advHighCHT] || p.set.advVal[advHighCHT] != 380 {
		t.Errorf("High CHT: on %v limit %v", p.set.advOn[advHighCHT], p.set.advVal[advHighCHT])
	}
	pl.tap(downKey)
	pl.tap(downKey)
	if p.set.advScroll != 4 {
		t.Errorf("advisories Down twice: first row %d, want 4", p.set.advScroll)
	}
	pl.tap(backKey)

	// Engine Temperature: Reset Lean needs lean assist; Lean Assist Alerts
	pl.key(true, "Engine Temperature")
	pl.key(true, "Reset Lean")
	if p.set.mconfirm != "" {
		t.Error("Reset Lean asked without lean assist")
	}
	pl.key(true, "Lean Assist Alerts")
	la := leanAlertKeys()
	pl.tap(la[0].r) // Alert 1: grey until its degrees are set
	if p.set.leanAlertOn[0] {
		t.Error("Alert 1 on with no degrees")
	}
	pl.tap(la[1].r)
	if p.set.mkpIn.Text != "-1" {
		t.Errorf("unset degrees show %q, want -1 (trainer)", p.set.mkpIn.Text)
	}
	pl.mtype("5", "0")
	pl.tap(la[2].r) // Type
	if p.set.leanAlertDeg[0] != 50 || !p.set.leanAlertOn[0] || !p.set.leanAlertLOP[0] {
		t.Errorf("alert 1: %v on %v LOP %v", p.set.leanAlertDeg[0], p.set.leanAlertOn[0], p.set.leanAlertLOP[0])
	}
	pl.tap(backKey)
	pl.tap(backKey)
	pl.tap(backKey)
	if p.set.mm.menu != "" {
		t.Errorf("Back to the page: menu %q", p.set.mm.menu)
	}
}

// TestFuelComputer checks the fuel computer's sums (PG 9-83) and the burn.
func TestFuelComputer(t *testing.T) {
	st := cruise() // 10 GPH, 140 kt
	st.acWeight, st.zfw = true, 1800
	f := fuelOf(st, 40, 2)
	if f.endurH != 4 || f.rangeNM != 560 || f.efficient != 14 {
		t.Errorf("endurance %v range %v efficiency %v; want 4, 560, 14", f.endurH, f.rangeNM, f.efficient)
	}
	if f.total != 39 {
		t.Errorf("gauges %v, want 39", f.total)
	}
	d, ok := efis.DestDistance(st.plan, geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon})
	if !ok || d <= 0 {
		t.Fatalf("destination distance %v %v", d, ok)
	}
	if want := 40 - 10*d/140; math.Abs(f.atDest-want) > 1e-9 {
		t.Errorf("fuel at DEST %v, want %v", f.atDest, want)
	}
	if f.curWt != 1800+40*6 {
		t.Errorf("weight %v", f.curWt)
	}
	if hoursText(4.5) != "4+30" || galText(math.NaN()) != "____" {
		t.Errorf("formats %q %q", hoursText(4.5), galText(math.NaN()))
	}

	p := New()
	t0 := time.Unix(1000, 0)
	p.engc.est = 40
	st.now = t0
	p.updateEngine(&st)
	st.now = t0.Add(3 * time.Second)
	p.updateEngine(&st)
	if want := 40 - 10*3.0/3600; math.Abs(p.engc.est-want) > 1e-9 || math.Abs(p.engc.used-10*3.0/3600) > 1e-9 {
		t.Errorf("after 3 s: est %v used %v", p.engc.est, p.engc.used)
	}
	if p.engc.hobbs <= 0 || p.engc.flight <= 0 || p.engc.tach <= 0 {
		t.Errorf("hours %v %v %v", p.engc.hobbs, p.engc.flight, p.engc.tach)
	}
}

// TestEngineAdvisory raises a High CHT advisory, acknowledges it with the
// Advisory key, and clears it.
func TestEngineAdvisory(t *testing.T) {
	p := New()
	st := cruise()
	st.eng[0].CHTF = 400
	p.set.advOn[advHighCHT] = true
	st.settings = p.set
	p.updateEngine(&st)
	if active, fresh := anyAdvisory(st); !active || !fresh {
		t.Fatalf("advisory active %v fresh %v", active, fresh)
	}
	p.touchAdvisoryKey(st)
	p.updateEngine(&st)
	if _, fresh := anyAdvisory(st); fresh || !p.set.advList {
		t.Errorf("after the key: fresh %v list %v", fresh, p.set.advList)
	}
	st.eng[0].CHTF = 350
	p.updateEngine(&st)
	if active, _ := anyAdvisory(st); active {
		t.Error("advisory still active at 350°F")
	}
	savePNG(t, "gdu1210-eng-advisory.png", draw(func() state { s := cruise(); s.mfdPage = pageEng; s.advTrig[0] = true; return s }()))
}

// TestEngineScreens renders the engine pages.
func TestEngineScreens(t *testing.T) {
	for _, id := range []string{pageEng, "fuelcomp", "fuelsetup", "hours", "advisories", "engtemp", "leanalerts"} {
		st := cruise()
		st.mfdPage, st.mm = pageEng, menuNav{menu: id}
		st.fuel = fuelOf(st, 40, 12)
		st.hobbs, st.flightH, st.tachH = 1.2, 0.9, 1.1
		savePNG(t, "gdu1210-engmenu-"+id+".png", draw(st))
		if d := mfdMenus[id]; d != nil {
			for _, pg := range d.pages {
				for _, k := range pg {
					if !k.r.In(d.panel) {
						t.Errorf("%s: key %q outside the panel", id, k.label)
					}
				}
			}
		}
	}
	st := cruise()
	st.mfdPage, st.mm, st.mkp, st.mkpIn.Text, st.mkpIn.Fresh = pageEng, menuNav{menu: "fuelcomp"}, "EST", "0", true
	st.fuel = fuelOf(st, 0, 0)
	savePNG(t, "gdu1210-engmenu-keypad.png", draw(st))
	st.mkp, st.mm, st.mconfirm = "", menuNav{menu: "engtemp"}, "lean"
	savePNG(t, "gdu1210-engmenu-confirm.png", draw(st))
	st = cruise()
	// 8 gallons at 10 GPH and 140 kt: 112 NM, and 7 NM with the 45 min
	// reserve kept
	st.mfdPage, st.rangeNM = pageMap, 150
	st.fuel = fuelOf(st, 8, 0)
	img := draw(st)
	savePNG(t, "gdu1210-map-fuelring.png", img)
	if count(img, mfdRect, efis.Yellow) == 0 || count(img, mfdRect, efis.Green) == 0 {
		t.Error("no yellow and green fuel range rings")
	}
}
