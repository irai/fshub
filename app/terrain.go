package app

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/irai/fshub/app/sysui"
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/terrain"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/cockpit"
)

// Terrain for this instance's navigators, and its settings. With no -terrain folder, tiles are downloaded around the aircraft
// and kept in a cache on this host (gns/terrain, cache.go). The settings are
// the same on every host, so they are in the cockpit profile, and on the Data
// page.

// Store keys of a host's own copy of the terrain settings.
const (
	keyTerrainDownload = "terrain.download" // "1" (the default) or "0"
	keyTerrainCacheMB  = "terrain.cachemb"  // cache size limit in MB
)

// terrainCacheMB are the cache size limits offered, in MB.
var terrainCacheMB = []int64{250, 500, 1000, 2000, 5000, 10000}

const defaultTerrainCacheMB = 1000

type terrainOnce struct {
	once sync.Once
	db   *terrain.DB
	err  error
	done atomic.Bool // opened, or failed to: the settings don't open it
}

// Terrain returns this instance's terrain: the -terrain folder, or the
// download cache. It is opened on first use.
func (a *App) Terrain() (*terrain.DB, error) {
	t := &a.terr
	t.once.Do(func() {
		defer t.done.Store(true)
		if dir := a.Opts.Env.TerrainDir; dir != "" {
			t.db, t.err = terrain.Open(dir)
			return
		}
		base := a.Opts.TerrainCache
		if base == "" {
			if base, t.err = terrain.DefaultCacheDir(); t.err != nil {
				return
			}
		}
		want := a.terrainChoice()
		t.db, t.err = terrain.OpenCache(base, terrain.CacheOptions{
			Download: want.Download,
			MaxBytes: want.MaxMB << 20,
		})
	})
	return t.db, t.err
}

func (a *App) terrainDownload() bool {
	v, ok := a.Opts.Store.Get(keyTerrainDownload)
	return !ok || v == "1"
}

func (a *App) terrainCacheMB() int64 {
	v, _ := a.Opts.Store.Get(keyTerrainCacheMB)
	if mb, err := strconv.ParseInt(v, 10, 64); err == nil && mb > 0 {
		return mb
	}
	return defaultTerrainCacheMB
}

// terrainChoice is the cockpit's terrain settings. Until the profile has
// them they are this host's own copy.
func (a *App) terrainChoice() cockpit.Terrain {
	if cp, ok := a.cockpitPanel(); ok {
		if t := cp.Profile().Terrain; t != nil {
			return *t
		}
	}
	return cockpit.Terrain{Download: a.terrainDownload(), MaxMB: a.terrainCacheMB()}
}

// syncTerrain makes this host's terrain follow the cockpit profile. As with
// the home airport (syncHome) each host keeps a copy. The gateway's goes into
// a profile that has none: one from before the profile had terrain, or one
// that an older fshub edited.
func (a *App) syncTerrain() {
	cp, ok := a.cockpitPanel()
	if !ok {
		return
	}
	a.svcMu.Lock()
	if t := cp.Profile().Terrain; t != nil {
		for k, v := range map[string]string{keyTerrainDownload: onOff(t.Download), keyTerrainCacheMB: strconv.FormatInt(t.MaxMB, 10)} {
			if was, _ := a.Opts.Store.Get(k); was != v {
				a.Opts.Store.Set(k, v)
			}
		}
	} else if a.IsGateway() && profileSettled(cp) {
		own := a.terrainChoice()
		if err := cp.Edit(cockpit.Edit{Op: "terrain", Terrain: &own}); err != nil {
			a.Opts.Logger.Error("fshub: terrain to the cockpit profile", "error", err)
		}
	}
	a.svcMu.Unlock()

	if !a.terr.done.Load() {
		return // it opens with these settings
	}
	db, err := a.Terrain()
	if err != nil {
		return // terrainReport says so
	}
	s, want := db.Stats(), a.terrainChoice()
	if s.Folder != "" {
		return // the user's own tiles: nothing is downloaded
	}
	if s.Download != want.Download {
		err = db.SetDownload(want.Download)
	}
	if s.MaxBytes != want.MaxMB<<20 {
		err = errors.Join(err, db.SetMaxBytes(want.MaxMB<<20))
	}
	if err != nil {
		a.Opts.Logger.Error("fshub: terrain settings", "error", err)
	}
}

