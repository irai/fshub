package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/irai/fshub/gns/terrain"
	"github.com/irai/fshub/panels/cockpit"
)

// Terrain for this instance's navigators, and its settings. With no -terrain folder, tiles are downloaded around the aircraft
// and kept in a cache on this host (gns/terrain, cache.go). The settings
// are saved in the store, so no flag is needed.

// Store keys for the terrain settings.
const (
	keyTerrainDownload = "terrain.download" // "1" (the default) or "0"
	keyTerrainSource   = "terrain.source"   // a terrain.Source ID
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
		t.db, t.err = terrain.OpenCache(base, terrain.CacheOptions{
			Source:   a.terrainSource(),
			Download: a.terrainDownload(),
			MaxBytes: a.terrainCacheMB() << 20,
		})
	})
	return t.db, t.err
}

func (a *App) terrainDownload() bool {
	v, ok := a.Opts.Store.Get(keyTerrainDownload)
	return !ok || v == "1"
}

func (a *App) terrainSource() string {
	v, _ := a.Opts.Store.Get(keyTerrainSource)
	return v // "" or unknown: the default source
}

func (a *App) terrainCacheMB() int64 {
	v, _ := a.Opts.Store.Get(keyTerrainCacheMB)
	if mb, err := strconv.ParseInt(v, 10, 64); err == nil && mb > 0 {
		return mb
	}
	return defaultTerrainCacheMB
}

// SetTerrain changes one terrain setting and saves it: "download" (on),
// "source" (value: a source ID), "cache" (value: the size limit in MB) or
// "clear" (delete the cached tiles).
func (a *App) SetTerrain(setting, value string) error {
	db, err := a.Terrain()
	if err != nil {
		return err
	}
	switch setting {
	case "download":
		on := value == "1"
		if err := db.SetDownload(on); err != nil {
			return err
		}
		a.Opts.Store.Set(keyTerrainDownload, value)
	case "source":
		if err := db.SetSource(value); err != nil {
			return err
		}
		a.Opts.Store.Set(keyTerrainSource, value)
	case "cache":
		mb, err := strconv.ParseInt(value, 10, 64)
		if err != nil || mb <= 0 {
			return fmt.Errorf("fshub: terrain cache size %q", value)
		}
		if err := db.SetMaxBytes(mb << 20); err != nil {
			return err
		}
		a.Opts.Store.Set(keyTerrainCacheMB, value)
	case "clear":
		return db.ClearCache()
	default:
		return fmt.Errorf("fshub: no terrain setting %q", setting)
	}
	return nil
}

// terrainSettings is terrain in the settings: downloads on or off, the
// source, the cache size limit, what is cached, and the credits. Looking at
// the settings does not open the terrain, so a host with no panel that uses
// it never reads the cache; it then shows what is saved.
func (a *App) terrainSettings() []cockpit.Section {
	sec := cockpit.Section{Title: "Terrain"}
	if !a.terr.done.Load() {
		if dir := a.Opts.Env.TerrainDir; dir != "" {
			sec.Note = "Terrain comes from the folder " + dir + " (the -terrain option). Nothing is downloaded."
			return []cockpit.Section{sec}
		}
		src := terrain.Sources()[0]
		for _, s := range terrain.Sources() {
			if s.ID == a.terrainSource() {
				src = s
			}
		}
		return a.terrainCacheSettings(terrain.Stats{Source: src, Download: a.terrainDownload(), MaxBytes: a.terrainCacheMB() << 20}, false)
	}
	db, err := a.Terrain()
	if err != nil {
		sec.Items = []cockpit.Setting{{Title: "No terrain", Value: err.Error(), Bad: true}}
		return []cockpit.Section{sec}
	}
	s := db.Stats()
	if s.Folder != "" {
		sec.Note = fmt.Sprintf("Terrain comes from the folder %s (the -terrain option): %d tiles. Nothing is downloaded. Start fshub without -terrain to download terrain instead.", s.Folder, s.Tiles)
		return []cockpit.Section{sec}
	}
	return a.terrainCacheSettings(s, true)
}

// terrainCacheSettings is the settings of downloaded terrain. opened: s has
// what is cached.
func (a *App) terrainCacheSettings(s terrain.Stats, opened bool) []cockpit.Section {
	sec := cockpit.Section{Title: "Terrain",
		Note: "Terrain is downloaded around the aircraft as it flies and kept on this host. When the cache is full, the tiles used longest ago are removed."}
	dl := cockpit.Setting{ID: setTerrain + "download", Kind: cockpit.KindSwitch, Title: "Download tiles", On: s.Download}
	if !s.Download {
		dl.Note = "Only tiles already cached are used."
	}
	source := cockpit.Setting{Title: "Source", Note: s.Source.About, Value: s.Source.Title}
	if list := terrain.Sources(); len(list) > 1 {
		source.ID, source.Kind, source.Value = setTerrain+"source", cockpit.KindChoice, s.Source.ID
		for _, src := range list {
			source.Options = append(source.Options, cockpit.Option{Value: src.ID, Title: src.Title})
		}
	}
	cur := s.MaxBytes >> 20
	size := cockpit.Setting{ID: setTerrain + "cache", Kind: cockpit.KindChoice, Title: "Cache size limit", Value: strconv.FormatInt(cur, 10)}
	sizes := terrainCacheMB
	if !slices.Contains(sizes, cur) {
		sizes = append(slices.Clone(sizes), cur)
		slices.Sort(sizes)
	}
	for _, mb := range sizes {
		size.Options = append(size.Options, cockpit.Option{Value: strconv.FormatInt(mb, 10), Title: fmtBytes(mb << 20)})
	}
	sec.Items = []cockpit.Setting{dl, source, size}
	if opened {
		sec.Items = append(sec.Items, cockpit.Setting{ID: setTerrain + "clear", Kind: cockpit.KindAction, Title: fmt.Sprintf("Cached: %d tiles, %s", s.Tiles, fmtBytes(s.Bytes)),
			Note: s.CacheDir, Button: "Clear", Confirm: "Delete every cached tile?"})
		n := fmt.Sprintf("%d since fshub started", s.Downloaded)
		if s.Pending > 0 {
			n = fmt.Sprintf("%d waiting, ", s.Pending) + n
		}
		sec.Items = append(sec.Items, cockpit.Setting{Title: "Downloads", Value: n})
		if s.LastError != "" && time.Since(s.LastErrAt) < 10*time.Minute {
			sec.Items = append(sec.Items, cockpit.Setting{Title: "Last error, " + s.LastErrAt.Format("15:04"), Value: s.LastError, Bad: true})
		}
	}
	return []cockpit.Section{sec, {Title: "Terrain data credits",
		Note: s.Source.Title + "\n" + strings.Join(s.Source.Credits, "\n") + "\nTerrain is for simulation only. It is not for navigation."}}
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
