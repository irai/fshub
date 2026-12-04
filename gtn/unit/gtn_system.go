package unit

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- GTN System pages (pilot's guide section 15) ----
//
// The GTN's System tiles and the pages behind them, laid out as the GTN 6.72
// trainer set to a GTN 635 shows them. The GNC 355 has its own versions of
// several of these pages (gnc_system.go, gnc_util.go); the settings they
// change are shared.

// gtnSysSettings are the System settings only the GTN pages change.
type gtnSysSettings struct {
	arrival     bool            // Arrival alert (PG 15.5.1; trainer: off)
	arrivalNM   float64         // its proximity to the destination (PG 15.5.2)
	arrivalSent *navdb.Waypoint // the destination the alert was given for
	clickVol    int             // key click volume, percent (PG 15.8; trainer 0 %)
	backlight   int             // manual backlight offset, percent (PG 15.9)
	sbasOff     [4]bool         // SBAS providers turned off (PG 15.2.2)
}

// sys635Tiles are the GTN 635's System tiles (trainer): the COM window takes
// the place of the user data fields, so there is no User Fields tile, and
// Connext Setup is greyed out with no Flight Stream installed.
var sys635Tiles = []tile{
	{"System\nStatus", iconSystem, func(*Unit) page { return &gtnSysStatusPage{} }, false},
	{"GPS\nStatus", iconRAIM, func(*Unit) page { return &gtnGPSStatusPage{} }, false},
	// the simulator is the unit's external equipment: its output settings
	{"External\nLRUs", iconLogs, func(*Unit) page { return &simOutPage{} }, false},
	{"Setup", iconSystem, func(*Unit) page { return &setupPage{} }, false},
	{"Alerts", iconNotam, func(*Unit) page { return &gtnAlertsPage{} }, false},
	{"Units", iconDALT, func(*Unit) page { return &gtnUnitsPage{} }, false},
	{"Audio", iconFreq, func(*Unit) page { return &gtnAudioPage{} }, false},
	{"Backlight", iconClean, func(*Unit) page { return &gtnBacklightPage{} }, false},
	{"Connext\nSetup", iconFreq, nil, true},
}

// systemTiles are the System tiles of the unit's model.
func (u *Unit) systemTiles() []tile {
	if u.model == GTN635 {
		return sys635Tiles
	}
	return sysTiles
}

// sysTitle draws "System - <name>".
func sysTitle(c *gfx.Canvas, r image.Rectangle, ic icon, name string) {
	drawTitle(c, r, ic, "System - "+name)
}

// frameGroup draws a captioned frame on a slate page: the caption breaks
// the top line instead of sitting on a black patch (trainer).
func frameGroup(c *gfx.Canvas, r image.Rectangle, caption string) {
	w := gfx.TextW(caption, gfx.Label)
	c.HLine(r.Min.X+4, r.Min.X+8, r.Min.Y, keyRim)
	c.HLine(r.Min.X+14+w, r.Max.X-5, r.Min.Y, keyRim)
	c.HLine(r.Min.X+4, r.Max.X-5, r.Max.Y-1, keyRim)
	c.VLine(r.Min.X, r.Min.Y+4, r.Max.Y-5, keyRim)
	c.VLine(r.Max.X-1, r.Min.Y+4, r.Max.Y-5, keyRim)
	c.Line(r.Min.X, r.Min.Y+4, r.Min.X+4, r.Min.Y, keyRim)
	c.Line(r.Max.X-5, r.Min.Y, r.Max.X-1, r.Min.Y+4, keyRim)
	c.Line(r.Min.X, r.Max.Y-5, r.Min.X+4, r.Max.Y-1, keyRim)
	c.Line(r.Max.X-5, r.Max.Y-1, r.Max.X-1, r.Max.Y-5, keyRim)
	c.Text(r.Min.X+11, r.Min.Y-8, caption, label, gfx.Label)
}

// arrowKey is a key with a large cyan arrow pointing left (dir < 0) or
// right (trainer: Audio, Backlight, COM sidetone).
func (u *Unit) arrowKey(c *gfx.Canvas, r image.Rectangle, dir int, enabled bool, fn func()) {
	drawKeyFace(c, r, false)
	col := colorT(cyan)
	if !enabled {
		col = dim
	}
	cx, cy := float64(r.Min.X+r.Dx()/2), float64(r.Min.Y+r.Dy()/2)
	d := float64(dir)
	c.FillPoly([][2]float64{{cx + 16*d, cy}, {cx + 2*d, cy - 13}, {cx + 2*d, cy + 13}}, col)
	c.Fill(image.Rect(int(math.Min(cx-14*d, cx+3*d)), int(cy)-5, int(math.Max(cx-14*d, cx+3*d)), int(cy)+5), col)
	if enabled && fn != nil {
		u.hit(r, fn)
	}
}

// infoBox is a black box of label / value rows (System Info).
func infoBox(c *gfx.Canvas, b image.Rectangle, rows [][2]string) {
	c.FillRound(b, 5, black)
	c.RoundRect(b, 5, 1, keyRim)
	for i, rw := range rows {
		y := b.Min.Y + 8 + i*28
		c.Text(b.Min.X+10, y, rw[0], label, gfx.Body)
		c.TextR(b.Max.X-10, y, rw[1], white, gfx.Body)
	}
}

// ---- System Status (PG 15.1) ----

type gtnSysStatusPage struct{ menu bool }

func (p *gtnSysStatusPage) title() string { return "System - System Status" }

func (p *gtnSysStatusPage) keys(u *Unit) frameKeys {
	if p.menu {
		return frameKeys{back: &softKey{label: "Back", icon: iconBack, fn: func() { p.menu = false }}}
	}
	return frameKeys{menu: &softKey{label: "Menu", icon: iconMenu, fn: func() { p.menu = true }}}
}

// geometry (trainer)
var (
	ssInfo  = image.Rect(212, 44, 336, 100)
	ssGroup = image.Rect(76, 132, 474, 224)
	ssDB    = [3]image.Rectangle{image.Rect(82, 146, 204, 216), image.Rect(212, 146, 336, 216), image.Rect(344, 146, 468, 216)}
)

func (p *gtnSysStatusPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	sysTitle(c, r, iconSystem, "System Status")
	u.drawKey(c, ssInfo, &softKey{label: "System\nInfo", fn: func() { u.push(&gtnSysInfoPage{}) }})
	frameGroup(c, ssGroup, "Database Info")
	u.drawKey(c, ssDB[0], &softKey{label: "Active", fn: func() { u.push(&gtnDBPage{}) }})
	u.drawKey(c, ssDB[1], &softKey{label: "Standby", fn: func() { u.push(&gtnDBPage{standby: true}) }})
	// fshub never has two databases of one kind, so there are no conflicts
	u.drawKey(c, ssDB[2], &softKey{label: "Conflicts", disabled: true})
	if p.menu {
		// System Status Menu (PG figure 15-4): Database SYNC keeps two
		// units' databases the same; fshub reads one database, so it is off
		mr := image.Rect(r.Min.X+6, r.Min.Y+130, r.Max.X-6, r.Max.Y-2)
		c.FillRound(mr, 8, black)
		c.RoundRect(mr, 8, 1, keyRim)
		u.block(mr)
		c.TextC(mr.Min.X+mr.Dx()/2, mr.Min.Y+6, "System Status Menu", white, gfx.Body)
		u.toggleKey(c, image.Rect(mr.Min.X+mr.Dx()/2-64, mr.Min.Y+30, mr.Min.X+mr.Dx()/2+64, mr.Max.Y-6), "Database\nSYNC", false, false, nil)
	}
}

// gtnSysInfoPage is System Info: serial number, system ID and software
// versions (PG 15.1.1, 15.1.2).
type gtnSysInfoPage struct{}

func (p *gtnSysInfoPage) title() string        { return "System - System Info" }
func (p *gtnSysInfoPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *gtnSysInfoPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	sysTitle(c, r, iconSystem, "System Info")
	infoBox(c, image.Rect(76, 28, 474, 90), [][2]string{{"Serial Number:", "fshub"}, {"System ID:", "_________"}})
	rows := [][2]string{{"Main Software Version:", "fshub"}, {"GPS / WAAS Software Version:", "Simulator"}}
	if u.hasCOM() {
		rows = append(rows, [2]string{"COM Software Version:", "Simulator"})
	}
	infoBox(c, image.Rect(76, 98, 474, 238), rows)
}

// gtnDBPage lists the active or standby databases (PG 15.1.3): the
// navigation database's region, cycle, effective and expiry dates
// (navdb.Version), then the terrain and airspace fshub was given, which
// have no cycle.
type gtnDBPage struct{ standby bool }

func (p *gtnDBPage) title() string {
	if p.standby {
		return "System - Standby Database Info"
	}
	return "System - Active Database Info"
}
func (p *gtnDBPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *gtnDBPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	b := image.Rect(76, 28, 474, 240)
	c.FillRound(b, 5, black)
	c.RoundRect(b, 5, 1, keyRim)
	if p.standby {
		sysTitle(c, r, iconSystem, "Standby Database Info")
		c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+80, "No standby databases", label, gfx.Body)
		return
	}
	sysTitle(c, r, iconSystem, "Active Database Info")
	// Navigation Database: Region and Cycle, then Effective and Expires
	// (trainer). Effective is amber before the cycle takes effect and
	// Expires amber once it has expired (PG 8.7.3).
	v := u.navVersion()
	effCol, expCol := cycleColors(v.Cycle, u.now())
	cx := b.Min.X + b.Dx()/2
	y := b.Min.Y + 4
	c.TextC(cx, y, "Navigation Database", label, gfx.Body)
	pair := func(y int, l1, v1 string, c1 color.RGBA, l2, v2 string, c2 color.RGBA) {
		c.Text(b.Min.X+10, y, l1, label, gfx.Body)
		c.TextR(cx-6, y, v1, c1, gfx.Body)
		c.Text(cx+5, y, l2, label, gfx.Body)
		c.TextR(b.Max.X-10, y, v2, c2, gfx.Body)
	}
	pair(y+28, "Region:", v.Region, white, "Cycle:", v.Cycle.String(), white)
	pair(y+56, "Effective:", navdb.FormatDBDate(v.Cycle.Effective()), effCol, "Expires:", navdb.FormatDBDate(v.Cycle.Expires()), expCol)
	y += 86
	// fshub's other databases: what each holds, as they have no cycle
	type section struct{ name, l, v string }
	secs := []section{{"Terrain Database", "Source:", u.terrainInfo()}}
	if u.airspace != nil {
		secs = append(secs, section{"Airspace Database", "Source:", "User file"})
	}
	for _, s := range secs {
		if y+50 > b.Max.Y {
			break
		}
		c.HLine(b.Min.X+6, b.Max.X-7, y-3, keyRim)
		c.TextC(cx, y, s.name, label, gfx.Body)
		c.Text(b.Min.X+10, y+24, s.l, label, gfx.Body)
		c.TextR(b.Max.X-10, y+24, s.v, white, gfx.Body)
		y += 54
	}
}

