package g5

import (
	"encoding/json"
	"log/slog"

	"github.com/irai/fshub/bus"
)

// The unit keeps the pilot's setup choices across a restart, as the real
// unit keeps its settings: the units, the bearing pointers, the backlight,
// ESP and GPSS. The page and the menu are not kept: the unit starts on the
// page it is configured for (PG 1.5.1).

// saved is what is kept, as saved in the instance's store.
type saved struct {
	BaroUnit  string    `json:"baroUnit"`
	Brg       [2]string `json:"bearing"`
	Backlight int       `json:"backlight"`
	BLAuto    bool      `json:"backlightAuto"`
	ESP       bool      `json:"esp"`
	GPSS      bool      `json:"gpss"`
}

func savedOf(s settings) saved {
	return saved{BaroUnit: s.baroUnit, Brg: s.brg, Backlight: s.backlight, BLAuto: s.blAuto, ESP: s.esp, GPSS: s.gpssOn}
}

// apply sets the saved choices on s, keeping the defaults for anything
// that is not valid.
func (v saved) apply(s *settings) {
	switch v.BaroUnit {
	case unitInHg, unitHPa, unitMB:
		s.baroUnit = v.BaroUnit
	}
	for i, b := range v.Brg {
		switch b {
		case brgNone, brgGPS, brgVLOC:
			s.brg[i] = b
		}
	}
	if v.Backlight >= 1 && v.Backlight <= 100 {
		s.backlight = v.Backlight
	}
	s.blAuto, s.esp, s.gpssOn = v.BLAuto, v.ESP, v.GPSS
}

// settingsKey is where a panel's settings are kept in the instance's
// store.
func settingsKey(key string) string { return "g5/" + key + "/settings" }

// loadSettings starts the unit with its saved settings, if it has any.
func (p *Panel) loadSettings(store bus.Store, key string) {
	p.store, p.key = store, key
	if store == nil {
		return
	}
	v, ok := store.Get(settingsKey(key))
	if !ok {
		return
	}
	sv := savedOf(defaultSettings)
	if err := json.Unmarshal([]byte(v), &sv); err != nil {
		slog.Warn("g5: settings", "panel", key, "error", err)
		return
	}
	sv.apply(&p.set)
	p.saved = v
}

// edit changes the pilot's settings and saves them.
func (p *Panel) edit(fn func(*settings)) {
	p.mu.Lock()
	fn(&p.set)
	p.saveLocked()
	p.mu.Unlock()
}

// saveLocked saves the settings if a kept one changed. p.mu is held.
func (p *Panel) saveLocked() {
	if p.store == nil {
		return
	}
	b, err := json.Marshal(savedOf(p.set))
	if err != nil || string(b) == p.saved {
		return
	}
	p.saved = string(b)
	p.store.Set(settingsKey(p.key), p.saved)
}
