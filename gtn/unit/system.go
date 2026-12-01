package unit

import (
	"fmt"
	"image"
	"time"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// ---- System (pilot's guide section 15) ----

// sysTiles are the GTN 625's System tiles; the GTN 635's are sys635Tiles.
var sysTiles = []tile{
	{"System\nStatus", iconSystem, func(*Unit) page { return &gtnSysStatusPage{} }, false},
	{"GPS\nStatus", iconRAIM, func(*Unit) page { return &gtnGPSStatusPage{} }, false},
	// the simulator is the unit's external equipment: its output settings
	{"External\nLRUs", iconLogs, func(*Unit) page { return &simOutPage{} }, false},
	{"Setup", iconSystem, func(*Unit) page { return &setupPage{} }, false},
	{"Alerts", iconNotam, func(*Unit) page { return &gtnAlertsPage{} }, false},
	{"User\nFields", iconMenu, func(*Unit) page { return &userFieldsPage{} }, false},
	{"Units", iconDALT, func(*Unit) page { return &gtnUnitsPage{} }, false},
	{"Audio", iconFreq, func(*Unit) page { return &gtnAudioPage{} }, false},
	{"Backlight", iconClean, func(*Unit) page { return &gtnBacklightPage{} }, false},
	{"Connext\nSetup", iconFreq, nil, false},
}

type sysMenu struct{ tilePage }

func (p *sysMenu) title() string { return "System" }

func (p *sysMenu) keys(u *Unit) frameKeys {
	return frameKeys{right: p.upDown(u, len(u.systemTiles()))}
}

func (p *sysMenu) knob(u *Unit, k Knob, n int)    { p.scroll(n, len(u.systemTiles())) }
func (p *sysMenu) drag(u *Unit, x, y, dx, dy int) { p.dragTiles(dy, len(u.systemTiles())) }

func (p *sysMenu) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconSystem, "System")
	p.drawTiles(u, c, r, u.systemTiles())
}

// ---- settings ----

// setupSettings are the System - Setup choices.
type setupSettings struct {
	localOffset time.Duration // local time = UTC + offset
	timeFormat  int           // timeLocal24 (trainer), timeLocal12, timeUTC
	rwySurface  int           // surfaceAny, surfaceHard, surfaceHardSoft (trainer), surfaceWater
	minRwyFt    int
	userApts    bool // include user airports (trainer: on)
	abcKeys     bool // keyboard ABC instead of QWERTY
}

const (
	timeLocal24 = iota
	timeLocal12
	timeUTC
)

var timeFormatNames = [...]string{"Local 24 hour", "Local 12 hour", "UTC"}

const (
	surfaceAny = iota
	surfaceHard
	surfaceHardSoft
	surfaceWater
)

var surfaceNames = [...]string{"Any", "Hard Only", "Hard / Soft", "Water"}

func defaultSetup() setupSettings {
	return setupSettings{timeFormat: timeLocal24, rwySurface: surfaceHardSoft, userApts: true}
}

// clock formats a time as the Date/Time setup says: the time and its
// suffix ("LCL" or "UTC").
func (u *Unit) clock(t time.Time) (string, string) {
	t = t.UTC()
	switch u.setup.timeFormat {
	case timeUTC:
		return t.Format("15:04"), "UTC"
	case timeLocal12:
		lt := t.Add(u.setup.localOffset)
		return lt.Format("3:04"), lt.Format("PM")
	}
	return t.Add(u.setup.localOffset).Format("15:04"), "LCL"
}

// offset is the shown time zone's offset from UTC.
func (u *Unit) offset() time.Duration {
	if u.setup.timeFormat == timeUTC {
		return 0
	}
	return u.setup.localOffset
}

// zone is the suffix of times shown ("LCL" or "UTC").
func (u *Unit) zone() string {
	if u.setup.timeFormat == timeUTC {
		return "UTC"
	}
	return "LCL"
}

// localTime is t in the shown time zone (as a UTC-labelled time).
func (u *Unit) localTime(t time.Time) time.Time { return t.UTC().Add(u.offset()) }

// fromLocalDate turns a date and time entered in the shown zone into UTC.
func (u *Unit) fromLocalDate(y, mo, d, h, m int) time.Time {
	return time.Date(y, time.Month(mo), d, h, m, 0, 0, time.UTC).Add(-u.offset())
}

// nearestFilter applies the Nearest Airport criteria (guide 15.4.3).
func (u *Unit) nearestFilter(w *navdb.Waypoint) bool {
	s := u.setup
	if w.Kind == navdb.User {
		return s.userApts
	}
	if s.rwySurface == surfaceWater {
		return w.SubType == "seaplane_base"
	}
	if len(w.Runways) == 0 {
		return s.minRwyFt == 0 && s.rwySurface != surfaceHard
	}
	for _, r := range w.Runways {
		if r.LengthFt < s.minRwyFt {
			continue
		}
		if s.rwySurface == surfaceHard && !r.Hard {
			continue
		}
		return true
	}
	return false
}