// ---- GPS Status (PG 15.2) ----

type gtnGPSStatusPage struct{}

func (p *gtnGPSStatusPage) title() string { return "System - GPS Status" }

func (p *gtnGPSStatusPage) keys(u *Unit) frameKeys {
	return frameKeys{menu: &softKey{label: "SBAS", icon: iconRAIM, fn: func() { u.push(&sbasPage{}) }}}
}

// draw shows what the GPS sensor gives: the solution, position, accuracy
// and phase of flight, and what has failed (gpsfix.go). There is no
// satellite data, so the sky view and signal bars are empty.
func (p *gtnGPSStatusPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconRAIM, "System - GPS Status")
	sky := image.Rect(72, 28, 200, 156)
	c.FillRound(sky, 5, black)
	cx, cy := sky.Min.X+sky.Dx()/2, sky.Min.Y+sky.Dy()/2
	c.Ring(cx, cy, 56, 1, white)
	c.Ring(cx, cy, 28, 1, white)
	c.TextC(sky.Min.X+10, sky.Min.Y+4, "N", white, gfx.Label)
	c.TextC(cx, cy+33, "No satellites", dim, gfx.Label)
	fix := u.fix()
	x := 206
	c.Text(x, 32, "GPS Solution", label, gfx.Body)
	c.Text(x, 50, fix.solution, white, gfx.Ident)
	c.Text(x, 84, "Position", label, gfx.Body)
	if u.state.Valid {
		c.Text(x, 104, geo.FormatLat(u.state.Pos.Lat), white, gfx.Body)
		c.Text(x, 124, geo.FormatLon(u.state.Pos.Lon), white, gfx.Body)
	} else {
		c.Text(x, 104, "__°__.__'", white, gfx.Body)
	}
	c.VLine(340, 32, 152, keyRim)
	for i, f := range [][2]string{{"EPU", fix.epu}, {"HDOP", "_._"}, {"VFOM", fix.vfom}, {"HFOM", fix.hfom}} {
		fx, fy := 348+(i%2)*74, 30+(i/2)*46
		c.Text(fx, fy, f[0], label, gfx.Body)
		c.Text(fx, fy+20, f[1], white, gfx.Body)
	}
	c.Text(348, 122, "Phase of Flight", label, gfx.Body)
	mode := string(u.sol.Mode)
	if mode == "" && u.state.Valid {
		mode = "ENR"
	}
	c.Text(348, 140, mode, green, gfx.Body)
	gr := image.Rect(74, 164, 474, 244)
	c.FillRound(gr, 5, black)
	c.TextC(gr.Min.X+gr.Dx()/2, gr.Min.Y+28, "Simulator GPS: no signal data", dim, gfx.Label)
	if fix.note != "" {
		c.TextC(gr.Min.X+gr.Dx()/2, gr.Min.Y+50, fix.note, yellow, gfx.Body)
	}
}

