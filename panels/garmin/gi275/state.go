package gi275

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain/relief"
	"github.com/irai/fshub/panels/garmin/efis"
)

// state is everything one frame draws, read from the bus once. The ...OK
// flags say a label is usable: present, recent and not flagged failed.
type state struct {
	now time.Time
	in  install
	settings

	att   labels.AttitudeRec
	attOK bool
	air   labels.AirDataRec
	airOK bool
	gps   labels.GPSPositionRec
	gpsOK bool
	sim   labels.SimInfoRec
	simOK bool
	ap    labels.APStateRec // the autopilot's bugs: heading, altitude, airspeed
	apOK  bool
	// fshub's own autopilot (garmin.gfc600), when there is one: its flight
	// director replaces the simulator's
	afcs   labels.AFCSStateRec
	afcsOK bool

	// the NAV receiver (PG 2-16): navOK when it reports, nav valid only
	// when it shows a VOR or localizer (not the simulator's GPS)
	nav   efis.VLOC
	navOK bool

	// the unit's CDI source, GPS or VLOC, the same on every page (the ADI's
	// CDI, the HSI, the CDI page), its navigator's NAV_SOLUTION, and the
	// bearing pointers
	cdi     efis.Nav
	sol     labels.NavSolutionRec
	solOK   bool
	bearing [2]efis.Bearing
	plan    nav.SharedPlan
	hasPlan bool

	traffic   []labels.TrafficRec
	trafficOK bool
	tas       int // traffic advisories
	terrLevel int // efis.TerrainNone...

	eng   efis.Engine
	engOK bool
	afr   labels.AirframeRec
	afrOK bool

	db        *navdb.DB                              // airports and navaids, or nil
	rwyNear   efis.RunwayFinder                      // where runways are, for the map
	airspace  *airspace.Set                          // the user's airspace, or nil
	terrain   func(geo.LatLon) (ft float64, ok bool) // terrain height, or nil; not for concurrent use
	terrCache *relief.Cache                          // the terrain kept between frames, or nil

	tasKt  float64
	baroMB float64 // altimeter setting shown, hPa
	selIAS float64 // the airspeed bug, 0 when unset
	// the trend vectors: the airspeed and altitude in the look-ahead time
	// less the present ones (PG pp. 41, 45)
	iasTrend, altTrend float64
	altAlert           int  // the selected altitude alert state (efis.AlertNone...)
	altFlash           bool // and its five seconds of flashing (PG p. 60)
	vs                 [nVspeeds]float64
	profile            efis.Profile
	engPr              efis.EngineProfile
	fuel               fuelCounter

	// primaryLost: a standby unit lost the primary ADI and reverts to it
	primaryLost bool

	menu menuState
	msgs []string // active system messages (PG 3-23)
	// msgNew: the Message Alert Indicator flashes until the pilot sees
	// the Messages page (PG 1-3)
	msgNew bool
}