// ---- System - Setup ----

type setupPage struct{}

func (p *setupPage) title() string        { return "System - Setup" }
func (p *setupPage) keys(*Unit) frameKeys { return frameKeys{} }

// geometry (trainer, scaled)
var (
	setupTiles = [3]image.Rectangle{image.Rect(88, 32, 201, 132), image.Rect(216, 32, 328, 132), image.Rect(343, 32, 455, 132)}
	setupRow2  = [2]image.Rectangle{image.Rect(127, 162, 240, 225), image.Rect(303, 162, 416, 225)}
)

// GTN 635 Setup geometry (trainer): CDI, Date / Time and Keyboard on the
// first row; Nearest Airport, COM and Crossfill on the second.
var (
	setup635Tiles = [4]image.Rectangle{image.Rect(92, 28, 204, 123), image.Rect(218, 28, 330, 123), image.Rect(92, 140, 204, 235), image.Rect(218, 140, 330, 235)}
	setup635Kbd   = image.Rect(344, 46, 456, 106)
	setup635Xfill = image.Rect(344, 152, 456, 206)
)

func (p *setupPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconSystem, "System - Setup")
	kb := "QWERTY"
	if u.setup.abcKeys {
		kb = "ABC"
	}
	if u.model == GTN635 {
		opens := []struct {
			s  string
			ic icon
			pg func() page
		}{
			{"CDI", iconDNav, func() page { return &setupCDIPage{} }},
			{"Date / Time", iconTimer, func() page { return &setupTimePage{} }},
			{"Nearest\nAirport", iconNearest, func() page { return &setupNearestPage{} }},
			{"COM", iconFreq, func() page { return &setupCOMPage{} }},
		}
		for i, o := range opens {
			pg := o.pg
			u.drawKey(c, setup635Tiles[i], &softKey{label: o.s, icon: o.ic, fn: func() { u.push(pg()) }})
		}
		u.valueKey(c, setup635Kbd, "Keyboard", kb, "", true, func() { u.setup.abcKeys = !u.setup.abcKeys })
		u.toggleKey(c, setup635Xfill, "Crossfill", false, false, nil)
		return
	}
	opens := []struct {
		s  string
		ic icon
		pg func() page
	}{
		{"CDI", iconDNav, func() page { return &setupCDIPage{} }},
		{"Date / Time", iconTimer, func() page { return &setupTimePage{} }},
		{"Nearest\nAirport", iconNearest, func() page { return &setupNearestPage{} }},
	}
	for i, o := range opens {
		pg := o.pg
		u.drawKey(c, setupTiles[i], &softKey{label: o.s, icon: o.ic, fn: func() { u.push(pg()) }})
	}
	// crossfill needs a second GTN
	u.toggleKey(c, setupRow2[0], "Crossfill", false, false, nil)
	u.valueKey(c, setupRow2[1], "Keyboard", kb, "", true, func() { u.setup.abcKeys = !u.setup.abcKeys })
}

// optionKey is a full-width setting key in the middle of a setup page.
func (u *Unit) optionKey(c *gfx.Canvas, y int, lbl, val, unit string, fn func()) image.Rectangle {
	kr := image.Rect(173, y, 381, y+64)
	u.valueKey(c, kr, lbl, val, unit, true, fn)
	return kr
}

// choicePage lists choices as keys; touching one sets it and returns.
type choicePage struct {
	heading string
	choices []string
	sel     int
	set     func(int)
}

func (p *choicePage) title() string        { return p.heading }
func (p *choicePage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *choicePage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconNone, p.heading)
	for i, s := range p.choices {
		col, row := i%2, i/2
		kr := image.Rect(r.Min.X+40+col*175, r.Min.Y+34+row*72, r.Min.X+200+col*175, r.Min.Y+96+row*72)
		drawKeyFace(c, kr, i == p.sel)
		tc := white
		if i == p.sel {
			tc = black
		}
		drawCaption(c, kr, s, tc, gfx.Ident)
		i := i
		u.hit(kr, func() { u.back(); p.set(i) })
	}
}

// CDI scale: Auto, 2.0, 1.0 or 0.3 NM (guide 15.4.1)
var cdiChoices = []nav.CDIScale{nav.CDIAuto, nav.CDI2_0, nav.CDI1_0, nav.CDI0_3}
var cdiNames = []string{"Auto", "2.00 NM", "1.00 NM", "0.30 NM"}

type setupCDIPage struct{}

func (p *setupCDIPage) title() string        { return "System - Setup CDI" }
func (p *setupCDIPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *setupCDIPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconDNav, "System - Setup CDI")
	cur, name := 0, u.Nav.CDIScale.String()
	for i, s := range cdiChoices {
		if s == u.Nav.CDIScale {
			cur, name = i, cdiNames[i]
		}
	}
	// a scale the GTN does not offer (5.0 NM, set on a GNS of the same GPS
	// system, which shares it) shows as it is, not as Auto
	u.optionKey(c, 64, "CDI Scale", name, "", func() {
		u.push(&choicePage{heading: "CDI Scale", choices: cdiNames, sel: cur, set: func(i int) {
			u.Nav.CDIScale = cdiChoices[i]
			u.sol = u.Nav.Update(u.state)
		}})
	})
}

