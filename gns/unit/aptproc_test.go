package unit

import (
	"strings"
	"testing"

	"github.com/irai/fshub/gns/navdb"
)

func TestWPTApproachPageLoads(t *testing.T) {
	u := procUnit(t) // direct to KXMP with the KXMP CIFP excerpt
	u.Hold(KeyCLR)
	u.Turn(RightOuter, 1) // WPT
	u.Turn(RightInner, 3) // APT APPROACH
	if _, title := u.Page(); title != "APT APPROACH" {
		t.Fatalf("page %s", title)
	}
	u.Press(KeyRightPush)
	u.Turn(RightOuter, 1) // approach field
	var p *aptProcPage
	u.mu.Lock()
	p = u.current().(*aptProcPage)
	list := p.list(u)
	u.mu.Unlock()
	if len(list) == 0 {
		t.Fatal("no approaches listed for KXMP")
	}
	// pick RNAV 36 and its WESTT transition
	for i := 0; i < len(list) && list[p.pi].Name != "RNAV 36"; i++ {
		u.Turn(RightInner, 1)
	}
	u.Turn(RightOuter, 1)
	u.mu.Lock()
	tr := p.trans(u)
	u.mu.Unlock()
	for i := 0; i < len(tr) && tr[p.ti] != "WESTT"; i++ {
		u.Turn(RightInner, 1)
	}
	u.Draw()
	u.Press(KeyMENU)
	u.Press(KeyENT) // Load into Active FPL?
	ref := u.Nav.Plan().Procedure(navdb.Approach)
	if ref == nil || ref.Proc.Name != "RNAV 36" || ref.Trans != "WESTT" {
		t.Fatalf("loaded %+v (msgs %v)", ref, u.msgs)
	}
	if !strings.Contains(strings.Join(u.msgs, "|"), "RNAV 36 loaded") {
		t.Fatalf("messages %v", u.msgs)
	}
}

func TestAirportSearchByNameAndCity(t *testing.T) {
	u := newTestUnit(t)
	u.Turn(RightOuter, 1) // WPT, APT INFO
	u.Press(KeyRightPush)
	u.Turn(RightOuter, 1) // facility name
	// spell "CAN" -> CANBERRA (YSCB); the first click opens the field
	u.Turn(RightInner, 1)
	for i, ch := range "CAN" {
		if i > 0 {
			u.Turn(RightOuter, 1)
		}
		u.Turn(RightInner, int(ch-'A')+1)
	}
	u.mu.Lock()
	got := u.wptSel[navdb.Airport]
	u.mu.Unlock()
	if got == nil || got.Ident != "YSCB" {
		t.Fatalf("name search CAN -> %v", got)
	}
	u.Press(KeyENT)
	u.Draw()
	// city field: "WOL" -> WOLLONGONG (YWOL)
	u.Turn(RightOuter, 1)
	u.Turn(RightInner, 1) // opens the field
	for i, ch := range "WOL" {
		if i > 0 {
			u.Turn(RightOuter, 1)
		}
		u.Turn(RightInner, int(ch-'A')+1)
	}
	u.mu.Lock()
	got = u.wptSel[navdb.Airport]
	u.mu.Unlock()
	if got == nil || got.Ident != "YWOL" {
		t.Fatalf("city search WOL -> %v", got)
	}
	if hits := u.DB.FindByCity("SYD", 5, navdb.Airport); len(hits) != 2 {
		t.Fatalf("FindByCity SYD = %d", len(hits))
	}
}
