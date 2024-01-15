package fs

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/irai/fshub/simconnect"
)

var _ FlightSimulatorInterface = &FS2020{}

func NewFS2020() (*FS2020, error) {
	var err error
	fs := &FS2020{simEvents: make(map[string]*simEvent)}
	if fs.simConnect, err = simconnect.Open("fshub", simconnect.DefaultAddr); err != nil {
		return nil, err
	}

	if err := fs.setupVars(); err != nil {
		fs.Close()
		return nil, err
	}

	if err := fs.setupEvents(); err != nil {
		fs.Close()
		return nil, err
	}

	fs.notification = NewNotification()

	return fs, nil
}

func (s *FS2020) Close() error {
	s.shutdown = true
	time.Sleep(500 * time.Millisecond)
	return s.simConnect.Close()
}

func (h *FS2020) Name() string {
	return "FS2020"
}

func (h *FS2020) GetCoreInstruments() CoreInstruments {
	return h.coreInstruments
}
func (h *FS2020) GetFlight() Flight {
	return h.flight
}

func (h *FS2020) GetLandingGear() LandingGear {
	return h.aircraftLandingGear
}

func (h *FS2020) GetEngine(number int) Engine {
	return h.aircraftEngine1
}

func (h *FS2020) GetAutopilot() Autopilot {
	return h.aircraftAutopilot
}
func (h *FS2020) GetRadio() Radio {
	return h.aircraftRadio
}

func (h *FS2020) RegisterNotification(id string, notification string, f func() error) error {
	return h.notification.register(id, notification, f)
}

func (h *FS2020) IsFlying() bool {
	return h.Running && !h.Paused
}

type fs2020Action struct {
	name int
	f    func(h *FS2020, value float32) error
}

func fs2020SetOnOff(on, off string) func(h *FS2020, value float32) error {
	return func(h *FS2020, value float32) error {
		if value > 0 {
			return h.transmitClientEvent(h.simEvents[on], 1)
		}
		return h.transmitClientEvent(h.simEvents[off], 0)
	}
}

func fs2020Inc(inc, dec string) func(h *FS2020, value float32) error {
	return func(h *FS2020, value float32) error {
		if value > 0 {
			return h.transmitClientEvent(h.simEvents[inc], 1)
		}
		return h.transmitClientEvent(h.simEvents[dec], 1)
	}
}

func fs2020Percentage(s string) func(h *FS2020, value float32) error {
	return func(h *FS2020, value float32) error {
		return h.transmitClientEvent(h.simEvents[s], pToAxis(value))
	}
}