type setupTimePage struct{}

func (p *setupTimePage) title() string        { return "System - Setup Date / Time" }
func (p *setupTimePage) keys(*Unit) frameKeys { return frameKeys{} }

func fmtOffset(d time.Duration) string {
	sign := "+"
	if d < 0 {
		sign, d = "-", -d
	}
	return fmt.Sprintf("%s%02d:%02d", sign, int(d.Hours()), int(d.Minutes())%60)
}

func (p *setupTimePage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconTimer, "System - Setup Date / Time")
	now := u.now().UTC()
	lt := now
	if u.setup.timeFormat != timeUTC {
		lt = now.Add(u.setup.localOffset)
	}
	cx := r.Min.X + r.Dx()/2
	c.TextC(cx, r.Min.Y+30, fmtDate(lt), white, gfx.Ident)
	_, suffix := u.clock(now)
	clockText := lt.Format("15:04:05")
	if u.setup.timeFormat == timeLocal12 {
		clockText = lt.Format("3:04:05")
	}
	drawValueUnit(c, cx, r.Min.Y+60, clockText, suffix, white, gfx.Ident, 1)
	u.optionKey(c, 96, "Local Offset", fmtOffset(u.setup.localOffset), "", func() {
		np := newNumPage("Local Offset", "", "##:##", 0, fmtOffset(u.setup.localOffset), func(d string, neg bool) {
			off := parseHMS(d)
			if off > 14*time.Hour {
				return
			}
			if neg {
				off = -off
			}
			u.setup.localOffset = off
		})
		np.signed, np.neg = true, u.setup.localOffset < 0
		u.push(np)
	})
	u.optionKey(c, 170, "Time Format", timeFormatNames[u.setup.timeFormat], "", func() {
		u.push(&choicePage{heading: "Time Format", choices: timeFormatNames[:], sel: u.setup.timeFormat,
			set: func(i int) { u.setup.timeFormat = i }})
	})
}

type setupNearestPage struct{}

func (p *setupNearestPage) title() string        { return "System - Setup Nearest Airport" }
func (p *setupNearestPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *setupNearestPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconNearest, "System - Setup Nearest Airport")
	s := &u.setup
	changed := func() { u.nearestAt = time.Time{} } // search again on the next update
	u.optionKey(c, 30, "Runway Surface", surfaceNames[s.rwySurface], "", func() {
		u.push(&choicePage{heading: "Runway Surface", choices: surfaceNames[:], sel: s.rwySurface,
			set: func(i int) { s.rwySurface = i; changed() }})
	})
	u.optionKey(c, 102, "Minimum Runway Length", fmt.Sprintf("%d", s.minRwyFt), "FT", func() {
		u.push(newNumPage("Minimum Runway Length", "FT", "", 5, fmt.Sprintf("%d", s.minRwyFt), func(d string, _ bool) {
			s.minRwyFt = atoi(d)
			changed()
		}))
	})
	u.toggleKey(c, image.Rect(173, 174, 381, 238), "Include User Airports", s.userApts, true, func() {
		s.userApts = !s.userApts
		changed()
	})
}

// ---- User Fields: the data fields in the right column ----

type userFieldsPage struct{}

func (p *userFieldsPage) title() string        { return "System - User Fields" }
func (p *userFieldsPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *userFieldsPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconMenu, "System - User Fields")
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+34, "Data fields in the right column", label, gfx.Body)
	for i := range u.barFields {
		i := i
		u.optionKey(c, 64+i*76, []string{"Upper Field", "Lower Field"}[i], u.barFields[i].label(), "", func() {
			u.push(&fieldPage{target: &u.barFields[i], def: defaultBarFields[i]})
		})
	}
	kr := image.Rect(r.Min.X+20, r.Max.Y-44, r.Min.X+150, r.Max.Y-4)
	u.drawKey(c, kr, &softKey{label: "Restore\nDefaults", fn: func() { u.barFields = defaultBarFields }})
}

// ---- simulator output (External LRUs) ----

type simOutPage struct{}

func (p *simOutPage) title() string        { return "System - External LRUs" }
func (p *simOutPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *simOutPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconLogs, "Simulator Output")
	kr := image.Rect(r.Min.X+110, r.Min.Y+50, r.Max.X-110, r.Min.Y+110)
	u.valueKey(c, kr, "Steering", u.linkMode.String(), "", true, func() { u.linkMode = u.linkMode.Next(1) })
	if u.linkStatus != "" {
		c.TextC(r.Min.X+r.Dx()/2, kr.Max.Y+16, u.linkStatus, label, gfx.Body)
	}
}
