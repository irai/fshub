package gi275

import (
	"image"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/garmin/efis"
)

// newOnADI is an MFD turned to its ADI page, for the tests of the ADI.
func newOnADI() *Panel {
	p := New()
	p.set.page = pageADI
	return p
}

// The MFD starts on the HSI. The Large knob turns through the pages and stops at the ends, where a
// further turn flashes the end-of-pages mark on that side; a rapid
// counter-clockwise turn goes to the ADI; a primary ADI has the ADI only
// (GI 275 PG 1.4, trainer).
func TestPageRing(t *testing.T) {
	if p := New(); p.set.page != pageHSI {
		t.Fatalf("the MFD starts on %q, want HSI", p.set.page)
	}
	p := newOnADI()
	last := allPages[len(allPages)-1]
	steps := []struct {
		n    int
		want string
		end  int // the end-of-pages side the turn flashes, 0 for none
	}{{1, allPages[1], 0}, {1, allPages[2], 0}, {-1, allPages[1], 0}, {-1, pageADI, 0}, {-1, pageADI, -1},
		{len(allPages) - 1, last, 0}, {1, last, 1}, {2, last, 1}, {-1, allPages[len(allPages)-2], 0},
		{-2, allPages[len(allPages)-4], 0}, {-3, pageADI, 0}}
	for _, s := range steps {
		p.mu.Lock()
		p.set.endAt, p.set.endSide = time.Time{}, 0
		p.mu.Unlock()
		p.Knob("LARGE", s.n)
		if p.set.page != s.want {
			t.Fatalf("turn %d: page %q, want %q", s.n, p.set.page, s.want)
		}
		if p.set.endSide != s.end || (s.end != 0) == p.set.endAt.IsZero() {
			t.Fatalf("turn %d to %q: end side %d at %v, want %d", s.n, s.want, p.set.endSide, p.set.endAt, s.end)
		}
	}
	if p.set.pageAt.IsZero() {
		t.Error("the page bar's time is not set")
	}

	// the mark flashes at the side turned towards, then goes
	st := cruise()
	st.page, st.endAt, st.endSide = last, st.now, 1
	img := draw(st)
	if !near(img, image.Pt(W-20, H/2), 6, isWhite) {
		t.Error("no end-of-pages mark at the right")
	}
	if near(img, image.Pt(20, H/2), 6, isWhite) {
		t.Error("end-of-pages mark at the left")
	}
	savePNG(t, "gi275-page-end.png", img)
	st.now = st.endAt.Add(endFor)
	if near(draw(st), image.Pt(W-20, H/2), 6, isWhite) {
		t.Error("the end-of-pages mark stays")
	}

	pr := NewWith(installFrom(map[string]string{"unit": "primary"}))
	pr.Knob("LARGE", 2)
	if pr.set.page != pageADI {
		t.Errorf("primary ADI turned to %q", pr.set.page)
	}
	if d := pr.Descriptor(); !d.HasRole(rolePrimaryADI) {
		t.Error("primary ADI without its role")
	}
	if d := New().Descriptor(); d.HasRole(rolePrimaryADI) {
		t.Error("standby unit has the primary ADI role")
	}

	// the two panel types people pick from: the PFD is the primary ADI
	// whatever its unit option, the MFD the standby ADI / MFD
	for _, tc := range []struct {
		typ, unit string
		opts      map[string]string
		pages     []string
		primary   bool
		start     string
	}{
		{TypePFD, unitPrimaryADI, nil, []string{pageADI}, true, pageADI},
		{TypePFD, unitPrimaryADI, map[string]string{"unit": "standby"}, []string{pageADI}, true, pageADI},
		{Type, unitStandby, nil, allPages, false, pageHSI},
	} {
		bp, err := panels.New(tc.typ, panels.Config{Options: tc.opts})
		if err != nil {
			t.Fatal(err)
		}
		gp := bp.(*Panel)
		d := gp.Descriptor()
		if d.Type != tc.typ || gp.in.unit != tc.unit || !slices.Equal(gp.in.pages, tc.pages) || d.HasRole(rolePrimaryADI) != tc.primary {
			t.Errorf("%s %v: type %s, unit %s, pages %v, primary role %v", tc.typ, tc.opts, d.Type, gp.in.unit, gp.in.pages, d.HasRole(rolePrimaryADI))
		}
		if gp.set.page != tc.start {
			t.Errorf("%s %v starts on %q, want %q", tc.typ, tc.opts, gp.set.page, tc.start)
		}
		if _, ok := labels.TypeByName(tc.typ); !ok {
			t.Errorf("%s is not in the panel type registry", tc.typ)
		}
	}
	opts := map[string]string{"unit": "standby"}
	if _, err := panels.New(TypePFD, panels.Config{Options: opts}); err != nil || opts["unit"] != "standby" {
		t.Errorf("the PFD changed its caller's options to %v (%v)", opts, err)
	}

	hsi := NewWith(installFrom(map[string]string{"unit": "primary-hsi"}))
	if hsi.set.page != pageHSI {
		t.Errorf("primary HSI starts on %q", hsi.set.page)
	}
	hsi.Knob("LARGE", -5) // a rapid turn: no ADI page to go to
	if hsi.set.page == pageADI {
		t.Error("primary HSI went to the ADI page")
	}
}

