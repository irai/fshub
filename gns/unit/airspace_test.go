package unit

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

func airspaceUnit(t *testing.T) *Unit {
	t.Helper()
	s, err := airspace.LoadFile("../airspace/testdata/sample.txt")
	if err != nil {
		t.Fatal(err)
	}
	u := New(navdb.Demo())
	u.SetAirspace(s)
	return u
}

// fly moves south towards the TEST CTR north edge (34Â°00'S) from distNM
// north of it, at 120 kt and 1500 ft, one Update per 0.6 NM.
func flyAirspace(u *Unit, fromNM, toNM float64) {
	edge := geo.LatLon{Lat: -34, Lon: 150.92}
	for d := fromNM; d >= toNM; d -= 0.6 {
		u.Update(nav.State{Valid: true, Pos: geo.Destination(edge, 0, d), GSKt: 120, TrackTrue: 180, MagVar: 12.8, AltFt: 1500,
			Time: time.Unix(0, 0).UTC()})
	}
}

func messages(u *Unit) string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return strings.Join(u.msgs, "|")
}

func TestAirspaceAlertsDefaultOff(t *testing.T) {
	u := airspaceUnit(t)
	flyAirspace(u, 12, -1)
	if m := messages(u); strings.Contains(m, "irspace") {
		t.Fatalf("airspace messages with alarms off: %q", m)
	}
	u.mu.Lock()
	n := len(u.airAlerts)
	u.mu.Unlock()
	if n == 0 {
		t.Fatal("NRST AIRSPACE list should fill even with alarms off")
	}
}

func TestAirspaceAlertMessages(t *testing.T) {
	u := airspaceUnit(t)
	// Setup 1: cursor on, large knob to the CLASS D alarm, small knob On
	u.Turn(RightOuter, 2) // AUX
	u.Turn(RightInner, 2) // Setup 1
	if _, title := u.Page(); title != "SETUP 1" {
		t.Fatalf("on %q", title)
	}
	u.Press(KeyRightPush)
	u.Turn(RightOuter, setupFieldAirAlarm+int(airspace.AlarmClassD))
	u.Turn(RightInner, 1)
	u.Draw()
	u.mu.Lock()
	on, buf := u.setup.airAlarm[airspace.AlarmClassD], u.setup.airBufferFt
	u.mu.Unlock()
	if !on || buf != 200 {
		t.Fatalf("class D alarm %v, buffer %v", on, buf)
	}

	flyAirspace(u, 12, 2.5)
	if m := messages(u); m != "Airspace ahead -- less than 10 minutes" {
		t.Fatalf("12 -> 2.5 NM: %q", m)
	}
	flyAirspace(u, 1.9, 0.1)
	flyAirspace(u, -0.5, -3)
	want := "Airspace ahead -- less than 10 minutes|Airspace near and ahead|Inside Airspace"
	if m := messages(u); m != want {
		t.Fatalf("messages %q, want %q", m, want)
	}
}

// Guide: the airspace messages are disabled within 30 NM of an arrival
// airport when an approach is loaded; the NRST list still fills.
func TestAirspaceMessagesQuietNearApproachAirport(t *testing.T) {
	u := airspaceUnit(t)
	u.mu.Lock()
	for g := range u.setup.airAlarm {
		u.setup.airAlarm[g] = true
	}
	apt := &navdb.Waypoint{Ident: "XAPT", Kind: navdb.Airport, Pos: geo.LatLon{Lat: -34.1, Lon: 150.92}}
	fix := func(id string, lat float64) *navdb.Waypoint {
		return &navdb.Waypoint{Ident: id, Kind: navdb.Intersection, Pos: geo.LatLon{Lat: lat, Lon: 150.92}}
	}
	appr := &navdb.Procedure{Kind: navdb.Approach, Airport: apt, Ident: "R18", Name: "RNAV 18", RouteType: 'R',
		Common: []navdb.Leg{
			{Type: "IF", Fix: fix("FAFX", -34.0), FixIdent: "FAFX", Desc: "   F"},
			{Type: "TF", Fix: fix("RW18", -34.09), FixIdent: "RW18", Desc: "   M"},
		}}
	if err := u.Nav.LoadProcedure(nav.ProcRef{Proc: appr}); err != nil {
		t.Fatal(err)
	}
	u.mu.Unlock()
	flyAirspace(u, 12, -3)
	if m := messages(u); strings.Contains(m, "irspace") {
		t.Fatalf("airspace messages near the approach airport: %q", m)
	}
	u.mu.Lock()
	n := len(u.airAlerts)
	u.mu.Unlock()
	if n == 0 {
		t.Fatal("NRST AIRSPACE list empty")
	}
}

