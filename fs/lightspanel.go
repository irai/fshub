package fs

type LightsPanel struct {
	name     string
	Flags    byte
	fs       *FlightSimulator
	keyboard bool
	switches []Switch
	pots     []Potentiometer
}

func NewLightsPanel(fs *FlightSimulator) *LightsPanel {
	h := &LightsPanel{name: "LightsPanel", fs: fs}
	fs.panels = append(fs.panels, h)
	h.pots = []Potentiometer{
		{Pin: 57, Name: "throttle", Max: fs.Keyboard.FSSetThrotleMax, Min: fs.Keyboard.FSSetThrotleMin, Set: fs.Keyboard.FSSetThrotle, value: 0, Step: PotStandardResolution},
		{Pin: 58, Name: "mixture", Max: fs.Keyboard.FSSetMixtureMax, Min: fs.Keyboard.FSSetMixtureMin, Set: fs.Keyboard.FSSetMixture, value: 0, Step: PotStandardResolution},
		{Pin: 59, Name: "propeller", Max: fs.Keyboard.FSSetPropellerPitchMax, Min: fs.Keyboard.FSSetPropellerPitchMin, Set: fs.Keyboard.FSSetPropellerPitch, value: 0, Step: PotStandardResolution},
	}
	h.switches = []Switch{
		{Pin: 32, Name: "strobe light", Value: 0, On: fs.Keyboard.FSStrobeLightOn, Off: fs.Keyboard.FSStrobeLightOff},
		{Pin: 34, Name: "nav light", Value: 0, On: fs.Keyboard.FSNavLightOn, Off: fs.Keyboard.FSNavLightOff},
		{Pin: 36, Name: "taxi light", Value: 0, On: fs.Keyboard.FSTaxiLightOn, Off: fs.Keyboard.FSTaxiLightOff},
		{Pin: 38, Name: "landing light", Value: 0, On: fs.Keyboard.FSLandingLightOn, Off: fs.Keyboard.FSLandingLightOff},
		{Pin: 39, Name: "carby heat", Value: 0, On: fs.Keyboard.FSCarbyHeatOn, Off: fs.Keyboard.FSCarbyHeatOff},
		{Pin: 40, Name: "beacon light", Value: 0, On: fs.Keyboard.FSBeaconLightOn, Off: fs.Keyboard.FSBeaconLightOff},
		{Pin: 41, Name: "gear", Value: 0, On: fs.Keyboard.FSGearUp, Off: fs.Keyboard.FSGearDown},
		{Pin: 42, Name: "pitot heat", Value: 0, On: fs.Keyboard.FSPitotHeatOn, Off: fs.Keyboard.FSPitotHeatOff},
		{Pin: 43, Name: "avionics", Value: 0, On: fs.Keyboard.FSAvionicsOn, Off: fs.Keyboard.FSAvionicsOff},
		{Pin: 44, Name: "fuel pump", Value: 0, On: fs.Keyboard.FSFuelPumpOn, Off: fs.Keyboard.FSFuelPumpOff},
		{Pin: 45, Name: "master battery", Value: 0, On: fs.Keyboard.MasterBatteryOn, Off: fs.Keyboard.MasterBatteryOff},
		{Pin: 53, Name: "atc", Value: 0, On: fs.Keyboard.FSAtcOn, Off: NoAction},
	}
	return h
}

func (h *LightsPanel) SetName(s string)   { h.name = s }
func (h *LightsPanel) Name() string       { return h.name }
func (h *LightsPanel) SetKeyboard(b bool) { h.keyboard = b }
func (h *LightsPanel) IsKeyboard() bool   { return h.keyboard }

func (h *LightsPanel) ProcessSwitch(pin int, value int) error {
	for i := 0; i < len(h.switches); i++ {
		if pin == h.switches[i].Pin {
			return h.switches[i].Change(value)
		}
	}
	return ErrPinNotMapped
}

func (h *LightsPanel) ProcessPot(pin int, value int) (err error) {
	for i := 0; i < len(h.pots); i++ {
		if pin == h.pots[i].Pin {
			return h.pots[i].Change(value)
		}
	}
	return ErrPinNotMapped
}

func (s *LightsPanel) ProcessRotary(id int, value int) error {
	switch id {
	case 6:
		if value < 0 { // pins are inverted
			s.fs.Keyboard.FSElevatorTrimUp()
			return s.fs.Keyboard.FSElevatorTrimUp()
		}
		s.fs.Keyboard.ElevatorTrimDown()
		return s.fs.Keyboard.ElevatorTrimDown()
	}
	return ErrPinNotMapped
}
