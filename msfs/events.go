package msfs

import (
	"fmt"

	"github.com/irai/fshub/simconnect"
)

type simEvent struct {
	DefineID uint32
	Name     string
}

func (s *FS2020) getSimEventById(id uint32) *simEvent {
	for e := range s.simEvents {
		if s.simEvents[e].DefineID == id {
			return s.simEvents[e]
		}
	}
	return nil
}

func (fs *FS2020) setupEvents() error {
	// Events - K variables
	// These are events used to trigger actions within the simulator. They are not variables in the traditional sense.
	//
	// see: https://docs.flightsimulator.com/html/Programming_Tools/Event_IDs/Event_IDs.htm
	fs.simEvents = make(map[string]*simEvent)

	lightEvents := []*simEvent{
		{Name: "LANDING_LIGHTS_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "LANDING_LIGHTS_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "BEACON_LIGHTS_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "BEACON_LIGHTS_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV_LIGHTS_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV_LIGHTS_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "STROBES_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "STROBES_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "TAXI_LIGHTS_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "TAXI_LIGHTS_OFF", DefineID: fs.simConnect.NewEventID()},
	}

	fs.lightsGroupID = fs.simConnect.NewDefineID()
	for _, e := range lightEvents {
		fs.simEvents[e.Name] = e
		fs.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		fs.sent("event " + e.Name)
		fs.simConnect.AddClientEventToNotificationGroup(fs.lightsGroupID, e.DefineID, false)
		fs.sent("event group " + e.Name)
	}
	fs.simConnect.SetNotificationGroupPriority(fs.lightsGroupID, simconnect.GROUP_PRIORITY_HIGHEST)

	engineEvents := []*simEvent{
		{Name: "MIXTURE_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "MIXTURE1_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "MIXTURE2_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "MIXTURE3_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "MIXTURE4_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "THROTTLE_SET", DefineID: fs.simConnect.NewEventID()}, // original event that accept negative value for reverse thrust
		// {Name: "AXIS_THROTTLE_SET", DefineID: fs.simConnect.NewEventID()},     // not sure when to use this. it does not work with tbm930
		{Name: "THROTTLE1_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "THROTTLE2_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "THROTTLE3_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "THROTTLE4_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "PROP_PITCH_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "PROP_PITCH1_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "PROP_PITCH2_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "PROP_PITCH3_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "PROP_PITCH4_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "ANTI_ICE_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "ANTI_ICE_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "ANTI_ICE_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "MASTER_BATTERY_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "MASTER_BATTERY_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "ALTERNATOR_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "ALTERNATOR_OFF", DefineID: fs.simConnect.NewEventID()},
	}
	for n := 1; n <= maxEngines; n++ {
		for _, action := range []string{"OFF", "BOTH", "SET"} {
			engineEvents = append(engineEvents, &simEvent{Name: fmt.Sprintf("MAGNETO%d_%s", n, action), DefineID: fs.simConnect.NewEventID()})
		}
	}

	fs.engineGroupID = fs.simConnect.NewDefineID()
	for _, e := range engineEvents {
		fs.simEvents[e.Name] = e
		fs.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		fs.sent("event " + e.Name)
		// fs.simConnect.AddClientEventToNotificationGroup(fs.engineGroupID, e.DefineID, false)
	}
	// fs.simConnect.SetNotificationGroupPriority(fs.engineGroupID, simconnect.GROUP_PRIORITY_HIGHEST)

	instrumentEvents := []*simEvent{
		{Name: "HEADING_BUG_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "HEADING_BUG_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "HEADING_BUG_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "PITOT_HEAT_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "PITOT_HEAT_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "KOHLSMAN_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "KOHLSMAN_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "KOHLSMAN_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "GPS_OBS_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "VOR1_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "VOR2_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "TOGGLE_GPS_DRIVES_NAV1", DefineID: fs.simConnect.NewEventID()},
	}
	fs.miscGroupID = fs.simConnect.NewDefineID()
	for _, e := range instrumentEvents {
		fs.simEvents[e.Name] = e
		fs.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		fs.sent("event " + e.Name)
		fs.simConnect.AddClientEventToNotificationGroup(fs.miscGroupID, e.DefineID, false)
		fs.sent("event group " + e.Name)
	}
	fs.simConnect.SetNotificationGroupPriority(fs.miscGroupID, simconnect.GROUP_PRIORITY_HIGHEST)

	flightControlEvents := []*simEvent{
		{Name: "ELEV_TRIM_DN", DefineID: fs.simConnect.NewEventID()},
		{Name: "ELEV_TRIM_UP", DefineID: fs.simConnect.NewEventID()},
		{Name: "FLAPS_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "FLAPS_DOWN", DefineID: fs.simConnect.NewEventID()},
		{Name: "FLAPS_UP", DefineID: fs.simConnect.NewEventID()},
		{Name: "SPOILERS_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "GEAR_DOWN", DefineID: fs.simConnect.NewEventID()},
		{Name: "GEAR_UP", DefineID: fs.simConnect.NewEventID()},
		{Name: "GEAR_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "PARKING_BRAKE_SET", DefineID: fs.simConnect.NewEventID()},
	}
	fs.flightControlGroupID = fs.simConnect.NewDefineID()
	for _, e := range flightControlEvents {
		fs.simEvents[e.Name] = e
		fs.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		fs.sent("event " + e.Name)
		fs.simConnect.AddClientEventToNotificationGroup(fs.flightControlGroupID, e.DefineID, false)
		fs.sent("event group " + e.Name)
	}
	fs.simConnect.SetNotificationGroupPriority(fs.flightControlGroupID, simconnect.GROUP_PRIORITY_HIGHEST)

	apEvents := []*simEvent{
		{Name: "AP_ALT_HOLD", DefineID: fs.simConnect.NewEventID()},           // toggle
		{Name: "AP_HDG_HOLD", DefineID: fs.simConnect.NewEventID()},           // toggle   - does not work on C172
		{Name: "AP_PANEL_HEADING_HOLD", DefineID: fs.simConnect.NewEventID()}, // toggle   - works on C172
		{Name: "AP_MASTER", DefineID: fs.simConnect.NewEventID()},             // toggle
		{Name: "TOGGLE_FLIGHT_DIRECTOR", DefineID: fs.simConnect.NewEventID()},
		{Name: "AP_VS_HOLD", DefineID: fs.simConnect.NewEventID()}, // toggle
		{Name: "AP_VS_VAR_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "AP_VS_VAR_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "AP_NAV1_HOLD", DefineID: fs.simConnect.NewEventID()}, // toggle
		{Name: "AP_APR_HOLD", DefineID: fs.simConnect.NewEventID()},  // toggle
		{Name: "AP_ALT_VAR_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "AP_ALT_VAR_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "AP_ALT_VAR_SET_ENGLISH", DefineID: fs.simConnect.NewEventID()}, // feet
		{Name: "AP_VS_VAR_SET_ENGLISH", DefineID: fs.simConnect.NewEventID()},  // feet per minute
		{Name: "AP_SPD_VAR_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "AP_SPD_VAR_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "AP_SPD_VAR_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "FLIGHT_LEVEL_CHANGE", DefineID: fs.simConnect.NewEventID()}, // toggle
	}
	fs.autopilotGroupID = fs.simConnect.NewDefineID()
	for _, e := range apEvents {
		fs.simEvents[e.Name] = e
		fs.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		fs.sent("event " + e.Name)
		fs.simConnect.AddClientEventToNotificationGroup(fs.autopilotGroupID, e.DefineID, false)
		fs.sent("event group " + e.Name)
	}
	fs.simConnect.SetNotificationGroupPriority(fs.autopilotGroupID, simconnect.GROUP_PRIORITY_HIGHEST)

	radioEvents := []*simEvent{
		// {Name: "COM_RADIO", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM_RADIO_FRACT_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM_RADIO_FRACT_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM_RADIO_WHOLE_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM_RADIO_WHOLE_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM1_RADIO_SWAP", DefineID: fs.simConnect.NewEventID()},     // does not work on C172
		{Name: "COM_STBY_RADIO_SWAP", DefineID: fs.simConnect.NewEventID()}, // works on C172
		{Name: "COM_STBY_RADIO_SET_HZ", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM2_STBY_RADIO_SET_HZ", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM2_RADIO_FRACT_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM2_RADIO_FRACT_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM2_RADIO_WHOLE_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM2_RADIO_WHOLE_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM2_RADIO_SWAP", DefineID: fs.simConnect.NewEventID()},

		{Name: "NAV1_RADIO_FRACT_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV1_RADIO_FRACT_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV1_RADIO_WHOLE_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV1_RADIO_WHOLE_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV1_RADIO_SWAP", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV2_RADIO_FRACT_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV2_RADIO_FRACT_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV2_RADIO_WHOLE_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV2_RADIO_WHOLE_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV2_RADIO_SWAP", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV1_STBY_SET_HZ", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV2_STBY_SET_HZ", DefineID: fs.simConnect.NewEventID()},

		{Name: "XPNDR_1_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_1_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_10_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_10_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_100_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_100_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_1000_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_1000_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_IDENT_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_IDENT_OFF", DefineID: fs.simConnect.NewEventID()},
	}
	fs.radioGroupID = fs.simConnect.NewDefineID()
	for _, e := range radioEvents {
		fs.simEvents[e.Name] = e
		fs.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		fs.sent("event " + e.Name)
		// fs.simConnect.AddClientEventToNotificationGroup(fs.radioGroupID, e.DefineID, false)
	}
	// fs.simConnect.SetNotificationGroupPriority(fs.radioGroupID, simconnect.GROUP_PRIORITY_HIGHEST)

	fuelEvents := []*simEvent{
		{Name: "FUEL_SELECTOR_ALL", DefineID: fs.simConnect.NewEventID()},
		{Name: "FUEL_SELECTOR_LEFT", DefineID: fs.simConnect.NewEventID()},
		{Name: "FUEL_SELECTOR_RIGHT", DefineID: fs.simConnect.NewEventID()},
		{Name: "FUEL_SELECTOR_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "FUEL_PUMP", DefineID: fs.simConnect.NewEventID()}, // legacy event but still used
		{Name: "SHUTOFF_VALVE_TOGGLE", DefineID: fs.simConnect.NewEventID()},
		{Name: "SHUTOFF_VALVE_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "SHUTOFF_VALVE_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "FUELSYSTEM_PUMP_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "FUELSYSTEM_PUMP_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "FUELSYSTEM_JUNCTION_SET", DefineID: fs.simConnect.NewEventID()},
	}
	fs.fuelGroupID = fs.simConnect.NewDefineID()
	for _, e := range fuelEvents {
		fs.simEvents[e.Name] = e
		fs.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		fs.sent("event " + e.Name)
		fs.simConnect.AddClientEventToNotificationGroup(fs.fuelGroupID, e.DefineID, false)
		fs.sent("event group " + e.Name)
	}
	fs.simConnect.SetNotificationGroupPriority(fs.fuelGroupID, simconnect.GROUP_PRIORITY_HIGHEST)

	simulationEvents := []*simEvent{
		{Name: "SimStart", DefineID: fs.simConnect.NewEventID()},
		{Name: "SimStop", DefineID: fs.simConnect.NewEventID()},
		{Name: "Pause", DefineID: fs.simConnect.NewEventID()},
		{Name: "PositionChanged", DefineID: fs.simConnect.NewEventID()},
		{Name: "FlightLoaded", DefineID: fs.simConnect.NewEventID()},
	}
	for _, event := range simulationEvents {
		fs.simEvents[event.Name] = event
		fs.simConnect.SubscribeToSystemEvent(event.DefineID, event.Name)
	}

	fs.radioCom1 = msfs2020Radio{
		Name:     "COM1",
		wholeInc: fs.simEvents["COM_RADIO_WHOLE_INC"],
		wholeDec: fs.simEvents["COM_RADIO_WHOLE_DEC"],
		fracInc:  fs.simEvents["COM_RADIO_FRACT_INC"],
		fracDec:  fs.simEvents["COM_RADIO_FRACT_DEC"],
		swap:     fs.simEvents["COM1_RADIO_SWAP"],
	}
	fs.radioCom2 = msfs2020Radio{
		Name:     "COM2",
		wholeInc: fs.simEvents["COM2_RADIO_WHOLE_INC"],
		wholeDec: fs.simEvents["COM2_RADIO_WHOLE_DEC"],
		fracInc:  fs.simEvents["COM2_RADIO_FRACT_INC"],
		fracDec:  fs.simEvents["COM2_RADIO_FRACT_DEC"],
		swap:     fs.simEvents["COM2_RADIO_SWAP"],
	}
	fs.radioComSelected = fs.radioCom1

	fs.radioNav1 = msfs2020Radio{
		Name:     "NAV1",
		wholeInc: fs.simEvents["NAV1_RADIO_WHOLE_INC"],
		wholeDec: fs.simEvents["NAV1_RADIO_WHOLE_DEC"],
		fracInc:  fs.simEvents["NAV1_RADIO_FRACT_INC"],
		fracDec:  fs.simEvents["NAV1_RADIO_FRACT_DEC"],
		swap:     fs.simEvents["NAV1_RADIO_SWAP"],
	}
	fs.radioNav2 = msfs2020Radio{
		Name:     "NAV2",
		wholeInc: fs.simEvents["NAV2_RADIO_WHOLE_INC"],
		wholeDec: fs.simEvents["NAV2_RADIO_WHOLE_DEC"],
		fracInc:  fs.simEvents["NAV2_RADIO_FRACT_INC"],
		fracDec:  fs.simEvents["NAV2_RADIO_FRACT_DEC"],
		swap:     fs.simEvents["NAV2_RADIO_SWAP"],
	}
	fs.radioNavSelected = fs.radioNav1

	return nil
}

// SetComRadio notes which COM radio the pilot talks on. It sends nothing:
// SetTransmitter (audio.go) moves the transmitter, and the simulator's
// read-back ends here.
func (s *FS2020) SetComRadio(name string) {
	switch name {
	case "COM1":
		s.radioComSelected = s.radioCom1
		// s.requestVarsByID(s.radioVarsID)
		// TODO: the panel arrow indicator is not working on the 182
		// s.TransmitClientEvent(s.simEvents["COM_RADIO"], 1)
		// s.TransmitClientEvent(s.simEvents["SELECT_1"], 1)
	case "COM2":
		s.radioComSelected = s.radioCom2
		// s.requestVarsByID(s.radioVarsID)
		// s.TransmitClientEvent(s.simEvents["COM_RADIO"], 1)
		// s.TransmitClientEvent(s.simEvents["SELECT_2"], 1)
	default:
		s.radioComSelected = s.radioCom1
	}
}

func (s *FS2020) SetNavRadio(name string) {
	// G1000 hack to set the active nav on the G1000 as there is no event/var to show the selected com
	switch name {
	case "NAV1":
		s.radioNavSelected = s.radioNav1
		// s.requestVarsByID(s.radioVarsID)
		// TODO: the panel arrow indicator is not working on the 182
		// s.TransmitClientEvent(s.simEvents["COM_RADIO"], 1)
		// s.TransmitClientEvent(s.simEvents["SELECT_1"], 1)
	case "NAV2":
		s.radioNavSelected = s.radioNav2
		// s.requestVarsByID(s.radioVarsID)
		// s.TransmitClientEvent(s.simEvents["COM_RADIO"], 1)
		// s.TransmitClientEvent(s.simEvents["SELECT_2"], 1)
	default:
		s.radioNavSelected = s.radioNav1
	}
	s.navigation = s.buildNavigation(s.navigationRaw)
}
