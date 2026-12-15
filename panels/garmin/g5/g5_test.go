package g5

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/simtest"
)

// cruise is a state in level cruise with every source valid, on a VOR.
func cruise() state {
	return state{
		now:      time.Unix(0, 0),
		in:       defaultInstall,
		typ:      Type,
		settings: defaultSettings,
		power:    powerState{on: true, battPct: 100},
		att:      labels.AttitudeRec{HeadingMag: 166, HeadingTrue: 178},
		attOK:    true,
		air:      labels.AirDataRec{IAS: 132, TAS: 140, AltIndFt: 5300, BaroMB: 1009, OATC: 5},
		airOK:    true,
		gps:      labels.GPSPositionRec{Lat: -33.9, Lon: 151, AltFt: 5420, GSKt: 150, TrackTrue: 184, Fix: true},
		gpsOK:    true,
		sim:      labels.SimInfoRec{MagVar: 12},
		simOK:    true,
		ap:       labels.APStateRec{HeadingLock: 170, AltitudeTarget: 6000},
		apOK:     true,
		nav:      efis.VLOC{Crs: 160, Dev: 0.4, Valid: true, ToFrom: labels.ToFromTo, Ident: "SY", Brg: 158, BrgOK: true},
		navOK:    true,
		tasKt:    140,
		baroMB:   1009,
		profile:  efis.DefaultProfile,
	}
}

func draw(st state) *image.RGBA {
	c := gfx.New(W, H)
	render(c, st)
	return c.Img
}

func savePNG(t *testing.T, name string, img image.Image) {
	dir := os.Getenv("G5_SCREENSHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func isSky(c color.RGBA) bool    { return c.B > 2*c.R/1 && c.B > c.G && c.B > 0x60 }
func isGround(c color.RGBA) bool { return c.R > c.B && c.G > c.B && c.R > 0x50 }
func isRed(c color.RGBA) bool    { return c.R > 0xc0 && c.G < 0x40 && c.B < 0x40 }
func isMagenta(c color.RGBA) bool {
	return c.R > 0xc0 && c.G < 0x60 && c.B > 0xc0
}
func isGreen(c color.RGBA) bool { return c.G > 0xc0 && c.R < 0x60 && c.B < 0x60 }
func isCyan(c color.RGBA) bool  { return c.G > 0xc0 && c.B > 0xc0 && c.R < 0x60 }

// near reports whether a pixel within d of p satisfies f.
func near(img *image.RGBA, p image.Point, d int, f func(color.RGBA) bool) bool {
	for dx := -d; dx <= d; dx++ {
		for dy := -d; dy <= d; dy++ {
			if f(img.RGBAAt(p.X+dx, p.Y+dy)) {
				return true
			}
		}
	}
	return false
}

// any reports whether a pixel in r satisfies f.
func anyIn(img *image.RGBA, r image.Rectangle, f func(color.RGBA) bool) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if f(img.RGBAAt(x, y)) {
				return true
			}
		}
	}
	return false
}

// The attitude: sky above the aircraft symbol and ground below in level
// flight; nose up moves the horizon down (PG 2.1.2).
func TestAttitude(t *testing.T) {
	st := cruise()
	img := draw(st)
	savePNG(t, "g5-pfd.png", img)
	if !isSky(img.RGBAAt(adiCX+30, adiCY-30)) || !isGround(img.RGBAAt(adiCX+30, adiCY+30)) {
		t.Errorf("level: above %v, below %v", img.RGBAAt(adiCX+30, adiCY-30), img.RGBAAt(adiCX+30, adiCY+30))
	}
	st.att.Pitch = 8 // 40 px at 5 px/°
	img = draw(st)
	if !isSky(img.RGBAAt(adiCX+30, adiCY+20)) {
		t.Errorf("nose up: %v below the symbol, want sky", img.RGBAAt(adiCX+30, adiCY+20))
	}
	st = cruise()
	st.att.Roll = 30
	img = draw(st)
	savePNG(t, "g5-pfd-bank.png", img)
	// in a right bank the horizon's right side rises
	if !isGround(img.RGBAAt(adiCX+45, adiCY-10)) {
		t.Errorf("right bank: %v right of the symbol, want ground", img.RGBAAt(adiCX+45, adiCY-10))
	}
}

