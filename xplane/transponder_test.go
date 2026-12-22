package xplane

import (
	"testing"

	"github.com/irai/fshub/fs"
)

// X-Plane reports the squawk as its digits in decimal: 6543 is 6543. It was
// converted to octal, so panels showed 14617 (user report 2026-12-22, read
// from X-Plane 12.4.4). Small codes keep their leading zeros.
func TestTransponderReadback(t *testing.T) {
	for code, want := range map[int]string{6543: "6543", 1200: "1200", 7777: "7777", 452: "0452", 0: "0000", -1: "0000"} {
		if got := formatTransponderCode(code); got != want {
			t.Errorf("code %d reads %q, want %q", code, got, want)
		}
	}
	// the modes fshub sets read back as themselves
	for mode, want := range map[int]string{0: fs.TransponderStateOff, 1: fs.TransponderStateStby, 2: fs.TransponderStateOn,
		3: fs.TransponderStateAlt, 4: fs.TransponderStateTst} {
		if got := xplaneTransponderMode(mode); got != want {
			t.Errorf("mode %d reads %q, want %q", mode, got, want)
		}
	}
}
