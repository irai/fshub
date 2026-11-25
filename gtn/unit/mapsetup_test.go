package unit

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

func TestMapShownRules(t *testing.T) {
	u := New(navdb.New())
	// the ranges the cases were written for, heliports off
	u.mapSet.rng = [mfCount]float64{50, 4, 7.5, 50, 25}
	u.mapSet.heliports = false
	apt := func(sub string) *navdb.Waypoint { return &navdb.Waypoint{Kind: navdb.Airport, SubType: sub} }
	large, small, heli := apt("large_airport"), apt("small_airport"), apt("heliport")
	vor := &navdb.Waypoint{Kind: navdb.VOR}
	cases := []struct {
		name   string
		w      *navdb.Waypoint
		ring   float64
		detail int
		want   bool
	}{
		{"large at 50", large, 50, 0, true},
		{"large beyond the airport range", large, 75, 0, false},
		{"small at 10", small, 10, 0, true},
		{"small at 25 (over a third of 50)", small, 25, 0, false},
		{"heliport, off by default", heli, 2.5, 0, false},
		{"closed", apt("closed"), 1, 0, false},
		{"small at detail 1", small, 5, 1, false},
		{"large at detail 2", large, 5, 2, true},
		{"VOR at detail 1", vor, 10, 1, true},
		{"VOR at detail 2", vor, 10, 2, false},
		{"large at detail 3", large, 5, 3, false},
	}
	for _, c := range cases {
		u.mapSet.detail = c.detail
		if got := u.shown(c.w, c.ring); got != c.want {
			t.Errorf("%s: shown %v, want %v", c.name, got, c.want)
		}
	}
	u.mapSet.detail = 0
	u.mapSet.heliports = true
	if !u.shown(heli, 2.5) {
		t.Error("heliport with Heliports on")
	}
}

// A cluster of 30 small airports within half a mile, plus a large one:
// the map shows the large airport and only labels that do not overlap.
func TestMapDeclutterLabels(t *testing.T) {
	db := navdb.New()
	c0 := geo.LatLon{Lat: -34, Lon: 151}
	big := &navdb.Waypoint{Ident: "YBIG", Kind: navdb.Airport, SubType: "large_airport", Pos: c0, MagVar: math.NaN()}
	db.Add(big)
	for i := 0; i < 30; i++ {
		p := geo.Destination(c0, float64(i)*12, 0.3+float64(i%3)*0.1)
		db.Add(&navdb.Waypoint{Ident: fmt.Sprintf("YS%02d", i), Kind: navdb.Airport, SubType: "small_airport", Pos: p, MagVar: math.NaN()})
	}
	u := New(db)
	u.Update(nav.State{Valid: true, Pos: geo.Destination(c0, 270, 3), GSKt: 100, TrackTrue: 90, Time: time.Now().UTC()})
	v := mapView{r: mainRect, centre: gtnGeom.mapCentre, pxPerNM: float64(gtnGeom.mapRingR) / 5, rotation: 90, pos: u.state.Pos}
	c := gfx.New(ScreenW, ScreenH)
	syms, labels := u.drawWaypoints(c.Sub(mainRect), v, 5)
	if syms >= 31 || labels >= syms || labels == 0 {
		t.Fatalf("drew %d symbols and %d labels of 31 crowded airports", syms, labels)
	}
	// the large airport always gets its label: it is drawn first
	u.mapSet.rng[mfAirport] = 0
	if s, _ := u.drawWaypoints(c.Sub(mainRect), v, 5); s != 0 {
		t.Fatalf("airport range Off still drew %d", s)
	}
	// unless it is in the flight plan
	u.Nav.DirectTo(big)
	if s, _ := u.drawWaypoints(c.Sub(mainRect), v, 5); s != 1 {
		t.Fatalf("the direct-to airport should show with airports off: %d", s)
	}
}

// TestMapSetupPage follows the trainer: Map Menu (Map Detail slider, Map
// Overlays), Map Setup's tabs, a range list and the Heliports toggle.
func TestMapSetupPage(t *testing.T) {
	u := newTestUnit(t)
	tapTile(u, 0, 0) // Map
	u.Touch(centre(slotMenu))
	shot(t, u, "160-map-menu")
	u.Touch(gmmSlider.Min.X+30, gmmBar.Min.Y+gmmBar.Dy()/3) // one step down
	if u.mapSet.detail != 1 {
		t.Fatalf("detail %d", u.mapSet.detail)
	}
	u.Touch(centre(gmmOverlays))
	shot(t, u, "162-map-overlays")
	u.Touch(centre(gmoKey(2, 1))) // Traffic
	if !u.trfc.overlay {
		t.Fatal("Traffic overlay")
	}
	u.Touch(centre(slotBack)) // to the menu
	u.Touch(centre(gmmSetup))
	if _, ok := u.top().(*mapSetupPage); !ok {
		t.Fatalf("Map Setup opened %q", u.Page())
	}
	shot(t, u, "161-map-setup")
	u.Touch(centre(msTabs[1])) // Aviation
	shot(t, u, "163-map-setup-aviation")
	u.Touch(centre(msRow.Add(imagePt(0, msPitch)))) // Heliports: on by default
	if u.mapSet.heliports {
		t.Fatal("Heliports toggle")
	}
	u.Touch(centre(slotMenu))                         // nothing there
	u.Touch(centre(rightKeys.Add(imagePt(30, 0))))    // Down two rows
	u.Touch(centre(rightKeys.Add(imagePt(30, 0))))    // Intersection, NDB, VOR
	u.Touch(centre(msRow.Add(imagePt(0, 2*msPitch)))) // VOR Range
	tapList(t, u, "25 NM")
	if u.mapSet.rng[mfVOR] != 25 {
		t.Fatalf("VOR range %v", u.mapSet.rng[mfVOR])
	}
	u.Touch(centre(msTabs[3])) // Airspace: MOA at 40 NM
	if u.mapSet.asRng[4] != 40 {
		t.Fatal("MOA range default")
	}
}

// TestMapUserFields: Change User Fields, a corner key, Select User Field
// with data only (trainer).
func TestMapUserFields(t *testing.T) {
	u := newTestUnit(t)
	tapTile(u, 0, 0)
	p := u.top().(*mapPage)
	u.Touch(centre(slotMenu))
	u.Touch(centre(gmmChange))
	if !p.config {
		t.Fatal("Change User Fields")
	}
	shot(t, u, "164-map-config")
	u.Touch(centre(mapCornerKey(0)))
	sp, ok := u.top().(*userFieldPage)
	if !ok || sp.allowFP {
		t.Fatalf("corner key opened %q", u.Page())
	}
	u.Touch(centre(ufRow)) // above DTK: DIS to Dest
	if u.mapFields[0] != fDISD {
		t.Fatalf("top left field %v", u.mapFields[0])
	}
	u.Touch(centre(slotBack))
	if p.config {
		t.Fatal("Back did not end configuring")
	}
	u.Touch(centre(slotMenu))
	u.Touch(centre(gmmRestore))
	if u.mapFields != defaultMapFields {
		t.Fatal("Restore Defaults")
	}
}
