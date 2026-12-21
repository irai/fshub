package xplane

import (
	"log/slog"
	"strings"
	"sync"

	"github.com/irai/fshub/fs"
)

// Demand (fs.DemandSetter). Each dataref fshub asks for has its own rate;
// a group nobody uses drops to once a second. Re-sending RREF with the same
// index changes its rate in place. No group stops completely, because
// silence is how fshub notices X-Plane has quit.

type xpDemand struct {
	mu  sync.Mutex
	low map[string]bool // group asked for at 1 Hz
}

// groupOf is the data group of a dataref, or "" for datarefs that always
// keep their rate.
func groupOf(name string) string {
	switch {
	case coreNames[name]:
		return fs.GroupCore
	case audioRefs[name]:
		return fs.GroupAudio
	case strings.Contains(name, "/engine/"), strings.Contains(name, "/engines/"), strings.HasPrefix(name, "sim/cockpit/misc/vacuum"):
		return fs.GroupEngine
	case strings.Contains(name, "/gear/"), strings.Contains(name, "/acf_gear_"):
		return fs.GroupGear
	case strings.Contains(name, "/autopilot/"):
		return fs.GroupAutopilot
	case strings.Contains(name, "frequency_hz"), strings.Contains(name, "transponder_"):
		return fs.GroupRadio
	case strings.Contains(name, "/radios/"), strings.HasPrefix(name, "sim/cockpit/switches/HSI_selector"):
		return fs.GroupNavigation
	}
	return ""
}

// freqOf is the rate to ask for a dataref at.
func (h *XPlane12) freqOf(d dataRef) int32 {
	h.demand.mu.Lock()
	defer h.demand.mu.Unlock()
	if g := groupOf(d.name); g != "" && h.demand.low[g] && d.freq > 1 {
		return 1
	}
	return d.freq
}

// SetDemand implements fs.DemandSetter.
func (h *XPlane12) SetDemand(group string, hz float64) {
	low := hz <= 1
	h.demand.mu.Lock()
	if h.demand.low == nil {
		h.demand.low = map[string]bool{}
	}
	if h.demand.low[group] == low {
		h.demand.mu.Unlock()
		return
	}
	h.demand.low[group] = low
	h.demand.mu.Unlock()
	if h.conn == nil {
		return
	}
	for _, d := range aircraftDataRefs {
		if groupOf(d.name) != group {
			continue
		}
		if err := h.sendRREF(h.freqOf(d), d.id, d.name); err != nil {
			slog.Debug("xplane: dataref rate", "dataref", d.name, "error", err)
		}
	}
}