// sbasNames are the SBAS providers (PG 15.2.2; trainer: WAAS, EGNOS, MSAS
// and GAGAN, all on).
var sbasNames = [4]string{"WAAS", "EGNOS", "MSAS", "GAGAN"}

// sbasPage turns SBAS providers on and off, and says whether SBAS is in
// use (the line under the keys is fshub's own). With every provider off the
// unit navigates without SBAS (Unit.receiver).
type sbasPage struct{ top int }

func (p *sbasPage) title() string { return "SBAS Providers" }

func (p *sbasPage) keys(u *Unit) frameKeys {
	return frameKeys{right: []*softKey{
		{label: "Up", icon: iconUp, disabled: p.top == 0, fn: func() { p.top-- }},
		{label: "Down", icon: iconDown, disabled: p.top >= len(sbasNames)-3, fn: func() { p.top++ }},
	}}
}

func (p *sbasPage) knob(u *Unit, k Knob, n int) { p.top = clamp(p.top+n, 0, len(sbasNames)-3) }

func (p *sbasPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconRAIM, "SBAS Providers")
	frame := image.Rect(122, 28, 428, 242)
	c.FillRound(frame, 5, black)
	c.RoundRect(frame, 5, 1, keyRim)
	for i := 0; i < 3; i++ {
		n := p.top + i
		kr := image.Rect(160, 34+i*60, 390, 88+i*60)
		u.toggleKey(c, kr, sbasNames[n], !u.gsys.sbasOff[n], true, func() { u.gsys.sbasOff[n] = !u.gsys.sbasOff[n] })
	}
	fix := u.fix()
	col := yellow
	switch {
	case fix.sbasOK:
		col = green
	case !u.state.Valid || !u.state.Integrity.Known:
		col = dim
	}
	c.TextC(frame.Min.X+frame.Dx()/2, 216, fix.sbas, col, gfx.Body)
	scrollBar(c, image.Rect(frame.Max.X-8, frame.Min.Y+8, frame.Max.X-5, frame.Max.Y-8), p.top, 3, len(sbasNames))
}

