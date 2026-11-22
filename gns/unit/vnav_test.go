package unit

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

func TestVNAVProfile(t *testing.T) {
	u := New(navdb.Demo())
	ywol := u.DB.Find("YWOL", geo.LatLon{})[0]
	// 30 NM north of YWOL at 120 kt and 5500 ft, direct to YWOL
	start := geo.Destination(ywol.Pos, 0, 30)
	st := nav.State{Valid: true, Pos: start, GSKt: 120, TrackTrue: 180, MagVar: 12.8, AltFt: 5500, Time: time.Unix(0, 0).UTC()}
	u.Update(st)
	u.mu.Lock()
	u.Nav.DirectTo(ywol)
	u.mu.Unlock()
	u.Update(st)

	// VNAV: 1500 ft above YWOL (elev 31 ft), 5 NM before it, -500 fpm
	u.Press(KeyVNAV)
	u.Press(KeyRightPush)
	u.Turn(RightInner, 15) // 1500 ft
	u.Turn(RightOuter, 1)
	u.Turn(RightInner, 1) // Above Wpt
	u.Turn(RightOuter, 1)
	u.Turn(RightInner, 5) // 5.0 NM
	u.Turn(RightOuter, 3) // profile
	u.Turn(RightInner, -2)

	u.mu.Lock()
	v := u.vnav
	s := u.vnavCompute()
	u.mu.Unlock()
	if v.targetFt != 1500 || !v.aboveWpt || v.offsetNM != 5 || v.after || v.profileFm != -500 {
		t.Fatalf("settings %+v", v)
	}
	// 25 NM to the target point at 120 kt = 12.5 min; 5500 -> 1531 ft
	if math.Abs(s.distNM-25) > 0.1 || math.Abs(s.targetMSL-1531) > 0.5 {
		t.Fatalf("dist %.2f target %.0f", s.distNM, s.targetMSL)
	}
	if math.Abs(s.vsrFpm-(-3969.0/12.5)) > 3 {
		t.Fatalf("VSR %.0f", s.vsrFpm)
	}
	// descent of 3969 ft at 500 fpm = 7.94 min = 15.9 NM; starts 9.1 NM from now = 4.6 min
	if math.Abs(s.toDescent.Minutes()-(25-3969.0/500/60*120)/2) > 0.1 {
		t.Fatalf("time to descent %v", s.toDescent)
	}

	// messages are off by default; turn on via MENU and fly to 1 minute before
	u.Press(KeyMENU)
	u.Press(KeyENT)
	st.Pos = geo.Destination(ywol.Pos, 0, 5+15.88+1.9)
	u.Update(st)
	u.mu.Lock()
	msgs := strings.Join(u.msgs, "|")
	u.mu.Unlock()
	if !strings.Contains(msgs, "Approaching VNAV profile") {
		t.Fatalf("messages %q", msgs)
	}

	// Default NAV VSR field shows the required rate
	u.mu.Lock()
	val := u.itemValue(itemVSR)
	u.mu.Unlock()
	if !strings.HasSuffix(val, "fpm") || !strings.HasPrefix(val, "-") {
		t.Fatalf("VSR field %q", val)
	}
}
