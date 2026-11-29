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
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sensor"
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

	navSources   int     // navigators on the bus (bearing pointer GPS2 needs two)
	// engine pages (engmenu.go)
	fuel                  fuelView
	hobbs, flightH, tachH float64
	advTrig, advAck       [nAdv]bool
	leanTxt               string
	gMin, gMax   float64 // the G-meter's attained extremes
	gSeen        bool
	stallKt      float64 // stall speed now, from the angle of attack; 0 when unknown
	lean         leanState
	tas          int // traffic advisories (alerts.go)
	terrainLevel int // terrainNone, terrainCaution, terrainWarning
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

// engine is one engine in display units. Values the sender does not have
// are NaN and show as dashes.
type engine struct {
	rpm                   float64
	mapInHg               float64
	ffGPH                 float64
	egtF, chtF            float64
	oilPSI, oilF, fuelPSI float64
}

// engineFrom converts an ENGINES item. With Units set it uses the real
// units. Older senders only have 0..1 gauge positions for oil, fuel flow
// and EGT over the MSFS binding's fixed ranges (msfs/vars.go), so those
// are scaled back and the rest is unknown.
func engineFrom(e labels.EngineRec) engine {
	nan := math.NaN()
	if e.Units {
		return engine{rpm: float64(e.RPM), mapInHg: float64(e.ManifoldInHg), ffGPH: float64(e.FuelFlowGPH),
			egtF: float64(e.EGTF), chtF: float64(e.CHTF), oilPSI: float64(e.OilPSI), oilF: float64(e.OilF),
			fuelPSI: float64(e.FuelPSI)}
	}
	return engine{
		rpm:     float64(e.RPM),
		mapInHg: nan,
		ffGPH:   float64(e.FuelFlow) * 20,     // 0..20 GPH
		egtF:    float64(e.EGT)*2000 - 459.67, // 0..2000 °R
		chtF:    nan,
		oilPSI:  float64(e.OilPressure) * 120,               // 0..120 psi
		oilF:    (40+float64(e.OilTemperature)*80)*9/5 + 32, // 40..120 °C
		fuelPSI: nan,
	}
}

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

