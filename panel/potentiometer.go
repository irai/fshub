package panel

import "log/slog"

const maxPotValue = 1023 // 10 bits

// Potentiometer provides a common structure to handle 10 bits potentiometers.
// It provide definitions for maximum and minimum values.
type Potentiometer struct {
	Name  string
	Pin   int
	value int
	Step  int
	Max   func(value int) error
	Min   func(value int) error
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
	if p.isMax() {
		slog.Debug("pot set to maximum", slog.String("name", p.Name), slog.Int("pin", p.Pin), slog.Int("value", p.value))
		return p.Max(from10BitsTo14Bits(p.value))
	}
	if p.isMin() {
		slog.Debug("pot set to minimum", slog.String("name", p.Name), slog.Int("pin", p.Pin), slog.Int("value", p.value))
		return p.Min(from10BitsTo14Bits(p.value))
	}
	slog.Debug("pot value", slog.String("name", p.Name), slog.Int("pin", p.Pin), slog.Int("value", p.value))
	return p.Set(from10BitsTo14Bits(p.value))
}

func (p *Potentiometer) isMax() bool { return p.value > maxPotValue-p.Step }
func (p *Potentiometer) isMin() bool { return p.value < p.Step*2 }
