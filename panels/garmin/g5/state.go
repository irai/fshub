package g5

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/panels/garmin/efis"
)

// state is everything one frame draws, read from the bus once. The ...OK
// flags say a label is usable: present, recent and not flagged failed.
type state struct {
	now time.Time
	in  install
	typ string
	settings
	menu  menuState
	power powerState

	att   labels.AttitudeRec
	attOK bool
	air   labels.AirDataRec
	airOK bool
	gps   labels.GPSPositionRec
	gpsOK bool
	sim   labels.SimInfoRec
	simOK bool
	ap    labels.APStateRec // the autopilot's bugs: heading and altitude
	apOK  bool
	// fshub's own autopilot (garmin.gfc600), when there is one: its modes
	// and flight director replace the simulator's
	afcs   labels.AFCSStateRec
	afcsOK bool
	afr    labels.AirframeRec // the bus voltage: external power or battery
	afrOK  bool

	// the NAV receiver: navOK when it reports
	nav   efis.VLOC
	navOK bool
	// the CDI source the navigator selects (PG 2.3: the source is changed
	// on the external navigator), and the bearing pointers
	cdi     efis.Nav
	bearing [2]efis.Bearing

	tasKt    float64
	baroMB   float64 // altimeter setting shown, hPa
	iasTrend float64 // the airspeed in 6 s less the present one (PG 2.1.1)
	turnRate float64 // °/s, right positive (PG 2.1.4)
	altAlert int     // the selected altitude alert state (efis.AlertNone...)
	altFlash bool    // and its five seconds of flashing (PG 2.1.3.2)
	profile  efis.Profile

	syncing bool // Heading Bug Auto Sync Mode (PG 3.3.5.2.1)

	msgs   []string // active system messages (PG 1.6.1)
	msgNew bool     // the [!] indicator flashes until the pilot views them
}

// snapshot reads the bus into a state.
func (p *Panel) snapshot() state {
	p.mu.Lock()
	port := p.port
	st := state{now: p.now(), in: p.in, typ: p.typ, settings: p.set, menu: p.menu, power: p.power,
		syncing: p.syncing, profile: efis.DefaultProfile}
	p.mu.Unlock()
	fresh := func(l labels.Label) ([]byte, bool) { return efis.Fresh(port, l, 0) }
	if rec, ok := fresh(labels.Attitude); ok {
		st.att, st.attOK = labels.DecodeAttitude(rec), true
	}
	if rec, ok := fresh(labels.AirData); ok {
		st.air, st.airOK = labels.DecodeAirData(rec), true
	}
	if rec, ok := fresh(labels.GPSPosition); ok {
		st.gps = labels.DecodeGPSPosition(rec)
		st.gpsOK = st.gps.Fix
	}
	if rec, ok := fresh(labels.SimInfo); ok {
		st.sim, st.simOK = labels.DecodeSimInfo(rec), true
		st.profile = efis.ProfileFor(st.sim.Aircraft)
	}
	st.afcs, st.afcsOK = efis.AFCS(port)
	if rec, ok := fresh(labels.APState); ok {
		st.ap, st.apOK = labels.DecodeAPState(rec), true
		efis.APBugs(&st.ap, p.ctl())
	}
	if rec, ok := fresh(labels.Airframe); ok {
		st.afr, st.afrOK = labels.DecodeAirframe(rec), true
	}
	if rec, ok := fresh(labels.NavReceiver); ok {
		n := labels.DecodeNavReceiver(rec)
		st.navOK = true
		st.nav = efis.VLOCFrom(n)
		if n.Source == "GPS" {
			st.nav.Valid, st.nav.GSOK = false, false
		}
	}
	if port != nil {
		st.cdi = efis.ReadNav(port)
		for i, src := range st.brg {
			st.bearing[i] = efis.ReadBearing(port, bearingSource(src), st.cdi)
		}
	}
	if st.airOK {
		st.tasKt = float64(st.air.TAS)
		if st.tasKt <= 0 {
			st.tasKt = efis.TrueAirspeed(float64(st.air.IAS), float64(st.air.AltIndFt), float64(st.air.BaroMB), float64(st.air.OATC))
		}
	}
	p.mu.Lock()
	if hdg, _, ok := st.heading(); ok && st.airOK {
		p.trend.Update(st.now, float64(st.air.IAS), hdg)
		st.iasTrend = p.trend.IASRate * efis.TrendSeconds
		st.turnRate = p.trend.HdgRate
	}
	if st.airOK && st.apOK {
		p.alert.Update(st.now, float64(st.air.AltIndFt), float64(st.ap.AltitudeTarget))
		st.altAlert = p.alert.State
		st.altFlash = p.alert.Active(st.now) != efis.AlertNone
		if st.in.tone && st.power.on {
			p.aural.observe(st.altAlert)
		}
	}
	p.mu.Unlock()
	st.baroMB = p.pendingOr("BARO", float64(st.air.BaroMB))
	st.nav.Crs = p.pendingOr("CRS", st.nav.Crs)
	if st.cdi.VLOC {
		st.cdi.Crs = p.pendingOr("CRS", st.cdi.Crs)
	}

	// back to the PFD page at an unusual attitude (PG 1.5.1 note)
	if st.page == pageHSI && st.in.unusualPFD && st.unusual() {
		st.page = pagePFD
		p.edit(func(s *settings) { s.page = pagePFD })
	}

	st.msgs = messages(st)
	key := strings.Join(st.msgs, "\n")
	p.mu.Lock()
	if st.menu.open && st.menu.list == listMessages {
		p.msgAck = key // seen
	}
	st.msgNew = len(st.msgs) > 0 && key != p.msgAck
	p.mu.Unlock()
	return st
}