// Failures: no attitude is a red X and ATTITUDE FAIL; no heading shows the
// GPS track in magenta; with neither the heading tape is a red X (PG
// 1.4.1).
func TestFailures(t *testing.T) {
	st := cruise()
	st.attOK = false
	img := draw(st)
	savePNG(t, "g5-attitude-fail.png", img)
	if !anyIn(img, image.Rect(60, 80, 100, 120), isRed) {
		t.Error("attitude fail: no red X")
	}
	// the heading readout is the GPS track, magenta
	if hdg, trk, ok := st.heading(); !ok || !trk || int(hdg+0.5) != 172 {
		t.Errorf("heading() = %v %v %v, want the track 172 magnetic", hdg, trk, ok)
	}
	if !anyIn(img, image.Rect(W/2-20, 2, W/2+20, 20), isMagenta) {
		t.Error("track readout not magenta")
	}
	st.gpsOK = false
	img = draw(st)
	if !anyIn(img, hdgTape, isRed) {
		t.Error("no heading or track: no red X on the tape")
	}
	if _, _, ok := st.heading(); ok {
		t.Error("heading() ok with neither source")
	}
}

// The HSI page: the rose, the green VOR course and the cyan heading bug
// (PG 2.2).
func TestHSIPage(t *testing.T) {
	st := cruise()
	st.page = pageHSI
	img := draw(st)
	savePNG(t, "g5-hsi.png", img)
	// the course pointer at 160° with heading 166 points up, a little left
	if !anyIn(img, image.Rect(roseCX-20, roseCY-roseR+12, roseCX+6, roseCY-roseR+30), isGreen) {
		t.Error("no green course pointer at the top of the rose")
	}
	// the heading bug at 170°, just right of the lubber line
	if !anyIn(img, image.Rect(roseCX, roseCY-roseR-2, roseCX+20, roseCY-roseR+10), isCyan) {
		t.Error("no cyan heading bug at the top of the rose")
	}
	// the bearing pointer on VLOC
	st.brg[0] = brgVLOC
	st.bearing[0] = efis.Bearing{Src: "NAV1", OK: true, Brg: 76}
	img = draw(st)
	savePNG(t, "g5-hsi-brg.png", img)
	// 76 - 166 = -90: the pointer runs across, its head on the left
	if !anyIn(img, image.Rect(roseCX-roseR+6, roseCY-4, roseCX-ringR, roseCY+4), isCyan) {
		t.Error("no cyan bearing pointer on the left")
	}
	// no heading and no track: no rose, a red X
	st.attOK, st.gpsOK = false, false
	img = draw(st)
	if !near(img, image.Pt(roseCX-60, roseCY-60), 4, isRed) {
		t.Error("no red X without heading")
	}
}

// The tapes' numbers and the selected altitude alert (PG 2.1.3.2).
func TestAltitudeAlert(t *testing.T) {
	st := cruise()
	st.altAlert, st.altFlash = efis.Alert1000, true
	savePNG(t, "g5-alt-alert.png", draw(st))
	st = cruise()
	st.altAlert, st.altFlash = efis.AlertDeviate, true
	img := draw(st)
	savePNG(t, "g5-alt-dev.png", img)
	if !anyIn(img, selAltBox, func(c color.RGBA) bool { return c.R > 0xc0 && c.G > 0xc0 && c.B < 0x40 }) {
		t.Error("deviation: selected altitude not yellow")
	}
}

// The autopilot box: active green, armed white, the reference beside the
// vertical mode (PG 3.2.6, 3.3.4).
func TestAPBox(t *testing.T) {
	st := cruise()
	st.afcs = labels.AFCSStateRec{AP: true, FD: true, YD: true, LatActive: "HDG", LatArmed: "GPS", VertActive: "VS",
		VertArm1: "ALTS", VSRefFPM: 500, FDPitch: 2, FDBank: 5}
	st.afcsOK = true
	m := st.apModes()
	if m.lat != "HDG" || m.latArm != "GPS" || m.vert != "VS" || m.vertArm != "ALTS" || m.vertRef != "500fpm" || !m.ap {
		t.Errorf("modes %+v", m)
	}
	img := draw(st)
	savePNG(t, "g5-ap.png", img)
	if !anyIn(img, apBox, isGreen) {
		t.Error("no green active modes")
	}
	// the simulator's autopilot
	st = cruise()
	st.ap.Master, st.ap.HeadingHold, st.ap.AltitudeHold, st.ap.AltitudeLock = true, true, true, 6000
	m = st.apModes()
	if m.lat != "HDG" || m.vert != "ALT" || m.vertRef != "6000ft" {
		t.Errorf("sim modes %+v", m)
	}
	// all off: no box
	st = cruise()
	if st.apModes().shown() {
		t.Error("box shown with the autopilot off")
	}
}