// scrollBar draws a thin bar showing which of n rows (shown of them from
// top) are visible.
func scrollBar(c *gfx.Canvas, track image.Rectangle, top, shown, n int) {
	if n <= shown {
		return
	}
	c.Fill(track, colorRGBA(60, 70, 80))
	h := track.Dy() * shown / n
	y := track.Min.Y + (track.Dy()-h)*top/(n-shown)
	c.Fill(image.Rect(track.Min.X, y, track.Max.X, y+h), label)
}

// ---- Alerts (PG 15.5) ----

type gtnAlertsPage struct{}

func (p *gtnAlertsPage) title() string        { return "System - Alerts" }
func (p *gtnAlertsPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *gtnAlertsPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	sysTitle(c, r, iconNotam, "Alerts")
	s := &u.gsys
	gr := image.Rect(112, 48, 438, 140)
	c.FillRound(gr, 6, black)
	frameGroup(c, gr, "Arrival Alert")
	u.toggleKey(c, image.Rect(124, 60, 264, 128), "Arrival", s.arrival, true, func() {
		s.arrival = !s.arrival
		s.arrivalSent = nil
	})
	u.valueKey(c, image.Rect(286, 60, 426, 128), "Proximity", fmt.Sprintf("%.1f", s.arrivalNM), "NM", s.arrival, func() {
		u.push(newNumPage("Proximity", "NM", "##.#", 0, fmt.Sprintf("%04.1f", s.arrivalNM), func(d string, _ bool) {
			s.arrivalNM = float64(atoi(d)) / 10
			s.arrivalSent = nil
		}))
	})
	u.drawKey(c, image.Rect(186, 172, 362, 236), &softKey{label: "Airspace Alert\nOptions", fn: func() { u.push(&gtnAirAlertsPage{}) }})
}

// updateArrival gives the arrival message once when the aircraft comes
// within the set proximity of the flight plan's destination (PG 15.5:
// "a message when the aircraft is within the selected proximity of the
// destination"). The guide does not give the message's wording.
func (u *Unit) updateArrival() {
	s := &u.gsys
	fp := u.Nav.Plan()
	if !s.arrival || !u.state.Valid || fp == nil || len(fp.Waypoints) == 0 {
		return
	}
	dest := fp.Waypoints[len(fp.Waypoints)-1]
	d := geo.Distance(u.state.Pos, dest.Pos)
	switch {
	case d <= s.arrivalNM && s.arrivalSent != dest:
		s.arrivalSent = dest
		u.msgs = append(u.msgs, "Arriving at destination "+dest.Ident)
	case d > s.arrivalNM+1 && s.arrivalSent == dest:
		s.arrivalSent = nil // left the area: alert again on the next arrival
	}
}

