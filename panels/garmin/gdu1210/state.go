package gdu1210

import (
	"math"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/efis"
	"github.com/irai/fshub/panels/navbus"
)

// state is everything one frame draws, read from the bus once so the
// panes agree with each other. The ...OK flags say a label is usable:
// present, recent and not flagged failed.
type state struct {
	now time.Time

	att   labels.AttitudeRec
	attOK bool
	air   labels.AirDataRec
	airOK bool
	gps   labels.GPSPositionRec
	gpsOK bool
	sim   labels.SimInfoRec
	simOK bool
	ap    labels.APStateRec
	apOK  bool
	eng   []engine
	engOK bool
	afr   labels.AirframeRec
	afrOK bool

	// afcs is fshub's own flight control system (garmin.gfc600)
	afcs   labels.AFCSStateRec
	afcsOK bool

	tasKt float64 // computed from IAS, altitude and OAT; 0 when unknown
	// trend vectors (PG 3-27, 3-36, 3-51): where airspeed, altitude and
	// heading will be in 6 seconds at the present rate
	iasTrend, altTrend, hdgTrend float64
	turnRate                     float64 // degrees per second, from the heading

	nav     navView
	plan    nav.SharedPlan
	hasPlan bool

	knob    string // the PFD knob's function
	profile profile
	settings

	altAlert int     // selected altitude alert showing (phase5.go)
	selIAS   float64 // selected airspeed, knots; 0 when unknown
	baroMB   float64 // altimeter setting shown, hPa
	bearing  [2]bearingView

	traffic   []labels.TrafficRec
	trafficOK bool
	db        *navdb.DB                              // airports and navaids, or nil
	airspace  *airspace.Set                          // the user's OpenAir airspace, or nil
	terrain   func(geo.LatLon) (ft float64, ok bool) // terrain height, or nil

	navSources int // navigators on the bus (bearing pointer GPS2 needs two)
	// engine pages (engmenu.go)
	fuel                  fuelView
	hobbs, flightH, tachH float64
	advTrig, advAck       [nAdv]bool
	leanTxt               string
	gMin, gMax            float64 // the G-meter's attained extremes
	gSeen                 bool
	stallKt               float64 // stall speed now, from the angle of attack; 0 when unknown
	lean                  leanState
	tas                   int // traffic advisories (alerts.go)
	terrainLevel          int // terrainNone, terrainCaution, terrainWarning
}

// navView is what the HSI shows for the selected CDI source.
type navView struct {
	ok      bool // a source is selected
	vloc    bool
	name    string // "GPS1", "VOR1", "LOC1"
	valid   bool   // the source has a usable deviation
	crs     float64
	dev     float64 // full scale = ±1 (two dots)
	toFrom  uint8   // labels.ToFrom*
	ident   string
	disNM   float64
	disOK   bool
	phase   string // GPS flight phase: ENR, TERM, LPV...
	obs     string // "OBS", "SUSP" or ""
	gsOK    bool
	gsDev   float64 // glideslope diamond, ±1 full scale, positive = up (aircraft below the path)
	srcAddr bus.Addr
	brg     float64 // bearing to the VOR, for CRS sync
	brgOK   bool
	// the VOR1 course preset while GPS is the source (PG 3-62): NAV 1's
	// OBS, ready for when the pilot switches to VLOC
	preset   float64
	presetOK bool
	// VNAV from the navigator (VERT_SOLUTION)
	vnavOK       bool
	vsrFPM       float64 // vertical speed required
	vnavTargetFt float64
}

// vnavFullScaleFt is the VDI full scale for navigator VNAV.
const vnavFullScaleFt = 500

// engineFrom converts an ENGINES item (efis.EngineFrom).
var engineFrom = efis.EngineFrom

// trends keeps the previous sample of the values the trend vectors are
// computed from, and their smoothed rates.
type trends struct {
	at               time.Time
	ias, hdg         float64
	iasRate, hdgRate float64
}

// trendSeconds is the look-ahead of the trend vectors (PG 3-27, 3-36,
// 3-51).
const trendSeconds = 6

// update folds a new sample into the smoothed rates. Samples closer than
// 100 ms are skipped so two pages drawing at once don't produce spikes.
func (t *trends) update(now time.Time, ias, hdg float64) {
	if t.at.IsZero() {
		t.at, t.ias, t.hdg = now, ias, hdg
		return
	}
	dt := now.Sub(t.at).Seconds()
	if dt < 0.1 {
		return
	}
	if dt > 3 { // a gap: start again
		t.at, t.ias, t.hdg, t.iasRate, t.hdgRate = now, ias, hdg, 0, 0
		return
	}
	const k = 0.3 // low-pass weight of the new sample
	t.iasRate += k * ((ias-t.ias)/dt - t.iasRate)
	t.hdgRate += k * (normSigned(hdg-t.hdg)/dt - t.hdgRate)
	t.at, t.ias, t.hdg = now, ias, hdg
}