func (p *Panel) latest(l labels.Label, src bus.Addr) (bus.Signal, bool) {
	p.mu.Lock()
	port := p.port
	p.mu.Unlock()
	if port == nil {
		return bus.Signal{}, false
	}
	if src == 0 {
		src = sensor.Source(port, l) // the GPS, ADC or AHRS this display reads
	}
	s, ok := port.Latest(l, src)
	if !ok || s.Status == bus.FailureWarning || s.Status == bus.NoComputedData || time.Since(s.At) > navbus.MaxAge {
		return bus.Signal{}, false
	}
	return s, true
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
		p.lean.update(st.eng[0].egtF)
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

// bearingView reads a bearing pointer's source: NAV1 from the simulator's
// NAV_RECEIVER (absent on a localizer, PG 3-74), GPS1 from the coupled
// navigator, else the first one, GPS2 from the second navigator.
func (p *Panel) bearingView(src string, cdi navView) bearingView {
	b := bearingView{src: src}
	switch src {
	case "GPS2":
		p.mu.Lock()
		port := p.port
		p.mu.Unlock()
		if port == nil {
			break
		}
		srcs := navbus.NavSources(port.Directory())
		if len(srcs) < 2 {
			break
		}
		if rec, ok := p.fresh(labels.NavSolution, srcs[1].Addr); ok {
			n := labels.DecodeNavSolution(rec)
			b.ok = n.Valid && n.Active
			b.brg, b.ident, b.disNM, b.disOK = float64(n.BRGMag), n.ToIdent, float64(n.DISNM), true
		}
		return b
	case "NAV1":
		if rec, ok := p.fresh(labels.NavReceiver, 0); ok {
			n := labels.DecodeNavReceiver(rec)
			b.ok = n.BearingValid && !n.GlideslopeValid && n.Source != "GPS"
			b.brg, b.ident, b.disNM, b.disOK = float64(n.BearingMag), n.StationIdent, float64(n.DistanceNM), n.DistanceNM > 0
		}
	case "GPS", "GPS1":
		addr := cdi.srcAddr
		if !cdi.ok || cdi.vloc || addr == 0 {
			p.mu.Lock()
			port := p.port
			p.mu.Unlock()
			if port != nil {
				if srcs := navbus.NavSources(port.Directory()); len(srcs) > 0 {
					addr = srcs[0].Addr
				}
			}
		}
		if rec, ok := p.fresh(labels.NavSolution, addr); ok && addr != 0 {
			n := labels.DecodeNavSolution(rec)
			b.ok = n.Valid && n.Active
			b.brg, b.ident, b.disNM, b.disOK = float64(n.BRGMag), n.ToIdent, float64(n.DISNM), true
		}
	}
	return b
}

// navView reads the selected CDI source: the coupled navigator's
// NAV_SOLUTION on GPS, the simulator's NAV_RECEIVER on VLOC.
func (p *Panel) navView() navView {
	src, ok := p.cdiSource()
	if !ok {
		return navView{}
	}
	v := navView{ok: true, vloc: src.VLOC, srcAddr: bus.Addr(src.Src)}
	if src.VLOC {
		v.name = "VOR1"
		if rec, ok := p.fresh(labels.NavReceiver, 0); ok {
			n := labels.DecodeNavReceiver(rec)
			v.crs, v.dev, v.valid = float64(n.ObsCourseMag), float64(n.CdiNeedle)/127, n.CdiValid
			v.toFrom = map[string]uint8{"TO": labels.ToFromTo, "FROM": labels.ToFromFrom}[n.ToFrom]
			v.ident, v.disNM, v.disOK = n.StationIdent, float64(n.DistanceNM), n.DistanceNM > 0
			v.brg, v.brgOK = float64(n.BearingMag), n.BearingValid
			if n.GlideslopeValid {
				v.name = "LOC1"
				v.gsOK, v.gsDev = true, float64(n.GlideslopeDev)/119
			}
		}
		return v
	}
	v.name = "GPS1"
	if rec, ok := p.fresh(labels.NavReceiver, 0); ok {
		v.preset, v.presetOK = float64(labels.DecodeNavReceiver(rec).ObsCourseMag), true
	}
	if rec, ok := p.fresh(labels.NavSolution, bus.Addr(src.Src)); ok {
		n := labels.DecodeNavSolution(rec)
		v.valid = n.Valid && n.Active
		v.crs = float64(n.DTKMag)
		if n.CDIScaleNM > 0 {
			// right of course: XTK > 0, the needle goes left
			v.dev = -float64(n.XTKNM / n.CDIScaleNM)
		}
		v.toFrom, v.ident, v.disNM, v.disOK = n.ToFrom, n.ToIdent, float64(n.DISNM), v.valid
		v.phase, v.obs = n.Phase, n.OBSAnnun
		if n.GPValid && n.GPFullScaleFt > 0 {
			// the approach glidepath (magenta diamond, PG section 3):
			// above the path the diamond is below centre
			v.gsOK, v.gsDev = true, -float64(n.GPDevFt/n.GPFullScaleFt)
			return v
		}
	}
	if rec, ok := p.fresh(labels.VertSolution, bus.Addr(src.Src)); ok {
		vs := labels.DecodeVertSolution(rec)
		if vs.Valid {
			// VNAV from the navigator (PG 3-24): the VDI with the V source,
			// full scale ±500 ft (en route and arrival VNAV; above the path
			// the diamond is below centre), the required vertical speed and
			// the target altitude
			v.gsOK, v.gsDev = true, -float64(vs.VDIFt)/vnavFullScaleFt
			v.vnavOK, v.vsrFPM, v.vnavTargetFt = true, float64(vs.VSReqFPM), float64(vs.TargetAltFt)
		}
	}
	return v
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

// trueAirspeed is TAS from IAS (taken as CAS), indicated altitude, the
// altimeter setting and the outside air temperature: IAS / sqrt(σ), with
// the density ratio σ from the ISA pressure at the pressure altitude.
func trueAirspeed(ias, altFt, baroMB, oatC float64) float64 {
	if ias <= 0 {
		return 0
	}
	if baroMB <= 0 {
		baroMB = 1013.25
	}
	pa := altFt + (1013.25-baroMB)*27 // about 27 ft per hPa near sea level
	pRatio := math.Pow(1-6.8756e-6*pa, 5.2559)
	sigma := pRatio * 288.15 / (oatC + 273.15)
	if sigma <= 0 {
		return ias
	}
	return ias / math.Sqrt(sigma)
}

// normDeg normalises an angle to 0..360.
func normDeg(d float64) float64 {
	d = math.Mod(d, 360)
	if d < 0 {
		d += 360
	}
	return d
}

// normSigned normalises an angle to -180..180.
func normSigned(d float64) float64 {
	d = normDeg(d)
	if d > 180 {
		d -= 360
	}
	return d
}

// stallSpeed is the speed at which the wing would stall at the present
// load factor, from the angle of attack (PG 3-29: the low-speed awareness
// band "incorporates angle of attack information"). Lift goes with the
// angle above zero lift times the speed squared, so the stall comes at
// ias * sqrt((aoa - zero) / (stall - zero)). It is 0 when the sender has no
// angle of attack, on the ground and at very low angles.
func stallSpeed(ias float64, a labels.AirframeRec) float64 {
	aoa, stall, zero := float64(a.AOADeg), float64(a.StallAOADeg), float64(a.ZeroLiftAOADeg)
	if stall-zero < 2 || aoa-zero < 0.5 || ias < 40 {
		return 0
	}
	return ias * math.Sqrt((aoa-zero)/(stall-zero))
}