// gtnAirAlertsPage is Airspace Alert Options: the airspace groups that give
// alerts and the altitude buffer (PG 15.5.3). The settings are the ones the
// GNC 355's Airspace Alerts page sets.
type gtnAirAlertsPage struct{}

func (p *gtnAirAlertsPage) title() string        { return "System - Airspace Alerts" }
func (p *gtnAirAlertsPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *gtnAirAlertsPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	sysTitle(c, r, iconNotam, "Airspace Alerts")
	g := &u.gnc
	keys := [6]image.Rectangle{
		image.Rect(74, 28, 196, 92), image.Rect(214, 28, 336, 92), image.Rect(352, 28, 474, 92),
		image.Rect(74, 102, 196, 166), image.Rect(214, 102, 336, 166), image.Rect(352, 102, 474, 166),
	}
	order := [6]int{gncAlertB, gncAlertC, gncAlertD, gncAlertRestricted, gncAlertMOA, gncAlertOther}
	for i, grp := range order {
		u.toggleKey(c, keys[i], gncAlertNames[grp], g.airAlert[grp], true, func() { g.airAlert[grp] = !g.airAlert[grp] })
	}
	u.valueKey(c, image.Rect(214, 178, 336, 242), "Altitude Buffer", fmt.Sprintf("%d", g.airBuffer), "FT", true, func() {
		u.push(newNumPage("Altitude Buffer", "FT", "", 4, fmt.Sprintf("%d", g.airBuffer), func(d string, _ bool) {
			g.airBuffer = min(atoi(d), 9999)
			u.nearestAt = time.Time{} // assess again on the next update
		}))
	})
}

// ---- Units (PG 15.7) ----

// unitRow is a line of the Units list: its label, the choice shown, and
// what touching it does (nil: greyed out).
type unitRow struct {
	label, value string
	open         func()
}

func (u *Unit) unitRows() []unitRow {
	s := &u.units
	pick := func(heading string, names []string, cur *int) func() {
		return func() {
			u.push(&choicePage{heading: heading, choices: names, sel: *cur, set: func(i int) { *cur = i }})
		}
	}
	mv := u.state.MagVar
	var mvOpen func()
	if s.nav == navUser {
		mv = s.userVar
		mvOpen = func() {
			np := newNumPage("Magnetic Variation", "°", "", 3, fmt.Sprintf("%.0f", math.Abs(s.userVar)), func(d string, west bool) {
				v := math.Min(float64(atoi(d)), 180)
				if west {
					v = -v
				}
				s.userVar = v
			})
			np.signed, np.neg = true, s.userVar < 0 // minus is west
			u.push(np)
		}
	}
	// Altitude, position format and pressure are always feet, degrees and
	// minutes, and inches: fshub does not convert them, so their keys are
	// greyed out.
	return []unitRow{
		{"Altitude/Vertical Speed", "Feet (FT/FPM)", nil},
		{"Distance/Speed", distNames[s.dist], pick("Distance/Speed", distNames, &s.dist)},
		{"Fuel", fuelNames[s.fuel], pick("Fuel", fuelNames, &s.fuel)},
		{"Magnetic Variation", fmtVar(mv), mvOpen},
		{"NAV Angle", navNames[s.nav], pick("NAV Angle", navNames, &s.nav)},
		{"Position Format", "LAT/LON DD°MM.M'", nil},
		{"Pressure", "Inches of Mercury (IN)", nil},
		{"Temperature", tempNames[s.temp], pick("Temperature", tempNames, &s.temp)},
	}
}

type gtnUnitsPage struct {
	top    int
	scroll dragScroll
}

const unitsShown = 3

func (p *gtnUnitsPage) title() string { return "System - Units" }

func (p *gtnUnitsPage) keys(u *Unit) frameKeys {
	n := len(u.unitRows())
	return frameKeys{right: []*softKey{
		{label: "Up", icon: iconUp, disabled: p.top == 0, fn: func() { p.top-- }},
		{label: "Down", icon: iconDown, disabled: p.top >= n-unitsShown, fn: func() { p.top++ }},
	}}
}

func (p *gtnUnitsPage) knob(u *Unit, k Knob, n int) {
	p.top = clamp(p.top+n, 0, len(u.unitRows())-unitsShown)
}