// snapshot reads the bus into a state.
func (p *Panel) snapshot() state {
	p.mu.Lock()
	port := p.port
	st := state{now: p.now(), in: p.in, settings: p.set, menu: p.menu, profile: efis.DefaultProfile,
		engPr: efis.DefaultEngine}
	env, procs := p.env, p.procs
	p.mu.Unlock()
	fresh := func(l labels.Label) ([]byte, bool) { return efis.Fresh(port, l, 0) }
	if rec, ok := fresh(labels.Attitude); ok {
		st.att, st.attOK = labels.DecodeAttitude(rec), true
	}
	if rec, ok := fresh(labels.AirData); ok {
		st.air, st.airOK = labels.DecodeAirData(rec), true
		if st.standby() && !st.sync.Baro && st.ownBaro == 0 && st.air.BaroMB > 0 {
			// BARO sync off since a restart: the setting now is the unit's own
			st.ownBaro = float64(st.air.BaroMB)
			p.edit(func(s *settings) { s.ownBaro = st.ownBaro })
		}
		if st.localBaro() {
			// the altimeter on this unit's own setting (Standby SYNC)
			st.air.AltIndFt = float32(rebaro(float64(st.air.AltIndFt), float64(st.air.BaroMB), st.ownBaro))
		}
	}
	if rec, ok := fresh(labels.GPSPosition); ok {
		st.gps = labels.DecodeGPSPosition(rec)
		st.gpsOK = st.gps.Fix
	}
	if rec, ok := fresh(labels.SimInfo); ok {
		st.sim, st.simOK = labels.DecodeSimInfo(rec), true
		st.profile = efis.ProfileFor(st.sim.Aircraft)
		st.engPr = efis.EngineFor(st.profile.Name)
	}
	st.afcs, st.afcsOK = efis.AFCS(port)
	if rec, ok := fresh(labels.APState); ok {
		st.ap, st.apOK = labels.DecodeAPState(rec), true
		efis.APBugs(&st.ap, p.ctl())
	}
	if rec, ok := fresh(labels.NavReceiver); ok {
		n := labels.DecodeNavReceiver(rec)
		st.navOK = true
		st.nav = efis.VLOCFrom(n)
		if n.Source == "GPS" {
			// the simulator's GPS drives this receiver's needles: the ADI's
			// CDI shows VOR/LOC only (PG 2-16)
			st.nav.Valid, st.nav.GSOK = false, false
		}
	}
	if port != nil {
		st.cdi = efis.ReadNav(port)
		if st.standby() && !st.sync.CDI && !st.ownCDI.ok && st.cdi.OK {
			st.ownCDI = cdiChoice{ok: true, src: st.cdi.Src, vloc: st.cdi.VLOC}
			p.edit(func(s *settings) { s.ownCDI = st.ownCDI })
		}
		if st.localCDI() {
			st.cdi = efis.ReadNavSource(port, st.ownCDI.src, st.ownCDI.vloc)
		}
		if st.cdi.OK && !st.cdi.VLOC {
			if rec, ok := efis.Fresh(port, labels.NavSolution, st.cdi.Src); ok {
				st.sol, st.solOK = labels.DecodeNavSolution(rec), true
			}
		}
		for i, src := range st.brgSrc {
			st.bearing[i] = efis.ReadBearing(port, src, st.cdi)
		}
		if s, ok := efis.Latest(port, labels.Traffic, 0); ok {
			st.traffic, st.trafficOK = efis.TrafficItems(s.Items()), true
		}
		if s, ok := efis.Latest(port, labels.Engines, 0); ok {
			if items := s.Items(); len(items) > 0 {
				st.eng, st.engOK = efis.EngineFrom(labels.DecodeEngine(items[0])), true
			}
		}
	}
	if !st.engOK {
		st.eng = efis.NoEngine()
	}
	if rec, ok := fresh(labels.Airframe); ok {
		st.afr, st.afrOK = labels.DecodeAirframe(rec), true
	}
	st.plan, st.hasPlan = p.plans.Active(st.cdi)
	if env != nil {
		st.db, st.airspace = env.DB, env.Airspaces()
		st.rwyNear = efis.RunwaysFrom(port, env, procs)
		if t := env.TerrainNow(); t != nil {
			// one sampler per frame: it reads a tile without the lock
			st.terrain = t.Sampler()
			st.terrCache = &p.terr
		}
	}
	if st.airOK {
		st.tasKt = efis.TrueAirspeed(float64(st.air.IAS), float64(st.air.AltIndFt), float64(st.air.BaroMB), float64(st.air.OATC))
	}
	for i, v := range vspeeds {
		st.vs[i] = v.of(st.profile)
		if st.vsKt[i] > 0 {
			st.vs[i] = st.vsKt[i]
		}
	}
	if st.airOK {
		st.altTrend = float64(st.air.VSFPM) / 60 * efis.TrendSeconds
		p.mu.Lock()
		p.trend.Update(st.now, float64(st.air.IAS), float64(st.att.HeadingMag))
		st.iasTrend = p.trend.IASRate * st.in.trendSecs
		if st.apOK {
			p.alert.Update(st.now, float64(st.air.AltIndFt), float64(st.ap.AltitudeTarget))
			st.altAlert = p.alert.State
			st.altFlash = p.alert.Active(st.now) != efis.AlertNone
		}
		p.mu.Unlock()
	}
	st.baroMB = p.pendingOr("BARO", float64(st.air.BaroMB))
	if st.localBaro() {
		st.baroMB = st.ownBaro
	}
	st.nav.Crs = p.pendingOr("CRS", st.nav.Crs)
	if st.cdi.VLOC {
		st.cdi.Crs = p.pendingOr("CRS", st.cdi.Crs)
	}
	st.selIAS = efis.SelectedIAS(st.ap)
	if o, ok := efis.OwnFrom(st.gps, st.gpsOK, st.air, st.airOK); ok {
		if st.trafficOK {
			st.tas = efis.TACount(o, st.traffic)
		}
		if !st.terrInhibit {
			st.terrLevel = efis.TerrainAlert(o, st.terrain, st.db)
		}
	}

	st.msgs = messages(st)
	key := strings.Join(st.msgs, "\n")
	p.mu.Lock()
	if st.menu.page == "messages" {
		p.msgAck = key // seen
	}
	st.msgNew = len(st.msgs) > 0 && key != p.msgAck
	if port != nil && p.in.unit != unitPrimaryADI && p.in.unit != unitPrimaryHSI && slices.Contains(p.in.pages, pageADI) {
		st.primaryLost = p.primary.lost(port.Directory())
	}
	st.fuel = p.fuel
	p.mu.Unlock()
	return st
}

