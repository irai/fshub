package app

import (
	"fmt"
	"html"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/irai/fshub/gns/terrain"
)

// Terrain for this instance's navigators, and its settings on the cockpit
// page. With no -terrain folder, tiles are downloaded around the aircraft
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
}

// Terrain returns this instance's terrain: the -terrain folder, or the
// download cache. It is opened on first use.
func (a *App) Terrain() (*terrain.DB, error) {
	t := &a.terr
	t.once.Do(func() {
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

// terrainSetting serves POST /terrain?do=<setting>&value=<value>.
func (a *App) terrainSetting(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if err := a.SetTerrain(r.FormValue("do"), r.FormValue("value")); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/#terrain", http.StatusSeeOther)
}

// terrainSection is the Terrain part of the cockpit page: downloads on or
// off, the source, the cache size limit, what is cached, and the credits.
func (a *App) terrainSection(w http.ResponseWriter) {
	fmt.Fprint(w, `<h2 id=terrain>Terrain</h2>`)
	db, err := a.Terrain()
	if err != nil {
		fmt.Fprintf(w, "<p class=note>No terrain: %s</p>", html.EscapeString(err.Error()))
		return
	}
	s := db.Stats()
	if s.Folder != "" {
		fmt.Fprintf(w, "<p class=muted>Terrain comes from the folder %s (the -terrain option): %d tiles. Nothing is downloaded. Start fshub without -terrain to download terrain instead.</p>",
			html.EscapeString(s.Folder), s.Tiles)
		return
	}
	fmt.Fprint(w, "<p class=muted>Terrain is used by the navigators' Terrain pages, the terrain map layer, and MSA and ESA. Tiles are downloaded around the aircraft as it flies and kept on this host, so places you fly often are not downloaded again. When the cache is full, the tiles used longest ago are removed.</p><table>")

	state, button, to := "off: only tiles already cached are used", "turn on", "1"
	if s.Download {
		state, button, to = "on", "turn off", "0"
	}
	fmt.Fprintf(w, `<tr><td>Download tiles</td><td class=muted>%s</td><td>%s</td></tr>`, state, terrainButton("download", to, button, ""))

	fmt.Fprintf(w, `<tr><td>Source</td><td>%s<br><span class=muted>%s</span></td><td>`, html.EscapeString(s.Source.Title), html.EscapeString(s.Source.About))
	if list := terrain.Sources(); len(list) > 1 {
		fmt.Fprint(w, `<form method=post action="/terrain" style="display:inline"><input type=hidden name=do value=source><select name=value>`)
		for _, src := range list {
			sel := ""
			if src.ID == s.Source.ID {
				sel = " selected"
			}
			fmt.Fprintf(w, `<option value="%s"%s>%s</option>`, html.EscapeString(src.ID), sel, html.EscapeString(src.Title))
		}
		fmt.Fprint(w, `</select> <button>use</button></form>`)
	}
	fmt.Fprint(w, `</td></tr>`)

	fmt.Fprint(w, `<tr><td>Cache size limit</td><td><form method=post action="/terrain" style="display:inline"><input type=hidden name=do value=cache><select name=value>`)
	cur := s.MaxBytes >> 20
	listed := false
	for _, mb := range terrainCacheMB {
		sel := ""
		if mb == cur {
			sel, listed = " selected", true
		}
		fmt.Fprintf(w, `<option value="%d"%s>%s</option>`, mb, sel, fmtBytes(mb<<20))
	}
	if !listed {
		fmt.Fprintf(w, `<option value="%d" selected>%s</option>`, cur, fmtBytes(cur<<20))
	}
	fmt.Fprint(w, `</select> <button>set</button></form></td><td></td></tr>`)

	fmt.Fprintf(w, `<tr><td>Cached</td><td class=muted>%d tiles, %s<br>%s</td><td>%s</td></tr>`,
		s.Tiles, fmtBytes(s.Bytes), html.EscapeString(s.CacheDir),
		terrainButton("clear", "", "clear", "Delete every cached terrain tile? They are downloaded again when needed."))

	dl := fmt.Sprintf("%d downloaded since fshub started", s.Downloaded)
	if s.Pending > 0 {
		dl = fmt.Sprintf("%d waiting &middot; %s", s.Pending, dl)
	}
	if s.LastError != "" && time.Since(s.LastErrAt) < 10*time.Minute {
		dl += "<br>Last error " + s.LastErrAt.Format("15:04") + ": " + html.EscapeString(s.LastError)
	}
	fmt.Fprintf(w, `<tr><td>Downloads</td><td class=muted>%s</td><td></td></tr></table>`, dl)

	fmt.Fprintf(w, "<details><summary>Terrain data credits</summary><p class=muted>%s:</p><ul>", html.EscapeString(s.Source.Title))
	for _, c := range s.Source.Credits {
		fmt.Fprintf(w, "<li>%s</li>", html.EscapeString(c))
	}
	fmt.Fprint(w, "</ul><p class=muted>Terrain is for simulation only. It is not for navigation.</p></details>")
}

// terrainButton is a one-button form posting a terrain setting, with an
// optional confirmation question.
func terrainButton(do, value, label, confirm string) string {
	onsubmit := ""
	if confirm != "" {
		onsubmit = fmt.Sprintf(` onsubmit="return confirm('%s')"`, html.EscapeString(confirm))
	}
	return fmt.Sprintf(`<form method=post action="/terrain" style="display:inline"%s><input type=hidden name=do value=%s><input type=hidden name=value value="%s"><button>%s</button></form>`,
		onsubmit, do, value, label)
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
