package xplane

import (
	"math"
	"time"
)

// Core instruments: attitude, air data and position, each asked for with
// RREF at coreHz. fshub used to take them from X-Plane's DATA output, which
// comes at whatever rate the user's data output settings say, and whose
// altitude is the true one, so the altimeter ignored its setting.

// coreHz is the rate of the core datarefs while a panel uses them (SetDemand
// drops them to 1 Hz otherwise): the bus's own maximum for ATTITUDE.
// X-Plane sends at most once a frame. They share one rate so that each
// packet is one moment: the attitude, air data and position go out with one
// sample time (CoreSampleTime).
const coreHz = 50

var (
	// Attitude and heading as they are, not as a gyro shows them: the
	// display's own AHRS (the gateway's sensor panel) is what fails.
	varPitch       = dataRef{id: newDataRefID(), freq: coreHz, name: "sim/flightmodel/position/true_theta"} // degrees, nose up positive
	varRoll        = dataRef{id: newDataRefID(), freq: coreHz, name: "sim/flightmodel/position/true_phi"}   // degrees, right bank positive
	varHeadingTrue = dataRef{id: newDataRefID(), freq: coreHz, name: "sim/flightmodel/position/true_psi"}
	varHeadingMag  = dataRef{id: newDataRefID(), freq: coreHz, name: "sim/flightmodel/position/mag_psi"}
	varLatitude    = dataRef{id: newDataRefID(), freq: coreHz, name: "sim/flightmodel/position/latitude"}
	varLongitude   = dataRef{id: newDataRefID(), freq: coreHz, name: "sim/flightmodel/position/longitude"}
	varElevation   = dataRef{id: newDataRefID(), freq: coreHz, name: "sim/flightmodel/position/elevation"} // metres above mean sea level
	varGroundTrack = dataRef{id: newDataRefID(), freq: coreHz, name: "sim/flightmodel/position/hpath"}
	varGroundSpeed = dataRef{id: newDataRefID(), freq: coreHz, name: "sim/flightmodel/position/groundspeed"} // m/s
	// the pilot's own instruments, so a blocked pitot tube or static port
	// and the altimeter setting show
	varIAS         = dataRef{id: newDataRefID(), freq: coreHz, name: "sim/cockpit2/gauges/indicators/airspeed_kts_pilot"}
	varAltitude    = dataRef{id: newDataRefID(), freq: coreHz, name: "sim/cockpit2/gauges/indicators/altitude_ft_pilot"}
	varVVI         = dataRef{id: newDataRefID(), freq: coreHz, name: "sim/cockpit2/gauges/indicators/vvi_fpm_pilot"}
	varSlipDeg     = dataRef{id: newDataRefID(), freq: coreHz, name: "sim/cockpit2/gauges/indicators/slip_deg"}
	varTurnRateDeg = dataRef{id: newDataRefID(), freq: coreHz, name: "sim/cockpit2/gauges/indicators/turn_rate_heading_deg_pilot"}
)

var coreDataRefs = []dataRef{varPitch, varRoll, varHeadingTrue, varHeadingMag, varLatitude, varLongitude, varElevation,
	varGroundTrack, varGroundSpeed, varIAS, varAltitude, varVVI, varSlipDeg, varTurnRateDeg}

// coreNames are the names in coreDataRefs, for groupOf.
var coreNames = func() map[string]bool {
	m := map[string]bool{}
	for _, d := range coreDataRefs {
		m[d.name] = true
	}
	return m
}()

func init() { aircraftDataRefs = append(aircraftDataRefs, coreDataRefs...) }

const feetPerMetre = 3.28084

// coreValue stores a core dataref value. It reports whether id was one.
func (h *XPlane12) coreValue(id int32, value float32) bool {
	ci := &h.coreInstruments
	v := float64(value)
	switch id {
	case varPitch.id:
		ci.PitchDegrees = v
		h.coreAt.Store(time.Now().UnixMilli())
	case varRoll.id:
		ci.RollDegrees = v
	case varHeadingTrue.id:
		ci.HeadingIndicatorTrue = v
		h.haveHdgTrue = true
		h.updateMagVar()
	case varHeadingMag.id:
		ci.HeadingIndicator = v
		h.haveHdgMag = true
		h.updateMagVar()
	case varLatitude.id:
		ci.Latitude = v
	case varLongitude.id:
		ci.Longitude = v
	case varElevation.id:
		ci.GPSAltitude = v * feetPerMetre
	case varGroundTrack.id:
		h.rref.groundTrack = value
	case varGroundSpeed.id:
		h.rref.groundSpeedMS = value
		h.rref.haveGroundSpeed = true
	case varIAS.id:
		ci.IAS = v
	case varAltitude.id:
		ci.IndicatedAltitute = v
	case varVVI.id:
		ci.VSI = v
	case varSlipDeg.id:
		ci.TurnCoordinator = xpBallSign * v // ball right positive
	case varTurnRateDeg.id:
		ci.TurnRate = v * math.Pi / 180 / 6
	default:
		return false
	}
	return true
}

// updateMagVar works out the magnetic variation, east positive as fshub
// uses it, from X-Plane's own true and magnetic headings. X-Plane's
// variation is west positive in its DATA output (it read -12.8 at Sydney,
// 12.8 degrees east), and taken as it was it put every magnetic course 25
// degrees out (live run, 2026-11-26).
func (h *XPlane12) updateMagVar() {
	if h.haveHdgTrue && h.haveHdgMag {
		h.coreInstruments.MagneticVariation = xplaneMagVar(h.coreInstruments.HeadingIndicatorTrue, h.coreInstruments.HeadingIndicator)
	}
}
