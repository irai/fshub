package panel

import "log/slog"

const maxPotValue = 1023 // 10 bits

// Potentiometer provides a common structure to handle 10 bits potentiometers.
type Potentiometer struct {
	Name  string
	Pin   int
	value int
	Set   func(value int) error
}

func from10BitsTo14Bits(value int) int {
	return value << 4
}

func (p *Potentiometer) Change(value int) error {
	diff := value - p.value
	p.value = value

	if diff == 0 {
		slog.Debug("pot discard fluctuation", slog.String("name", p.Name), slog.Int("pin", p.Pin), slog.Int("value", p.value), slog.Int("newvalue", value))
		return nil
	}
	slog.Debug("pot value", slog.String("name", p.Name), slog.Int("pin", p.Pin), slog.Int("value", p.value))
	return p.Set(from10BitsTo14Bits(p.value))
}