// Unusual attitude takes the HSI page back to the PFD (PG 1.5.1 note).
func TestUnusual(t *testing.T) {
	st := cruise()
	for _, c := range []struct {
		pitch, roll float32
		want        bool
	}{{0, 0, false}, {31, 0, true}, {-21, 0, true}, {0, 61, true}, {0, -61, true}, {25, 55, false}} {
		st.att.Pitch, st.att.Roll = c.pitch, c.roll
		if got := st.unusual(); got != c.want {
			t.Errorf("pitch %v roll %v: unusual %v", c.pitch, c.roll, got)
		}
	}
}

// The wind from the GAD 13 (PG 4.2): flying 180 true at 140 kt TAS with a
// ground track of 180 at 120 kt is a 20 kt headwind from 180 true.
func TestWind(t *testing.T) {
	st := cruise()
	st.att.HeadingTrue, st.gps.TrackTrue, st.gps.GSKt, st.tasKt = 180, 180, 120, 140
	st.sim.MagVar = 0
	dir, kt, ok := st.wind()
	if !ok || int(dir+0.5) != 180 || int(kt+0.5) != 20 {
		t.Errorf("wind %v/%v %v, want 180/20", dir, kt, ok)
	}
	st.in.gad13 = false
	if _, _, ok := st.wind(); ok {
		t.Error("wind without a GAD 13")
	}
}

// The menu: open with a push, move with the knob, select with a push; the
// HSI item changes page; Setup (on the HSI page) and Back (PG 1.5.2, 2.2,
// 2.2.1.1). The attitude indicator's HSI page is off unless the installer
// enables it (IM 5.3.1).
func TestMenu(t *testing.T) {
	labelsOf := func(p *Panel) string {
		var out []string
		st := p.snapshot()
		for _, it := range menuItems(st) {
			if it.line != "" {
				out = append(out, it.line)
				continue
			}
			out = append(out, it.label(st))
		}
		return strings.Join(out, ",")
	}
	if q := New(); true {
		q.Key("PUSH", false)
		if got := labelsOf(q); got != "Heading,Altitude,Back" {
			t.Fatalf("default ADI menu %q", got)
		}
	}
	p := NewWith(installFrom(map[string]string{"hsi": "on"}))
	p.Key("PUSH", false)
	if got := labelsOf(p); got != "Heading,Altitude,HSI,Back" {
		t.Fatalf("PFD menu %q", got)
	}
	savePNG(t, "g5-menu.png", p.Draw())
	p.Knob("KNOB", 2)
	p.Key("PUSH", false) // HSI
	if st := p.snapshot(); st.page != pageHSI || st.menu.open {
		t.Fatalf("after HSI: page %s, menu open %v", st.page, st.menu.open)
	}
	p.Key("PUSH", false)
	if got := labelsOf(p); got != "Heading,PFD,Setup,Back" {
		t.Fatalf("HSI menu %q", got)
	}
	p.Knob("KNOB", 2)
	p.Key("PUSH", false) // Setup
	if got := labelsOf(p); got != "Bearing Pointer 1,Bearing Pointer 2,Back" {
		t.Fatalf("Setup %q", got)
	}
	p.Key("PUSH", false) // Bearing Pointer 1: edit
	p.Knob("KNOB", 1)    // GPS
	p.Key("PUSH", false) // done
	p.Knob("KNOB", 1)
	p.Key("PUSH", false)
	p.Knob("KNOB", 2) // VLOC
	p.Key("PUSH", false)
	st := p.snapshot()
	if st.brg != [2]string{brgGPS, brgVLOC} || st.menu.editing {
		t.Fatalf("settings: brg %q, editing %v", st.brg, st.menu.editing)
	}
	savePNG(t, "g5-setup.png", p.Draw())
	p.Knob("KNOB", 10)   // the cursor stops on Back
	p.Key("PUSH", false) // back to the main menu, on Setup
	st = p.snapshot()
	if st.menu.list != listMain || st.menu.sel != 2 {
		t.Fatalf("Back: list %q sel %d", st.menu.list, st.menu.sel)
	}
	p.Knob("KNOB", 1)
	p.Key("PUSH", false) // Back closes the menu
	if p.snapshot().menu.open {
		t.Fatal("menu still open")
	}
	// the G5 HSI starts on the HSI page (IM 5.9.2)
	if h := NewHSI(); h.snapshot().page != pageHSI {
		t.Error("G5 HSI not on the HSI page")
	}
}

