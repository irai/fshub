package xplane

import (
	"testing"

	"github.com/irai/fshub/fs"
)

// A failure dataref read back over RREF shows as active at 6 and clears
// otherwise; non-failure ids are left alone.
func TestFailureDatarefs(t *testing.T) {
	h := &XPlane12{}
	if !h.failureValue(varFailEngine[1].id, failNow) || !h.failureValue(varFailPitot.id, failNow) {
		t.Fatal("failure datarefs not recognised")
	}
	if h.failureValue(varOnGround.id, 1) {
		t.Fatal("a non-failure dataref taken as a failure")
	}
	got := h.ActiveFailures()
	if len(got) != 2 || got[0] != (fs.FailureKey{Name: fs.FailEngine, Index: 2}) || got[1] != (fs.FailureKey{Name: fs.FailPitot}) {
		t.Fatalf("active %v", got)
	}
	h.failureValue(varFailPitot.id, failWorking)
	if got := h.ActiveFailures(); len(got) != 1 {
		t.Fatalf("active %v after the pitot cleared", got)
	}
	if _, err := failureRef(fs.FailureKey{Name: fs.FailEngine, Index: 5}); err == nil {
		t.Error("engine 5 accepted")
	}
}
