package app

import (
	"strings"
	"testing"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/terrain"
)

// The settings show terrain without opening it; each change is saved and
// applied to the open terrain at once.
func TestTerrainSettings(t *testing.T) {
	store := bus.NewMemStore()
	a := newTestApp(t, store, false)
	const download, size, clear = setTerrain + "download", setTerrain + "cache", setTerrain + "clear"

	it, ok := setting(a, download)
	if !ok || it.On {
		t.Fatalf("downloads %+v %t", it, ok)
	}
	if it, _ = setting(a, size); it.Value != "1000" {
		t.Fatalf("cache limit %+v", it)
	}
	if _, ok = setting(a, clear); ok || a.terr.done.Load() {
		t.Fatal("looking at the settings opened the terrain")
	}
	credits, _ := section(a, "Terrain data credits")
	for _, want := range []string{"Terrain Tiles (AWS Open Data)", "U.S. Geological Survey", "not for navigation"} {
		if !strings.Contains(credits.Note, want) {
			t.Errorf("credits lack %q", want)
		}
	}

	set(t, a, download, "1")
	db, _ := a.Terrain()
	if v, _ := store.Get(keyTerrainDownload); v != "1" || !db.Stats().Download {
		t.Error("downloads not turned on")
	}
	set(t, a, download, "0")
	if it, _ = setting(a, download); it.On || db.Stats().Download {
		t.Error("downloads not turned off")
	}
	set(t, a, size, "250")
	if v, _ := store.Get(keyTerrainCacheMB); v != "250" || db.Stats().MaxBytes != 250<<20 {
		t.Errorf("cache limit %v", db.Stats().MaxBytes)
	}
	set(t, a, setTerrain+"source", terrain.DefaultSource)
	if it, ok = setting(a, clear); !ok || it.Confirm == "" {
		t.Errorf("clearing the cache does not ask: %+v %t", it, ok)
	}
	set(t, a, clear, "")

	for _, bad := range [][2]string{{"source", "nosuch"}, {"cache", "-5"}, {"nosuch", ""}} {
		if _, err := a.SetSetting(setTerrain+bad[0], bad[1]); err == nil {
			t.Errorf("%s %q taken", bad[0], bad[1])
		}
	}
	if v, _ := store.Get(keyTerrainSource); v != terrain.DefaultSource {
		t.Errorf("source saved as %q", v)
	}

	// settings are read again on the next start
	if it, _ = setting(newTestApp(t, store, false), size); it.Value != "250" {
		t.Errorf("cache limit not kept across a restart: %+v", it)
	}
}

// With a -terrain folder the settings say so and offer no downloads.
func TestTerrainFolder(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	reopen := func(dir string) {
		a.closeTerrain()
		a.terr = terrainOnce{} // as if started with -terrain dir
		a.Opts.Env.TerrainDir = dir
	}
	none := func() {
		t.Helper()
		if _, ok := setting(a, setTerrain+"download"); ok {
			t.Fatal("downloads offered with a folder")
		}
	}
	reopen(t.TempDir())
	none()
	a.Terrain()
	none()
	if s, _ := section(a, "Terrain"); len(s.Items) != 1 || !s.Items[0].Bad {
		t.Fatalf("a folder without tiles: %+v", s)
	}
	dir := t.TempDir()
	if err := terrain.WriteHGT(dir+"/S34E151.hgt", 11, func(r, c int) int16 { return 5 }); err != nil {
		t.Fatal(err)
	}
	reopen(dir)
	a.Terrain()
	none()
	if s, _ := section(a, "Terrain"); !strings.Contains(s.Note, "(the -terrain option): 1 tiles") {
		t.Fatalf("a folder: %+v", s)
	}
	if _, err := a.SetSetting(setTerrain+"download", "1"); err == nil {
		t.Error("the download setting was taken with a folder")
	}
}
