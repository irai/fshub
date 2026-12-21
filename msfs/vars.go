package msfs

import (
	"fmt"
	"log/slog"
	"math"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/simconnect"
)

type simVar struct {
	Name     string
	DataType simconnect.SimConnectDataType
	Unit     string
	epsilon  float32 // only send changes greather than epsilon
}

// A variables
// These are flight simulator variables and you can retrieve and (in some cases) set them using the SimConnect API.
//
//	see: https://docs.flightsimulator.com/html/Programming_Tools/SimVars/Simulation_Variables.htm
//
// L variables
// These are custom to a specific addon. In MSFS 2020, it is possible to get and/or set an RPN "L" variable
// through SimConnect using the SimConnect_AddToDataDefinition function, for example:
//
//		    SimConnect_AddToDataDefinition(hSimConnect, DataDefinitionID, "L:VARIABLE_NAME", "number", SIMCONNECT_DATATYPE_FLOAT64);
//	     see: https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_AddToDataDefinition.htm
//
// E variables
// These are environmental variables that are set by the simulator and can be retrieved using the SimConnect API.
//
//	see: https://docs.flightsimulator.com/html/Programming_Tools/Programming_APIs.htm#EnvironmentVariables
//
// During variable registration, we group variables by category using the same define ID. Simconnect will then send all variables in a group
// when any of the variables in the group changes and is much more efficient than requesting each variable individually.
var aircraftVars = []*simVar{
	{Name: "NUMBER OF ENGINES", Unit: "number", DataType: simconnect.INT32},
	{Name: "ENGINE TYPE", Unit: "number", DataType: simconnect.INT32},
	{Name: "CARB HEAT AVAILABLE", Unit: "bool", DataType: simconnect.INT32},
	{Name: "NEW FUEL SYSTEM", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT AVAILABLE", Unit: "bool", DataType: simconnect.INT32},
	{Name: "SPOILER AVAILABLE", Unit: "bool", DataType: simconnect.INT32},
	{Name: "FLAPS NUM HANDLE POSITIONS", Unit: "", DataType: simconnect.INT32},
	{Name: "DESIGN SPEED VS0", Unit: "number", DataType: simconnect.INT32},
	{Name: "DESIGN SPEED VS1", Unit: "number", DataType: simconnect.INT32},
	{Name: "TRANSPONDER AVAILABLE", Unit: "bool", DataType: simconnect.INT32},
	{Name: "NUM FUEL SELECTORS", Unit: "bool", DataType: simconnect.INT32},
	{Name: "TITLE", Unit: "", DataType: simconnect.STRING256},
}

func (s *FS2020) varsToAircraftDefinition(b []byte) fs.AircraftDefinition {
	ret := fs.AircraftDefinition{
		NumberofEngines:       int(simconnect.ToUint32(b[0 : 0+4])),
		EngineType:            int(simconnect.ToUint32(b[4 : 4+4])),
		CarbHeatAvailable:     simconnect.ToUint32(b[8:8+4]) == 1,
		NewFuelSystem:         simconnect.ToUint32(b[12:12+4]) == 1,
		AutopilotAvailable:    simconnect.ToUint32(b[16:16+4]) == 1,
		SpoilerAvailable:      simconnect.ToUint32(b[20:20+4]) == 1,
		NumberFlapPositions:   int(simconnect.ToUint32(b[24 : 24+4])),
		VS0:                   int(simconnect.ToUint32(b[28 : 28+4])),
		VS1:                   int(simconnect.ToUint32(b[32 : 32+4])),
		TransponderAvailable:  simconnect.ToUint32(b[36:36+4]) == 1,
		NumberOfFuelSelectors: int(simconnect.ToUint32(b[40 : 40+4])),
		Title:                 simconnect.ToString(b[44 : 44+256]),
	}
	return ret
}

var landingGearVars = []*simVar{
	// The legs by the SDK's Landing Gear Index: 0 centre, 1 left, 2 right.
	// Read as a fraction, 0 up to 1 down (it is an enum only when written).
	{Name: "GEAR POSITION:0", Unit: "percent over 100", DataType: simconnect.FLOAT64, epsilon: 0.005},
	{Name: "GEAR POSITION:1", Unit: "percent over 100", DataType: simconnect.FLOAT64, epsilon: 0.005},
	{Name: "GEAR POSITION:2", Unit: "percent over 100", DataType: simconnect.FLOAT64, epsilon: 0.005},
}

// gearLeg is a leg's state from how far it is extended: 0 up, 1 down, 2
// between the two, as the X-Plane link has it.
func gearLeg(extended float64) int {
	switch {
	case extended <= 0.01:
		return 0
	case extended >= 0.99:
		return 1
	}
	return 2
}

func (s *FS2020) varsToLandingGear(b []byte) fs.LandingGear {
	leg := func(i int) int { return gearLeg(simconnect.ToFloat64(b[i*8 : i*8+8])) }
	return fs.LandingGear{Nose: leg(0), Left: leg(1), Right: leg(2)}
}

var coreInstrumentsVars = []*simVar{
	{Name: "AIRSPEED INDICATED", Unit: fs.Settings.AirspeedUnit, DataType: simconnect.FLOAT64, epsilon: 1.00}, // notify changes greather than 1.0 knot
	{Name: "INDICATED ALTITUDE", Unit: fs.Settings.AltitudeUnit, DataType: simconnect.FLOAT64, epsilon: 1.00}, // notify changes greather than 1.0 knot
	{Name: "ATTITUDE INDICATOR PITCH DEGREES", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.3},   // notify changes greather than 0.3 degrees
	{Name: "PLANE HEADING DEGREES MAGNETIC", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 1},       // notify changes greather than 1 degree
	{Name: "VERTICAL SPEED", Unit: fs.Settings.VerticalSpeedUnit, DataType: simconnect.FLOAT64, epsilon: 10},  // notify changes greather than 10 feet/minute
	{Name: "PLANE BANK DEGREES", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.3},                 // notify changes greather than 0.3 degrees
	{Name: "PLANE LATITUDE", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.0001},                  // notify changes greather than 0.0001 degrees
	{Name: "PLANE LONGITUDE", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.0001},                 // notify changes greather than 0.0001 degrees
	{Name: "TURN COORDINATOR BALL", Unit: "Position 128", DataType: simconnect.FLOAT64, epsilon: 1},           //nofity changes greather than 1 position
	{Name: "TURN INDICATOR RATE", Unit: "Radians per second", DataType: simconnect.FLOAT64, epsilon: 1},       //nofity changes greather than 1 radian/second
	{Name: "KOHLSMAN SETTING MB:1", Unit: "Millibars", DataType: simconnect.INT32, epsilon: 1},                //nofity changes greather than 1 radian/second
	// ground speed and track from the flight model, not from the sim's GPS
	// (which fshub may override); see groundVelocity
	{Name: "GROUND VELOCITY", Unit: "knots", DataType: simconnect.FLOAT64, epsilon: 0.5},
	{Name: "VELOCITY WORLD X", Unit: "feet per second", DataType: simconnect.FLOAT64, epsilon: 0.5}, // east
	{Name: "VELOCITY WORLD Z", Unit: "feet per second", DataType: simconnect.FLOAT64, epsilon: 0.5}, // north
	// true heading (offset 108) for ATTITUDE: synthetic vision and the flight
	// path marker work in true bearings
	{Name: "PLANE HEADING DEGREES TRUE", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.5},
	// true altitude (offset 116), which is what a GPS receiver reports
	{Name: "PLANE ALTITUDE", Unit: "feet", DataType: simconnect.FLOAT64, epsilon: 1.00},
}

// groundVelocity is ground speed and true track from the core instruments
// block. KOHLSMAN is an INT32, so the extra fields start at byte 84.
type groundVelocity struct {
	gsKt, trackTrue float64
}

// varsToGroundVelocity reads the ground velocity fields. Below 2 kt the
// track is meaningless (taxi jitter), so the previous track is kept.
func varsToGroundVelocity(b []byte, prev groundVelocity) (groundVelocity, bool) {
	if len(b) < 108 {
		return prev, false
	}
	g := groundVelocity{gsKt: simconnect.ToFloat64(b[84:92]), trackTrue: prev.trackTrue}
	east, north := simconnect.ToFloat64(b[92:100]), simconnect.ToFloat64(b[100:108])
	if g.gsKt >= 2 {
		g.trackTrue = math.Mod(math.Atan2(east, north)*180/math.Pi+360, 360)
	}
	return g, true
}

func (s *FS2020) varsToCoreInstruments(b []byte) fs.CoreInstruments {
	ci := fs.CoreInstruments{
		IAS:               simconnect.ToFloat64(b[0 : 0+8]),
		IndicatedAltitute: simconnect.ToFloat64(b[8 : 8+8]),
		PitchDegrees:      -simconnect.ToFloat64(b[16 : 16+8]), // positive nose down in MSFS: checked live 2026-11-28, a 3000 fpm climb read -22°
		HeadingIndicator:  simconnect.ToFloat64(b[24 : 24+8]),
		VSI:               simconnect.ToFloat64(b[32 : 32+8]),
		RollDegrees:       -simconnect.ToFloat64(b[40 : 40+8]), // MSFS sign is opposite X-Plane / panel convention
		Latitude:          simconnect.ToFloat64(b[48 : 48+8]),
		Longitude:         simconnect.ToFloat64(b[56 : 56+8]),
		TurnCoordinator:   simconnect.ToFloat64(b[64:64+8]) / 127.0 * 6.0,
		TurnRate:          simconnect.ToFloat64(b[72 : 72+8]),
		BaroSettingMB:     simconnect.ToUint32(b[80 : 80+8]),
	}
	if len(b) >= 116 {
		ci.HeadingIndicatorTrue = simconnect.ToFloat64(b[108:116])
	}
	ci.GPSAltitude = ci.IndicatedAltitute // a shorter block has nothing better
	if len(b) >= 124 {
		ci.GPSAltitude = simconnect.ToFloat64(b[116:124])
	}
	return ci
}

var autopilotVars = []*simVar{
	{Name: "AUTOPILOT MASTER", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT AIRSPEED HOLD", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT ALTITUDE LOCK", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT ATTITUDE HOLD", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT HEADING LOCK", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT VERTICAL HOLD", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT NAV1 LOCK", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT HEADING LOCK DIR", Unit: "degrees", DataType: simconnect.INT32}, // same as heading bug
	{Name: "AUTOPILOT ALTITUDE LOCK VAR", Unit: "feet", DataType: simconnect.INT32},
	{Name: "AUTOPILOT VERTICAL HOLD VAR", Unit: "feet/minute", DataType: simconnect.INT32},
	{Name: "AUTOPILOT FLIGHT LEVEL CHANGE", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT APPROACH HOLD", Unit: "bool", DataType: simconnect.INT32},
	// NOTE: MSFS SimConnect does not expose reliable armed-mode simvars.
	// Armed-mode detection is X-Plane only (via *_status datarefs). The armed
	// fields in fs.Autopilot stay false for MSFS; the panel defaults to false.

	// selected airspeed and the flight director (byte 48 on)
	{Name: "AUTOPILOT AIRSPEED HOLD VAR", Unit: "knots", DataType: simconnect.FLOAT64, epsilon: 0.5},
	{Name: "AUTOPILOT FLIGHT DIRECTOR ACTIVE", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT FLIGHT DIRECTOR PITCH", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.2},
	{Name: "AUTOPILOT FLIGHT DIRECTOR BANK", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.2},
}

func (s *FS2020) varsToAutopilot(b []byte) fs.Autopilot {
	a := varsToAutopilotBase(b)
	if len(b) >= 76 {
		a.AirspeedTarget = simconnect.ToFloat64(b[48:56])
		a.FDActive = simconnect.ToUint32(b[56:60]) == 1
		// MSFS gives the command bars in its own signs, as PLANE PITCH and
		// BANK DEGREES: nose down and left bank positive
		a.FDPitch = -simconnect.ToFloat64(b[60:68])
		a.FDBank = -simconnect.ToFloat64(b[68:76])
	}
	return a
}

func varsToAutopilotBase(b []byte) fs.Autopilot {
	return fs.Autopilot{
		Master:           simconnect.ToUint32(b[0:4]) == 1,
		AirspeedHold:     simconnect.ToUint32(b[4:8]) == 1,
		AltitudeHold:     simconnect.ToUint32(b[8:12]) == 1,
		AttitudeHold:     simconnect.ToUint32(b[12:16]) == 1,
		HeadingHold:      simconnect.ToUint32(b[16:20]) == 1,
		VsHold:           simconnect.ToUint32(b[20:24]) == 1,
		NavHold:          simconnect.ToUint32(b[24:28]) == 1,
		HeadingLock:      simconnect.ToUint32(b[28:32]),
		AltitudeLock:     simconnect.ToUint32(b[32:36]),
		AltitudeTarget:   simconnect.ToUint32(b[32:36]),
		VerticalHoldLock: int32(simconnect.ToUint32(b[36:40])),
		FLC:              simconnect.ToUint32(b[40:44]) == 1,
		ApproachHold:     simconnect.ToUint32(b[44:48]) == 1,
		// Armed fields default to false — MSFS has no readable armed simvars.
	}
}

// maxEngines is how many engines fshub reads and controls.
const maxEngines = 4

// engineGaugeVars is an engine's gauges for engines 2 to 4, in this order
// from byte engineGaugesAt of the engine block. Engine 1's are at the
// offsets they had before the others were read.
var engineGaugeVars = []simVar{
	{Name: "GENERAL ENG OIL PRESSURE", Unit: "psi", DataType: simconnect.FLOAT64, epsilon: 0.2},
	{Name: "GENERAL ENG OIL TEMPERATURE", Unit: "celsius", DataType: simconnect.FLOAT64, epsilon: 0.5},
	{Name: "ENG FUEL FLOW GPH", Unit: "gallons per hour", DataType: simconnect.FLOAT64, epsilon: 0.05},
	{Name: "ENG EXHAUST GAS TEMPERATURE", Unit: "rankine", DataType: simconnect.FLOAT64, epsilon: 1},
	{Name: "ENG MANIFOLD PRESSURE", Unit: "inches of mercury", DataType: simconnect.FLOAT64, epsilon: 0.05},
	{Name: "RECIP ENG CYLINDER HEAD TEMPERATURE", Unit: "celsius", DataType: simconnect.FLOAT64, epsilon: 1},
	{Name: "GENERAL ENG FUEL PRESSURE", Unit: "psi", DataType: simconnect.FLOAT64, epsilon: 0.2},
}

const engineGaugesAt = 240

func init() {
	for n := 2; n <= maxEngines; n++ {
		for _, v := range engineGaugeVars {
			v.Name = fmt.Sprintf("%s:%d", v.Name, n)
			engineVars = append(engineVars, &v)
		}
	}
}

var engineVars = []*simVar{
	{Name: "GENERAL ENG FUEL PUMP ON:1", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG ANTI ICE POSITION:1", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG FUEL VALVE:1", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG RPM:1", Unit: "rpm", DataType: simconnect.INT32},
	{Name: "GENERAL ENG FUEL PUMP ON:2", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG ANTI ICE POSITION:2", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG FUEL VALVE:2", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG RPM:2", Unit: "rpm", DataType: simconnect.INT32},
	{Name: "GENERAL ENG FUEL PUMP ON:3", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG ANTI ICE POSITION:3", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG FUEL VALVE:3", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG RPM:3", Unit: "rpm", DataType: simconnect.INT32},
	{Name: "GENERAL ENG FUEL PUMP ON:4", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG ANTI ICE POSITION:4", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG FUEL VALVE:4", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG RPM:4", Unit: "rpm", DataType: simconnect.INT32},
	{Name: "GENERAL ENG OIL PRESSURE:1", Unit: "psi", DataType: simconnect.FLOAT64},
	{Name: "GENERAL ENG OIL TEMPERATURE:1", Unit: "celsius", DataType: simconnect.FLOAT64},
	{Name: "ENG FUEL FLOW GPH:1", Unit: "gallons per hour", DataType: simconnect.FLOAT64},
	{Name: "ENG EXHAUST GAS TEMPERATURE:1", Unit: "rankine", DataType: simconnect.FLOAT64},
	{Name: "SUCTION PRESSURE", Unit: "inches of mercury", DataType: simconnect.FLOAT64},
	// engine displays: real units for engine 1, fuel, electrics and load
	// factor (byte 104 on)
	{Name: "ENG MANIFOLD PRESSURE:1", Unit: "inches of mercury", DataType: simconnect.FLOAT64, epsilon: 0.05},
	{Name: "RECIP ENG CYLINDER HEAD TEMPERATURE:1", Unit: "celsius", DataType: simconnect.FLOAT64, epsilon: 1},
	{Name: "GENERAL ENG FUEL PRESSURE:1", Unit: "psi", DataType: simconnect.FLOAT64, epsilon: 0.2},
	{Name: "FUEL TANK LEFT MAIN QUANTITY", Unit: "gallons", DataType: simconnect.FLOAT64, epsilon: 0.05},
	{Name: "FUEL TANK RIGHT MAIN QUANTITY", Unit: "gallons", DataType: simconnect.FLOAT64, epsilon: 0.05},
	{Name: "FUEL TANK LEFT AUX QUANTITY", Unit: "gallons", DataType: simconnect.FLOAT64, epsilon: 0.05},
	{Name: "FUEL TANK RIGHT AUX QUANTITY", Unit: "gallons", DataType: simconnect.FLOAT64, epsilon: 0.05},
	{Name: "FUEL TANK CENTER QUANTITY", Unit: "gallons", DataType: simconnect.FLOAT64, epsilon: 0.05},
	{Name: "ELECTRICAL MAIN BUS VOLTAGE", Unit: "volts", DataType: simconnect.FLOAT64, epsilon: 0.1},
	{Name: "ELECTRICAL GENALT BUS AMPS:1", Unit: "amperes", DataType: simconnect.FLOAT64, epsilon: 0.5},
	{Name: "ELECTRICAL BATTERY LOAD", Unit: "amperes", DataType: simconnect.FLOAT64, epsilon: 0.5},
	{Name: "G FORCE", Unit: "GForce", DataType: simconnect.FLOAT64, epsilon: 0.05},
	// Aircraft with modular electrics (MSFS 2024 Dakota) leave the main bus
	// and battery load variables at 0; these two still read (varsToAirframe).
	{Name: "ELECTRICAL BATTERY VOLTAGE", Unit: "volts", DataType: simconnect.FLOAT64, epsilon: 0.1},
	{Name: "ELECTRICAL TOTAL LOAD AMPS", Unit: "amperes", DataType: simconnect.FLOAT64, epsilon: 0.5},
	// angle of attack for the low-speed awareness band (offsets 216-232)
	{Name: "INCIDENCE ALPHA", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.1},
	{Name: "STALL ALPHA", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.1},
	{Name: "ZERO LIFT ALPHA", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.1},
}

// rankineToF and celsiusToF convert temperatures for engine displays.
func rankineToF(r float64) float64 { return r - 459.67 }
func celsiusToF(c float64) float64 { return c*9/5 + 32 }

// varsToAirframe reads the fuel, electrical and load factor fields at the
// end of the engine block. ok is false for a shorter block.
func varsToAirframe(b []byte) (fs.Airframe, bool) {
	if len(b) < 200 {
		return fs.Airframe{}, false
	}
	v := func(off int) float64 { return simconnect.ToFloat64(b[off : off+8]) }
	a := fs.Airframe{LeftMainGal: v(128), RightMainGal: v(136), LeftAuxGal: v(144), RightAuxGal: v(152), CenterGal: v(160),
		BusVolts: v(168), AltAmps: v(176), BatAmps: -v(184), GLoad: v(192)}
	if len(b) >= 216 {
		a = modularElectrics(a, v(200), v(208))
	}
	if len(b) >= 240 {
		a.AOADeg, a.StallAOADeg, a.ZeroLiftAOADeg = v(216), v(224), v(232)
	}
	return a, true
}

// modularElectrics fills in the bus volts and battery amps for aircraft
// whose electrical system leaves ELECTRICAL MAIN BUS VOLTAGE and
// ELECTRICAL BATTERY LOAD at 0 (seen on the MSFS 2024 Dakota: battery
// 25.7 V, total load 52 A, both legacy variables 0). The bus is then at
// least the battery's voltage, and the battery supplies whatever the
// alternator does not (negative: discharging).
func modularElectrics(a fs.Airframe, batVolts, totalAmps float64) fs.Airframe {
	if a.BusVolts < 1 {
		a.BusVolts = batVolts
	}
	if a.BatAmps == 0 && totalAmps > 0 {
		a.BatAmps = a.AltAmps - totalAmps
	}
	return a
}

func msfsOilPressureGauge(psi float64) float64 {
	const maxPSI = 120
	if psi < 0 {
		return 0
	}
	if psi > maxPSI {
		return 1
	}
	return psi / maxPSI
}

func msfsOilTempGauge(c float64) float64 {
	const lo, hi = 40, 120
	if c <= lo {
		return 0
	}
	if c >= hi {
		return 1
	}
	return (c - lo) / (hi - lo)
}

func msfsFuelFlowGauge(gph float64) float64 {
	const maxGPH = 20.0
	if gph < 0 {
		return 0
	}
	if gph > maxGPH {
		return 1
	}
	return gph / maxGPH
}

func msfsEGTGauge(rankine float64) float64 {
	const maxRankine = 2000.0
	if rankine < 0 {
		return 0
	}
	if rankine > maxRankine {
		return 1
	}
	return rankine / maxRankine
}

func msfsVacuumGauge(inHg float64) float64 {
	const maxInHg = 8.0
	if inHg < 0 {
		return 0
	}
	if inHg > maxInHg {
		return 1
	}
	return inHg / maxInHg
}

func (s *FS2020) varsToEngines(b []byte) (e [4]fs.Engine) {
	for i := 0; i < 4; i++ {
		e[i].FuelPump = simconnect.ToUint32(b[i*16:i*16+4]) == 1
		e[i].AntiIce = simconnect.ToUint32(b[i*16+4:i*16+8]) == 1
		e[i].FuelValve = simconnect.ToUint32(b[i*16+8:i*16+12]) == 1
		e[i].RPM = simconnect.ToUint32(b[i*16+12 : i*16+16])
	}
	size := len(engineGaugeVars) * 8
	for i := 1; i < maxEngines; i++ {
		at := engineGaugesAt + (i-1)*size
		if len(b) < at+size {
			break
		}
		v := func(n int) float64 { return simconnect.ToFloat64(b[at+n*8 : at+n*8+8]) }
		setGauges(&e[i], v(0), v(1), v(2), v(3), v(4), v(5), v(6))
	}
	if len(b) >= 64+16 {
		e[0].OilPressure = msfsOilPressureGauge(simconnect.ToFloat64(b[64 : 64+8]))
		e[0].OilTemperature = msfsOilTempGauge(simconnect.ToFloat64(b[72 : 72+8]))
	}
	if len(b) >= 80+24 {
		e[0].FuelFlow = msfsFuelFlowGauge(simconnect.ToFloat64(b[80 : 80+8]))
		e[0].EGT = msfsEGTGauge(simconnect.ToFloat64(b[88 : 88+8]))
		e[0].Vacuum = msfsVacuumGauge(simconnect.ToFloat64(b[96 : 96+8]))
	}
	if len(b) >= 128 {
		v := func(off int) float64 { return simconnect.ToFloat64(b[off : off+8]) }
		setGauges(&e[0], v(64), v(72), v(80), v(88), v(104), v(112), v(120))
	}
	return e
}

// setGauges fills in an engine's gauges, as gauge positions and in units.
func setGauges(e *fs.Engine, oilPSI, oilC, gph, egtR, mapInHg, chtC, fuelPSI float64) {
	e.OilPressure, e.OilTemperature = msfsOilPressureGauge(oilPSI), msfsOilTempGauge(oilC)
	e.FuelFlow, e.EGT = msfsFuelFlowGauge(gph), msfsEGTGauge(egtR)
	e.Units = true
	e.OilPSI, e.OilF = oilPSI, celsiusToF(oilC)
	e.FuelFlowGPH, e.EGTF = gph, rankineToF(egtR)
	e.ManifoldInHg, e.CHTF, e.FuelPSI = mapInHg, celsiusToF(chtC), fuelPSI
}

var radioTransponderStateVar = &simVar{Name: "TRANSPONDER STATE:1", Unit: "number", DataType: simconnect.INT32} // 0 = off, 1 = standby, 2 = test, 3 = on, 4 = altitude, 5 = ground

var radioVars = []*simVar{
	{Name: "COM ACTIVE FREQUENCY:1", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	{Name: "COM STANDBY FREQUENCY:1", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	{Name: "COM ACTIVE FREQUENCY:2", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	{Name: "COM STANDBY FREQUENCY:2", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	{Name: "TRANSPONDER CODE:1", Unit: "BCO16", DataType: simconnect.INT32}, // use BCO16 instead of BCD16 which is wrongly documented
	radioTransponderStateVar,
	// {Name: "TRANSPONDER STATE:1", Unit: "number", DataType: simconnect.INT32}, // 0 = off, 1 = standby, 2 = test, 3 = on, 4 = altitude, 5 = ground
	{Name: "NAV ACTIVE FREQUENCY:1", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	{Name: "NAV STANDBY FREQUENCY:1", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	{Name: "NAV ACTIVE FREQUENCY:2", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	{Name: "NAV STANDBY FREQUENCY:2", Unit: "Frequency BCD16", DataType: simconnect.INT32},
}

func fromTransponderState(state uint32) string {
	switch state {
	case 0:
		return fs.TransponderStateOff
	case 1:
		return fs.TransponderStateStby
	case 2:
		return fs.TransponderStateTst
	case 3:
		return fs.TransponderStateOn
	case 4:
		return fs.TransponderStateAlt
	}
	return ""
}

func toTransponderState(state string) uint32 {
	switch state {
	case fs.TransponderStateOff:
		return 0
	case fs.TransponderStateStby:
		return 1
	case fs.TransponderStateTst:
		return 2
	case fs.TransponderStateOn:
		return 3

	case fs.TransponderStateAlt:
		return 4
	}
	return 0
}

func (s *FS2020) varsToRadio(b []byte) (r fs.Radio) {
	return fs.Radio{
		Com1ActiveFreq:   simconnect.Bcd16ToRadioString(b[0 : 0+4]),
		Com1StandbyFreq:  simconnect.Bcd16ToRadioString(b[4 : 4+4]),
		Com2ActiveFreq:   simconnect.Bcd16ToRadioString(b[8 : 8+4]),
		Com2StandbyFreq:  simconnect.Bcd16ToRadioString(b[12 : 12+4]),
		Transponder:      simconnect.Bcd16ToString(b[16 : 16+4]),
		TransponderState: fromTransponderState(simconnect.ToUint32(b[20 : 20+4])),
		Nav1ActiveFreq:   simconnect.Bcd16ToRadioString(b[24 : 24+4]),
		Nav1StandbyFreq:  simconnect.Bcd16ToRadioString(b[28 : 28+4]),
		Nav2ActiveFreq:   simconnect.Bcd16ToRadioString(b[32 : 32+4]),
		Nav2StandbyFreq:  simconnect.Bcd16ToRadioString(b[36 : 36+4]),
	}
}

var weatherVars = []*simVar{
	// integers are sufficient for these values; they do not need to be very precise
	{Name: "AMBIENT WIND DIRECTION", Unit: "Degrees", DataType: simconnect.INT32, epsilon: 1},
	{Name: "AMBIENT WIND VELOCITY", Unit: "knots", DataType: simconnect.INT32, epsilon: 1},
	{Name: "AMBIENT TEMPERATURE", Unit: "celsius", DataType: simconnect.INT32, epsilon: 1},
	{Name: "ZULU TIME", Unit: "seconds", DataType: simconnect.FLOAT64, epsilon: 1},
}

func (s *FS2020) varsToWeather(b []byte) (w fs.Weather) {
	w.WindDirection = int32(simconnect.ToUint32(b[0 : 0+4]))
	w.WindSpeed = int32(simconnect.ToUint32(b[4 : 4+4]))
	w.OutsideAirTemperature = int32(simconnect.ToUint32(b[8 : 8+4]))
	w.ZuluTimeSec = int32(simconnect.ToFloat64(b[12 : 12+8]))
	return w
}

var navigationVars = []*simVar{
	{Name: "HSI CDI NEEDLE", Unit: "number", DataType: simconnect.INT32, epsilon: 1},
	{Name: "HSI CDI NEEDLE VALID", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GPS OBS ACTIVE", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GPS OBS VALUE", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.5},
	{Name: "NAV OBS:1", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.5},
	{Name: "NAV OBS:2", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.5},
	{Name: "GPS WP DESIRED TRACK", Unit: "radians", DataType: simconnect.FLOAT64, epsilon: 0.01},
	{Name: "GPS GROUND MAGNETIC TRACK", Unit: "radians", DataType: simconnect.FLOAT64, epsilon: 0.01},
	{Name: "HSI BEARING", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.5},
	{Name: "HSI BEARING VALID", Unit: "bool", DataType: simconnect.INT32},
	{Name: "HSI TF FLAGS", Unit: "number", DataType: simconnect.INT32},
	{Name: "HSI STATION IDENT", Unit: "", DataType: simconnect.STRING256},
	{Name: "HSI DISTANCE", Unit: "nautical miles", DataType: simconnect.FLOAT64, epsilon: 0.01},
	{Name: "GPS WP CROSS TRK", Unit: "meters", DataType: simconnect.FLOAT64, epsilon: 1},
	{Name: "GPS DRIVES NAV1", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GPS GSI NEEDLE", Unit: "number", DataType: simconnect.INT32, epsilon: 1},
	{Name: "GPS HAS GLIDEPATH", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GPS IS APPROACH ACTIVE", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GPS APPROACH APPROACH TYPE", Unit: "number", DataType: simconnect.INT32},
}

type navigationRaw struct {
	cdiNeedle       int32
	cdiValid        bool
	gpsObsActive    bool
	gpsObsValue     float64
	navObs1         float64
	navObs2         float64
	desiredTrackRad float64
	groundTrackRad  float64
	bearing         float64
	bearingValid    bool
	toFromFlags     uint32
	stationIdent    string
	distanceNM      float64
	crossTrackM     float64
	gpsDrivesNav1   bool
	glideslopeDev   int32
	glideslopeValid bool
	approachActive  bool
	approachType    uint32
}

func radToMagDeg(rad float64) float64 {
	deg := rad * 180 / 3.141592653589793
	for deg < 0 {
		deg += 360
	}
	for deg >= 360 {
		deg -= 360
	}
	return deg
}

func hsiToFrom(flags uint32) string {
	switch flags {
	case 1:
		return "FROM"
	case 2:
		return "TO"
	default:
		return "OFF"
	}
}

func msfsFlightPhase(approachActive bool, approachType uint32) string {
	if !approachActive {
		return "ENR"
	}
	switch approachType {
	case 1:
		return "LNAV"
	case 2:
		return "L/VNAV"
	case 3:
		return "LPV"
	default:
		return "APR"
	}
}

func (s *FS2020) varsToNavigationRaw(b []byte) navigationRaw {
	return navigationRaw{
		cdiNeedle:       int32(simconnect.ToUint32(b[0:4])),
		cdiValid:        simconnect.ToUint32(b[4:8]) == 1,
		gpsObsActive:    simconnect.ToUint32(b[8:12]) == 1,
		gpsObsValue:     simconnect.ToFloat64(b[12:20]),
		navObs1:         simconnect.ToFloat64(b[20:28]),
		navObs2:         simconnect.ToFloat64(b[28:36]),
		desiredTrackRad: simconnect.ToFloat64(b[36:44]),
		groundTrackRad:  simconnect.ToFloat64(b[44:52]),
		bearing:         simconnect.ToFloat64(b[52:60]),
		bearingValid:    simconnect.ToUint32(b[60:64]) == 1,
		toFromFlags:     simconnect.ToUint32(b[64:68]),
		stationIdent:    simconnect.ToString(b[68 : 68+256]),
		distanceNM:      simconnect.ToFloat64(b[324:332]),
		crossTrackM:     simconnect.ToFloat64(b[332:340]),
		gpsDrivesNav1:   simconnect.ToUint32(b[340:344]) == 1,
		glideslopeDev:   int32(simconnect.ToUint32(b[344:348])),
		glideslopeValid: simconnect.ToUint32(b[348:352]) == 1,
		approachActive:  simconnect.ToUint32(b[352:356]) == 1,
		approachType:    simconnect.ToUint32(b[356:360]),
	}
}

func (s *FS2020) buildNavigation(raw navigationRaw) fs.Navigation {
	n := fs.Navigation{
		CdiNeedle:       raw.cdiNeedle,
		CdiValid:        raw.cdiValid,
		GroundTrackMag:  radToMagDeg(raw.groundTrackRad),
		BearingMag:      raw.bearing,
		BearingValid:    raw.bearingValid,
		ToFrom:          hsiToFrom(raw.toFromFlags),
		StationIdent:    raw.stationIdent,
		DistanceNM:      raw.distanceNM,
		CrossTrackM:     raw.crossTrackM,
		GlideslopeDev:   raw.glideslopeDev,
		GlideslopeValid: raw.glideslopeValid,
		FlightPhase:     msfsFlightPhase(raw.approachActive, raw.approachType),
	}
	if raw.gpsDrivesNav1 {
		n.Source = "GPS"
		if raw.gpsObsActive {
			n.ObsActive = true
			n.ObsCourseMag = raw.gpsObsValue
			n.DesiredTrackMag = raw.gpsObsValue
		} else {
			n.DesiredTrackMag = radToMagDeg(raw.desiredTrackRad)
		}
	} else if s.radioNavSelected.Name == "NAV2" {
		n.Source = "VOR2"
		n.ObsCourseMag = raw.navObs2
		n.DesiredTrackMag = raw.navObs2
	} else {
		n.Source = "VOR1"
		n.ObsCourseMag = raw.navObs1
		n.DesiredTrackMag = raw.navObs1
	}
	return n
}

func (fs *FS2020) setupVars() error {

	fs.coreInstrumentsVarsId = fs.simConnect.NewDefineID()
	for _, e := range coreInstrumentsVars {
		fs.simConnect.AddToDataDefinition(fs.coreInstrumentsVarsId, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
		fs.sent("simvar " + e.Name)
		slog.Info("added simvar", "packetID", fs.simConnect.GetLastSentPacketID(), "name", e.Name, "unit", e.Unit, "dataType", e.DataType)
	}

	fs.aircraftVarsID = fs.simConnect.NewDefineID()
	for _, e := range aircraftVars {
		fs.simConnect.AddToDataDefinition(fs.aircraftVarsID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
		fs.sent("simvar " + e.Name)
		slog.Info("added simvar", "packetID", fs.simConnect.GetLastSentPacketID(), "name", e.Name, "unit", e.Unit, "dataType", e.DataType)
	}

	fs.landingGearVarsID = fs.simConnect.NewDefineID()
	for _, e := range landingGearVars {
		fs.simConnect.AddToDataDefinition(fs.landingGearVarsID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
		fs.sent("simvar " + e.Name)
		slog.Info("added simvar", "packetID", fs.simConnect.GetLastSentPacketID(), "name", e.Name, "unit", e.Unit, "dataType", e.DataType)
	}

	fs.autopilotVarsID = fs.simConnect.NewDefineID()
	for _, e := range autopilotVars {
		fs.simConnect.AddToDataDefinition(fs.autopilotVarsID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
		fs.sent("simvar " + e.Name)
		slog.Info("added simvar", "packetID", fs.simConnect.GetLastSentPacketID(), "name", e.Name, "unit", e.Unit, "dataType", e.DataType)
	}

	fs.engineVarsID = fs.simConnect.NewDefineID()
	for _, e := range engineVars {
		fs.simConnect.AddToDataDefinition(fs.engineVarsID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
		fs.sent("simvar " + e.Name)
		slog.Info("added simvar", "packetID", fs.simConnect.GetLastSentPacketID(), "name", e.Name, "unit", e.Unit, "dataType", e.DataType)
	}

	fs.radioVarsID = fs.simConnect.NewDefineID()
	for _, e := range radioVars {
		fs.simConnect.AddToDataDefinition(fs.radioVarsID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
		fs.sent("simvar " + e.Name)
		slog.Info("added simvar", "packetID", fs.simConnect.GetLastSentPacketID(), "name", e.Name, "unit", e.Unit, "dataType", e.DataType)
	}

	fs.weatherVarsID = fs.simConnect.NewDefineID()
	for _, e := range weatherVars {
		fs.simConnect.AddToDataDefinition(fs.weatherVarsID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
		fs.sent("simvar " + e.Name)
		slog.Info("added simvar", "packetID", fs.simConnect.GetLastSentPacketID(), "name", e.Name, "unit", e.Unit, "dataType", e.DataType)
	}

	fs.navigationVarsID = fs.simConnect.NewDefineID()
	for _, e := range navigationVars {
		fs.simConnect.AddToDataDefinition(fs.navigationVarsID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
		fs.sent("simvar " + e.Name)
		slog.Info("added simvar", "packetID", fs.simConnect.GetLastSentPacketID(), "name", e.Name, "unit", e.Unit, "dataType", e.DataType)
	}

	fs.flightPlanVarsID = fs.simConnect.NewDefineID()
	for _, e := range flightPlanVars {
		fs.simConnect.AddToDataDefinition(fs.flightPlanVarsID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
		fs.sent("simvar " + e.Name)
		slog.Info("added simvar", "packetID", fs.simConnect.GetLastSentPacketID(), "name", e.Name, "unit", e.Unit, "dataType", e.DataType)
	}

	fs.gpsLegVarsID = fs.simConnect.NewDefineID()
	for _, e := range gpsLegVars {
		fs.simConnect.AddToDataDefinition(fs.gpsLegVarsID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
		fs.sent("simvar " + e.Name)
	}

	fs.setupAudio()
	fs.setupTraffic()
	fs.setupControls()

	// single var required to set state
	fs.transponderStateVarID = fs.simConnect.NewDefineID()
	fs.simConnect.AddToDataDefinition(fs.transponderStateVarID, radioTransponderStateVar.Name,
		radioTransponderStateVar.Unit,
		radioTransponderStateVar.DataType, radioTransponderStateVar.epsilon, simconnect.UNUSED)
	return nil
}