var fs2020ActionsInc = []fs2020Action{
	{name: HeadingBugID, f: fs2020Inc("HEADING_BUG_INC", "HEADING_BUG_DEC")},
	{name: AltitudeID, f: fs2020Inc("AP_ALT_VAR_INC", "AP_ALT_VAR_DEC")},
	{name: AutopilotVerticalSpeedID, f: fs2020Inc("AP_VS_VAR_INC", "AP_VS_VAR_DEC")},
	{name: ElevatorTrimID, f: fs2020Inc("ELEV_TRIM_UP", "ELEV_TRIM_DN")},
}
var fs2020ActionsSet = []fs2020Action{
	{name: HeadingBugID, f: fs2020SetHeadingBug},
	{name: StrobeLightsID, f: fs2020SetOnOff("STROBES_ON", "STROBES_OFF")},
	{name: LandingLightsID, f: fs2020SetOnOff("LANDING_LIGHTS_ON", "LANDING_LIGHTS_OFF")},
	{name: TaxiLightsID, f: fs2020SetOnOff("TAXI_LIGHTS_ON", "TAXI_LIGHTS_OFF")},
	{name: BeaconLightsID, f: fs2020SetOnOff("BEACON_LIGHTS_ON", "BEACON_LIGHTS_OFF")},
	{name: NavLightsID, f: fs2020SetOnOff("NAV_LIGHTS_ON", "NAV_LIGHTS_OFF")},
	{name: ParkingBrakeID, f: fs2020SetOnOff("PARKING_BRAKE_SET", "PARKING_BRAKE_SET")},
	{name: PitotHeatID, f: fs2020SetOnOff("PITOT_HEAT_ON", "PITOT_HEAT_OFF")},
	{name: LandingGearID, f: fs2020SetOnOff("GEAR_UP", "GEAR_DOWN")},
	{name: CarbyHeatID, f: fs2020SetOnOff("ANTI_ICE_ON", "ANTI_ICE_OFF")},
	{name: FlapsID, f: fs2020SetFlaps},
	{name: SpoilersID, f: fs2020Percentage("SPOILERS_SET")},
	// autopilot
	{name: AutopiloMasterID, f: fs2020SetOnOff("AP_MASTER", "AP_MASTER")},
	{name: AutopilotHeadingHoldID, f: fs2020SetOnOff("AP_HDG_HOLD", "AP_HDG_HOLD")},
	{name: AutopilotAltitudeHoldID, f: fs2020SetOnOff("AP_ALT_HOLD", "AP_ALT_HOLD")},
	{name: AutopilotVerticalSpeedHoldID, f: fs2020SetOnOff("AP_VS_HOLD", "AP_VS_HOLD")},
	{name: AutopilotNavHoldID, f: fs2020SetOnOff("AP_NAV1_HOLD", "AP_NAV1_HOLD")},
	{name: AutopilotFlightDirHoldID, f: fs2020SetOnOff("TOGGLE_FLIGHT_DIRECTOR", "TOGGLE_FLIGHT_DIRECTOR")},
	{name: AutopilotApproachHoldID, f: fs2020SetOnOff("AP_APR_HOLD", "AP_APR_HOLD")},
	// fuel
	{name: FuelTankID, f: fs2020FuelTanks},
	{name: FuelShutoffValveID, f: fs2020SetOnOff("SHUTOFF_VALVE_TOGGLE", "SHUTOFF_VALVE_TOGGLE")},
	//radio
	{name: ComRadioActiveToggleID, f: fs2020Com1Com2Toggle},
}

func (h *FS2020) FSSet(variable int, value float32) error {
	for _, action := range fs2020ActionsSet {
		if variable == action.name {
			slog.Info("FSSet", "variable", variable, "value", value)
			return action.f(h, value)
		}
	}
	return fmt.Errorf("%w %d", ErrInvalidVariable, variable)
}

type fs2020ActionN struct {
	name  int
	index uint32
	f     func(h *FS2020, index uint32, value float32) error
}

var fs2020ActionsSetN = []fs2020ActionN{
	{name: FuelPumpID, f: ms2020SetFuelPump},
	{name: ThrottleID, f: ms2020SetThrotle},
	{name: MixtureID, f: fs2020SetMixture},
	{name: PropellerPitchID, f: fs2020SetPropellerPitch},
	{name: ReverseThrustID, f: fs2020SetReverseTrust},
	{name: ComRadioSwapID, f: fs2020ComRadioSwap},
}

func fs2020IncN(inc, dec string) func(h *FS2020, index uint32, value float32) error {
	return func(h *FS2020, index uint32, value float32) error {
		if value > 0 {
			return h.transmitClientEvent(h.simEvents[inc], 1)
		}
		return h.transmitClientEvent(h.simEvents[dec], 1)
	}
}

func (h *FS2020) FSSetN(variable int, index uint32, value float32) error {
	for _, action := range fs2020ActionsSetN {
		if variable == action.name {
			slog.Info("FSSetN", "variable", variable, "value", value)
			return action.f(h, index, value)
		}
	}
	return fmt.Errorf("%w %d", ErrInvalidVariable, variable)
}

