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

func TestMapSetupPage(t *testing.T) {
	u := newTestUnit(t)
	tapTile(u, 0, 0) // Map
	u.Touch(centre(slotMenu))
	shot(t, u, "160-map-menu")
	u.Touch(centre(mapMenuKey(2, 1))) // Map Detail
	if u.mapSet.detail != 1 {
		t.Fatalf("detail %d", u.mapSet.detail)
	}
	u.Touch(centre(mapMenuKey(2, 0))) // Map Setup
	if _, ok := u.top().(*mapSetupPage); !ok {
		t.Fatalf("Map Setup opened %q", u.Page())
	}
	shot(t, u, "161-map-setup")
	u.Touch(centre(mapSetupKey(mfVOR)))
	tapList(t, u, "25 NM")
	if u.mapSet.rng[mfVOR] != 25 {
		t.Fatalf("VOR range %v", u.mapSet.rng[mfVOR])
	}
	u.Touch(centre(mapSetupKey(5)))
	if !u.mapSet.heliports {
		t.Fatal("Heliports key")
	}
}