// Installer settings from panel options (IM 5.3.1).
func TestInstallOptions(t *testing.T) {
	in := installFrom(nil)
	if in.hsiPage || !in.gpsData || in.baro != unitInHg || !in.autoOff || !in.tone || in.hdgSync || in.stdTurn {
		t.Errorf("defaults %+v", in)
	}
	in = installFrom(map[string]string{"hsi": "on", "gpsdata": "hide", "baro": "hPa", "autooff": "never", "tone": "off",
		"hdgsync": "on", "stdturn": "show", "pointer": "sky", "espbank": "55"})
	if !in.hsiPage || in.gpsData || in.baro != unitHPa || in.autoOff || in.tone || !in.hdgSync || !in.stdTurn ||
		!in.skyPointer || in.espBank != 55 {
		t.Errorf("options %+v", in)
	}
	st := cruise()
	st.in.baro = unitHPa
	st.in.gpsData = false
	st.in.stdTurn = true
	img := draw(st)
	savePNG(t, "g5-options.png", img)
	if anyIn(img, gsBox, isMagenta) {
		t.Error("ground speed shown with the GPS data field hidden")
	}
}

// The CDI is above the slip/skid ball and is not displayed when the
// deviation is not valid (PG 2.3.1).
func TestCDI(t *testing.T) {
	st := cruise()
	img := draw(st)
	if !anyIn(img, image.Rect(adiCX-40, cdiY-6, adiCX+40, cdiY+6), isGreen) {
		t.Error("no green VOR deviation bar")
	}
	if cdiY >= slipY || slipY >= turnY {
		t.Errorf("order: CDI %d, ball %d, turn rate %d", cdiY, slipY, turnY)
	}
	st.nav.Valid = false
	img = draw(st)
	if anyIn(img, image.Rect(adiCX-40, cdiY-6, adiCX+40, cdiY+6), isGreen) {
		t.Error("CDI shown with no valid deviation")
	}
}

// The altitude alert tone: once as each alert starts (PG 2.1.3.2).
func TestTone(t *testing.T) {
	var a aural
	for _, s := range []int{efis.AlertNone, efis.Alert1000, efis.Alert1000, efis.AlertNone, efis.Alert200, efis.AlertDeviate} {
		a.observe(s)
	}
	if a.seq != 3 || len(a.queue) != 3 || !a.queue[0].Tone {
		t.Errorf("tones %d %+v", a.seq, a.queue)
	}
}

// Heading Bug Auto Sync Mode (PG 3.3.5.2.1): allowed with the autopilot
// engaged in a navigation lateral mode; Heading reads SYNC; HDG SYNC shows.
func TestAutoSync(t *testing.T) {
	st := cruise()
	st.afcs = labels.AFCSStateRec{AP: true, FD: true, LatActive: "GPS", VertActive: "ALT"}
	st.afcsOK = true
	if !st.autoSyncAllowed() {
		t.Error("not allowed in GPS with the AP on")
	}
	st.afcs.LatActive = "HDG"
	if st.autoSyncAllowed() {
		t.Error("allowed in HDG")
	}
	st.afcs.LatActive, st.afcs.AP = "LOC", false
	if st.autoSyncAllowed() {
		t.Error("allowed with the AP off")
	}
	st.afcs.AP = true
	st.syncing = true
	if v := headingItem().value(st); v != "SYNC" {
		t.Errorf("Heading value %q", v)
	}
	img := draw(st)
	savePNG(t, "g5-hdg-sync.png", img)
	if !anyIn(img, image.Rect(2, 28, 48, 44), isCyan) {
		t.Error("no HDG SYNC annunciator")
	}
	// without the installer's setting a hold syncs once
	p := New()
	p.setSyncing(false)
	headingItem().edit.sync(p, st)
	if p.snapshot().syncing {
		t.Error("Auto Sync without the installer's setting")
	}
}