// clearTerrain deletes the terrain this host has downloaded. Tiles in a
// -terrain folder are the user's own and stay.
func (a *App) clearTerrain() error {
	db, err := a.Terrain()
	if err != nil {
		return err
	}
	if err := db.ClearCache(); err != nil && !errors.Is(err, terrain.ErrNotCache) {
		return err
	}
	return nil
}

// Ids of the terrain settings on the Data page, with setTerrainClear.
const (
	setTerrain         = "terrain:"
	setTerrainDownload = setTerrain + "download"
	setTerrainMax      = setTerrain + "max"
)

// terrainItems are the terrain settings of the Data page, one set for every
// host. There are none while no downloaded terrain is used.
func (a *App) terrainItems(b *sysui.Band, has map[string][]hostReport) []cockpit.Setting {
	folder := panels.DataSource(panels.DataTerrain, panels.SourceFile)
	used, others := false, false
	for _, s := range b.Sources {
		if id := strings.TrimPrefix(s.ID, setData); id != folder {
			used = used || s.On
			others = others || len(has[id]) > 0
		}
	}
	if !b.On || !used || len(has[folder]) > 0 && !others {
		return nil
	}
	cur := a.terrainChoice()
	size := cockpit.Setting{ID: setTerrainMax, Kind: cockpit.KindChoice, Title: "Storage limit on each computer", Value: strconv.FormatInt(cur.MaxMB, 10)}
	sizes := terrainCacheMB
	if !slices.Contains(sizes, cur.MaxMB) {
		sizes = append(slices.Clone(sizes), cur.MaxMB)
		slices.Sort(sizes)
	}
	for _, mb := range sizes {
		size.Options = append(size.Options, cockpit.Option{Value: strconv.FormatInt(mb, 10), Title: fmtBytes(mb << 20)})
	}
	return []cockpit.Setting{
		{ID: setTerrainDownload, Kind: cockpit.KindSwitch, Title: "Download new terrain", On: cur.Download,
			Note: "As you fly. Off, panels use only the terrain already saved."},
		size,
		{ID: setTerrainClear, Kind: cockpit.KindAction, Title: "Saved terrain", Note: "It is downloaded again when it is needed.",
			Button: "Clear", Confirm: "Delete the saved terrain on every computer?"},
	}
}

// setTerrainPage changes a terrain setting for the whole cockpit.
func (a *App) setTerrainPage(id, value string) (string, error) {
	cp, ok := a.cockpitPanel()
	if !ok || cp.Port() == nil {
		return "", errors.New("fshub: not on the bus yet, try again")
	}
	t := a.terrainChoice()
	switch id {
	case setTerrainDownload:
		t.Download = value == "1"
	case setTerrainMax:
		mb, err := strconv.ParseInt(value, 10, 64)
		if err != nil || mb <= 0 {
			return "", fmt.Errorf("fshub: terrain storage limit %q", value)
		}
		t.MaxMB = mb
	case setTerrainClear:
		return a.clearEveryTerrain(cp.Port())
	default:
		return "", errors.New("fshub: unknown setting " + id)
	}
	if err := cp.Edit(cockpit.Edit{Op: "terrain", Terrain: &t}); err != nil {
		return "", err
	}
	a.syncTerrain()
	return "", nil
}

// clearEveryTerrain clears the saved terrain of every host on the bus.
func (a *App) clearEveryTerrain(port bus.Port) (string, error) {
	var failed []string
	for _, c := range port.Directory().ByRole(cockpit.Role) {
		if _, err := a.setOnHost(c.Instance, setTerrainClear, ""); err != nil {
			a.Opts.Logger.Error("fshub: clearing terrain", "host", c.Host, "error", err)
			failed = append(failed, c.Host)
		}
	}
	if len(failed) > 0 {
		return "", errors.New("saved terrain was not cleared on " + strings.Join(failed, ", "))
	}
	return "Saved terrain cleared on every computer", nil
}

// fmtBytes shows a size in MB or GB.
func fmtBytes(n int64) string {
	switch {
	case n >= 1000<<20:
		return strconv.FormatFloat(float64(n)/(1000<<20), 'f', -1, 64) + " GB"
	case n >= 1<<20 || n == 0:
		return strconv.FormatInt(n>>20, 10) + " MB"
	}
	return strconv.FormatInt(n>>10, 10) + " KB"
}

// closeTerrain stops terrain downloads. Terrain can't be opened after it.
func (a *App) closeTerrain() {
	a.terr.once.Do(func() {}) // waits for an Open in progress
	a.terr.db.Close()
}
