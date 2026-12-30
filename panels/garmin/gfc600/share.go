package gfc600

import (
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
)

// The GFCs on one AP system (panels/avsys) are one autopilot: they share
// their settings, so a key pressed on any of them shows on all, and the
// gateway can take any one's commands. Each GFC owns its settings as the
// object "afcs.settings" and puts it when they change, whether the pilot
// changed them or a capture or reversion did. A GFC on the same AP system
// loads a newer copy. Lamport versions settle changes made at once the same
// way everywhere, as for flight plans (panels/navbus crossfill). Any GFC
// takes the pilot's keys; the changes the autopilot makes itself are those
// of the one that flies.

// Object name and schema of the shared settings.
const (
	ObjSettings    = "afcs.settings"
	SettingsSchema = 1
)

// Settings are what the GFCs on one AP system share: engagement, modes and
// references. Flight director commands, integrators and flashing are each
// unit's own, worked out from the same settings and the same sensors.
type Settings struct {
	AP, FD, YD, CWS bool
	Lat, LatArm     string
	NavSrc, NavID   string
	APR             bool
	Vert, VertArm   string
	AltsArm, AltArm bool
	RolRef, PitRef  float64
	VSRef, IASRef   float64
	AltRef          float64
	AltsTarget      float64
	AltsVS          float64
	Alert           string
	AlertLevel      uint8
	// LatFlashes and VertFlashes count the mode changes that flash (a
	// capture, a reversion), so they flash on a standby too.
	LatFlashes, VertFlashes uint32
}

// settingsWire is ObjSettings as sent.
type settingsWire struct {
	Settings
	Relay *avsys.WireVersion `json:"relay,omitempty"` // avsys.ObjectShare.HandOn
}

// Settings returns the current settings.
func (a *AFCS) Settings() Settings {
	s, _ := a.settings()
	return s
}

// settings returns the current settings and the count of the controls
// worked.
func (a *AFCS) settings() (Settings, uint64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return Settings{AP: a.ap, FD: a.fd, YD: a.yd, CWS: a.cws, Lat: a.lat, LatArm: a.latArm, NavSrc: a.navSrc, NavID: a.navID,
		APR: a.apr, Vert: a.vert, VertArm: a.vertArm, AltsArm: a.altsArm, AltArm: a.altArm, RolRef: a.rolRef, PitRef: a.pitRef,
		VSRef: a.vsRef, IASRef: a.iasRef, AltRef: a.altRef, AltsTarget: a.altsTarget, AltsVS: a.altsVS,
		Alert: a.alert, AlertLevel: a.alertLevel, LatFlashes: a.latFlashes, VertFlashes: a.vertFlashes}, a.presses
}

// LoadSettings takes another unit's settings.
func (a *AFCS) LoadSettings(s Settings) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if s.AP && !a.ap {
		a.engAt = a.in.Now // the servo grace starts here
	}
	if s.Alert != a.alert || s.AlertLevel != a.alertLevel {
		a.alertUntil = time.Time{}
		if s.Alert != "" && s.AlertLevel == 1 { // caution: times out as a manual disconnect does
			a.alertUntil = a.in.Now.Add(a.cfg.ManualAlertFor)
		}
	}
	if s.Lat != a.lat || s.LatFlashes != a.latFlashes {
		a.latFlash = a.flashFor(a.lat != "" && s.LatFlashes != a.latFlashes)
	}
	if s.Vert != a.vert || s.VertFlashes != a.vertFlashes {
		a.vertFlash = a.flashFor(a.vert != "" && s.VertFlashes != a.vertFlashes)
	}
	a.latFlashes, a.vertFlashes = s.LatFlashes, s.VertFlashes
	a.ap, a.fd, a.yd, a.cws = s.AP, s.FD, s.YD, s.CWS
	a.lat, a.latArm, a.navSrc, a.navID, a.apr = s.Lat, s.LatArm, s.NavSrc, s.NavID, s.APR
	a.vert, a.vertArm, a.altsArm, a.altArm = s.Vert, s.VertArm, s.AltsArm, s.AltArm
	a.rolRef, a.pitRef, a.vsRef, a.iasRef, a.altRef = s.RolRef, s.PitRef, s.VSRef, s.IASRef, s.AltRef
	a.altsTarget, a.altsVS = s.AltsTarget, s.AltsVS
	a.alert, a.alertLevel = s.Alert, s.AlertLevel
	a.pitBase = a.in.Pitch
}

