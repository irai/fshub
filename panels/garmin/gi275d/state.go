package gi275d

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/irai/fshub/bus/labels"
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

	// the NAV receiver (PG 2-16): navOK when it reports, nav valid only
	// when it shows a VOR or localizer (not the simulator's GPS)
	nav   efis.VLOC
	navOK bool

	tasKt   float64
	baroMB  float64 // altimeter setting shown, hPa
	profile efis.Profile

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
	st := state{now: p.now(), in: p.in, settings: p.set, menu: p.menu, profile: efis.DefaultProfile}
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
	if rec, ok := fresh(labels.NavReceiver); ok {
		n := labels.DecodeNavReceiver(rec)
		st.navOK = true
		st.nav = efis.VLOCFrom(n)
		if n.Source == "GPS" {
			// the simulator's GPS drives this receiver's needles: the GI
			// 275D shows VOR/LOC only (PG 2-16)
			st.nav.Valid, st.nav.GSOK = false, false
		}
	}
	if st.airOK {
		st.tasKt = efis.TrueAirspeed(float64(st.air.IAS), float64(st.air.AltIndFt), float64(st.air.BaroMB), float64(st.air.OATC))
	}
	st.baroMB = p.pendingOr("BARO", float64(st.air.BaroMB))
	st.nav.Crs = p.pendingOr("CRS", st.nav.Crs)

	st.msgs = messages(st)
	key := strings.Join(st.msgs, "\n")
	p.mu.Lock()
	if st.menu.page == "messages" {
		p.msgAck = key // seen
	}
	st.msgNew = len(st.msgs) > 0 && key != p.msgAck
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
		mv := 0.0
		if st.simOK {
			mv = float64(st.sim.MagVar)
		}
		return efis.NormDeg(float64(st.gps.TrackTrue) - mv), true, true
	}
	return 0, false, false
}