func (p *gtnUnitsPage) drag(u *Unit, x, y, dx, dy int) {
	p.top = clamp(p.top-p.scroll.add(dy, 36), 0, len(u.unitRows())-unitsShown)
}

func (p *gtnUnitsPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	sysTitle(c, r, iconDALT, "Units")
	rows := u.unitRows()
	p.top = clamp(p.top, 0, len(rows)-unitsShown)
	frame := image.Rect(106, 28, 446, 242)
	c.FillRound(frame, 5, black)
	c.RoundRect(frame, 5, 1, keyRim)
	for i := 0; i < unitsShown; i++ {
		row := rows[p.top+i]
		kr := image.Rect(124, 32+i*70, 424, 96+i*70)
		drawKeyFace(c, kr, false)
		lc, vc := colorT(label), colorT(cyan)
		if row.open == nil {
			lc, vc = dim, dim
		}
		c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+4, row.label, lc, gfx.Label)
		// "Feet ( FT/FPM )": the name, then its unit in brackets, smaller
		name, unit := row.value, ""
		if i := strings.Index(row.value, " ("); i > 0 {
			name, unit = row.value[:i], "( "+strings.Trim(row.value[i+1:], "()")+" )"
		}
		nw, uw := gfx.TextW(name, gfx.Ident), 0
		if unit != "" {
			uw = 6 + gfx.TextW(unit, gfx.Label)
		}
		x := kr.Min.X + (kr.Dx()-nw-uw)/2
		c.Text(x, kr.Min.Y+24, name, vc, gfx.Ident)
		if unit != "" {
			c.Text(x+nw+6, kr.Min.Y+31, unit, vc, gfx.Label)
		}
		if row.open != nil {
			u.hit(kr, row.open)
		}
	}
	scrollBar(c, image.Rect(frame.Max.X-8, frame.Min.Y+8, frame.Max.X-5, frame.Max.Y-8), p.top, unitsShown, len(rows))
}

// ---- Audio (PG 15.8) ----

// gtnAudioPage sets the key click volume. fshub makes no click sound, so
// the setting is kept but not heard.
type gtnAudioPage struct{}

func (p *gtnAudioPage) title() string        { return "System - Audio" }
func (p *gtnAudioPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *gtnAudioPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	sysTitle(c, r, iconFreq, "Audio")
	s := &u.gsys
	gr := image.Rect(100, 50, 450, 124)
	c.FillRound(gr, 6, black)
	frameGroup(c, gr, "Click Volume")
	u.arrowKey(c, image.Rect(106, 58, 170, 118), -1, true, func() { s.clickVol = max(0, s.clickVol-10) })
	u.arrowKey(c, image.Rect(378, 58, 444, 118), 1, true, func() { s.clickVol = min(100, s.clickVol+10) })
	volumeRamp(c, image.Rect(176, 60, 372, 116), s.clickVol)
}

// volumeRamp is the volume wedge: a grey triangle rising to the right,
// filled cyan up to pct, with the percentage at the upper left (trainer).
func volumeRamp(c *gfx.Canvas, r image.Rectangle, pct int) {
	x0, x1 := float64(r.Min.X+4), float64(r.Max.X-4)
	y0, y1 := float64(r.Max.Y-4), float64(r.Min.Y+6)
	c.FillPoly([][2]float64{{x0, y0}, {x1, y0}, {x1, y1}}, colorRGBA(70, 76, 84))
	if pct > 0 {
		xf := x0 + (x1-x0)*float64(pct)/100
		yf := y0 - (y0-y1)*float64(pct)/100
		c.FillPoly([][2]float64{{x0, y0}, {xf, y0}, {xf, yf}}, colorRGBA(40, 160, 200))
	}
	c.Text(r.Min.X+20, r.Min.Y+2, fmt.Sprintf("%d%%", pct), cyan, gfx.Body)
}

// ---- Backlight (PG 15.9) ----

// gtnBacklightPage sets the manual backlight offset (+100 % to -10 %, PG
// 15.9). The browser screen has no backlight, so the level stays 100 %
// less any negative offset, and the screen itself is not dimmed.
type gtnBacklightPage struct{}