// bearingSource is the efis bearing source of a Bearing Pointer setting.
func bearingSource(s string) string {
	switch s {
	case brgGPS:
		return "GPS1"
	case brgVLOC:
		return "NAV1"
	}
	return ""
}

// messages are the system messages fshub can raise (PG 1.6.1, Table
// 1-2), in white.
func messages(st state) []string {
	var m []string
	if st.power.onBatt {
		m = append(m, "External Power Lost")
		if st.power.battPct <= lowBattPct {
			m = append(m, "Low battery")
		}
	}
	slices.Sort(m)
	return m
}

// unusual reports whether the attitude is unusual: pitch beyond +30° or
// -20°, or bank beyond 60°. The guide gives no limits (PG 1.5.1 refers
// to the installation manual); these are the usual Garmin ones.
func (st state) unusual() bool {
	if !st.attOK {
		return false
	}
	return st.att.Pitch > 30 || st.att.Pitch < -20 || math.Abs(float64(st.att.Roll)) > 60
}

// heading returns the heading shown and whether it is the GPS ground
// track instead: with no magnetometer heading the G5 shows the GPS track
// (PG 1.4.1.2, 2.1.5). ok is false with neither.
func (st state) heading() (hdg float64, trk, ok bool) {
	if st.attOK {
		return float64(st.att.HeadingMag), false, true
	}
	if st.gpsOK && st.gps.GSKt > 5 {
		return st.trackMag(), true, true
	}
	return 0, false, false
}

// trackMag is the GPS ground track, magnetic.
func (st state) trackMag() float64 {
	mv := 0.0
	if st.simOK {
		mv = float64(st.sim.MagVar)
	}
	return geo.Norm360(float64(st.gps.TrackTrue) - mv)
}

// trackOK reports whether the GPS ground track is usable.
func (st state) trackOK() bool { return st.gpsOK && st.gps.GSKt > 5 }

// wind is the wind from the GAD 13 (PG 4.2): the ground vector less the
// air vector, the direction it blows from (magnetic) and its speed. ok is
// false without a heading, TAS and the GPS, or below 30 kt.
func (st state) wind() (dir, kt float64, ok bool) {
	if !st.in.gad13 || !st.attOK || !st.airOK || !st.gpsOK || st.tasKt < 30 || st.gps.GSKt < 30 {
		return 0, 0, false
	}
	rad := math.Pi / 180
	ah, gt := float64(st.att.HeadingTrue)*rad, float64(st.gps.TrackTrue)*rad
	// north and east components of the wind's motion
	wn := float64(st.gps.GSKt)*math.Cos(gt) - st.tasKt*math.Cos(ah)
	we := float64(st.gps.GSKt)*math.Sin(gt) - st.tasKt*math.Sin(ah)
	kt = math.Hypot(wn, we)
	to := math.Atan2(we, wn) / rad
	mv := 0.0
	if st.simOK {
		mv = float64(st.sim.MagVar)
	}
	return geo.Norm360(to + 180 - mv), kt, true
}

// vlocCourse is the VOR or localizer course the Course menu item sets
// (PG 2.3.5): the CDI source's on VLOC, or NAV 1's when the navigator has
// selected no source. ok is false on a GPS source.
func (st state) vlocCourse() (float64, bool) {
	switch {
	case st.cdi.OK && st.cdi.VLOC:
		return st.cdi.Crs, true
	case !st.cdi.OK && st.navOK && st.nav.Valid:
		return st.nav.Crs, true
	}
	return 0, false
}

// gpssValid reports whether GPSS has steering to give: the HSI's source is
// GPS with an active leg (PG 4.1.1: else "GPSS" turns amber).
func (st state) gpssValid() bool { return st.cdi.OK && !st.cdi.VLOC && st.cdi.Valid }
