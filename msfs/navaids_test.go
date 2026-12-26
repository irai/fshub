package msfs

import (
	"testing"

	"github.com/irai/fshub/simconnect"
)

// The localizers in the simulator's VOR list are not VORs.
func TestVORType(t *testing.T) {
	const nav, loc, gs, dme = simconnect.VOR_LIST_HAS_NAV_SIGNAL, simconnect.VOR_LIST_HAS_LOCALIZER,
		simconnect.VOR_LIST_HAS_GLIDE_SLOPE, simconnect.VOR_LIST_HAS_DME
	for flags, want := range map[uint32]string{nav: "VOR", nav | dme: "VOR-DME", dme: "DME", 0: "VOR",
		loc: "", nav | loc: "", nav | loc | gs | dme: "", loc | dme: ""} {
		if got := vorType(flags); got != want {
			t.Errorf("flags %#x: %q, want %q", flags, got, want)
		}
	}
}
