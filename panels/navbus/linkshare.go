package navbus

import (
	"encoding/json"
	"log/slog"
	"sync"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/link"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
)

// Simulator output settings of a GPS system. The gateway couples the
// simulator to one navigator of GPS 1 (panels/sim Coupler), with that
// navigator's sim output mode and HSI course setting. So the simulator gets
// the same whichever unit it is, the navigators of one GPS system share
// these settings: each owns them as the object "gps.link", puts it when
// they change on its setup page, and loads a newer one from a unit on the
// same GPS system, with the rules of the shared flight plan (Lamport
// versions, the start-up settings never sent). The rest of the guidance
// (OBS, SUSP, parallel track, CDI scale) travels in the plan itself
// (gns/nav SharedPlan), and the CDI's GPS/VLOC choice is HSI 1's nav
// source (NAV_SOURCE_SELECT, kept in the cockpit profile).

// Object name and schema of the shared simulator output settings.
const (
	ObjLink    = "gps.link"
	LinkSchema = 1
)

// Linker is a navigator unit with simulator output settings (gtn/unit,
// gns/unit).
type Linker interface {
	LinkSettings() link.Settings
	LoadLinkSettings(link.Settings)
}

// linkWire is ObjLink as sent.
type linkWire struct {
	link.Settings
	Relay *avsys.WireVersion `json:"relay,omitempty"` // avsys.ObjectShare.HandOn
}

// LinkShare keeps a navigator's simulator output settings in step with the
// other navigators on its GPS system.
type LinkShare struct {
	U Linker

	mu   sync.Mutex
	port bus.Port
	last link.Settings
	have bool
	ver  avsys.ObjectShare // the shared-state rules (panels/avsys)
}

// Start connects to the bus (call from the panel's Run).
func (s *LinkShare) Start(port bus.Port) {
	s.mu.Lock()
	s.port = port
	s.mu.Unlock()
	port.Objects().Watch(ObjLink, LinkSchema, s.remote)
}

// Tick puts the settings when they changed (call every update).
func (s *LinkShare) Tick() {
	cur := s.U.LinkSettings()
	s.mu.Lock()
	port := s.port
	if !s.have {
		// the start-up settings are a baseline, not a change: a unit that
		// joins takes the system's settings
		s.last, s.have = cur, true
		s.mu.Unlock()
		return
	}
	if port == nil || cur == s.last {
		s.mu.Unlock()
		if port != nil && s.ver.Orphaned(port, ObjLink) {
			s.ver.HandOn(port, ObjLink, LinkSchema, func(relay *avsys.WireVersion) []byte {
				b, _ := json.Marshal(linkWire{cur, relay})
				return b
			})
		}
		return
	}
	s.last = cur
	s.mu.Unlock()
	b, _ := json.Marshal(cur)
	s.ver.Put(port, ObjLink, LinkSchema, b)
}

// sameSystem reports whether the panel at a is a navigator on this one's
// GPS system.
func (s *LinkShare) sameSystem(port bus.Port, a bus.Addr) bool {
	d := port.Directory()
	other, ok := d.Get(a)
	me, ok2 := d.Get(port.Addr())
	if !ok || !ok2 || !other.HasRole(RoleNavSource) || !me.HasRole(RoleNavSource) {
		return false
	}
	prof := cockpit.Current(port)
	return avsys.Number(prof, other, avsys.GPS) == avsys.Number(prof, me, avsys.GPS)
}

func (s *LinkShare) remote(o bus.Object) {
	s.mu.Lock()
	port := s.port
	s.mu.Unlock()
	if port == nil || !s.sameSystem(port, o.Owner) {
		return
	}
	var set linkWire
	if err := json.Unmarshal(o.Data, &set); err != nil {
		slog.Error("navbus: shared sim output settings", "error", err)
		return
	}
	if !set.Valid() || !s.ver.Adopt(avsys.StateVersion(o, set.Relay), o.Owner) {
		return
	}
	s.U.LoadLinkSettings(set.Settings)
	// what we now have is the other unit's: don't send it back
	now := s.U.LinkSettings()
	s.mu.Lock()
	s.last, s.have = now, true
	s.mu.Unlock()
}
