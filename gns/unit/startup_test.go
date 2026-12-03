package unit

import (
	"testing"

	"github.com/irai/fshub/gns/navdb"
)

func TestPowerUpSequence(t *testing.T) {
	u := newTestUnit(t)
	u.PowerOn()
	if !u.Starting() {
		t.Fatal("not starting")
	}
	u.Turn(RightOuter, 1)
	u.Hold(KeyCLR)
	u.Press(KeyDirect)
	u.Draw()
	if !u.Starting() {
		t.Fatal("non-ENT input ended start-up")
	}
	u.Turn(LeftInner, 1) // radios still tune
	if u.Radios().ComStandby == 136975 {
		t.Fatal("radio did not tune during start-up")
	}
	// the database page shows the cycle of the data loaded (X-Plane's
	// 2406 here) with its effective and expiry dates
	u.DB.SetVersion(navdb.Version{Region: "X-Plane", Cycle: navdb.Cycle{Year: 2024, N: 6}})
	saveShot(t, u, "startup-database")
	u.Press(KeyENT) // database page
	if !u.Starting() {
		t.Fatal("ended after database page")
	}
	u.Draw()
	u.Press(KeyENT) // self-test OK?
	if u.Starting() {
		t.Fatal("still starting after self-test")
	}
	if g, p := u.Page(); g != "NAV" || p != "MAP" {
		t.Fatalf("after power-up %s %s, want NAV MAP", g, p)
	}
}