// The settings survive a restart (they are saved as JSON).
func TestSaved(t *testing.T) {
	s := defaultSettings
	s.brg, s.backlight, s.blAuto, s.esp, s.gpssOn = [2]string{brgVLOC, brgGPS}, 40, false, false, true
	back := defaultSettings
	savedOf(s).apply(&back)
	back.page = s.page
	if back != s {
		t.Errorf("round trip %+v, want %+v", back, s)
	}
	bad := saved{Brg: [2]string{"x", "y"}, Backlight: 500}
	back = defaultSettings
	bad.apply(&back)
	if back.brg != defaultSettings.brg || back.backlight > 100 {
		t.Errorf("bad values taken: %+v", back)
	}
}

// tick moves p's power on a second.
func tick(p *Panel, now *time.Time, external, ground bool) {
	*now = now.Add(time.Second)
	p.mu.Lock()
	p.updatePower(*now, external, ground)
	p.mu.Unlock()
}

// Power: the battery drains with external power lost in flight and shows;
// a hold turns the unit off; a press turns it on, aligning (PG 1.3, 2.1.7).
func TestPower(t *testing.T) {
	now := time.Unix(1000, 0)
	p := New()
	p.now = func() time.Time { return now }
	for i := 0; i < 60; i++ {
		tick(p, &now, false, false)
	}
	st := p.snapshot()
	if !st.power.on || !st.power.onBatt || st.power.battPct >= 100 || !st.showBattery() {
		t.Fatalf("on battery: %+v, shown %v", st.power, st.showBattery())
	}
	if len(st.msgs) == 0 || st.msgs[0] != "External Power Lost" || !st.msgNew {
		t.Errorf("messages %q new %v", st.msgs, st.msgNew)
	}
	savePNG(t, "g5-battery.png", p.Draw())
	// external power back: charging
	tick(p, &now, true, false)
	if st := p.snapshot(); st.power.onBatt || !st.power.charging || st.showBattery() {
		t.Errorf("charging: %+v", st.power)
	}
	// the power button: the backlight page, Auto, off and on
	p.Key("POWER", false)
	if st := p.snapshot(); !st.power.backlightOpen || !st.showBattery() {
		t.Error("power press: no backlight page")
	}
	p.Knob("KNOB", -4)
	if st := p.snapshot(); st.blAuto || st.backlight != 80 {
		t.Errorf("backlight %d auto %v", st.backlight, st.blAuto)
	}
	savePNG(t, "g5-backlight.png", p.Draw())
	p.Key("POWER", false) // Auto
	p.Key("PUSH", false)  // close
	if st := p.snapshot(); !st.blAuto || st.power.backlightOpen {
		t.Errorf("Auto %v, page open %v", st.blAuto, st.power.backlightOpen)
	}
	p.Key("POWER", true)
	if p.snapshot().power.on {
		t.Fatal("hold: still on")
	}
	img := p.Draw().(*image.RGBA)
	if anyIn(img, img.Bounds(), func(c color.RGBA) bool { return c.R|c.G|c.B != 0 }) {
		t.Error("off: screen not dark")
	}
	p.Key("POWER", false)
	if st := p.snapshot(); !st.power.on || !st.aligning() {
		t.Error("press: not on and aligning")
	}
	now = now.Add(alignFor)
	if p.snapshot().aligning() {
		t.Error("still aligning")
	}
	// no battery: off with the aircraft's power, on when it is back
	q := NewWith(install{battery: battNone})
	q.now = func() time.Time { return now }
	tick(q, &now, false, false)
	q.Key("POWER", false)
	if q.snapshot().power.on {
		t.Error("no battery: on without power")
	}
	tick(q, &now, true, false)
	if !q.snapshot().power.on {
		t.Error("no battery: not on when power is applied")
	}
}

// Automatic Power Off, On Ground Only (IM 5.3.1): power lost on the
// ground turns the unit off; turned on again it runs on the battery.
func TestAutoOff(t *testing.T) {
	now := time.Unix(1000, 0)
	p := New()
	p.now = func() time.Time { return now }
	tick(p, &now, true, true)
	tick(p, &now, false, true)
	if p.snapshot().power.on {
		t.Fatal("still on after power lost on the ground")
	}
	p.Key("POWER", false)
	tick(p, &now, false, true)
	if st := p.snapshot(); !st.power.on || !st.power.onBatt {
		t.Errorf("turned on again: %+v", st.power)
	}
	q := NewWith(installFrom(map[string]string{"autooff": "never"}))
	q.now = func() time.Time { return now }
	tick(q, &now, false, true)
	if !q.snapshot().power.on {
		t.Error("autooff=never: off on the ground")
	}
}

