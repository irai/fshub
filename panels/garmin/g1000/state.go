package g1000

import (
	"math"
	"strconv"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/garmin/efis"
	"github.com/irai/fshub/panels/navbus"
)

// state is what one frame draws, read from the bus before the unit's lock
// is taken, so the instruments agree with each other. The ...OK flags say
// a label is present, recent and not flagged failed.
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
	afcs  labels.AFCSStateRec
	// afcsOK: fshub's own autopilot (garmin.gfc600) is on the bus; its
	// modes replace the simulator autopilot's
	afcsOK bool
	eng    []efis.Engine
	engOK  bool
	afr    labels.AirframeRec
	afrOK  bool
	xpdr   labels.XpdrRec
	xpdrOK bool

	// radios, kHz; 0 when unknown
	com, nav [3][2]int // [system][0 active, 1 standby]
	comName  string

	tasKt    float64
	iasTrend float64
	altTrend float64
	turnRate float64
	hdgTrend float64
	altAlert int
	selIAS   float64
	baroMB   float64

	cdi     efis.Nav
	brg     [2]efis.Bearing
	plan    nav.SharedPlan // the FMS's own plan, as the maps draw it
	profile efis.Profile
	engPr   efis.EngineProfile

	traffic   []labels.TrafficRec
	trafficOK bool
	terrain   func(geo.LatLon) (float64, bool)

	adf adfState // the ADF (adf.go)

	// vertical guidance (PG 2.1, Vertical Deviation): gp is the GPS
	// approach glidepath (the magenta diamond); noGP an approach that lost
	// it (downgraded); noGS a localizer with no glideslope
	gp, noGP, noGS bool

	svt     efis.SVT          // synthetic vision (svt.go)
	runways []efis.Strip      // the runways on it
	rwyNear efis.RunwayFinder // where runways are, for the maps
	lean    leanAssist
	apprApt string // the active approach's airport and runway, for SVT
	apprRwy string
}