// What the Small knob sets follows the page and the touch buttons, and
// returns to the page's own after a while.
func TestKnobFunction(t *testing.T) {
	st := cruise()
	for page, want := range map[string]string{pageADI: knobBaro, pageHSI: knobHdg, pageCDI: knobCrs,
		pageMap: knobRange, pageTraffic: knobRange, pageTerrain: knobRange, pageData: "", pageFuel: ""} {
		st.page = page
		if got := st.knobFn(); got != want {
			t.Errorf("%s: knob %q, want %q", page, got, want)
		}
	}
	st.page, st.knob = pageADI, knobAlt
	if st.knobFn() != knobAlt {
		t.Error("the Selected Altitude did not take the knob")
	}

	// a touch on a button picks it, and a page change gives the knob back
	p := New()
	p.goPage(pageHSI)
	p.Touch(footRight.Min.X+10, footRight.Min.Y+10)
	if p.set.knob != knobCrs || p.menu.page != "" {
		t.Fatalf("CRS touch: knob %q, menu %q", p.set.knob, p.menu.page)
	}
	p.Touch(footRight.Min.X+10, footRight.Min.Y+10)
	if p.set.knob != knobCrs {
		t.Errorf("second CRS touch: knob %q", p.set.knob)
	}
	p.goPage(pageMap)
	r0 := p.set.mapRange
	p.Knob("SMALL", -1) // counter-clockwise zooms out
	if p.set.mapRange <= r0 {
		t.Errorf("range %v after zooming out from %v", p.set.mapRange, r0)
	}
	p.Knob("SMALL", 1)
	if p.set.mapRange != r0 {
		t.Errorf("range %v, want %v back", p.set.mapRange, r0)
	}
}

// Every page draws from a full state and from an empty one, with the
// buttons, the page bar and an alert.
func TestPageScreens(t *testing.T) {
	st := cruise()
	st.ap, st.apOK = labels.APStateRec{HeadingLock: 190, AltitudeTarget: 6000}, true
	st.selIAS = 140
	st.cdi = efis.Nav{OK: true, Name: "GPS1", Valid: true, Crs: 175, Dev: -0.3, ToFrom: labels.ToFromTo,
		Ident: "KXMP", DisNM: 12.4, DisOK: true, Phase: "TERM", GSOK: true, GSDev: 0.2, VNAVOK: true}
	st.sol, st.solOK = labels.NavSolutionRec{Valid: true, Active: true, ToIdent: "KXMP", BRGMag: 172, DTKMag: 175, XTKNM: 0.3, TKE: 2}, true
	st.bearing[0] = efis.Bearing{Src: "NAV1", OK: true, Brg: 120, Ident: "SY"}
	st.traffic, st.trafficOK = []labels.TrafficRec{{ID: "A", Lat: -33.93, Lon: 151.0, AltFt: 5600}}, true
	st.tas = 1
	st.eng, st.engOK = efis.Engine{RPM: 2400, MAPInHg: 24, FFGPH: 11, EGTF: 1380, CHTF: 360, OilPSI: 60, OilF: 190, FuelPSI: 20}, true
	st.afr, st.afrOK = labels.AirframeRec{LeftMainGal: 30, RightMainGal: 28}, true
	st.engPr = efis.DefaultEngine
	st.fuel.usedGal = 4.2
	empty := state{now: st.now, in: defaultInstall, settings: defaultSettings, profile: efis.DefaultProfile, eng: efis.NoEngine()}
	for _, pg := range allPages {
		st.page, st.pageAt = pg, st.now
		img := draw(st)
		savePNG(t, "gi275-page-"+strings.ReplaceAll(strings.ReplaceAll(pg, " ", ""), "/", "")+".png", img)
		empty.page = pg
		draw(empty)
		switch pg {
		case pageHSI:
			if !near(img, image.Pt(cx, hsiCY-100), 40, isMagenta) {
				t.Error("HSI: no magenta GPS course")
			}
		case pageTraffic, pageTerrain, pageMap:
			if !near(img, image.Pt(footMid.Min.X+footMid.Dx()/2, footMid.Min.Y+2), 4, isCyan) {
				t.Errorf("%s: the Range button has no knob rim", pg)
			}
		}
		if pg != pageTraffic && !near(img, image.Pt(cx, alertBanner.Min.Y+2), 6, isYellow) {
			t.Errorf("%s: no traffic alert", pg)
		}
	}
}