// The other screens, for the record.
func TestScreens(t *testing.T) {
	st := cruise()
	st.air.IAS = 160
	st.iasTrend = 12
	st.turnRate = 3
	st.cdi = efis.Nav{OK: true, Name: "GPS1", Valid: true, Crs: 172, Dev: -0.3, ToFrom: labels.ToFromTo, Ident: "KXMP",
		DisNM: 12.4, DisOK: true, Phase: "TERM", GSOK: true, GSDev: 0.2}
	savePNG(t, "g5-pfd-gps.png", draw(st))
	st.page = pageHSI
	st.brg = [2]string{brgGPS, brgVLOC}
	st.bearing = [2]efis.Bearing{{Src: "GPS1", OK: true, Brg: 200}, {Src: "NAV1", OK: true, Brg: 120}}
	savePNG(t, "g5-hsi-gps.png", draw(st))
	st.in.gpss, st.gpssOn = true, true
	savePNG(t, "g5-hsi-gpss.png", draw(st))
}

// rig is a gateway whose sim panel runs a fake simulator, and a second
// instance for the display, as in a networked cockpit.
type rig struct {
	fake *simtest.FakeSim
	ins  []*bus.Instance
}

func newRig(t *testing.T) *rig {
	r := &rig{fake: simtest.New()}
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = sim.Hooks{NoReal: true, Extensions: []sim.Extension{sim.Avsys{}, sim.Actuators{}},
				DemoOn: func() bool { return true }, NewDemo: func() fs.FlightSimulatorInterface { return r.fake }}
		}
		in, err := bus.New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		r.ins = append(r.ins, in)
	}
	return r
}

func waitFor(t *testing.T, what string, d time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// sets lists the fake simulator's sets of the named variables.
func sets(log []string, vars ...string) string {
	var out []string
	for _, w := range log {
		f := strings.Fields(w)
		if len(f) > 1 && f[0] == "set" {
			for _, v := range vars {
				if f[1] == v {
					out = append(out, w)
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.Fields(out[i])[1] < strings.Fields(out[j])[1] })
	return strings.Join(out, "; ")
}

// The display on a second instance reads the simulator through the
// gateway; its knob sets the altimeter and, on the HSI page, the heading
// bug through the autopilot system.
func TestOnTheBus(t *testing.T) { synctest.Test(t, testOnTheBus) }

func testOnTheBus(t *testing.T) {
	r := newRig(t)
	r.fake.Update(func(f *simtest.FakeSim) {
		f.CI.PitchDegrees, f.CI.HeadingIndicator, f.CI.BaroSettingMB = 2, 166, 1009
	})
	p := New()
	r.ins[1].AddPanel("g5", p)
	waitFor(t, "the display sees the simulator", 5*time.Second, func() bool {
		st := p.snapshot()
		_, ok := p.ctl().APC()
		return st.attOK && st.airOK && ok
	})
	st := p.snapshot()
	if st.att.HeadingMag != 166 || st.baroMB != 1009 {
		t.Errorf("snapshot: heading %v, baro %v", st.att.HeadingMag, st.baroMB)
	}
	savePNG(t, "g5-bus.png", p.Draw())
	p.Knob("KNOB", 2) // 1011 hPa
	want := "set BARO_SETTING_MB 0 1011"
	waitFor(t, "the altimeter setting", 5*time.Second, func() bool {
		return sets(r.fake.SetsCopy(), "BARO_SETTING_MB") == want
	})
	// the heading bug from the menu: Heading, two detents right
	hdg := p.snapshot().ap.HeadingLock
	p.Key("PUSH", false)
	p.Key("PUSH", false)
	p.Knob("KNOB", 2)
	waitFor(t, "the heading bug", 5*time.Second, func() bool {
		return p.snapshot().ap.HeadingLock == (hdg+2)%360
	})
	if p.Key("PUSH", false); p.snapshot().menu.open {
		t.Error("the push after Heading leaves the menu open")
	}
}
