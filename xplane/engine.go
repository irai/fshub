package xplane

import (
	"fmt"
	"math"

	"github.com/irai/fshub/fs"
)

// Engine readings, for each engine: gauge positions (0 to 1) and real
// units (fs.Engine).

// xpEngines is how many engines are read: what fs.Engine users show.
const xpEngines = 4

// engine fields
const (
	efRPM = iota
	efOilPress
	efOilTemp
	efFuelFlow
	efEGT
	efMAP
	efOilPSI
	efOilDeg
	efEGTC
	efCHTC
	efFuelPSI
	efCount
)

// engineFields are the datarefs behind the fields. The EGT and CHT here are
// always Celsius. The panel's own (cockpit2/engine/indicators) EGT is in
// whichever unit the aircraft's gauge has, and oil temperature has no other
// dataref, so its unit is read too (varOilInC).
var engineFields = [efCount]struct {
	name string
	freq int32
}{
	efRPM:      {"sim/cockpit2/engine/indicators/prop_speed_rpm[%d]", 5},
	efOilPress: {"sim/flightmodel/engine/ENGN_oil_press[%d]", 5},
	efOilTemp:  {"sim/flightmodel/engine/ENGN_oil_temp[%d]", 5},
	efFuelFlow: {"sim/cockpit2/engine/indicators/fuel_flow_kg_sec[%d]", 5},
	efEGT:      {"sim/flightmodel/engine/ENGN_EGT[%d]", 5},
	efMAP:      {"sim/cockpit2/engine/indicators/MPR_in_hg[%d]", 5},
	efOilPSI:   {"sim/cockpit2/engine/indicators/oil_pressure_psi[%d]", 2},
	efOilDeg:   {"sim/cockpit2/engine/indicators/oil_temperature_deg_C[%d]", 2},
	efEGTC:     {"sim/flightmodel2/engines/EGT_deg_cel[%d]", 2},
	efCHTC:     {"sim/flightmodel2/engines/CHT_deg_cel[%d]", 2},
	efFuelPSI:  {"sim/cockpit2/engine/indicators/fuel_pressure_psi[%d]", 2},
}

// varEngine[e][f] is field f of engine e.
var varEngine = func() (v [xpEngines][efCount]dataRef) {
	for e := range v {
		for f, d := range engineFields {
			v[e][f] = dataRef{id: newDataRefID(), freq: d.freq, name: fmt.Sprintf(d.name, e)}
		}
	}
	return v
}()

// engineRef locates an engine dataref id.
type engineRef struct{ engine, field int }

var engineRefs = map[int32]engineRef{}

var (
	varEngineVacuum = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/gauges/indicators/suction_1_ratio"}
	varOilInC       = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/engine/acf_oilT_is_C"}
)

// Airframe readings (fs.AirframeReporter).
var (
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
	for e := range varEngine {
		aircraftDataRefs = append(aircraftDataRefs, varEngine[e][:]...)
		for f, d := range varEngine[e] {
			engineRefs[d.id] = engineRef{e, f}
		}
	}
	aircraftDataRefs = append(aircraftDataRefs, varEngineVacuum, varOilInC,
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

// xpOil is the oil temperatures as X-Plane sends them, and their unit.
type xpOil struct {
	deg        [xpEngines]float32
	fahrenheit bool // until X-Plane says: Celsius, as the dataref's name has it
}

func (o xpOil) degF(e int) float64 {
	if o.fahrenheit {
		return float64(o.deg[e])
	}
	return cToF(o.deg[e])
}

// engineValue stores an engine or airframe dataref value. It reports
// whether id was one of them.
func (h *XPlane12) engineValue(id int32, value float32) bool {
	if r, ok := engineRefs[id]; ok {
		h.setEngine(r.engine, r.field, value)
		return true
	}
	a := &h.airframe
	switch id {
	case varEngineVacuum.id:
		// one vacuum system, on engine 1 as the MSFS side has it.
		// fs.Engine.Vacuum is a 0..1 gauge position over 0 to 8 inHg.
		// X-Plane's list calls the dataref a ratio, but its value is in
		// inHg: the suction gauges of X-Plane's own Cessna 172 (marked 3
		// to 7) and Super Cub (0 to 10) are driven straight from it.
		h.engines[0].Vacuum = math.Max(0, math.Min(1, float64(value)/8))
	case varOilInC.id:
		h.oil.fahrenheit = value < 1
		for e := range h.engines {
			h.engines[e].OilF = h.oil.degF(e)
		}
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
	return true
}

// setEngine stores field f of engine i.
func (h *XPlane12) setEngine(i, f int, value float32) {
	e, v := &h.engines[i], float64(value)
	switch f {
	case efRPM:
		e.RPM = uint32(math.Max(0, v))
	case efOilPress:
		e.OilPressure = v
	case efOilTemp:
		e.OilTemperature = v
	case efFuelFlow:
		e.FuelFlow = xplaneFuelFlowGauge(v)
		e.FuelFlowGPH = v * 3600 / avgasKgPerGal
	case efEGT:
		e.EGT = v
	case efMAP:
		e.ManifoldInHg = v
	case efOilPSI:
		e.OilPSI = v
	case efOilDeg:
		h.oil.deg[i] = value
		e.OilF = h.oil.degF(i)
	case efEGTC:
		e.EGTF = cToF(value)
	case efCHTC:
		e.CHTF = cToF(value)
	case efFuelPSI:
		e.FuelPSI = v
	}
	e.Units = true
}

// Airframe implements fs.AirframeReporter.
func (h *XPlane12) Airframe() (fs.Airframe, bool) { return h.airframe, h.airframeOK }