// flashFor returns when a mode that starts to flash now stops.
func (a *AFCS) flashFor(on bool) time.Time {
	if !on {
		return time.Time{}
	}
	return a.in.Now.Add(a.cfg.FlashFor)
}

// share keeps a GFC's settings in step with the other GFCs on its AP
// system.
type share struct {
	a *AFCS

	// mu is held while settings are sent or loaded, so last always is what
	// the unit gave or was given
	mu      sync.Mutex
	port    bus.Port
	last    Settings // the system's settings
	presses uint64   // the controls worked when last was taken
	have    bool
	ver     avsys.ObjectShare // the shared-state rules (panels/avsys)
}

func (s *share) start(port bus.Port) {
	s.mu.Lock()
	s.port = port
	s.mu.Unlock()
	port.Objects().Watch(ObjSettings, SettingsSchema, s.remote)
}

// tick puts the settings when they changed (call every step). With standby
// another unit flies: only a pilot's action on this one is a change, and
// flownByGFC says that the other is a GFC, whose settings this one shows.
func (s *share) tick(standby, flownByGFC bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, presses := s.a.settings()
	pressed := presses != s.presses
	s.presses = presses
	switch {
	case !s.have:
		// the starting settings are a baseline, not a change: a unit that
		// joins takes the others' settings instead of switching them off
		s.last, s.have = cur, true
	case s.port == nil:
	case cur == s.last:
		if s.ver.Orphaned(s.port, ObjSettings) {
			s.ver.HandOn(s.port, ObjSettings, SettingsSchema, func(relay *avsys.WireVersion) []byte {
				b, _ := json.Marshal(settingsWire{cur, relay})
				return b
			})
		}
	case standby && !pressed && flownByGFC:
		// taken from another type of unit (apshare.go), which the GFC that
		// flies may have taken otherwise: show what that one does
		s.a.LoadSettings(s.last)
	case standby && !pressed:
		s.last = cur // from the unit that flies, which every GFC follows
	default:
		s.put(cur)
	}
}

// put sends cur as a new version. The caller holds mu.
func (s *share) put(cur Settings) {
	s.last = cur
	b, _ := json.Marshal(settingsWire{Settings: cur})
	s.ver.Put(s.port, ObjSettings, SettingsSchema, b)
}

// sameSystem reports whether the panel at a is a flight control system on
// this one's AP system.
func (s *share) sameSystem(port bus.Port, a bus.Addr) bool {
	d := port.Directory()
	other, ok := d.Get(a)
	me, ok2 := d.Get(port.Addr())
	if !ok || !ok2 || !other.HasRole(Role) {
		return false
	}
	prof := cockpit.Current(port)
	return avsys.Number(prof, other, avsys.AP) == avsys.Number(prof, me, avsys.AP)
}

func (s *share) remote(o bus.Object) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.port == nil || !s.sameSystem(s.port, o.Owner) {
		return
	}
	var set settingsWire
	if err := json.Unmarshal(o.Data, &set); err != nil {
		slog.Error("gfc: shared settings", "error", err)
		return
	}
	v := avsys.StateVersion(o, set.Relay)
	if !s.ver.Newer(v) {
		return
	}
	// a key pressed here since the last tick is the later input
	if cur, presses := s.a.settings(); s.have && presses != s.presses && cur != s.last {
		s.presses = presses
		s.put(cur)
	}
	if !s.ver.Adopt(v, o.Owner) {
		return
	}
	s.a.LoadSettings(set.Settings)
	// what we now have is the other unit's: don't send it back
	s.last, s.presses = s.a.settings()
	s.have = true
}