var fs2020ActionsIncN = []fs2020ActionN{
	{name: ComRadioWholeID, index: 0, f: fs2020IncNComRadioWholeIncN},
	{name: ComRadioWholeID, index: 1, f: fs2020IncNComRadioWholeIncN},
	{name: ComRadioWholeID, index: 2, f: fs2020IncNComRadioWholeIncN},
	{name: ComRadioFractID, index: 0, f: fs2020IncNComRadioFractIncN},
	{name: ComRadioFractID, index: 1, f: fs2020IncNComRadioFractIncN},
	{name: ComRadioFractID, index: 2, f: fs2020IncNComRadioFractIncN},
}

func (h *FS2020) FSIncN(variable int, index uint32, value float32) error {
	for _, action := range fs2020ActionsIncN {
		if variable == action.name && index == action.index {
			slog.Info("FSIncN", "variable", variable, "value", value)
			return action.f(h, index, value)
		}
	}
	return fmt.Errorf("%w %d", ErrInvalidVariable, variable)
}

func (h *FS2020) FSInc(variable int, value float32) error {
	for _, action := range fs2020ActionsInc {
		if variable == action.name {
			return action.f(h, value)
		}
	}
	return fmt.Errorf("%w %d", ErrInvalidVariable, variable)
}

func fs2020SetHeadingBug(h *FS2020, value float32) error {
	return h.transmitClientEvent(h.simEvents["HEADING_BUG_SET"], uint32(h.coreInstruments.HeadingIndicator))
}

func fs2020SetFlaps(h *FS2020, pos float32) error {
	if int(pos) <= h.aircraft.NumberFlapPositions {
		return h.transmitClientEvent(h.simEvents["FLAPS_SET"], uint32(int(pos)*ms2020AxisResolution/h.aircraft.NumberFlapPositions))
	}
	// if not a position then it is a percentage
	return h.transmitClientEvent(h.simEvents["FLAPS_SET"], pToAxis(pos))
}

func fs2020FuelTanks(h *FS2020, value float32) error {
	switch value {
	case 1:
		return h.transmitClientEvent(h.simEvents["FUEL_SELECTOR_LEFT"], 1)
	case 2:
		return h.transmitClientEvent(h.simEvents["FUEL_SELECTOR_RIGHT"], 1)
	default:
		return h.transmitClientEvent(h.simEvents["FUEL_SELECTOR_ALL"], 1)
	}
}

// ms2020SetFuelPump sets the fuel pump on or off using a more complex logic
func ms2020SetFuelPump(h *FS2020, index uint32, value float32) error {
	switch value {
	case 0: // pump off
		if h.aircraft.NewFuelSystem { // newer and complex aircraft
			return h.transmitClientEvent(h.simEvents["FUELSYSTEM_PUMP_OFF"], 1) // FUEL_SYSTEM - P28A fuel pump
		}

		if h.aircraftEngine1.FuelPump {
			return h.transmitClientEvent(h.simEvents["FUEL_PUMP"], 0) // toggle - legacy FUEL cessna 182 fueld pump
		}
	default:

		if h.aircraft.NewFuelSystem { // newer and complex aircraft
			return h.transmitClientEvent(h.simEvents["FUELSYSTEM_PUMP_ON"], 1) // FUEL_SYSTEM - P28A fuel pump
		}

		// toggle - used in simple aircraft
		// cessna 182, diamond da40
		if !h.aircraftEngine1.FuelPump {
			return h.transmitClientEvent(h.simEvents["FUEL_PUMP"], 0)
		}
	}
	return nil
}

func ms2020SetThrotle(h *FS2020, index uint32, percentage float32) error {
	switch index {
	case 1:
		return h.transmitClientEvent(h.simEvents["THROTTLE1_SET"], pToAxis(percentage))
	case 2:
		return h.transmitClientEvent(h.simEvents["THROTTLE2_SET"], pToAxis(percentage))
	case 3:
		return h.transmitClientEvent(h.simEvents["THROTTLE3_SET"], pToAxis(percentage))
	case 4:
		return h.transmitClientEvent(h.simEvents["THROTTLE4_SET"], pToAxis(percentage))
	default:
		return h.transmitClientEvent(h.simEvents["THROTTLE_SET"], pToAxis(percentage))
	}
}