// snapshot reads the bus into a state. Called without the lock.
func (u *Unit) snapshot() state {
	u.mu.Lock()
	port, now, env, procs, svt := u.port, u.now(), u.env, u.Procs, u.svtOn()
	u.mu.Unlock()
	st := state{now: now, profile: efis.ProfileFor("")}
	st.engPr = efis.EngineFor(st.profile.Name)
	if port != nil {
		u.readBus(port, &st)
	}
	if env != nil {
		st.rwyNear = efis.RunwaysFrom(port, env, procs)
		if t := env.TerrainNow(); t != nil {
			st.terrain = t.Sampler()
			if here, ok := st.here(); ok && svt {
				st.runways = st.rwyNear(here, efis.SVTRunwayNM)
			}
		}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	st.plan = u.Nav.Share()
	u.adf, u.navKHz = st.adf, [3]int{0, st.nav[1][0], st.nav[2][0]}
	for i, src := range u.set.brg {
		if src == "ADF" {
			st.brg[i] = u.adfBearing(&st)
		}
	}
	u.vertical(&st)
	u.svtFrame(&st)
	u.leanTrack(&st)
	if st.airOK && st.attOK {
		u.trend.Update(st.now, float64(st.air.IAS), float64(st.att.HeadingMag))
		st.iasTrend = u.trend.IASRate * efis.TrendSeconds
		st.turnRate = u.trend.HdgRate
		st.hdgTrend = u.trend.HdgRate * efis.TrendSeconds
	}
	if st.airOK && st.apOK {
		u.alt.Update(st.now, float64(st.air.AltIndFt), float64(st.ap.AltitudeTarget))
		st.altAlert = u.alt.Active(st.now)
	}
	// values the display just sent, until the simulator reports them
	st.baroMB = u.pendingOr("BARO", float64(st.air.BaroMB))
	if st.cdi.VLOC {
		st.cdi.Crs = u.pendingOr("CRS", st.cdi.Crs)
	}
	for _, k := range []struct {
		name string
		v    *[3][2]int
		i    int
	}{{"COM1S", &st.com, 1}, {"COM2S", &st.com, 2}, {"NAV1S", &st.nav, 1}, {"NAV2S", &st.nav, 2}} {
		k.v[k.i][1] = int(u.pendingOr(k.name, float64(k.v[k.i][1])))
	}
	return st
}

// readBus fills the bus part of st.
func (u *Unit) readBus(port bus.Port, st *state) {
	if rec, ok := efis.Fresh(port, labels.Attitude, 0); ok {
		st.att, st.attOK = labels.DecodeAttitude(rec), true
	}
	if rec, ok := efis.Fresh(port, labels.AirData, 0); ok {
		st.air, st.airOK = labels.DecodeAirData(rec), true
	}
	if rec, ok := efis.Fresh(port, labels.GPSPosition, 0); ok {
		st.gps, st.gpsOK = labels.DecodeGPSPosition(rec), true
	}
	if rec, ok := efis.Fresh(port, labels.SimInfo, 0); ok {
		st.sim, st.simOK = labels.DecodeSimInfo(rec), true
		st.profile = efis.ProfileFor(st.sim.Aircraft)
		st.engPr = efis.EngineFor(st.profile.Name)
	}
	if rec, ok := efis.Fresh(port, labels.APState, 0); ok {
		st.ap, st.apOK = labels.DecodeAPState(rec), true
		efis.APBugs(&st.ap, u.ctl)
	}
	st.afcs, st.afcsOK = efis.AFCS(port)
	if s, ok := efis.Latest(port, labels.Engines, 0); ok {
		for _, it := range s.Items() {
			st.eng = append(st.eng, efis.EngineFrom(labels.DecodeEngine(it)))
		}
		st.engOK = len(st.eng) > 0
	}
	if rec, ok := efis.Fresh(port, labels.Airframe, 0); ok {
		st.afr, st.afrOK = labels.DecodeAirframe(rec), true
	}
	if rec, ok := efis.Fresh(port, labels.Xpdr, 0); ok {
		st.xpdr, st.xpdrOK = labels.DecodeXpdr(rec), true
	}
	// the XPDR system's state, as every unit of it shows it; the
	// simulator's read-back before the system has one (navpanel xpdr.go)
	if x, ok := u.ctl.Xpdr(); ok && x != (avsys.Xpdr{}) {
		code := strconv.Itoa(x.Code)
		for len(code) < 4 {
			code = "0" + code
		}
		st.xpdr, st.xpdrOK = labels.XpdrRec{Code: code, State: x.Mode}, true
	}
	if rec, ok := efis.Fresh(port, labels.ComNav, 0); ok {
		r := labels.DecodeComNav(rec)
		st.comName = r.ComName
		st.com[1] = [2]int{navbus.ParseKHz(r.Com1A), navbus.ParseKHz(r.Com1S)}
		st.com[2] = [2]int{navbus.ParseKHz(r.Com2A), navbus.ParseKHz(r.Com2S)}
		st.nav[1] = [2]int{navbus.ParseKHz(r.Nav1A), navbus.ParseKHz(r.Nav1S)}
		st.nav[2] = [2]int{navbus.ParseKHz(r.Nav2A), navbus.ParseKHz(r.Nav2S)}
	}
	// what the display's COM 1 and NAV 1 systems hold: the same on every
	// unit of them
	if r, ok := u.ctl.Com(); ok && r.Active != 0 {
		st.com[min(2, max(1, u.ctl.System(avsys.COM)))] = [2]int{r.Active, r.Standby}
	}
	if r, ok := u.ctl.Nav(); ok && r.Active != 0 {
		st.nav[min(2, max(1, u.ctl.System(avsys.NAV)))] = [2]int{r.Active, r.Standby}
	}
	if st.airOK {
		st.tasKt = efis.TrueAirspeed(float64(st.air.IAS), float64(st.air.AltIndFt), float64(st.air.BaroMB), float64(st.air.OATC))
		st.altTrend = float64(st.air.VSFPM) / 60 * efis.TrendSeconds
	}
	if s, ok := efis.Latest(port, labels.Traffic, 0); ok {
		st.traffic, st.trafficOK = efis.TrafficItems(s.Items()), true
	}
	st.cdi = efis.ReadNav(port)
	st.adf = readADF(port)
	st.selIAS = efis.SelectedIAS(st.ap)
	u.mu.Lock()
	b1, b2 := u.set.brg[0], u.set.brg[1]
	u.mu.Unlock()
	st.brg[0] = efis.ReadBearing(port, b1, st.cdi)
	st.brg[1] = efis.ReadBearing(port, b2, st.cdi)
}

// pendingOr returns the value last sent for name if it is recent, else
// cur. Called with the lock held.
func (u *Unit) pendingOr(name string, cur float64) float64 {
	if p, ok := u.pend[name]; ok && u.now().Sub(p.at) < pendTime {
		return p.v
	}
	return cur
}

// setPending remembers a value just sent. Called with the lock held.
func (u *Unit) setPending(name string, v float64) {
	u.pend[name] = pending{v: v, at: u.now()}
}

// here is the aircraft position, or false without a GPS fix.
func (st *state) here() (geo.LatLon, bool) {
	return geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}, st.gpsOK
}

