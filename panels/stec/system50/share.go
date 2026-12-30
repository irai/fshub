package system50

import (
	"math"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/avsys"
)

// The System 50 shares its settings with the other units of its AP system
// (avsys.APShare): another System 50 shows the same programmer, and a GFC
// 600 the modes it has too.

// APSettings implements avsys.APUnit.
func (a *AP) APSettings(avsys.APSettings) (s avsys.APSettings, presses uint64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s.Turn = a.turn
	if a.gnss {
		s.Extra |= labels.APExtraGPSS
	}
	if !a.ap {
		return s, a.presses
	}
	s.Modes = labels.APModeMaster
	switch a.mode {
	case STB:
		s.Modes, s.Extra = 0, s.Extra|labels.APExtraStandby
	case HDG:
		s.Modes |= labels.APModeHDG
	case NAV:
		s.Modes |= labels.APModeNAV
	case APR:
		s.Modes |= labels.APModeNAV | labels.APModeAPR
	case REV:
		s.Modes |= labels.APModeNAV | labels.APModeAPR
		s.Extra |= labels.APExtraREV
	}
	if a.alt {
		s.Modes |= labels.APModeALT
		s.Alt = altFt(a.altRef)
	}
	return s, a.presses
}

func altFt(v float64) int { return int(math.Round(v)) }

// LoadAPSettings implements avsys.APUnit. On with no roll mode this unit has
// (a GFC in ROL) is STB. Vertical speed and airspeed modes are not here, so
// the pitch is the pilot's.
func (a *AP) LoadAPSettings(s avsys.APSettings, presses uint64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if presses != a.presses {
		return false
	}
	a.turn = max(-TurnClicks, min(TurnClicks, s.Turn))
	a.gnss = s.Is(labels.APExtraGPSS)
	if !s.Has(labels.APModeMaster) && !s.Is(labels.APExtraStandby) {
		a.disengage()
		return true
	}
	if !a.ap {
		a.ap, a.mode, a.engAt = true, STB, a.in.Now
		a.bank, a.pitch = a.in.Bank, a.in.Pitch
	}
	mode := STB
	switch {
	case s.Is(labels.APExtraStandby):
	case s.Has(labels.APModeHDG):
		mode = HDG
	case s.Is(labels.APExtraREV):
		mode = REV
	case s.Has(labels.APModeAPR):
		mode = APR
	case s.Has(labels.APModeNAV):
		mode = NAV
	}
	if mode != a.mode {
		a.setMode(mode)
	}
	switch alt := mode != STB && s.Has(labels.APModeALT); {
	case !alt:
		a.alt = false
	case !a.alt || altFt(a.altRef) != s.Alt:
		a.alt, a.altRef, a.altAt, a.pitBase = true, float64(s.Alt), a.in.Now, a.in.Pitch
	}
	return true
}
