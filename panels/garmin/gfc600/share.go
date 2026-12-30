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
// way everywhere, as for flight plans (panels/navbus crossfill). No GFC
// leads.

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
}

// Settings returns the current settings.
func (a *AFCS) Settings() Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return Settings{AP: a.ap, FD: a.fd, YD: a.yd, CWS: a.cws, Lat: a.lat, LatArm: a.latArm, NavSrc: a.navSrc, NavID: a.navID,
		APR: a.apr, Vert: a.vert, VertArm: a.vertArm, AltsArm: a.altsArm, AltArm: a.altArm, RolRef: a.rolRef, PitRef: a.pitRef,
		VSRef: a.vsRef, IASRef: a.iasRef, AltRef: a.altRef, AltsTarget: a.altsTarget, AltsVS: a.altsVS,
		Alert: a.alert, AlertLevel: a.alertLevel}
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
	a.ap, a.fd, a.yd, a.cws = s.AP, s.FD, s.YD, s.CWS
	a.lat, a.latArm, a.navSrc, a.navID, a.apr = s.Lat, s.LatArm, s.NavSrc, s.NavID, s.APR
	a.vert, a.vertArm, a.altsArm, a.altArm = s.Vert, s.VertArm, s.AltsArm, s.AltArm
	a.rolRef, a.pitRef, a.vsRef, a.iasRef, a.altRef = s.RolRef, s.PitRef, s.VSRef, s.IASRef, s.AltRef
	a.altsTarget, a.altsVS = s.AltsTarget, s.AltsVS
	a.alert, a.alertLevel = s.Alert, s.AlertLevel
	a.pitBase = a.in.Pitch
}

// share keeps a GFC's settings in step with the other GFCs on its AP
// system.
type share struct {
	a *AFCS

	mu   sync.Mutex
	port bus.Port
	last Settings
	have bool
	from bus.Addr          // whose settings these are, 0 for this unit's own
	ver  avsys.ObjectShare // the shared-state rules (panels/avsys)
}

func (s *share) start(port bus.Port) {
	s.mu.Lock()
	s.port = port
	s.mu.Unlock()
	port.Objects().Watch(ObjSettings, SettingsSchema, s.remote)
}

// tick puts the settings when they changed (call every step).
func (s *share) tick() {
	cur := s.a.Settings()
	s.mu.Lock()
	port := s.port
	if !s.have {
		// the starting settings are a baseline, not a change: a unit that
		// joins takes the others' settings instead of switching them off
		s.last, s.have = cur, true
		s.mu.Unlock()
		return
	}
	if port == nil || cur == s.last && !s.orphaned(port) {
		s.mu.Unlock()
		return
	}
	s.last, s.from = cur, 0
	s.mu.Unlock()
	b, _ := json.Marshal(cur)
	s.ver.Put(port, ObjSettings, SettingsSchema, b)
}

// orphaned reports that the settings are those of a unit that has gone,
// and this unit flies in its place. It then puts them as its own: a unit
// that joins finds them nowhere else. The caller holds mu.
func (s *share) orphaned(port bus.Port) bool {
	if s.from == 0 {
		return false
	}
	if _, ok := port.Directory().Get(s.from); ok {
		return false
	}
	a, ok := avsys.ActiveUnit(port, avsys.AP, avsys.NumberOf(cockpit.Current(port), port.Descriptor().Name(), avsys.AP))
	return ok && a == port.Addr()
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
	port := s.port
	s.mu.Unlock()
	if port == nil || !s.ver.Newer(o.Version) || !s.sameSystem(port, o.Owner) {
		return
	}
	var set Settings
	if err := json.Unmarshal(o.Data, &set); err != nil {
		slog.Error("gfc: shared settings", "error", err)
		return
	}
	if !s.ver.Adopt(o.Version) {
		return
	}
	s.a.LoadSettings(set)
	// what we now have is the other unit's: don't send it back
	now := s.a.Settings()
	s.mu.Lock()
	s.last, s.have, s.from = now, true, o.Owner
	s.mu.Unlock()
}