// magVar is the variation to turn true bearings magnetic (east positive).
func (st *state) magVar() float64 {
	if st.simOK {
		return float64(st.sim.MagVar)
	}
	return 0
}

// trackMag is the ground track, magnetic.
func (st *state) trackMag() float64 {
	return geo.Norm360(float64(st.gps.TrackTrue) - st.magVar())
}

// fmtKHz formats a frequency in kHz as on the G1000's radio fields:
// "118.000" for COM, "110.50" for NAV.
func fmtKHz(k int, com bool) string {
	if k <= 0 {
		if com {
			return "---.---"
		}
		return "---.--"
	}
	mhz := k / 1000
	frac := k % 1000
	s := itoa3(mhz) + "."
	if com {
		return s + pad3(frac)
	}
	return s + pad3(frac)[:2]
}

func itoa3(v int) string { return efis.Itoa(float64(v), 1) }

func pad3(v int) string {
	s := efis.Itoa(float64(v), 1)
	for len(s) < 3 {
		s = "0" + s
	}
	return s
}

// round rounds to the nearest whole number.
func round(v float64) float64 { return math.Round(v) }

// vertical sets the frame's vertical guidance flags (PG 2.1): the GPS
// glidepath when the display's FMS has one and GPS is the CDI source;
// NO GP when the active approach was downgraded (PG 5.8, Table 5-9); NO
// GS on a localizer without a glideslope. Called with the lock held.
func (u *Unit) vertical(st *state) {
	gps := st.cdi.OK && !st.cdi.VLOC
	st.gp = gps && st.cdi.GSOK && u.sol.GPValid
	st.noGP = gps && !st.gp && u.Nav.ApproachActive() && u.sol.Downgraded
	st.noGS = st.cdi.VLOC && st.cdi.Name == "LOC1" && st.cdi.Valid && !st.cdi.GSOK
}

// leanTrack follows the EGT for lean assist (PG 3.2, Lean Assist Mode):
// while ASSIST is on, the hottest EGT seen is the peak; once the EGT is
// LeanPastF below it the engine is past peak, and the page shows the peak
// and the difference from it. Called with the lock held.
func (u *Unit) leanTrack(st *state) {
	l := &u.lean
	if !l.assist || !st.engOK || math.IsNaN(st.eng[0].EGTF) {
		return
	}
	egt := st.eng[0].EGTF
	if egt > l.peak {
		l.peak, l.peaked = egt, false
	} else if egt < l.peak-leanPastF {
		l.peaked = true
	}
	st.lean = *l
}

// leanPastF is how far the EGT must fall from the hottest value before
// the peak is shown: past the sensor's noise.
const leanPastF = 10
