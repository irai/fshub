package unit

import (
	"image"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
)

// A synthetic tile: flat 100 m with one 900 m (2953 ft) peak at 33.5 S
// 151.5 E.
var terrPeak = geo.LatLon{Lat: -33.5, Lon: 151.5}

func withTerrain(t *testing.T, u *Unit) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "S34E151.hgt")
	err := terrain.WriteHGT(path, 121, func(r, c int) int16 {
		if r >= 58 && r <= 62 && c >= 58 && c <= 62 {
			return 900
		}
		return 100
	})
	if err != nil {
		t.Fatal(err)
	}
	db, err := terrain.Open(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	u.SetTerrain(db)
}

// flyAt puts the aircraft distNM from the peak on bearing brg.
func flyAt(u *Unit, brg, distNM, trk, gs, alt float64) {
	u.Update(nav.State{Valid: true, Pos: geo.Destination(terrPeak, brg, distNM), GSKt: gs, TrackTrue: trk,
		MagVar: 12.5, AltFt: alt, Time: time.Now().UTC()})
}

// countColour counts screen pixels of exactly col inside r.
func countColour(img *image.RGBA, r image.Rectangle, col colorT) int {
	want := colorRGBAOf(col)
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if img.RGBAAt(x, y) == want {
				n++
			}
		}
	}
	return n
}

func TestTerrainPage(t *testing.T) {
	u := newTestUnit(t)
	tapTile(u, 0, 2)
	if u.Page() != "Terrain" {
		t.Fatalf("Terrain tile opened %q", u.Page())
	}
	shot(t, u, "130-terrain-nodata")

	withTerrain(t, u)
	// 1.5 NM south of the peak (its edge 0.5 NM ahead) at 2500 ft heading north
	flyAt(u, 180, 1.5, 0, 120, 2500)
	if u.terr.alert != terrain.Warning {
		t.Fatalf("alert %v, want a warning heading into the peak", u.terr.alert)
	}
	if len(u.msgs) == 0 || !strings.Contains(u.msgs[len(u.msgs)-1], "Terrain") {
		t.Fatalf("no terrain message: %v", u.msgs)
	}
	img := u.Draw()
	if countColour(img, mainRect, terrainColor(0, 0)) == 0 {
		t.Fatal("no red terrain drawn")
	}
	shot(t, u, "131-terrain")
	// turned away and climbing: no alert
	flyAt(u, 180, 3, 180, 120, 6000)
	if u.terr.alert != terrain.NoAlert {
		t.Fatalf("alert %v after turning away", u.terr.alert)
	}
	// menu: Arc view and alert inhibit
	u.Touch(centre(slotMenu))
	u.Touch(mainRect.Min.X+2+104+44, mainRect.Min.Y+14+50+32) // Arc
	if !u.terr.arc {
		t.Fatal("Arc key")
	}
	u.Touch(mainRect.Min.X+2+150+56, mainRect.Min.Y+14+146+32) // Terrain Inhibit
	if !u.terr.inhibit {
		t.Fatal("Inhibit key")
	}
	shot(t, u, "132-terrain-menu")
	u.Touch(centre(slotMenu))
	flyAt(u, 180, 3, 0, 120, 2500)
	if u.terr.alert != terrain.NoAlert {
		t.Fatal("alerts while inhibited")
	}
	shot(t, u, "133-terrain-arc")
}

func TestMapTerrainOverlay(t *testing.T) {
	u := newTestUnit(t)
	withTerrain(t, u)
	flyAt(u, 180, 3, 0, 120, 2500)
	tapTile(u, 0, 0) // Map
	u.Touch(centre(slotMenu))
	u.Touch(centre(gmmOverlays))
	u.Touch(centre(gmoKey(1, 0))) // Terrain
	if !u.terr.onMap {
		t.Fatal("Terrain overlay key")
	}
	u.Touch(centre(slotBack))
	u.Touch(centre(slotBack))
	if countColour(u.Draw(), mainRect, terrainColor(0, 0)) == 0 {
		t.Fatal("no terrain on the map")
	}
	shot(t, u, "134-map-terrain")
}

func TestAirspace(t *testing.T) {
	as, err := airspace.LoadFile("../../gns/airspace/testdata/sample.txt")
	if err != nil {
		t.Fatal(err)
	}
	u := newTestUnit(t)
	u.SetAirspace(as)
	// inside TEST CTR (34:00-34:10 S, 150:50-151:00 E, SFC-2500 ft)
	p := geo.LatLon{Lat: -34.0833, Lon: 150.9167}
	u.nearest.Stale()
	u.Update(nav.State{Valid: true, Pos: p, GSKt: 100, TrackTrue: 90, MagVar: 12.5, AltFt: 1500, Time: time.Now().UTC()})
	inside := false
	for _, al := range u.airAlerts {
		if al.A.Name == "TEST CTR" && al.Status == airspace.StatusInside {
			inside = true
		}
	}
	if !inside {
		t.Fatalf("not inside TEST CTR: %v", u.airAlerts)
	}
	msg := false
	for _, m := range u.msgs {
		if strings.Contains(m, "TEST CTR") {
			msg = true
		}
	}
	if !msg {
		t.Fatalf("no airspace message: %v", u.msgs)
	}
	// Nearest > Airspace (second row, third tile)
	tapTile(u, 1, 3)
	tapTile(u, 1, 2)
	if u.Page() != "Nearest Airspace" {
		t.Fatalf("Airspace tile opened %q", u.Page())
	}
	shot(t, u, "135-nearest-airspace")
	u.Press(KeyHome)
	tapTile(u, 0, 0)
	shot(t, u, "136-map-airspace")
}

// As on the GNS (guide message list): no airspace messages within 30 NM of
// the airport of a loaded approach; the Nearest Airspace list still fills.
func TestAirspaceQuietNearApproachAirport(t *testing.T) {
	as, err := airspace.LoadFile("../../gns/airspace/testdata/sample.txt")
	if err != nil {
		t.Fatal(err)
	}
	u := newTestUnit(t)
	u.SetAirspace(as)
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
	p := geo.LatLon{Lat: -34.0833, Lon: 150.9167} // inside TEST CTR
	u.Update(nav.State{Valid: true, Pos: p, GSKt: 100, TrackTrue: 90, MagVar: 12.5, AltFt: 1500, Time: time.Now().UTC()})
	for _, m := range u.msgs {
		if strings.Contains(m, "TEST CTR") {
			t.Fatalf("airspace message near the approach airport: %v", u.msgs)
		}
	}
	if len(u.airAlerts) == 0 {
		t.Fatal("Nearest Airspace list empty")
	}
}

// TestAirspaceUpdateKeepsSettings: a refreshed set, as the aircraft moves on,
// leaves the Map Menu's Airspace key as the pilot left it.
func TestAirspaceUpdateKeepsSettings(t *testing.T) {
	u := newTestUnit(t)
	u.SetAirspace(&airspace.Set{})
	if !u.mapAirspace {
		t.Fatal("airspace not shown once there is data")
	}
	u.mapAirspace = false
	next := &airspace.Set{}
	u.UpdateAirspace(next)
	if u.mapAirspace || u.airspace != next {
		t.Fatalf("after an update: shown %v", u.mapAirspace)
	}
}
