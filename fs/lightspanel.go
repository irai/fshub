package fs

import (
	"fmt"

	"golang.org/x/exp/slog"
)

type LightsPanel struct {
	name        string
	Flags       byte
	fs          *FlightSimulator
	keyboard    bool
	throttlePot pot
	mixturePot  pot
	pitchPot    pot
}

func NewLightsPanel(fs *FlightSimulator) *LightsPanel {
	h := &LightsPanel{name: "LightsPanel", fs: fs}
	fs.panels = append(fs.panels, h)
	h.throttlePot = pot{name: "throttle", value: 0, step: 1024 / 100}
	h.mixturePot = pot{name: "mixture", value: 0, step: 1024 / 65}
	h.pitchPot = pot{name: "pitch", value: 0, step: 1024 / 64}
	return h
}

func (h *LightsPanel) SetName(s string)   { h.name = s }
func (h *LightsPanel) Name() string       { return h.name }
func (h *LightsPanel) SetKeyboard(b bool) { h.keyboard = b }
func (h *LightsPanel) IsKeyboard() bool   { return h.keyboard }

func (s *LightsPanel) ProcessButton(id int, value int) error {
	fmt.Printf("%s button id=%d value=%d\n", s.Name(), id, value)
	return fmt.Errorf("button id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}

func (s *LightsPanel) ProcessSwitch(id int, value int) error {
	slog.Debug(s.Name()+" switch", slog.Int("pin", id), slog.Int("value", value))
	switch id {
	// NOTE: All switches are soldered the wrong way around
	//       on my first box
	case 32:
		if value == OFF {
			return s.fs.Keyboard.FSStrobeLightOn()
		}
		return s.fs.Keyboard.FSStrobeLightOff()
	case 34:
		if value == OFF {
			return s.fs.Keyboard.FSNavLightOn()
		}
		return s.fs.Keyboard.FSNavLightOff()
	case 36:
		if value == OFF {
			return s.fs.Keyboard.FSTaxiLightOn()
		}
		return s.fs.Keyboard.FSTaxiLightOff()
	case 38:
		if value == OFF {
			return s.fs.Keyboard.FSLandingLightOn()
		}
		return s.fs.Keyboard.FSLandingLightOff()
	case 40:
		if value == OFF {
			return s.fs.Keyboard.FSBeaconLightOn()
		}
		return s.fs.Keyboard.FSBeaconLightOff()
	case 42:
		if value == OFF {
			return s.fs.Keyboard.FSPitotHeatOn()
		}
		return s.fs.Keyboard.FSPitotHeatOff()
	case 44:
		if value == OFF {
			return s.fs.Keyboard.FSFuelPumpOn()
		}
		return s.fs.Keyboard.FSFuelPumpOff()
	case 7:
		break

	case 39:
		if value == ON {
			return s.fs.Keyboard.FSCarbyHeatOn()
		}
		return s.fs.Keyboard.FSCarbyHeatOff()
	case 45:
		if value == ON {
			return s.fs.Keyboard.MasterBatteryOn()
		}
		return s.fs.Keyboard.MasterBatteryOff()
	case 43:
		if value == ON {
			return s.fs.Keyboard.FSAvionicsOn()
		}
		return s.fs.Keyboard.FSAvionicsOff()
	case 41:
		if value == ON {
			return s.fs.Keyboard.FSGearUp()
		}
		return s.fs.Keyboard.FSGearDown()
	case 53:
		if value == ON {
			return s.fs.Keyboard.FSAtcOn()
		}
		// return s.fs.Keyboard.FSAtcOff()
		return nil
	}
	return fmt.Errorf("switch id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}

func (s *LightsPanel) ProcessPot(id int, value int) error {
	slog.Debug(s.Name()+" pot", slog.Int("pin", id), slog.Int("value", value))
	switch id {
	case 57:
		diff, changed := s.throttlePot.levelValue(value)
		if s.throttlePot.isMax() {
			s.fs.Keyboard.Delete(throtleIncreaseKeys.Name)
			s.fs.Keyboard.Delete(throtleDecreaseKeys.Name)
			return s.fs.Keyboard.FSSetThrotleMax()
		}
		if s.throttlePot.isMin() {
			s.fs.Keyboard.Delete(throtleIncreaseKeys.Name)
			s.fs.Keyboard.Delete(throtleDecreaseKeys.Name)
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
		if diff > 2 {
			for i := 0; i < diff-1; i++ {
				s.fs.Keyboard.FSSetThrotle(diff)
			}
		} else if diff < -2 {
			for i := diff + 1; i < 0; i++ {
				s.fs.Keyboard.FSSetThrotle(diff)
			}
		}
		return s.fs.Keyboard.FSSetThrotle(diff)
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

	return fmt.Errorf("pot id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}

func (s *LightsPanel) ProcessRotary(id int, value int) error {
	slog.Debug(s.Name()+" rotary", slog.Int("pin", id), slog.Int("value", value))
	switch id {
	case 6:
		if value < 0 { // pins are inverted
			s.fs.Keyboard.FSElevatorTrimUp()
			return s.fs.Keyboard.FSElevatorTrimUp()
		}
		s.fs.Keyboard.ElevatorTrimDown()
		return s.fs.Keyboard.ElevatorTrimDown()
	}
	return fmt.Errorf("rotary id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}