// The MFD Data page: a touch on a field opens its list; the knob and a
// push pick one and go back to the page.
func TestDataField(t *testing.T) {
	p := New()
	p.goPage(pageData)
	r := dataRect(3)
	p.Touch(r.Min.X+10, r.Min.Y+10)
	if p.menu.page != dataPage(3) {
		t.Fatalf("field touch: menu %q", p.menu.page)
	}
	want := slices.Index(dataChoices, "OAT")
	p.Knob("LARGE", want-p.menu.sel)
	p.Key("PUSH", false)
	if p.set.dataFields[3] != "OAT" || p.menu.page != "" {
		t.Errorf("field %q, menu %q", p.set.dataFields[3], p.menu.page)
	}
	if v := dataValue(cruise(), "OAT"); v != "5°C" {
		t.Errorf("OAT %q", v)
	}
}

// A swipe up from the foot of the screen opens the menu; on the Map page
// a drag pans and a push comes back over the aircraft.
func TestSwipeAndPan(t *testing.T) {
	p := New()
	p.goPage(pageHSI)
	p.Drag(cx, H-20, 0, -80)
	if p.menu.page != "main" {
		t.Fatalf("swipe up: menu %q", p.menu.page)
	}
	p.Key("PUSH", false) // Page Options: the HSI's
	if p.menu.page != optPage(pageHSI) {
		t.Errorf("Page Options on the HSI: %q", p.menu.page)
	}
	p.setMenu("")

	st := cruise()
	st.page = pageMap
	p.pan(st, 90, 0) // the map follows the finger right: the centre moves west
	if p.set.panE >= 0 || p.set.panN > 0.01 || p.set.panN < -0.01 {
		t.Errorf("pan east %.2f north %.2f", p.set.panE, p.set.panN)
	}
	p.goPage(pageMap)
	p.push(p.snapshot())
	if p.set.panE != 0 || p.set.panN != 0 {
		t.Error("a push did not centre the map")
	}
}

// Two units, as in an aircraft with a primary ADI and a standby: the
// standby follows the primary on the bus, and reverts to the ADI when
// the primary goes (GI 275 PG 1.4, Reversionary Operation). Both are
// units of the autopilot controls, so the heading bug either sets
// reaches the simulator.
func TestPrimaryAndStandby(t *testing.T) { synctest.Test(t, testPrimaryAndStandby) }

func testPrimaryAndStandby(t *testing.T) {
	r := newRig(t)
	primary := NewWith(installFrom(map[string]string{"unit": "primary"}))
	standby := NewWith(installFrom(map[string]string{"unit": "secondary"}))
	r.ins[0].AddPanel("gi1", primary)
	r.ins[1].AddPanel("gi2", standby)
	waitFor(t, "the standby sees the primary", 5*time.Second, func() bool {
		standby.snapshot()
		standby.mu.Lock()
		defer standby.mu.Unlock()
		return standby.primary.seen
	})
	standby.goPage(pageHSI)
	if st := standby.snapshot(); st.reverted() || st.shown() != pageHSI {
		t.Fatalf("standby reverted with the primary there: %q", st.shown())
	}
	waitFor(t, "the standby sees the simulator", 5*time.Second, func() bool {
		st := standby.snapshot()
		return st.attOK && st.apOK && apKnown(standby)
	})
	standby.Knob("SMALL", 3) // the HSI page's knob: the heading bug
	waitFor(t, "the heading bug reaches the simulator", 5*time.Second, func() bool {
		return slices.Contains(r.fake.SetsCopy(), "set HEADING_BUG 0 3")
	})

	r.ins[0].RemovePanel("gi1")
	waitFor(t, "the standby reverts", 10*time.Second, func() bool { return standby.snapshot().reverted() })
	st := standby.snapshot()
	if st.shown() != pageADI {
		t.Errorf("reverted standby shows %q", st.shown())
	}
	standby.Knob("LARGE", 1)
	if standby.snapshot().shown() != pageADI {
		t.Error("the Large knob left the ADI while reverted")
	}
}