// latest reads a label from the bus: from the GPS, ADC or AHRS this
// display reads when src is 0 (efis.Latest).
func (p *Panel) latest(l labels.Label, src bus.Addr) (bus.Signal, bool) {
	p.mu.Lock()
	port := p.port
	p.mu.Unlock()
	return efis.Latest(port, l, src)
}

func (p *Panel) fresh(l labels.Label, src bus.Addr) ([]byte, bool) {
	s, ok := p.latest(l, src)
	return s.Rec, ok
}

func (p *Panel) cdiSource() (labels.CDISourceRec, bool) {
	rec, ok := p.fresh(labels.CDISource, 0)
	if !ok {
		return labels.CDISourceRec{}, false
	}
	return labels.DecodeCDISource(rec), true
}

// snapshot reads the bus into a state.
func (p *Panel) snapshot() state {
	st := state{now: p.now(), profile: defaultProfile}
	if rec, ok := p.fresh(labels.Attitude, 0); ok {
		st.att, st.attOK = labels.DecodeAttitude(rec), true
	}
	if rec, ok := p.fresh(labels.AirData, 0); ok {
		st.air, st.airOK = labels.DecodeAirData(rec), true
	}
	if rec, ok := p.fresh(labels.GPSPosition, 0); ok {
		st.gps, st.gpsOK = labels.DecodeGPSPosition(rec), true
	}
	if rec, ok := p.fresh(labels.SimInfo, 0); ok {
		st.sim, st.simOK = labels.DecodeSimInfo(rec), true
	}
	if rec, ok := p.fresh(labels.APState, 0); ok {
		st.ap, st.apOK = labels.DecodeAPState(rec), true
	}
	// fshub's own autopilot (garmin.gfc600), when there is one: its modes
	// and flight director replace the simulator's
	if rec, ok := p.fresh(labels.AFCSState, 0); ok {
		st.afcs, st.afcsOK = labels.DecodeAFCSState(rec), true
	}
	if s, ok := p.latest(labels.Engines, 0); ok {
		for _, it := range s.Items() {
			st.eng = append(st.eng, engineFrom(labels.DecodeEngine(it)))
		}
		st.engOK = len(st.eng) > 0
	}
	if rec, ok := p.fresh(labels.Airframe, 0); ok {
		st.afr, st.afrOK = labels.DecodeAirframe(rec), true
	}
	if st.simOK {
		st.profile = profileFor(st.sim.Aircraft)
	}
	// gateways before the MSFS true heading fix send 0: rebuild it from
	// the magnetic heading and the variation (SVT and the flight path
	// marker work in true bearings)
	if st.attOK && st.simOK && st.att.HeadingTrue == 0 && st.att.HeadingMag != 0 {
		st.att.HeadingTrue = float32(normDeg(float64(st.att.HeadingMag) + float64(st.sim.MagVar)))
	}
	if st.afrOK && st.airOK {
		st.stallKt = stallSpeed(float64(st.air.IAS), st.afr)
	}
	if st.airOK {
		st.tasKt = trueAirspeed(float64(st.air.IAS), float64(st.air.AltIndFt), float64(st.air.BaroMB), float64(st.air.OATC))
		st.altTrend = float64(st.air.VSFPM) / 60 * trendSeconds
	}
	p.mu.Lock()
	if st.airOK && st.attOK {
		p.trend.update(st.now, float64(st.air.IAS), float64(st.att.HeadingMag))
		st.iasTrend = p.trend.iasRate * trendSeconds
		st.turnRate = p.trend.hdgRate
		st.hdgTrend = p.trend.hdgRate * trendSeconds
	}
	if st.airOK && st.apOK {
		p.alert.update(st.now, float64(st.air.AltIndFt), float64(st.ap.AltitudeTarget))
		st.altAlert = p.alert.active(st.now)
	}
	st.knob = p.knob
	st.settings = p.set
	if st.afrOK {
		g := float64(st.afr.GLoad)
		if !p.gSeen {
			p.gMin, p.gMax, p.gSeen = g, g, true
		}
		p.gMin, p.gMax = math.Min(p.gMin, g), math.Max(p.gMax, g)
	}
	st.gMin, st.gMax, st.gSeen = p.gMin, p.gMax, p.gSeen
	port := p.port
	if p.set.leanOn && st.engOK {
		p.lean.update(st.eng[0].EGTF)
	}
	st.lean = p.lean
	env := p.env
	p.mu.Unlock()
	if s, ok := p.latest(labels.Traffic, 0); ok {
		st.traffic, st.trafficOK = trafficItems(s.Items()), true
	}
	if env != nil {
		st.db, st.airspace = env.DB, env.Airspace
		if env.Terrain != nil {
			st.terrain = env.Terrain.Elevation
		}
	}
	if port != nil {
		st.navSources = len(navbus.NavSources(port.Directory()))
	}
	st.nav = p.navView()
	st.plan, st.hasPlan = p.activePlan(st.nav)

	// values the panel just sent, until the simulator reports them
	st.selIAS = p.pendingOr("IAS", float64(st.ap.AirspeedTarget))
	if st.selIAS < 20 {
		st.selIAS = 0 // aircraft without an airspeed hold report small numbers: unset
	}
	st.baroMB = p.pendingOr("BARO", float64(st.air.BaroMB))
	if st.nav.vloc {
		st.nav.crs = p.pendingOr("CRS", st.nav.crs)
	} else if st.nav.ok {
		// "CRS" pending is NAV 1's OBS: on GPS that is the preset
		if v := p.pendingOr("CRS", math.NaN()); !math.IsNaN(v) {
			st.nav.preset, st.nav.presetOK = v, true
		}
	}
	st.bearing[0] = p.bearingView(st.activeBearing(0), st.nav)
	st.bearing[1] = p.bearingView(st.activeBearing(1), st.nav)

	st.tas, st.terrainLevel = taCount(st), terrainAlert(st)
	p.mu.Lock()
	p.updateEngine(&st)
	p.aural.observe(st, st.tas, st.terrainLevel)
	p.mu.Unlock()
	return st
}