// Guide: pointer inside an airspace, ENT, "Review Airspace?", ENT shows the
// airspace information; ENT again returns to the map.
func TestReviewAirspaceFromMapPointer(t *testing.T) {
	u := airspaceUnit(t)
	u.startup = startupDone
	u.Update(nav.State{Valid: true, Pos: geo.LatLon{Lat: -33.9, Lon: 150.92}, GSKt: 0, MagVar: 12.8, AltFt: 1500, Time: time.Unix(0, 0).UTC()})
	u.mu.Lock()
	u.overlay, u.grp, u.pageIdx[GroupNAV] = nil, GroupNAV, 1 // Map page
	mp := u.current().(*mapPage)
	u.cursor = mp.cursorOn(u)
	mp.ptr = geo.LatLon{Lat: -34.05, Lon: 150.92} // inside TEST CTR
	u.mu.Unlock()
	u.Press(KeyENT)
	u.mu.Lock()
	if u.menu == nil || u.menu.items[0].label != "Review Airspace?" {
		u.mu.Unlock()
		t.Fatal("no Review Airspace? menu")
	}
	u.mu.Unlock()
	u.Press(KeyENT)
	u.mu.Lock()
	rp, ok := u.overlay.(*reviewAirspacePage)
	name := ""
	if ok {
		name = rp.n.detail.Name
	}
	u.mu.Unlock()
	if !ok || !strings.Contains(name, "TEST CTR") {
		t.Fatalf("airspace info overlay %T %q", u.overlay, name)
	}
	u.Draw()
	for i := 0; i < 3 && u.overlay != nil; i++ { // to Done?, ENT
		u.Turn(RightOuter, 1)
		u.Press(KeyENT)
	}
	if u.overlay != nil {
		t.Fatal("Done? did not return to the map")
	}
}

func TestNearestAirspacePage(t *testing.T) {
	u := airspaceUnit(t)
	flyAirspace(u, 6, 6)
	u.Turn(RightOuter, 3) // NRST
	u.Turn(RightInner, 5) // the last NRST page
	if _, title := u.Page(); title != "NRST AIRSPACE" {
		t.Fatalf("on %q", title)
	}
	u.Draw()
	u.mu.Lock()
	l := u.airAlerts
	u.mu.Unlock()
	if len(l) == 0 || l[0].A.Name != "TEST CTR" || l[0].Status != airspace.StatusAhead {
		t.Fatalf("alerts %+v", l)
	}
	if s := statusText(l[0]); s != "Ahead 03:00" && s != "Ahead 02:59" { // 6 NM at 120 kt
		t.Fatalf("status text %q", s)
	}
	u.Press(KeyRightPush)
	u.Press(KeyENT) // Airspace Information
	u.Draw()
	var p *nearestAirspacePage
	for _, pg := range u.groups[GroupNRST] {
		if a, ok := pg.(*nearestAirspacePage); ok {
			p = a
		}
	}
	if p.detail == nil || p.detail.Name != "TEST CTR" {
		t.Fatal("detail not shown")
	}
	u.Press(KeyENT) // frequency to COM standby
	if u.Radio.ComStandby != 120500 {
		t.Fatalf("COM standby %d", u.Radio.ComStandby)
	}
	u.Turn(RightOuter, 1)
	u.Press(KeyENT) // Done?
	if p.detail != nil {
		t.Fatal("Done? did not return to the list")
	}
}

func countColour(u *Unit, col color.RGBA) int {
	img := u.Draw()
	n := 0
	for y := gpsRect.Min.Y; y < gpsRect.Max.Y; y++ {
		for x := gpsRect.Min.X; x < gpsRect.Max.X; x++ {
			if img.RGBAAt(x, y) == col {
				n++
			}
		}
	}
	return n
}

func TestMapDrawsAirspace(t *testing.T) {
	u := airspaceUnit(t)
	// 8 NM south of the R100 circle centre: its southern edge is 3 NM north
	centre := geo.LatLon{Lat: -(33 + 40.0/60), Lon: 150 + 40.0/60}
	u.Update(nav.State{Valid: true, Pos: geo.Destination(centre, 180, 8), GSKt: 0, MagVar: 12.8, AltFt: 1000})
	u.mu.Lock()
	u.mapRange = 13 // 20 NM
	u.mu.Unlock()
	if n := countColour(u, gfx.Red); n < 50 {
		t.Fatalf("restricted boundary: %d red pixels", n)
	}
	// Default NAV map (declutter 1) still shows restricted airspace
	u.Hold(KeyCLR)
	if n := countColour(u, gfx.Red); n == 0 {
		t.Fatal("no airspace on the Default NAV map")
	}
	// Map declutter level 2 removes airspace
	u.Turn(RightInner, 1)
	u.Press(KeyCLR)
	u.Press(KeyCLR)
	if n := countColour(u, gfx.Red); n != 0 {
		t.Fatalf("declutter -2: %d red pixels", n)
	}
}

func TestSegVisible(t *testing.T) {
	r := image.Rect(0, 0, 100, 100)
	if segVisible(image.Pt(-10, 5), image.Pt(-20, 50), r) || !segVisible(image.Pt(-10, 50), image.Pt(200, 50), r) ||
		segVisible(image.Pt(0, 0), image.Pt(9000, 0), r) {
		t.Fatal("segVisible")
	}
}
