package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/terrain"
)

// The cockpit page shows the terrain settings; each switch is saved and
// applied to the open terrain at once.
func TestTerrainSettings(t *testing.T) {
	store := bus.NewMemStore()
	a := newTestApp(t, store, false)
	h := a.Handler()

	page := get(t, h, "/setup").Body.String()
	for _, want := range []string{`id=terrain`, "Download tiles", "off: only tiles already cached", "Terrain Tiles (AWS Open Data)",
		"Terrain data credits", "U.S. Geological Survey", "not for navigation", `<option value="1000" selected>1 GB</option>`} {
		if !strings.Contains(page, want) {
			t.Fatalf("cockpit page lacks %q:\n%s", want, page)
		}
	}

	post(t, h, "/terrain?do=download&value=1")
	db, _ := a.Terrain()
	if v, _ := store.Get(keyTerrainDownload); v != "1" || !db.Stats().Download {
		t.Error("downloads not turned on")
	}
	post(t, h, "/terrain?do=download&value=0")
	if db.Stats().Download {
		t.Error("downloads not turned off")
	}

	post(t, h, "/terrain?do=cache&value=250")
	if v, _ := store.Get(keyTerrainCacheMB); v != "250" || db.Stats().MaxBytes != 250<<20 {
		t.Errorf("cache limit %v", db.Stats().MaxBytes)
	}
	post(t, h, "/terrain?do=source&value="+terrain.DefaultSource)
	post(t, h, "/terrain?do=clear")

	for _, bad := range []string{"/terrain?do=source&value=nosuch", "/terrain?do=cache&value=-5", "/terrain?do=nosuch"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, bad, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, rec.Code)
		}
	}
	if v, _ := store.Get(keyTerrainSource); v != terrain.DefaultSource {
		t.Errorf("source saved as %q", v)
	}

	// settings are read again on the next start
	b := newTestApp(t, store, false)
	if s := get(t, b.Handler(), "/setup").Body.String(); !strings.Contains(s, `<option value="250" selected>250 MB</option>`) {
		t.Error("cache limit not kept across a restart")
	}
}

// With a -terrain folder the page says so and offers no download settings.
func TestTerrainFolder(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	reopen := func(dir string) string {
		a.closeTerrain()
		a.terr = terrainOnce{} // as if started with -terrain dir
		a.Opts.Env.TerrainDir = dir
		return get(t, a.Handler(), "/setup").Body.String()
	}
	if page := reopen(t.TempDir()); !strings.Contains(page, "No terrain:") || strings.Contains(page, "Download tiles") {
		t.Fatalf("page for a folder without tiles:\n%s", page)
	}
	dir := t.TempDir()
	if err := terrain.WriteHGT(dir+"/S34E151.hgt", 11, func(r, c int) int16 { return 5 }); err != nil {
		t.Fatal(err)
	}
	if page := reopen(dir); !strings.Contains(page, "(the -terrain option): 1 tiles") || strings.Contains(page, "Download tiles") {
		t.Fatalf("page for a folder:\n%s", page)
	}
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/terrain?do=download&value=1", nil))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("download setting with a folder: %d", rec.Code)
	}
}
