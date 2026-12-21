package g1000

import "testing"

// A selected altitude is flown on the altimeter but drawn over terrain at
// true heights: an aircraft level at it is on the line.
func TestTrueAlt(t *testing.T) {
	var st state
	st.airOK = true
	st.gps.AltFt, st.air.AltIndFt = 5420, 5000
	if got := st.trueAlt(5000); got != 5420 {
		t.Errorf("level at the selected altitude: drawn at %.0f ft, the aircraft at 5420", got)
	}
	st.airOK = false
	if got := st.trueAlt(5000); got != 5000 {
		t.Errorf("no air data: %.0f, want the selected 5000", got)
	}
}
