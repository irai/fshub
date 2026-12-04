package navpanel

import (
	"testing"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/avsys"
)

// A GTN on another XPDR system than the simulator's shows its own system,
// never the simulator's transponder: the systems are independent.
func TestXpdrShown(t *testing.T) {
	sim := &labels.XpdrRec{Code: "4321", State: fs.TransponderStateAlt}
	for _, c := range []struct {
		name       string
		x          avsys.Xpdr
		managed    bool
		system     int
		rb         *labels.XpdrRec
		code, mode string
		ok         bool
	}{
		{"XPDR 1 follows its system", avsys.Xpdr{Code: 1200, Mode: fs.TransponderStateOn}, true, 1, sim, "1200", "ON", true},
		{"XPDR 1 before the read-back", avsys.Xpdr{}, true, 1, sim, "4321", "ALT", true},
		{"XPDR 1 with nothing yet", avsys.Xpdr{}, true, 1, nil, "", "", false},
		{"XPDR 2 untouched", avsys.Xpdr{}, true, 2, sim, "0000", "STBY", true},
		{"XPDR 2 code set, mode never", avsys.Xpdr{Code: 7000}, true, 2, sim, "7000", "STBY", true},
		{"XPDR 2 set", avsys.Xpdr{Code: 377, Mode: fs.TransponderStateAlt}, true, 2, sim, "0377", "ALT", true},
		{"no systems on the gateway", avsys.Xpdr{}, false, 0, sim, "4321", "ALT", true},
	} {
		code, mode, ok := xpdrShown(c.x, c.managed, c.system, c.rb)
		if code != c.code || mode != c.mode || ok != c.ok {
			t.Errorf("%s: got %q %q %v, want %q %q %v", c.name, code, mode, ok, c.code, c.mode, c.ok)
		}
	}
}
