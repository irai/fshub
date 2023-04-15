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
		{Pin: 57, Name: "throttle", Max: fs.Keyboard.FSSetThrotleMax, Min: fs.Keyboard.FSSetThrotleMin, Set: fs.Keyboard.FSSetThrotle, value: 0, Step: (MaxPotValue + 1) / 128},
		{Pin: 58, Name: "mixture", Max: fs.Keyboard.FSSetMixtureMax, Min: fs.Keyboard.FSSetMixtureMin, Set: fs.Keyboard.FSSetMixture, value: 0, Step: (MaxPotValue + 1) / 64},
		{Pin: 59, Name: "propeller", Max: fs.Keyboard.FSSetPropellerPitchMax, Min: fs.Keyboard.FSSetPropellerPitchMin, Set: fs.Keyboard.FSSetPropellerPitch, value: 0, Step: (MaxPotValue + 1) / 64},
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

func (s *LightsPanel) ProcessSwitch(pin int, value int) error {
	for i := 0; i < len(s.switches); i++ {
		if pin == s.switches[i].Pin {
			return s.switches[i].ChangePin(value)
		}
	}
	return ErrPinNotMapped
}

func (s *LightsPanel) ProcessPot(pin int, value int) (err error) {
	for i := 0; i < len(s.pots); i++ {
		if pin == s.pots[i].Pin {
			return s.pots[i].Change(value)
		}
	}
	return ErrPinNotMapped
}

/*
func (s *LightsPanel) ProcessPotOLD(id int, value int) (err error) {
	switch id {
	case 57:
		diff, changed := s.throttlePot.levelValue(value)
		if s.throttlePot.isMax() {
			return s.fs.Keyboard.FSSetThrotleMax()
		}
		if s.throttlePot.isMin() {
			return s.fs.Keyboard.FSSetThrotleMin()
		}
		if diff == 0 {
			return nil
		}
		// changed direction - delete all keys
		if changed {
			slog.Debug("pot changed direction")
			s.fs.Keyboard.Delete(throtleIncreaseKeys.Name)
			s.fs.Keyboard.Delete(throtleDecreaseKeys.Name)
		}
		if diff > 0 {
			for i := 0; i < diff-1; i++ {
				err = s.fs.Keyboard.FSSetThrotle(1)
			}
			return err
		} else if diff < -1 {
			for i := diff + 1; i < 0; i++ {
				err = s.fs.Keyboard.FSSetThrotle(-1)
			}
			return err
		}
	case 58:
		diff, _ := s.mixturePot.levelValue(value)
		if s.mixturePot.isMax() {
			return s.fs.Keyboard.FSSetMixtureMax()
		}
		if s.mixturePot.isMin() {
			return s.fs.Keyboard.FSSetMixtureMin()
		}
		if diff == 0 {
			return nil
		}
		return s.fs.Keyboard.FSSetMixture(diff)
	case 59:
		diff, _ := s.pitchPot.levelValue(value)
		if s.pitchPot.isMax() {
			return s.fs.Keyboard.FSSetPropellerPitchMax()
		}
		if s.pitchPot.isMin() {
			return s.fs.Keyboard.FSSetPropellerPitchMin()
		}
		if diff == 0 {
			return nil
		}
		return s.fs.Keyboard.FSSetPropellerPitch(diff)
	}
	return ErrPinNotMapped
}
*/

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