func (p *gtnBacklightPage) title() string        { return "System - Backlight" }
func (p *gtnBacklightPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *gtnBacklightPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	sysTitle(c, r, iconClean, "Backlight")
	s := &u.gsys
	cx := r.Min.X + r.Dx()/2
	c.TextC(cx, 40, "Level", label, gfx.Body)
	c.TextC(cx, 58, fmt.Sprintf("%d%%", clamp(100+s.backlight, 0, 100)), white, gfx.Ident)
	gr := image.Rect(136, 112, 414, 186)
	c.FillRound(gr, 6, black)
	c.RoundRect(gr, 6, 1, keyRim)
	u.arrowKey(c, image.Rect(142, 118, 206, 180), -1, s.backlight > -10, func() { s.backlight = max(-10, s.backlight-1) })
	u.arrowKey(c, image.Rect(344, 118, 408, 180), 1, s.backlight < 100, func() { s.backlight = min(100, s.backlight+1) })
	c.TextC(cx, 122, "Manual Offset", label, gfx.Body)
	c.TextC(cx, 146, fmt.Sprintf("%+.1f%%", float64(s.backlight)), cyan, gfx.Ident)
	// grey scale, black to white, for judging the setting (trainer)
	const steps = 12
	bar := image.Rect(r.Min.X+2, 206, r.Max.X-2, r.Max.Y-2)
	for i := 0; i < steps; i++ {
		v := uint8(i * 255 / (steps - 1))
		c.Fill(image.Rect(bar.Min.X+i*bar.Dx()/steps, bar.Min.Y, bar.Min.X+(i+1)*bar.Dx()/steps, bar.Max.Y), colorRGBA(v, v, v))
	}
}

// ---- System - Setup COM (PG 15.4.4) ----

type setupCOMPage struct{}

func (p *setupCOMPage) title() string        { return "System - Setup COM" }
func (p *setupCOMPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *setupCOMPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	sysTitle(c, r, iconFreq, "Setup COM")
	g := &u.com
	sp := "25.0 kHz"
	if g.spacing833 {
		sp = "8.33 kHz"
	}
	u.valueKey(c, image.Rect(74, 38, 272, 102), "COM Channel Spacing", sp, "", true, func() { g.spacing833 = !g.spacing833 })
	u.toggleKey(c, image.Rect(280, 38, 476, 102), "Reverse Frequency\nLookup", g.lookup, true, func() { g.lookup = !g.lookup })
	gr := image.Rect(72, 142, 478, 236)
	c.FillRound(gr, 6, black)
	frameGroup(c, gr, "COM Sidetone Control")
	u.toggleKey(c, image.Rect(78, 160, 246, 230), "Link to COM VOL", g.sideLink, true, func() { g.sideLink = !g.sideLink })
	// PG 2-27 (GNC 355): the offset is +/-10 %
	u.arrowKey(c, image.Rect(252, 160, 314, 230), -1, g.sideOffset > -10, func() { g.sideOffset = max(-10, g.sideOffset-1) })
	u.arrowKey(c, image.Rect(408, 160, 472, 230), 1, g.sideOffset < 10, func() { g.sideOffset = min(10, g.sideOffset+1) })
	c.TextC(361, 170, "Offset", label, gfx.Label)
	c.TextC(361, 192, fmt.Sprintf("%+d%%", g.sideOffset), cyan, gfx.Body)
}

// ---- Utilities - RAIM Prediction, Checklists, Logs (PG 14) ----

// gtnRAIMPage is the GTN's RAIM Prediction: the GNC's prediction (gnc_util.go)
// laid out as the GTN trainer shows it, the three entries in a column and
// the RAIM status to their right.
type gtnRAIMPage struct{ *raimPage }

func (p gtnRAIMPage) title() string        { return "Utilities - RAIM Prediction" }
func (p gtnRAIMPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p gtnRAIMPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	utilTitle(c, r, iconRAIM, "RAIM Prediction")
	id := "_____"
	if p.wpt != nil {
		id = p.wpt.Ident
	}
	u.valueKey(c, image.Rect(78, 32, 255, 95), "Waypoint", id, "", true, func() {
		u.push(newKeypad(p.wpt, func(w *navdb.Waypoint) { p.wpt, p.computed = w, time.Time{} }))
	})
	lt := u.localTime(p.when)
	u.valueKey(c, image.Rect(78, 104, 255, 166), "Arrival Date", fmtDate(lt), "", true, func() {
		u.push(&datePage{heading: "Arrival Date", y: lt.Year(), m: int(lt.Month()), d: lt.Day(), enter: func(y, mo, d int) {
			p.when, p.computed = u.fromLocalDate(y, mo, d, lt.Hour(), lt.Minute()), time.Time{}
		}})
	})
	hm, zone := u.clock(p.when)
	u.valueKey(c, image.Rect(78, 175, 255, 238), "Arrival Time", hm, zone, true, func() {
		u.push(newNumPage("Arrival Time", "", "##:##", 0, lt.Format("15:04"), func(d string, _ bool) {
			t := parseHMS(d)
			p.when = u.fromLocalDate(lt.Year(), int(lt.Month()), lt.Day(), int(t.Hours()), int(t.Minutes())%60)
			p.computed = time.Time{}
		}))
	})
	c.VLine(268, 50, 230, keyRim)
	gr := image.Rect(283, 72, 472, 206)
	c.FillRound(gr, 6, black)
	frameGroup(c, gr, "RAIM Status")
	u.drawKey(c, image.Rect(293, 88, 462, 150), &softKey{label: "Compute RAIM", disabled: p.wpt == nil,
		fn: func() { p.compute(u) }})
	st, warn := p.status(u)
	col := white
	if warn {
		col = yellow
	}
	c.TextC(gr.Min.X+gr.Dx()/2, 172, st, col, gfx.Body)
}