// bearingView is what a bearing pointer shows (PG 3-71).
type bearingView struct {
	src   string // "NAV1", "GPS"; "" when off
	ok    bool   // the source has a bearing (else the pointer is absent)
	brg   float64
	ident string
	disNM float64
	disOK bool
}

// bearingView reads a bearing pointer's source (efis.ReadBearing; NAV1
// is absent on a localizer, PG 3-74).
func (p *Panel) bearingView(src string, cdi navView) bearingView {
	p.mu.Lock()
	port := p.port
	p.mu.Unlock()
	b := efis.ReadBearing(port, src, efis.Nav{OK: cdi.ok, VLOC: cdi.vloc, Src: cdi.srcAddr})
	return bearingView{src: b.Src, ok: b.OK, brg: b.Brg, ident: b.Ident, disNM: b.DisNM, disOK: b.DisOK}
}

// navView reads the selected CDI source (efis.ReadNav): the coupled
// navigator's NAV_SOLUTION on GPS, the simulator's NAV_RECEIVER on VLOC.
// On an approach the GPS glidepath is the magenta diamond (PG section 3);
// with navigator VNAV the VDI has the V source (PG 3-24).
func (p *Panel) navView() navView {
	p.mu.Lock()
	port := p.port
	p.mu.Unlock()
	if port == nil {
		return navView{}
	}
	n := efis.ReadNav(port)
	return navView{
		ok: n.OK, vloc: n.VLOC, name: n.Name, valid: n.Valid, crs: n.Crs, dev: n.Dev,
		toFrom: n.ToFrom, ident: n.Ident, disNM: n.DisNM, disOK: n.DisOK, phase: n.Phase,
		obs: n.OBS, gsOK: n.GSOK, gsDev: n.GSDev, srcAddr: n.Src, brg: n.Brg, brgOK: n.BrgOK,
		preset: n.Preset, presetOK: n.PresetOK, vnavOK: n.VNAVOK, vsrFPM: n.VSRFPM,
		vnavTargetFt: n.VNAVTargetFt,
	}
}

// activePlan is the flight plan of the coupled navigator, else the newest
// plan any navigator shares.
func (p *Panel) activePlan(v navView) (nav.SharedPlan, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if sp, ok := p.plans[v.srcAddr]; ok && v.ok {
		return sp, true
	}
	for _, sp := range p.plans {
		return sp, true
	}
	return nav.SharedPlan{}, false
}

// The air data maths is the shared one (panels/garmin/efis): TAS, angles
// normalised to 0..360 and -180..180, and the stall speed at the present
// load factor from the angle of attack (PG 3-29).
var (
	trueAirspeed = efis.TrueAirspeed
	normDeg      = efis.NormDeg
	normSigned   = efis.NormSigned
	stallSpeed   = efis.StallSpeed
)