// messages are the system messages fshub can raise (PG 3-23, 3-24). Only
// GPS1 and NAV1 are configured.
func messages(st state) []string {
	var m []string
	if !st.gpsOK {
		m = append(m, "GPS INOP")
		if st.attOK {
			m = append(m, "AHRS no GPS")
		}
	}
	if !st.navOK {
		m = append(m, "NAV INOP")
	}
	slices.Sort(m)
	return m
}

// unusual reports whether the attitude is extreme: pitch beyond +30° or
// -20°, or bank beyond 38° (PG 2-20). The display then removes the baro
// setting, the metric altitude, the VDI and the other fields, and the menu
// and touches are unavailable.
func (st state) unusual() bool {
	if !st.attOK {
		return false
	}
	return st.att.Pitch > 30 || st.att.Pitch < -20 || math.Abs(float64(st.att.Roll)) > 38
}

// gsl reports whether the altimeter shows GSL altitude from the GPS: the
// ADC failed and the installation allows it (PG 2-19).
func (st state) gsl() bool { return !st.airOK && st.gpsOK && st.in.gsl }

// heading returns the heading the card shows and whether it is the GPS
// track instead: with no magnetometer heading, the track in magenta (PG
// 2-14). ok is false with neither.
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

// headingTrue is the true heading the heading-up maps turn by: the
// magnetometer's, else the GPS track.
func (st state) headingTrue() (float64, bool) {
	if st.attOK {
		return float64(st.att.HeadingTrue), true
	}
	if st.gpsOK && st.gps.GSKt > 5 {
		return float64(st.gps.TrackTrue), true
	}
	return 0, false
}

// here is the aircraft's position.
func (st state) here() geo.LatLon { return geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon} }

// fuelCounter adds up the fuel burned from the fuel flow (Fuel page:
// Fuel Used), since the panel started or the pilot reset it.
type fuelCounter struct {
	usedGal float64
	at      time.Time
}

// update adds the fuel burned since the last sample. Gaps of more than a
// few seconds (no engine data) are not counted.
func (f *fuelCounter) update(now time.Time, ffGPH float64, ok bool) {
	if ok && !f.at.IsZero() && !math.IsNaN(ffGPH) && ffGPH > 0 {
		if dt := now.Sub(f.at).Seconds(); dt > 0 && dt < 5 {
			f.usedGal += ffGPH * dt / 3600
		}
	}
	f.at = now
}