func fs2020SetReverseTrust(h *FS2020, index uint32, percentage float32) error {
	// negative value sets reverse thrust
	// tested with King Air 350i and TBM930
	return h.transmitClientEvent(h.simEvents["THROTTLE_SET"], pToAxis(percentage)-1)

}

func fs2020SetMixture(h *FS2020, index uint32, percentage float32) error {
	switch index {
	case 1:
		return h.transmitClientEvent(h.simEvents["MIXTURE1_SET"], pToAxis(percentage))
	case 2:
		return h.transmitClientEvent(h.simEvents["MIXTURE2_SET"], pToAxis(percentage))
	case 3:
		return h.transmitClientEvent(h.simEvents["MIXTURE3_SET"], pToAxis(percentage))
	case 4:
		return h.transmitClientEvent(h.simEvents["MIXTURE4_SET"], pToAxis(percentage))
	default:
		return h.transmitClientEvent(h.simEvents["MIXTURE_SET"], pToAxis(percentage))
	}
}

func fs2020SetPropellerPitch(h *FS2020, index uint32, percentage float32) error {
	switch index {
	case 1:
		return h.transmitClientEvent(h.simEvents["PROP_PITCH1_SET"], pToAxis(percentage))
	case 2:
		return h.transmitClientEvent(h.simEvents["PROP_PITCH2_SET"], pToAxis(percentage))
	case 3:
		return h.transmitClientEvent(h.simEvents["PROP_PITCH3_SET"], pToAxis(percentage))
	case 4:
		return h.transmitClientEvent(h.simEvents["PROP_PITCH4_SET"], pToAxis(percentage))
	default:
		return h.transmitClientEvent(h.simEvents["PROP_PITCH_SET"], pToAxis(percentage))
	}
}

func fs2020Com1Com2Toggle(h *FS2020, value float32) error {
	if h.activeRadio.Name == "COM1" {
		h.SetCommRadio("COM2")
	} else {
		h.SetCommRadio("COM1")
	}
	return nil
}

func fs2020ComRadioSwap(h *FS2020, index uint32, value float32) error {
	return h.transmitClientEvent(h.activeRadio.swap, 0)
}

func fs2020IncNComRadioWholeIncN(h *FS2020, index uint32, value float32) error {
	switch index {
	case 1:
		if value > 0 {
			return h.transmitClientEvent(h.comm1Radio.wholeInc, 1)
		}
		return h.transmitClientEvent(h.comm1Radio.wholeDec, 1)
	case 2:
		if value > 0 {
			return h.transmitClientEvent(h.comm2Radio.wholeInc, 1)
		}
		return h.transmitClientEvent(h.comm2Radio.wholeDec, 1)
	default:
		if value > 0 {
			return h.transmitClientEvent(h.activeRadio.wholeInc, 0)
		}
		return h.transmitClientEvent(h.activeRadio.wholeDec, 0)
	}
}

func fs2020IncNComRadioFractIncN(h *FS2020, index uint32, value float32) error {
	switch index {
	case 1:
		if value > 0 {
			return h.transmitClientEvent(h.comm1Radio.fracInc, 1)
		}
		return h.transmitClientEvent(h.comm1Radio.fracDec, 1)
	case 2:
		if value > 0 {
			return h.transmitClientEvent(h.comm2Radio.fracInc, 1)
		}
		return h.transmitClientEvent(h.comm2Radio.fracDec, 1)
	default:
		if value > 0 {
			return h.transmitClientEvent(h.activeRadio.fracInc, 0)
		}
		return h.transmitClientEvent(h.activeRadio.fracDec, 0)
	}
}
