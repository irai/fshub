package unit

import (
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
)

// TestGNCUnits: statute miles, true courses, a user variation, Fahrenheit
// and fuel labels (PG 2-58).
func TestGNCUnits(t *testing.T) {
	u := newGNC(t)
	u.Nav.DirectTo(u.DB.Find("YSSY", geo.LatLon{})[0])
	flyGNC(u, 120, 3000)
	dis, du := fDIS.value(u)
	gs, gu := fGS.value(u)
	if du != "NM" || gu != "KT" || gs != "120" {
		t.Fatalf("defaults: %s %s, %s %s", dis, du, gs, gu)
	}
	u.units.dist = distSM
	dis2, du2 := fDIS.value(u)
	gs2, gu2 := fGS.value(u)
	if du2 != "SM" || gu2 != "MPH" || gs2 != "138" {
		t.Fatalf("statute: %s %s, %s %s", dis2, du2, gs2, gu2)
	}
	if want := geo.FormatNM(u.sol.DISNM * nmToSM); dis2 != want {
		t.Fatalf("distance %s SM, want %s", dis2, want)
	}
	if n, un := u.mapRangeLabel(5); n != "5.8" || un != "SM" {
		t.Fatalf("map range %s%s", n, un)
	}
	// NAV angle: the track is 284° true with 12.5° E variation
	trk, tu := fTRK.value(u)
	if trk != "272" || tu != "°" { // 271.5 rounds to 272
		t.Fatalf("magnetic track %s%s", trk, tu)
	}
	u.units.nav = navTrue
	if trk, tu := fTRK.value(u); trk != "284" || tu != "°T" {
		t.Fatalf("true track %s%s", trk, tu)
	}
	u.units.nav, u.units.userVar = navUser, 10
	if trk, tu := fTRK.value(u); trk != "274" || tu != "°U" {
		t.Fatalf("user track %s%s", trk, tu)
	}
	// temperature and fuel
	u.units.temp = tempF
	if v := u.toTemp(15); v != 59 {
		t.Fatalf("15 °C is %v °F", v)
	}
	if v := u.fromTemp(59); v != 15 {
		t.Fatalf("59 °F is %v °C", v)
	}
	u.units.fuel = fuelLb
	if u.fuelU() != "LB" || u.fuelFlowU() != "LB/HR" {
		t.Fatalf("fuel labels %s %s", u.fuelU(), u.fuelFlowU())
	}
	u.Press(KeyHome)
	tapGNCTile(t, u, "System")
	tapGNCTile(t, u, "Units")
	if u.Page() != "Units" {
		t.Fatalf("opened %q", u.Page())
	}
	shot(t, u, "gnc-units")
	u.Press(KeyHome)
	tapGNCTile(t, u, "Map")
	shot(t, u, "gnc-map-sm-true")
}

// TestGNCAirspaceAlerts: a group turned off gives no message; the altitude
// buffer widens the limits (PG 2-57).
func TestGNCAirspaceAlerts(t *testing.T) {
	as, err := airspace.LoadFile("../../gns/airspace/testdata/sample.txt")
	if err != nil {
		t.Fatal(err)
	}
	// inside TEST CTR (a Class D group, SFC-2500 ft) at 2600 ft: inside only
	// with the buffer
	at := func(u *Unit, alt float64) {
		u.nearestAt = time.Time{}
		u.Update(nav.State{Valid: true, Pos: geo.LatLon{Lat: -34.0833, Lon: 150.9167}, GSKt: 100, TrackTrue: 90, MagVar: 12.5, AltFt: alt, Time: time.Now().UTC()})
	}
	msg := func(u *Unit) bool {
		for _, m := range u.msgs {
			if strings.Contains(m, "Inside Airspace: TEST CTR") {
				return true
			}
		}
		return false
	}
	u := newGNC(t)
	u.SetAirspace(as)
	at(u, 2600)
	if !msg(u) {
		t.Fatalf("no alert with the 200 ft buffer: %v", u.msgs)
	}
	u = newGNC(t)
	u.SetAirspace(as)
	u.gnc.airBuffer = 0
	at(u, 2600)
	if msg(u) {
		t.Fatal("alert above the ceiling with no buffer")
	}
	u = newGNC(t)
	u.SetAirspace(as)
	u.gnc.airAlert[gncAlertD] = false
	at(u, 1500)
	if msg(u) {
		t.Fatal("alert with Class D off")
	}
	tapGNCTile(t, u, "System")
	tapGNCTile(t, u, "Airspace\nAlerts")
	shot(t, u, "gnc-air-alerts")
	if g := gncAlertGroup(airspace.ClassProhibited); g != -1 {
		t.Fatalf("prohibited is in group %d", g)
	}
}
