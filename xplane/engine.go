package xplane

import "github.com/irai/fshub/fs"

// Engine and airframe readings in real units for engine displays
// (fs.Engine Units fields and fs.AirframeReporter), engine 1 only.
var (
	varEngMAP      = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/engine/indicators/MPR_in_hg[0]"}
	varEngOilPSI   = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/engine/indicators/oil_pressure_psi[0]"}
	varEngOilC     = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/engine/indicators/oil_temperature_deg_C[0]"}
	varEngEGTC     = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/engine/indicators/EGT_deg_C[0]"}
	varEngCHTC     = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/engine/indicators/CHT_deg_C[0]"}
	varEngFuelPSI  = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/engine/indicators/fuel_pressure_psi[0]"}
	varFuelTank0   = dataRef{id: newDataRefID(), freq: 1, name: "sim/cockpit2/fuel/fuel_quantity[0]"}
	varFuelTank1   = dataRef{id: newDataRefID(), freq: 1, name: "sim/cockpit2/fuel/fuel_quantity[1]"}
	varBusVolts    = dataRef{id: newDataRefID(), freq: 1, name: "sim/cockpit2/electrical/bus_volts[0]"}
	varGenAmps     = dataRef{id: newDataRefID(), freq: 1, name: "sim/cockpit2/electrical/generator_amps[0]"}
	varBatteryAmps = dataRef{id: newDataRefID(), freq: 1, name: "sim/cockpit2/electrical/battery_amps[0]"}
	varGLoad       = dataRef{id: newDataRefID(), freq: 5, name: "sim/flightmodel2/misc/gforce_normal"}
	// angle of attack; X-Plane gives the stall warning angle, not the stall
	// or zero-lift angle (Airframe)
	varAOA          = dataRef{id: newDataRefID(), freq: 5, name: "sim/flightmodel2/misc/AoA_angle_degrees"}
	varStallWarnAOA = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/overflow/acf_stall_warn_alpha"}

	// selected airspeed and the flight director, for the autopilot record
	varAPAirspeedDial = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/autopilot/airspeed_dial_kts_mach"}
	varFDMode         = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/autopilot/flight_director_mode"}
	varFDPitch        = dataRef{id: newDataRefID(), freq: 10, name: "sim/cockpit2/autopilot/flight_director_pitch_deg"}
	varFDRoll         = dataRef{id: newDataRefID(), freq: 10, name: "sim/cockpit2/autopilot/flight_director_roll_deg"}
)

// apExtra holds the autopilot datarefs rebuildAutopilot adds to
// fs.Autopilot.
type apExtra struct {
	airspeedDial, fdMode, fdPitch, fdRoll float32
}

// xpZeroLiftAOA is the zero-lift angle assumed for X-Plane aircraft.
const xpZeroLiftAOA = -2.0

// avgasKgPerGal converts X-Plane's fuel masses to US gallons.
const avgasKgPerGal = 2.72

func init() {
	aircraftDataRefs = append(aircraftDataRefs, varEngMAP, varEngOilPSI, varEngOilC, varEngEGTC, varEngCHTC, varEngFuelPSI,
		varFuelTank0, varFuelTank1, varBusVolts, varGenAmps, varBatteryAmps, varGLoad, varAOA, varStallWarnAOA,
		varAPAirspeedDial, varFDMode, varFDPitch, varFDRoll)
}

// apValue stores an autopilot dataref of apExtra and rebuilds the
// autopilot. It reports whether id was one of them.
func (h *XPlane12) apValue(id int32, value float32) bool {
	switch id {
	case varAPAirspeedDial.id:
		h.apExtra.airspeedDial = value
	case varFDMode.id:
		h.apExtra.fdMode = value
	case varFDPitch.id:
		h.apExtra.fdPitch = value
	case varFDRoll.id:
		h.apExtra.fdRoll = value
	default:
		return false
	}
	h.rebuildAutopilot()
	return true
}

func cToF(c float32) float64 { return float64(c)*9/5 + 32 }

// engineValue stores an engine or airframe dataref value. It reports
// whether id was one of them.
func (h *XPlane12) engineValue(id int32, value float32) bool {
	e := &h.engines[0]
	a := &h.airframe
	switch id {
	case varEngMAP.id:
		e.ManifoldInHg = float64(value)
	case varEngOilPSI.id:
		e.OilPSI = float64(value)
	case varEngOilC.id:
		e.OilF = cToF(value)
	case varEngEGTC.id:
		e.EGTF = cToF(value)
	case varEngCHTC.id:
		e.CHTF = cToF(value)
	case varEngFuelPSI.id:
		e.FuelPSI = float64(value)
	case varFuelTank0.id:
		a.LeftMainGal = float64(value) / avgasKgPerGal
	case varFuelTank1.id:
		a.RightMainGal = float64(value) / avgasKgPerGal
	case varBusVolts.id:
		a.BusVolts = float64(value)
		h.airframeOK = true
	case varGenAmps.id:
		a.AltAmps = float64(value)
	case varBatteryAmps.id:
		a.BatAmps = float64(value)
	case varGLoad.id:
		a.GLoad = float64(value)
	case varAOA.id:
		a.AOADeg = float64(value)
	case varStallWarnAOA.id:
		// the stall warning comes a little before the stall: taking it as
		// the stall angle puts the low-speed band slightly high, the safe
		// side; a light single's wing has no lift at about -2 degrees
		// (both unverified in X-Plane)
		if value > 0 {
			a.StallAOADeg, a.ZeroLiftAOADeg = float64(value), xpZeroLiftAOA
		}
	default:
		return false
	}
	e.Units = true
	return true
}

// Airframe implements fs.AirframeReporter.
func (h *XPlane12) Airframe() (fs.Airframe, bool) { return h.airframe, h.airframeOK }
