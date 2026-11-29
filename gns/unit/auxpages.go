package unit

import (
	"fmt"
	"image"
	"math"
	"strings"
	"time"

	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/link"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// AUX group (pilot guide section 9): Flight Planning (Fuel, Trip,
// Density Alt / TAS / Winds), Utility, Setup 1, Setup 2. Values are entered
// with knob increments.

type fuelSettings struct {
	fobGal  float64 // fuel on board
	flowGPH float64 // fuel flow
}

type tripStats struct {
	departed time.Time // first time ground speed exceeded 35 kt
	odometer float64
	maxGS    float64
	lastPos  geo.LatLon
	lastTime time.Time
}

type setupSettings struct {
	simOut     link.Mode // AUX Setup 2: drive the simulator (gns/link)
	hsiCourse  bool      // AUX Setup 2: GPS desired track to the NAV1 course pointer
	arrivalOn  bool
	arrivalNM  float64
	arrivalHit string // ident the arrival alarm was given for
	localTime  bool
	offsetMin  int // local time offset in minutes
	minRwyFt   int
	hardOnly   bool

	airAlarm    [airspace.AlarmGroups]bool // airspace alert messages per type (default Off)
	airBufferFt float64                    // altitude buffer (default 200 ft)

	ilsManual bool // CDI / Alarms "ILS CDI Capture": Manual (factory default Auto)

	sbasOff [4]bool // AUX Setup 2 SBAS Selection: providers turned off (sbasNames)
}

// updateTrip accumulates the Utility page statistics; called from Update.
func (u *Unit) updateTrip(s nav.State) {
	t := &u.trip
	if !s.Valid {
		return
	}
	if s.GSKt > 35 && t.departed.IsZero() {
		t.departed = s.Time
	}
	if s.GSKt > t.maxGS {
		t.maxGS = s.GSKt
	}
	if !t.lastTime.IsZero() && s.GSKt > 35 {
		if d := geo.Distance(t.lastPos, s.Pos); d < 10 {
			t.odometer += d
		}
	}
	t.lastPos, t.lastTime = s.Pos, s.Time

	// arrival alarm (Setup 1): message once when within the set distance of
	// the final destination
	if u.setup.arrivalOn && u.sol.Active && u.sol.DestDISNM <= u.setup.arrivalNM {
		dest := u.sol.ToIdent
		if fp := u.Nav.Plan(); fp != nil && u.Nav.ActiveIndex() >= 0 && len(fp.Waypoints) > 0 {
			dest = fp.Waypoints[len(fp.Waypoints)-1].Ident
		}
		if u.setup.arrivalHit != dest {
			u.setup.arrivalHit = dest
			u.msgs = append(u.msgs, "Arrival at "+dest)
		}
	}
}

// fmtClock formats a UTC time as UTC or local, per Setup 1.
func (u *Unit) fmtClock(t time.Time) string {
	if t.IsZero() {
		return "__:__"
	}
	if u.setup.localTime {
		return t.UTC().Add(time.Duration(u.setup.offsetMin)*time.Minute).Format("15:04") + "lcl"
	}
	return t.UTC().Format("15:04") + "utc"
}

// nearestFilter applies the Setup 2 nearest airport criteria.
func (u *Unit) nearestFilter(w *navdb.Waypoint) bool {
	if u.setup.minRwyFt == 0 && !u.setup.hardOnly {
		return true
	}
	for _, r := range w.Runways {
		if r.LengthFt >= u.setup.minRwyFt && (!u.setup.hardOnly || r.Hard) {
			return true
		}
	}
	return false
}

// ---- AUX 1: Flight Planning ----

type auxPlanningPage struct {
	sel int
	sub int // -1 menu, 0 fuel, 1 trip, 2 dalt
	f   int // field in sub-page

	tripPPOS     bool
	tripFrom     identEdit
	tripTo       identEdit
	tripSpeed    float64
	fromW, toW   *navdb.Waypoint
	dIndAlt      float64
	dBaro        float64
	dCAS         float64
	dTAT         float64
	dHDG         float64
	daltDefaults bool
}

var auxPlanningItems = []string{"Fuel Planning", "Trip Planning", "Density Alt / TAS / Winds"}

func newAuxPlanningPage() *auxPlanningPage {
	return &auxPlanningPage{sub: -1, tripPPOS: true, tripSpeed: 120}
}

func (p *auxPlanningPage) title() string { return "FLIGHT PLANNING" }

func (p *auxPlanningPage) cursorOn(u *Unit) bool {
	p.f = 0
	if p.sub == 2 && !p.daltDefaults {
		p.daltDefaults = true
		p.dIndAlt, p.dBaro, p.dCAS, p.dTAT, p.dHDG = math.Round(u.state.AltFt/100)*100, 29.92, 120, 15, math.Round(u.sol.TRKMag)
	}
	return true
}

func (p *auxPlanningPage) fields() int {
	switch p.sub {
	case 0:
		return 2
	case 1:
		return 4
	case 2:
		return 5
	}
	return len(auxPlanningItems)
}

func (p *auxPlanningPage) turn(u *Unit, k Knob, n int) {
	if p.sub < 0 {
		p.sel = clamp(p.sel+n, 0, len(auxPlanningItems)-1)
		return
	}
	// ident editing in trip planning
	if p.sub == 1 && (p.f == 1 || p.f == 2) {
		ed := &p.tripFrom
		if p.f == 2 {
			ed = &p.tripTo
		}
		if ed.editing || k == RightInner {
			if k == RightInner {
				ed.turnChar(u, n)
			} else {
				ed.move(n)
			}
			return
		}
	}
	if k == RightOuter {
		p.f = clamp(p.f+n, 0, p.fields()-1)
		if p.sub == 1 && p.tripPPOS && p.f == 1 {
			p.f = clamp(p.f+n, 0, p.fields()-1) // FROM is skipped in P.POS mode
		}
		return
	}
	fn := float64(n)
	switch p.sub {
	case 0:
		if p.f == 0 {
			u.fuel.fobGal = math.Max(0, u.fuel.fobGal+fn)
		} else {
			u.fuel.flowGPH = math.Max(0, math.Round((u.fuel.flowGPH+0.1*fn)*10)/10)
		}
	case 1:
		switch p.f {
		case 0:
			p.tripPPOS = !p.tripPPOS
		case 3:
			p.tripSpeed = math.Max(0, p.tripSpeed+fn)
		}
	case 2:
		switch p.f {
		case 0:
			p.dIndAlt += 100 * fn
		case 1:
			p.dBaro = math.Round((p.dBaro+0.01*fn)*100) / 100
		case 2:
			p.dCAS = math.Max(0, p.dCAS+fn)
		case 3:
			p.dTAT += fn
		case 4:
			p.dHDG = geo.Norm360(p.dHDG + fn)
		}
	}
}

func (p *auxPlanningPage) key(u *Unit, k Key) bool {
	switch k {
	case KeyENT:
		if p.sub < 0 {
			if u.cursor {
				p.sub, p.f, p.daltDefaults = p.sel, 0, false
				p.cursorOn(u)
			}
			return true
		}
		if p.sub == 1 && (p.f == 1 || p.f == 2) {
			ed, dst := &p.tripFrom, &p.fromW
			if p.f == 2 {
				ed, dst = &p.tripTo, &p.toW
			}
			if ed.editing {
				if w := ed.resolve(u); w != nil {
					*dst = w
				}
				ed.cancel()
			}
		}
		p.f = clamp(p.f+1, 0, p.fields()-1)
		return true
	case KeyCLR, KeyRightPush:
		if p.sub >= 0 {
			p.tripFrom.cancel()
			p.tripTo.cancel()
			p.sub = -1
			if k == KeyCLR {
				return true
			}
		}
	}
	return false
}

func (p *auxPlanningPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 4
	y := r.Min.Y + 2
	title := "FLIGHT PLANNING"
	if p.sub >= 0 {
		title = auxPlanningItems[p.sub]
	}
	c.TextC(r.Min.X+r.Dx()/2, y, title, gfx.White, 1)
	y += gfx.CharH + 8
	sel := func(f int) bool { return u.cursor && p.f == f }
	switch p.sub {
	case -1:
		for i, it := range auxPlanningItems {
			field(c, x+8, y, it, u.cursor && p.sel == i)
			y += gfx.CharH + 6
		}
	case 0:
		p.drawFuel(u, c, x, y, sel)
	case 1:
		p.drawTrip(u, c, x, y, sel)
	case 2:
		p.drawDalt(u, c, x, y, sel)
	}
}

// routeRemaining is the distance to the final destination along the plan.
func (u *Unit) routeRemaining() float64 {
	if !u.sol.Active {
		return 0
	}
	return u.sol.DestDISNM
}

func (p *auxPlanningPage) drawFuel(u *Unit, c *gfx.Canvas, x, y int, sel func(int) bool) {
	f := u.fuel
	c.Text(x, y, "FUEL ON BOARD", gfx.Cyan, 1)
	field(c, x+130, y, fmt.Sprintf("%.0fgal", f.fobGal), sel(0))
	y += gfx.CharH + 2
	c.Text(x, y, "FUEL FLOW", gfx.Cyan, 1)
	field(c, x+130, y, fmt.Sprintf("%.1fgph", f.flowGPH), sel(1))
	y += gfx.CharH + 2
	gs := u.sol.GSKt
	c.Text(x, y, "GROUND SPEED", gfx.Cyan, 1)
	c.Text(x+130, y, fmt.Sprintf("%.0fkt", gs), gfx.Green, 1)
	y += gfx.CharH + 6
	dist := u.routeRemaining()
	line := func(label, val string) {
		c.Text(x, y, label, gfx.Cyan, 1)
		c.Text(x+130, y, val, gfx.Green, 1)
		y += gfx.CharH + 1
	}
	if f.flowGPH <= 0 || gs <= 35 {
		line("ENDURANCE", "__:__")
		line("RANGE", "____")
		return
	}
	hours := f.fobGal / f.flowGPH
	line("ENDURANCE", fmtDur(time.Duration(hours*float64(time.Hour))))
	line("RANGE", fmtNM(hours*gs))
	line("EFFICIENCY", fmt.Sprintf("%.1fnm/gal", gs/f.flowGPH))
	if dist > 0 {
		need := dist / gs * f.flowGPH
		line("FUEL REQUIRED", fmt.Sprintf("%.1fgal", need))
		line("FUEL AT DEST", fmt.Sprintf("%.1fgal", f.fobGal-need))
		line("RESERVE AT DEST", fmtDur(time.Duration((f.fobGal-need)/f.flowGPH*float64(time.Hour))))
	}
}

func (p *auxPlanningPage) drawTrip(u *Unit, c *gfx.Canvas, x, y int, sel func(int) bool) {
	mode := "FROM WPT"
	if p.tripPPOS {
		mode = "P.POS"
	}
	c.Text(x, y, "MODE", gfx.Cyan, 1)
	field(c, x+60, y, mode, sel(0))
	y += gfx.CharH + 4
	c.Text(x, y, "FROM", gfx.Cyan, 1)
	if p.tripPPOS {
		c.Text(x+60, y, "P.POS", gfx.Green, 1)
	} else {
		if !p.tripFrom.editing && p.fromW != nil {
			p.tripFrom.text = p.fromW.Ident
		}
		drawIdent(c, x+60, y, &p.tripFrom, sel(1))
	}
	c.Text(x+120, y, "TO", gfx.Cyan, 1)
	if !p.tripTo.editing && p.toW != nil {
		p.tripTo.text = p.toW.Ident
	}
	drawIdent(c, x+145, y, &p.tripTo, sel(2))
	y += gfx.CharH + 4
	c.Text(x, y, "SPEED", gfx.Cyan, 1)
	field(c, x+60, y, fmt.Sprintf("%.0fkt", p.tripSpeed), sel(3))
	y += gfx.CharH + 8
	var from geo.LatLon
	ok := p.toW != nil
	if p.tripPPOS {
		from, ok = u.state.Pos, ok && u.state.Valid
	} else if p.fromW != nil {
		from = p.fromW.Pos
	} else {
		ok = false
	}
	dtk, dis, ete := "____", "____", "__:__"
	if ok {
		d := geo.Distance(from, p.toW.Pos)
		dtk = fmtDeg(geo.Bearing(from, p.toW.Pos) - u.state.MagVar)
		dis = fmtNM(d)
		if p.tripSpeed > 0 {
			ete = fmtDur(time.Duration(d / p.tripSpeed * float64(time.Hour)))
		}
	}
	for _, l := range [][2]string{{"DTK", dtk}, {"DIS", dis}, {"ETE", ete}} {
		c.Text(x, y, l[0], gfx.Cyan, 1)
		c.Text(x+60, y, l[1], gfx.Green, 1)
		y += gfx.CharH + 1
	}
}

// densityAltTAS computes pressure altitude, density altitude and true
// airspeed (standard atmosphere; TAT used as outside air temperature).
func densityAltTAS(indAlt, baroInHg, cas, oatC float64) (pa, da, tas float64) {
	pa = indAlt + (29.92-baroInHg)*1000
	isa := 15 - 1.98*pa/1000
	da = pa + 118.8*(oatC-isa)
	pRatio := math.Pow(1-6.8756e-6*pa, 5.2559)
	sigma := pRatio / ((oatC + 273.15) / 288.15)
	tas = cas / math.Sqrt(sigma)
	return
}

// windFrom computes wind (direction it blows from, speed) from air vector
// (TAS on heading) and ground vector (GS on track), all magnetic.
func windFrom(tas, hdg, gs, trk float64) (dir, spd float64) {
	hs, hc := math.Sincos(hdg * math.Pi / 180)
	ts, tc := math.Sincos(trk * math.Pi / 180)
	wx, wy := gs*ts-tas*hs, gs*tc-tas*hc // wind vector (towards)
	spd = math.Hypot(wx, wy)
	dir = geo.Norm360(math.Atan2(-wx, -wy) * 180 / math.Pi)
	return
}

func (p *auxPlanningPage) drawDalt(u *Unit, c *gfx.Canvas, x, y int, sel func(int) bool) {
	in := []struct {
		label, val string
	}{
		{"INDICATED ALT", fmt.Sprintf("%.0fft", p.dIndAlt)},
		{"BARO", fmt.Sprintf("%.2fin", p.dBaro)},
		{"CAS", fmt.Sprintf("%.0fkt", p.dCAS)},
		{"TAT", fmt.Sprintf("%.0f°C", p.dTAT)},
		{"HDG", fmtDeg(p.dHDG)},
	}
	for i, l := range in {
		c.Text(x, y, l.label, gfx.Cyan, 1)
		field(c, x+120, y, l.val, sel(i))
		y += gfx.CharH + 1
	}
	y += 5
	_, da, tas := densityAltTAS(p.dIndAlt, p.dBaro, p.dCAS, p.dTAT)
	c.Text(x, y, "DENSITY ALT", gfx.Cyan, 1)
	c.Text(x+120, y, fmt.Sprintf("%.0fft", da), gfx.Green, 1)
	y += gfx.CharH + 1
	c.Text(x, y, "TAS", gfx.Cyan, 1)
	c.Text(x+120, y, fmt.Sprintf("%.0fkt", tas), gfx.Green, 1)
	y += gfx.CharH + 1
	c.Text(x, y, "WIND", gfx.Cyan, 1)
	if u.state.Valid && u.sol.GSKt > 35 {
		dir, spd := windFrom(tas, p.dHDG, u.sol.GSKt, u.sol.TRKMag)
		c.Text(x+120, y, fmt.Sprintf("%s %.0fkt", fmtDeg(dir), spd), gfx.Green, 1)
	} else {
		c.Text(x+120, y, "___° __kt", gfx.Green, 1)
	}
}

// ---- AUX 2: Utility ----

// The page ends with RAIM Prediction (500W PG section 9, Utility): the
// destination, the time of arrival there and "Compute RAIM?". fshub has no
// satellite almanac, so the prediction is the receiver's state when it is
// computed (nav.Integrity.RAIM): available unless the receiver has no
// horizontal bound good for an approach, which is the instructor's "GPS:
// integrity lost" failure. RAIM does not need SBAS.
type auxUtilityPage struct {
	raimAt    time.Time // when Compute RAIM? was entered, zero none
	raimWpt   string    // the waypoint it was computed for
	raimAvail bool      // the result, taken then
}

func (p *auxUtilityPage) title() string               { return "UTILITY" }
func (p *auxUtilityPage) cursorOn(u *Unit) bool       { return true } // on Compute RAIM?
func (p *auxUtilityPage) turn(u *Unit, k Knob, n int) {}

// raimDest is the waypoint of the prediction and the time of arrival
// there: the destination of the plan or the Direct-To waypoint.
func (p *auxUtilityPage) raimDest(u *Unit) (string, time.Time) {
	var w *navdb.Waypoint
	if fp := u.Nav.Plan(); fp != nil && len(fp.Waypoints) > 0 {
		w = fp.Waypoints[len(fp.Waypoints)-1]
	} else if d := u.Nav.DirectTarget(); d != nil {
		w = d
	}
	if w == nil {
		return "", time.Time{}
	}
	eta := u.state.Time
	if u.state.Valid && u.state.GSKt > 35 && !eta.IsZero() {
		eta = eta.Add(time.Duration(geo.Distance(u.state.Pos, w.Pos) / u.state.GSKt * float64(time.Hour)))
	}
	return w.Ident, eta
}

// raimStatus is the result line, and whether it is a warning.
func (p *auxUtilityPage) raimStatus(u *Unit, now time.Time) (string, bool) {
	id, _ := p.raimDest(u)
	switch {
	case id == "" || p.raimAt.IsZero() || p.raimWpt != id:
		return "", false
	case now.Sub(p.raimAt) < 2*time.Second:
		return "COMPUTING", false
	case p.raimAvail:
		return "RAIM AVAILABLE", false
	}
	return "RAIM NOT AVAILABLE", true
}

func (p *auxUtilityPage) key(u *Unit, k Key) bool {
	if k == KeyENT && u.cursor {
		if id, _ := p.raimDest(u); id != "" {
			p.raimAt, p.raimWpt, p.raimAvail = time.Now(), id, u.state.Integrity.RAIM()
		}
		return true
	}
	if k != KeyMENU {
		return false
	}
	u.openMenu(pageMenu,
		menuItem{label: "Reset Trip?", fn: func() { u.trip.odometer = 0; u.trip.departed = time.Time{} }},
		menuItem{label: "Reset Max Speed?", fn: func() { u.trip.maxGS = 0 }},
	)
	return true
}

func (p *auxUtilityPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 4
	y := r.Min.Y + 2
	c.TextC(r.Min.X+r.Dx()/2, y, "UTILITY", gfx.White, 1)
	y += gfx.CharH + 8
	t := u.trip
	flight := "__:__"
	if !t.departed.IsZero() && !u.state.Time.IsZero() {
		flight = fmtDur(u.state.Time.Sub(t.departed))
	}
	for _, l := range [][2]string{
		{"DEPARTURE TIME", u.fmtClock(t.departed)},
		{"FLIGHT TIMER", flight},
		{"TRIP ODOMETER", fmtNM(t.odometer)},
		{"MAX SPEED", fmt.Sprintf("%.0fkt", t.maxGS)},
		{"TIME", u.fmtClock(u.state.Time)},
	} {
		c.Text(x, y, l[0], gfx.Cyan, 1)
		c.Text(x+130, y, l[1], gfx.Green, 1)
		y += gfx.CharH + 3
	}
	y += 5
	c.Text(x, y, "RAIM PREDICTION", gfx.White, 1)
	y += gfx.CharH + 2
	id, eta := p.raimDest(u)
	wpt := "_____"
	if id != "" {
		wpt = id
	}
	c.Text(x, y, "WAYPOINT", gfx.Cyan, 1)
	c.Text(x+130, y, wpt, gfx.Green, 1)
	y += gfx.CharH + 1
	c.Text(x, y, "ARRIVAL", gfx.Cyan, 1)
	c.Text(x+130, y, u.fmtClock(eta), gfx.Green, 1)
	y += gfx.CharH + 3
	field(c, x, y, "Compute RAIM?", u.cursor)
	y += gfx.CharH + 3
	if st, warn := p.raimStatus(u, time.Now()); warn {
		c.TextOn(x, y, st, gfx.Black, gfx.Yellow, 1)
	} else {
		c.Text(x, y, st, gfx.Green, 1)
	}
}

// ---- AUX 3: Setup 1 ----

type setupPage struct{ f int }

// Setup 1 fields: CDI scale, arrival alarm on/off and distance, the airspace
// alarm per type, the airspace altitude buffer, time format and offset.
const (
	setupFieldCDI = iota
	setupFieldILS
	setupFieldArrOn
	setupFieldArrNM
	setupFieldAirAlarm  // first of airspace.AlarmGroups fields
	setupFieldAirBuffer = setupFieldAirAlarm + int(airspace.AlarmGroups)
	setupFieldTimeFmt   = setupFieldAirBuffer + 1
	setupFieldOffset    = setupFieldTimeFmt + 1
	setupFields         = setupFieldOffset + 1
)

func (p *setupPage) title() string { return "SETUP 1" }
func (p *setupPage) cursorOn(u *Unit) bool {
	p.f = 0
	return true
}
func (p *setupPage) key(u *Unit, k Key) bool {
	if k == KeyENT && u.cursor {
		p.f = clamp(p.f+1, 0, setupFields-1)
		return true
	}
	return false
}

func (p *setupPage) turn(u *Unit, k Knob, n int) {
	if k == RightOuter {
		p.f = clamp(p.f+n, 0, setupFields-1)
		return
	}
	s := &u.setup
	switch {
	case p.f == setupFieldCDI:
		u.Nav.CDIScale = nav.CDIScale(((int(u.Nav.CDIScale)+n)%4 + 4) % 4)
	case p.f == setupFieldILS:
		s.ilsManual = !s.ilsManual
	case p.f == setupFieldArrOn:
		s.arrivalOn = !s.arrivalOn
		s.arrivalHit = ""
	case p.f == setupFieldArrNM:
		s.arrivalNM = math.Max(0, math.Min(99.9, math.Round((s.arrivalNM+float64(n))*10)/10))
		s.arrivalHit = ""
	case p.f >= setupFieldAirAlarm && p.f < setupFieldAirBuffer:
		g := p.f - setupFieldAirAlarm
		s.airAlarm[g] = !s.airAlarm[g]
	case p.f == setupFieldAirBuffer:
		s.airBufferFt = math.Max(0, math.Min(9900, s.airBufferFt+100*float64(n)))
	case p.f == setupFieldTimeFmt:
		s.localTime = !s.localTime
	case p.f == setupFieldOffset:
		s.offsetMin = clamp(s.offsetMin+30*n, -14*60, 14*60)
	}
}

func onOff(b bool) string {
	if b {
		return "On"
	}
	return "Off"
}

func (p *setupPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 4
	y := r.Min.Y + 2
	sel := func(f int) bool { return u.cursor && p.f == f }
	c.TextC(r.Min.X+r.Dx()/2, y, "SETUP 1", gfx.White, 1)
	y += gfx.CharH + 6
	c.Text(x, y, "CDI / ALARMS", gfx.White, 1)
	y += gfx.CharH + 2
	c.Text(x, y, "SELECTED CDI", gfx.Cyan, 1)
	field(c, x+120, y, u.Nav.CDIScale.String(), sel(setupFieldCDI))
	y += gfx.CharH + 1
	c.Text(x, y, "SYSTEM CDI", gfx.Cyan, 1)
	c.Text(x+120, y, fmt.Sprintf("%.2fnm", u.sol.CDIScaleNM), gfx.Green, 1)
	y += gfx.CharH + 1
	c.Text(x, y, "ILS CDI CAPTURE", gfx.Cyan, 1)
	ils := "Auto"
	if u.setup.ilsManual {
		ils = "Manual"
	}
	field(c, x+120, y, ils, sel(setupFieldILS))
	y += gfx.CharH + 1
	c.Text(x, y, "ARRIVAL ALARM", gfx.Cyan, 1)
	field(c, x+120, y, onOff(u.setup.arrivalOn), sel(setupFieldArrOn))
	field(c, x+150, y, fmt.Sprintf("%.1fnm", u.setup.arrivalNM), sel(setupFieldArrNM))
	y += gfx.CharH + 1
	// airspace alarms, two per row, then the altitude buffer
	for g := 0; g <= int(airspace.AlarmGroups); g++ {
		cx := x + (g%2)*116
		if g == int(airspace.AlarmGroups) {
			c.Text(cx, y, "ALT BUFFER", gfx.Cyan, 1)
			field(c, cx+82, y, fmtBuffer(u.setup.airBufferFt), sel(setupFieldAirBuffer))
		} else {
			c.Text(cx, y, airspace.AlarmGroupNames[g], gfx.Cyan, 1)
			field(c, cx+82, y, onOff(u.setup.airAlarm[g]), sel(setupFieldAirAlarm+g))
		}
		if g%2 == 1 {
			y += gfx.CharH + 1
		}
	}
	y += 6
	c.Text(x, y, "DATE / TIME", gfx.White, 1)
	y += gfx.CharH + 2
	format := "UTC"
	if u.setup.localTime {
		format = "Local 24hr"
	}
	c.Text(x, y, "TIME FORMAT", gfx.Cyan, 1)
	field(c, x+120, y, format, sel(setupFieldTimeFmt))
	y += gfx.CharH + 1
	c.Text(x, y, "OFFSET", gfx.Cyan, 1)
	off := u.setup.offsetMin
	sign := "+"
	if off < 0 {
		sign, off = "-", -off
	}
	field(c, x+120, y, fmt.Sprintf("%s%02d:%02d", sign, off/60, off%60), sel(setupFieldOffset))
	y += gfx.CharH + 6
	if y+gfx.CharH <= r.Max.Y {
		c.Text(x, y, fmt.Sprintf("Units: nm, kt, ft  DB %d wpts", u.DB.Len()), gfx.Cyan, 1)
	}
}

// ---- AUX 4: Setup 2 ----

type setup2Page struct{ f int }

// Setup 2 fields: 0 to 4 as drawn, then one per SBAS provider.
const (
	setup2FieldSBAS = 5
	setup2Fields    = setup2FieldSBAS + len(sbasNames)
)

func (p *setup2Page) title() string { return "SETUP 2" }
func (p *setup2Page) cursorOn(u *Unit) bool {
	p.f = 0
	return true
}
func (p *setup2Page) key(u *Unit, k Key) bool {
	if k == KeyENT && u.cursor {
		p.f = clamp(p.f+1, 0, setup2Fields-1)
		return true
	}
	return false
}

func (p *setup2Page) turn(u *Unit, k Knob, n int) {
	if k == RightOuter {
		p.f = clamp(p.f+n, 0, setup2Fields-1)
		return
	}
	if p.f >= setup2FieldSBAS {
		// SBAS Selection: takes effect at the next position (Unit.receiver)
		u.setup.sbasOff[p.f-setup2FieldSBAS] = !u.setup.sbasOff[p.f-setup2FieldSBAS]
		return
	}
	switch p.f {
	case 3:
		u.setup.simOut = u.setup.simOut.Next(n)
	case 4:
		u.setup.hsiCourse = !u.setup.hsiCourse
	case 0:
		u.mapSet.orient = ((u.mapSet.orient+n)%3 + 3) % 3
	case 1:
		u.setup.hardOnly = !u.setup.hardOnly
		u.nearestAt = time.Time{}
	case 2:
		u.setup.minRwyFt = clamp(u.setup.minRwyFt+100*n, 0, 15000)
		u.nearestAt = time.Time{}
	}
}

func (p *setup2Page) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 4
	y := r.Min.Y + 2
	sel := func(f int) bool { return u.cursor && p.f == f }
	c.TextC(r.Min.X+r.Dx()/2, y, "SETUP 2", gfx.White, 1)
	y += gfx.CharH + 6
	c.Text(x, y, "MAP ORIENTATION", gfx.Cyan, 1)
	field(c, x+130, y, orientNames[u.mapSet.orient], sel(0))
	y += gfx.CharH + 8
	c.Text(x, y, "NEAREST AIRPORT CRITERIA", gfx.White, 1)
	y += gfx.CharH + 2
	surf := "Any"
	if u.setup.hardOnly {
		surf = "Hard Only"
	}
	c.Text(x, y, "RUNWAY SURFACE", gfx.Cyan, 1)
	field(c, x+130, y, surf, sel(1))
	y += gfx.CharH + 1
	c.Text(x, y, "MIN LENGTH", gfx.Cyan, 1)
	field(c, x+130, y, fmt.Sprintf("%dft", u.setup.minRwyFt), sel(2))
	y += gfx.CharH + 8
	c.Text(x, y, "SIMULATOR OUTPUT", gfx.White, 1)
	y += gfx.CharH + 2
	c.Text(x, y, "AP COUPLING", gfx.Cyan, 1)
	field(c, x+130, y, u.setup.simOut.String(), sel(3))
	y += gfx.CharH + 1
	hsi := "Off"
	if u.setup.hsiCourse {
		hsi = "On"
	}
	c.Text(x, y, "HSI COURSE", gfx.Cyan, 1)
	field(c, x+130, y, hsi, sel(4))
	y += gfx.CharH + 8
	c.Text(x, y, "SBAS SELECTION", gfx.White, 1)
	y += gfx.CharH + 2
	for i, name := range sbasNames {
		cx := x + (i%2)*116
		c.Text(cx, y, name, gfx.Cyan, 1)
		field(c, cx+60, y, onOff(!u.setup.sbasOff[i]), sel(setup2FieldSBAS+i))
		if i%2 == 1 {
			y += gfx.CharH + 1
		}
	}
	y -= gfx.CharH + 1
	if u.setup.simOut == link.Auto && u.linkStatus != "" {
		y += gfx.CharH + 3
		c.Text(x, y, strings.ToUpper(u.linkStatus), gfx.Green, gfx.Small)
	}
}
