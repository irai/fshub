package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irai/fshub/app/sysui"
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/terrain"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/cockpit"
)

// terrainItem is a terrain setting on an app's Data page.
func terrainItem(a *App, id string) (cockpit.Setting, bool) {
	b, _ := bandOf(a, panels.DataTerrain, "")
	return settingIn([]cockpit.Section{{Items: b.Items}}, id)
}

// saveTile gives an app's terrain cache a tile, and returns the open cache.
func saveTile(t *testing.T, a *App) *terrain.DB {
	t.Helper()
	dir := filepath.Join(a.Opts.TerrainCache, terrain.DefaultSource)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := terrain.WriteHGT(filepath.Join(dir, "S34E151.hgt"), 11, func(r, c int) int16 { return 5 }); err != nil {
		t.Fatal(err)
	}
	db, err := a.Terrain()
	if err != nil || db.Stats().Tiles != 1 {
		t.Fatalf("the saved tile: %+v %v", db.Stats(), err)
	}
	return db
}

// The terrain settings are one set for the cockpit: a change on any host
// reaches the open terrain of all, and each keeps a copy.
func TestTerrainIsTheCockpits(t *testing.T) {
	simPC, tablet := twoHosts(t)
	waitFor(t, "the settings on the tablet", func() bool { _, ok := terrainItem(tablet, setTerrainDownload); return ok })
	if simPC.terr.done.Load() || tablet.terr.done.Load() {
		t.Fatal("looking at the settings opened the terrain")
	}
	pc, tab := saveTile(t, simPC), saveTile(t, tablet)
	page, act := sysui.Page{Kind: sysui.PageData}, systemActions{tablet}
	change := func(id, value string) {
		t.Helper()
		if _, err := act.Set(page, id, value); err != nil {
			t.Fatal(err)
		}
	}
	change(setTerrainMax, "250")
	change(setTerrainDownload, "1")
	waitFor(t, "both hosts to follow", func() bool {
		for _, d := range []*terrain.DB{pc, tab} {
			if s := d.Stats(); !s.Download || s.MaxBytes != 250<<20 {
				return false
			}
		}
		it, _ := terrainItem(simPC, setTerrainMax)
		v, _ := simPC.Opts.Store.Get(keyTerrainCacheMB)
		return it.Value == "250" && v == "250"
	})
	change(setTerrainDownload, "0")
	waitFor(t, "downloads off on both", func() bool { return !pc.Stats().Download && !tab.Stats().Download })

	if it, _ := terrainItem(tablet, setTerrainClear); it.Confirm == "" {
		t.Fatalf("clearing does not ask: %+v", it)
	}
	if said, err := act.Set(page, setTerrainClear, ""); err != nil || said == "" {
		t.Fatalf("clear: %q %v", said, err)
	}
	if pc.Stats().Tiles != 0 || tab.Stats().Tiles != 0 {
		t.Fatal("terrain left after Clear")
	}
	for _, bad := range [][2]string{{setTerrainMax, "-5"}, {setTerrainMax, "x"}, {setTerrain + "nosuch", "1"}} {
		if _, err := act.Set(page, bad[0], bad[1]); err == nil {
			t.Errorf("%s %q taken", bad[0], bad[1])
		}
	}
	// nothing about it is on a computer's own page
	for _, s := range simPC.HostSettings().Sections {
		if strings.Contains(strings.ToLower(s.Title), "terrain") {
			t.Errorf("section %q on the computer's page", s.Title)
		}
	}
	b, _ := bandOf(tablet, panels.DataTerrain, "")
	credits := strings.Join(b.Credits, "\n")
	for _, want := range []string{"U.S. Geological Survey", "not for navigation"} {
		if !strings.Contains(credits, want) {
			t.Errorf("credits lack %q", want)
		}
	}
}

// Hosts that had settings of their own take the gateway's.
func TestTerrainFromTheGateway(t *testing.T) {
	simPC, tablet := twoHosts(t)
	simPC.Opts.Store.Set(keyTerrainCacheMB, "2000")
	tablet.Opts.Store.Set(keyTerrainCacheMB, "500")
	if err := simPC.SetDemo(true); err != nil { // makes it the gateway
		t.Fatal(err)
	}
	waitFor(t, "the gateway's settings on the tablet", func() bool {
		v, _ := tablet.Opts.Store.Get(keyTerrainCacheMB)
		return v == "2000" && tablet.terrainChoice() == cockpit.Terrain{MaxMB: 2000}
	})
}

// A host with a -terrain folder uses it whatever the settings, and Clear
// leaves its tiles alone.
func TestTerrainFolder(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	a.Instance.AddPanel(CockpitKey, cockpit.New(a.Opts.Store))
	waitFor(t, "the settings", func() bool { _, ok := terrainItem(a, setTerrainDownload); return ok })
	reopen := func(dir string) {
		a.closeTerrain()
		a.terr = terrainOnce{} // as if started with -terrain dir
		a.Opts.Env.TerrainDir = dir
		a.data.at = a.data.at.Add(-dataEvery) // look again
	}
	reopen(t.TempDir())
	a.Terrain()
	if b, src := bandOf(a, panels.DataTerrain, panels.SourceFile); !b.Bad || !src.Bad {
		t.Fatalf("a folder without tiles: %+v", b)
	}
	dir := t.TempDir()
	if err := terrain.WriteHGT(dir+"/S34E151.hgt", 11, func(r, c int) int16 { return 5 }); err != nil {
		t.Fatal(err)
	}
	reopen(dir)
	db, _ := a.Terrain()
	b, src := bandOf(a, panels.DataTerrain, panels.SourceFile)
	if src.State != "In use" || !strings.Contains(src.Where, dir) || len(b.Items) != 0 {
		t.Fatalf("a folder: %+v, settings %v", src, b.Items)
	}
	a.syncTerrain()
	set(t, a, setTerrainClear, "")
	if _, ok := db.Elevation(geo.LatLon{Lat: -33.5, Lon: 151.5}); !ok {
		t.Fatal("Clear deleted the user's own tiles")
	}
}
