package fs

import "golang.org/x/exp/slog"

const MaxPotValue = 1023                              // 10 bits
const PotStandardResolution = (MaxPotValue + 1) / 128 // +-8 seems to filter out usb related pot fluctuations

// Potentiometer provides a common structure to handle potentiometers. It levels out fluctuations
// and provide definitions for maximum and minimum values.
type Potentiometer struct {
	Name          string
	Pin           int
	previousValue int // for averaging with new input
	value         int // linear value based on step i.e. 0, 4, 8, 12 for step 4
	Step          int
	Max           func() error
	Min           func() error
	Set           func(value int) error
}

func (p *Potentiometer) Change(value int) error {
	diff := p.filter(value)
	if diff == 0 {
		// slog.Debug("pot discard fluctuation", slog.String("name", p.Name), slog.Int("pin", p.Pin), slog.Int("value", p.value), slog.Int("newvalue", value))
		return nil
	}
	if p.isMax() {
		slog.Debug("pot set to maximum", slog.String("name", p.Name), slog.Int("pin", p.Pin), slog.Int("value", p.value))
		return p.Max()
	}
	if p.isMin() {
		slog.Debug("pot set to minimum", slog.String("name", p.Name), slog.Int("pin", p.Pin), slog.Int("value", p.value))
		return p.Min()
	}
	slog.Debug("pot value", slog.String("name", p.Name), slog.Int("pin", p.Pin), slog.Int("value", p.value))
	return p.Set(p.value)
}

func (p *Potentiometer) isMax() bool { return p.value > MaxPotValue-p.Step }
func (p *Potentiometer) isMin() bool { return p.value < p.Step }

// filter large deviations by averaging the last two results and
// applying a linear filter to the different.
func (p *Potentiometer) filter(value int) (diff int) {
	average := (value + p.previousValue) / 2 // average last two values
	p.previousValue = value                  // save for the next average
	if (value == MaxPotValue || average >= MaxPotValue-p.Step) && !p.isMax() {
		p.value = MaxPotValue
		return 1
	}
	// if the pot is initially zero, it will not trigger the minimum function.
	// must test for value == 0 to catch this case.
	if (value == 0 || average < p.Step) && !p.isMin() {
		p.value = 0
		return -1
	}
	diff = (average - p.value) / p.Step
	if diff != 0 {
		p.value = p.value + diff*p.Step
	}
	return diff
}