// checklistsPage: checklists are loaded from the data card (PG 14.8);
// fshub has none.
type checklistsPage struct{}

func (p *checklistsPage) title() string        { return "Utilities - Checklists" }
func (p *checklistsPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *checklistsPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	utilTitle(c, r, iconChecklist, "Checklists")
	b := image.Rect(r.Min.X+6, r.Min.Y+28, r.Max.X-6, r.Max.Y-4)
	c.FillRound(b, 5, black)
	c.RoundRect(b, 5, 1, keyRim)
	c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+80, "No checklists loaded", label, gfx.Body)
}

// gtnLogsPage writes logs to the SD card (PG 14.9). fshub has no SD card,
// so both keys are unavailable.
type gtnLogsPage struct{}

func (p *gtnLogsPage) title() string        { return "Utilities - Logs" }
func (p *gtnLogsPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *gtnLogsPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	utilTitle(c, r, iconLogs, "Logs")
	gr := image.Rect(150, 52, 400, 218)
	c.FillRound(gr, 6, black)
	frameGroup(c, gr, "Write Logs to SD Card")
	u.drawKey(c, image.Rect(170, 72, 380, 128), &softKey{label: "WAAS Diagnostic Log", disabled: true})
	u.drawKey(c, image.Rect(170, 144, 380, 208), &softKey{label: "Flight Data Log", disabled: true})
}

// ---- Weather and Services menus ----

// fixedMenu is a page of tiles at set places: the Weather and Services
// menus (trainer). The pages behind the tiles need data links fshub does
// not have.
type fixedMenu struct {
	name  string
	ic    icon
	tiles []tile
	rects []image.Rectangle
}

func (p *fixedMenu) title() string        { return p.name }
func (p *fixedMenu) keys(*Unit) frameKeys { return frameKeys{} }

func (p *fixedMenu) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, p.ic, p.name)
	for i, t := range p.tiles {
		tr := p.rects[i]
		drawKeyFace(c, tr, false)
		lh := gfx.LineH(gfx.Label)
		lines := len(splitLines(t.label))
		iconBottom := tr.Max.Y - 5 - lh*lines
		drawIcon(c, t.icon, image.Rect(tr.Min.X+24, tr.Min.Y+8, tr.Max.X-24, iconBottom-2), false)
		drawCaption(c, image.Rect(tr.Min.X, iconBottom, tr.Max.X, tr.Max.Y-4), t.label, white, gfx.Label)
		name := strings.ReplaceAll(t.label, "\n", " ")
		if p.name == "Services" {
			name = "Services - " + name
		}
		u.hit(tr, func() { u.push(&unavailablePage{name: name}) })
	}
}

func weatherMenu() page {
	return &fixedMenu{name: "Weather", ic: iconWeather,
		tiles: []tile{{"SiriusXM\nWeather", iconWeather, nil, false}, {"FIS-B\nWeather", iconWeather, nil, false},
			{"Connext\nWeather", iconWeather, nil, false}, {"Stormscope", iconWeather, nil, false}},
		rects: []image.Rectangle{image.Rect(152, 30, 264, 128), image.Rect(285, 30, 397, 128),
			image.Rect(152, 144, 264, 242), image.Rect(285, 144, 397, 242)},
	}
}

func servicesMenu() page {
	return &fixedMenu{name: "Services", ic: iconServices,
		tiles: []tile{{"Phone", iconFreq, nil, false}, {"SMS Text", iconServices, nil, false}, {"Music", iconFreq, nil, false},
			{"Position RPTs", iconMap, nil, false}, {"Contacts", iconUser, nil, false}},
		rects: []image.Rectangle{image.Rect(83, 37, 200, 126), image.Rect(217, 37, 334, 126), image.Rect(350, 37, 467, 126),
			image.Rect(148, 141, 266, 232), image.Rect(282, 141, 400, 232)},
	}
}
