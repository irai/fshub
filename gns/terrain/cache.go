package terrain

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Downloaded terrain.
//
// OpenCache keeps tiles from a Source in a folder per source and fetches
// the ones around the aircraft as it flies (Covered marks the aircraft's
// tile). A tile stays on disk until the cache is over its size limit; then
// the tiles used least recently go first. The last-used time is the file's
// modification time, so it lasts across runs: places flown often stay
// cached. Tiles used in the last half hour, or in memory, are never
// removed, so the cache can go over its limit while they are in use.
//
// Downloads are stored at 3" (the highest of each 3x3 block of a 1"
// tile), gzipped: about 2 MB a tile.

const (
	// DefaultCacheBytes is the cache size limit when none is set.
	DefaultCacheBytes = 1000 << 20

	cachedN     = 1201             // samples a side of a stored tile (3")
	retryAfter  = time.Minute      // after a failed download
	noTileRetry = 24 * time.Hour   // after the source said it has no tile
	usedEvery   = 10 * time.Minute // how often the last-used time is saved
	keepRecent  = 30 * time.Minute // tiles used this recently are kept
	fetchRadius = 2                // tiles fetched each side of the aircraft's tile
	workers     = 2
	queueLen    = 64
)

// CacheOptions configure OpenCache.
type CacheOptions struct {
	Source   string // Source ID; "" or unknown: DefaultSource
	Download bool   // fetch missing tiles; off uses only what is cached
	MaxBytes int64  // cache size limit; 0: DefaultCacheBytes
	Client   *http.Client
}

// DefaultCacheDir is where downloaded tiles are kept:
// <user cache dir>/fshub/terrain.
func DefaultCacheDir() (string, error) {
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "fshub", "terrain"), nil
}

// Load is terrain for a -terrain flag of the stand-alone tools: a folder of
// tiles, "off" for none (nil), or "" for the download cache in
// DefaultCacheDir with downloads on and the default source and limit.
func Load(flag string) (*DB, error) {
	switch flag {
	case "off":
		return nil, nil
	case "":
		base, err := DefaultCacheDir()
		if err != nil {
			return nil, err
		}
		return OpenCache(base, CacheOptions{Download: true})
	}
	return Open(flag)
}

type cache struct {
	base     string // one folder per source below it
	src      Source
	download bool
	max      int64
	client   *http.Client

	gen     int // changes when the source or the folder's content is replaced
	entries map[key]*entry
	total   int64
	pending map[key]bool
	retry   map[key]time.Time
	near    key // the aircraft's tile (Covered)
	nearSet bool

	fetched   int
	lastErr   string
	lastErrAt time.Time
	loggedAt  time.Time

	queue  chan job
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

type entry struct {
	size int64
	used time.Time
}

type job struct {
	k   key
	gen int
	src Source
	dir string
}

func (c *cache) dir() string { return filepath.Join(c.base, c.src.ID) }

// OpenCache opens the tile cache in base (see DefaultCacheDir). It works
// with an empty cache: tiles arrive as the aircraft flies, if o.Download is
// on. Call Close to stop downloading.
func OpenCache(base string, o CacheOptions) (*DB, error) {
	src, ok := SourceByID(o.Source)
	if !ok {
		if o.Source != "" {
			slog.Warn("terrain: unknown source, using the default", "source", o.Source)
		}
		src, _ = SourceByID(DefaultSource)
	}
	if o.MaxBytes <= 0 {
		o.MaxBytes = DefaultCacheBytes
	}
	if o.Client == nil {
		o.Client = &http.Client{Timeout: 2 * time.Minute}
	}
	ctx, cancel := context.WithCancel(context.Background())
	d := newDB("")
	c := &cache{base: base, src: src, download: o.Download, max: o.MaxBytes, client: o.Client,
		queue: make(chan job, queueLen), ctx: ctx, cancel: cancel}
	d.cache = c
	d.mu.Lock()
	err := d.index()
	d.mu.Unlock()
	if err != nil {
		cancel()
		return nil, err
	}
	for range workers {
		c.wg.Add(1)
		go d.worker()
	}
	return d, nil
}

// index forgets everything loaded and reads the current source's folder
// (d.mu held).
func (d *DB) index() error {
	c := d.cache
	c.gen++
	d.files, d.fine, d.lru, d.coarse, d.bad = map[key]string{}, map[key]*tile{}, nil, map[key]*grid{}, map[key]error{}
	c.entries, c.total, c.pending, c.retry = map[key]*entry{}, 0, map[key]bool{}, map[key]time.Time{}
	dir := c.dir()
	d.dir = dir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("terrain: cache folder: %w", err)
	}
	list, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("terrain: cache folder: %w", err)
	}
	for _, e := range list {
		if e.IsDir() {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if strings.HasSuffix(e.Name(), ".tmp") { // a download cut short
			os.Remove(path)
			continue
		}
		k, ok := parseName(e.Name())
		if !ok {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		d.files[k] = path
		c.entries[k] = &entry{size: info.Size(), used: info.ModTime()}
		c.total += info.Size()
	}
	d.evict(key{lat: 1000})
	return nil
}

// Close stops downloading. Cached tiles stay usable.
func (d *DB) Close() {
	if d == nil || d.cache == nil {
		return
	}
	d.cache.cancel()
	d.cache.wg.Wait()
}

func wrapLon(lon int) int {
	switch {
	case lon < -180:
		return lon + 360
	case lon > 179:
		return lon - 360
	}
	return lon
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// want queues a download of tile k if it is missing, near the aircraft and
// not failing (d.mu held). It never blocks: when the queue is full the tile
// is asked for again on a later lookup.
func (d *DB) want(k key) {
	c := d.cache
	if c == nil || !c.download || k.lat < -90 || k.lat > 89 || k.lon < -180 || k.lon > 179 {
		return
	}
	if !c.nearSet {
		return // the aircraft's position is not known yet (Covered)
	}
	dl, dn := absInt(k.lat-c.near.lat), absInt(k.lon-c.near.lon)
	if dn > 180 {
		dn = 360 - dn
	}
	if dl > fetchRadius || dn > fetchRadius {
		return // a wide map view far from the aircraft: don't fetch half the world
	}
	if _, ok := d.files[k]; ok || c.pending[k] {
		return
	}
	if t, ok := c.retry[k]; ok && time.Now().Before(t) {
		return
	}
	select {
	case c.queue <- job{k: k, gen: c.gen, src: c.src, dir: c.dir()}:
		c.pending[k] = true
	default:
	}
}

// used records that tile k was read (d.mu held). The time is saved in the
// file's modification time, at most every usedEvery.
func (d *DB) used(k key) {
	c := d.cache
	if c == nil {
		return
	}
	e := c.entries[k]
	if e == nil {
		return
	}
	now := time.Now()
	if now.Sub(e.used) < usedEvery {
		return
	}
	e.used = now
	if err := os.Chtimes(d.files[k], now, now); err != nil {
		slog.Debug("terrain: marking a tile used", "error", err)
	}
}

// dropDamaged removes a cached tile that can't be read, so it is
// downloaded again (d.mu held). It reports false for a tile that is not
// from the cache.
func (d *DB) dropDamaged(k key, err error) bool {
	c := d.cache
	if c == nil || c.entries[k] == nil {
		return false
	}
	slog.Warn("terrain: removing a damaged cached tile", "error", err)
	os.Remove(d.files[k])
	d.forget(k)
	c.retry[k] = time.Now().Add(retryAfter)
	return true
}

// forget drops tile k from the cache index (d.mu held). Its coarse grid
// stays in memory.
func (d *DB) forget(k key) {
	c := d.cache
	if e := c.entries[k]; e != nil {
		c.total -= e.size
	}
	delete(c.entries, k)
	delete(d.files, k)
	delete(d.bad, k)
}

// evict removes the least recently used tiles until the cache is within
// its limit, keeping tile keep, tiles in memory and tiles used recently
// (d.mu held).
func (d *DB) evict(keep key) {
	c := d.cache
	recent := time.Now().Add(-keepRecent)
	for c.total > c.max {
		var victim key
		var ve *entry
		for k, e := range c.entries {
			if k == keep || e.used.After(recent) {
				continue
			}
			if _, ok := d.fine[k]; ok {
				continue
			}
			if ve == nil || e.used.Before(ve.used) {
				victim, ve = k, e
			}
		}
		if ve == nil {
			return
		}
		if err := os.Remove(d.files[victim]); err != nil && !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("terrain: removing a cached tile", "error", err)
		}
		d.forget(victim)
	}
}

// worker downloads queued tiles until Close.
func (d *DB) worker() {
	c := d.cache
	defer c.wg.Done()
	for {
		var j job
		select {
		case <-c.ctx.Done():
			return
		case j = <-c.queue:
		}
		d.mu.Lock()
		stale := j.gen != c.gen || !c.download
		d.mu.Unlock()
		if stale {
			continue
		}
		tmp, err := c.fetch(j)
		d.mu.Lock()
		if j.gen != c.gen { // the source changed or the cache was cleared meanwhile
			d.mu.Unlock()
			if tmp != "" {
				os.Remove(tmp)
			}
			continue
		}
		delete(c.pending, j.k)
		if err == nil {
			err = d.add(j, tmp)
		}
		if err != nil {
			d.failed(j, err)
		}
		d.mu.Unlock()
	}
}

// fetch downloads tile j and writes it, reduced and gzipped, to a temporary
// file in the cache folder.
func (c *cache) fetch(j job) (string, error) {
	b, err := j.src.Fetch(c.ctx, c.client, tileBase(j.k))
	if err != nil {
		return "", err
	}
	t, err := parseHGT(b)
	if err != nil {
		return "", err
	}
	t = t.reduce(cachedN)
	f, err := os.CreateTemp(j.dir, tileBase(j.k)+"-*.tmp")
	if err != nil {
		return "", err
	}
	zw := gzip.NewWriter(f)
	err = t.writeSamples(zw)
	if cerr := zw.Close(); err == nil {
		err = cerr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// add moves a downloaded tile into place (d.mu held).
func (d *DB) add(j job, tmp string) error {
	c := d.cache
	path := filepath.Join(j.dir, tileBase(j.k)+".hgt.gz")
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if e := c.entries[j.k]; e != nil {
		c.total -= e.size
	}
	d.files[j.k] = path
	c.entries[j.k] = &entry{size: info.Size(), used: time.Now()}
	c.total += info.Size()
	delete(d.bad, j.k)
	delete(c.retry, j.k)
	c.fetched++
	slog.Info("terrain: tile downloaded", "tile", tileBase(j.k), "source", j.src.ID, "bytes", info.Size())
	d.evict(j.k)
	return nil
}

// failed records a failed download (d.mu held). Network errors are logged
// at most once a minute.
func (d *DB) failed(j job, err error) {
	c := d.cache
	if errors.Is(err, ErrNoTile) {
		c.retry[j.k] = time.Now().Add(noTileRetry)
		slog.Debug("terrain: no tile", "tile", tileBase(j.k), "source", j.src.ID)
		return
	}
	if c.ctx.Err() != nil {
		return // closing
	}
	c.retry[j.k] = time.Now().Add(retryAfter)
	c.lastErr, c.lastErrAt = err.Error(), time.Now()
	if time.Since(c.loggedAt) >= time.Minute {
		c.loggedAt = time.Now()
		slog.Warn("terrain: download", "tile", tileBase(j.k), "source", j.src.ID, "error", err)
	}
}

// ErrNotCache is returned when a setting applies only to downloaded
// terrain but the tiles come from a folder.
var ErrNotCache = errors.New("terrain: tiles come from a folder, not the download cache")

// SetDownload turns downloading of missing tiles on or off. Cached tiles
// are used either way.
func (d *DB) SetDownload(on bool) error {
	if d == nil || d.cache == nil {
		return ErrNotCache
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cache.download = on
	if !on {
		d.cache.pending = map[key]bool{}
		d.cache.gen++ // drop queued and running downloads
	}
	return nil
}

// SetSource switches to another source and its own cache folder.
func (d *DB) SetSource(id string) error {
	if d == nil || d.cache == nil {
		return ErrNotCache
	}
	src, ok := SourceByID(id)
	if !ok {
		return fmt.Errorf("terrain: unknown source %q", id)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if src.ID == d.cache.src.ID {
		return nil
	}
	d.cache.src = src
	return d.index()
}

// SetMaxBytes sets the cache size limit and removes tiles to meet it.
func (d *DB) SetMaxBytes(n int64) error {
	if d == nil || d.cache == nil {
		return ErrNotCache
	}
	if n <= 0 {
		n = DefaultCacheBytes
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cache.max = n
	d.evict(key{lat: 1000})
	return nil
}

// ClearCache deletes every cached tile of the current source. Tiles are
// downloaded again as needed if downloads are on.
func (d *DB) ClearCache() error {
	if d == nil || d.cache == nil {
		return ErrNotCache
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for k := range d.cache.entries {
		if err := os.Remove(d.files[k]); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return d.index()
}

// SourceID is the ID of the source tiles are downloaded from, "" when they
// come from a folder.
func (d *DB) SourceID() string {
	if d == nil || d.cache == nil {
		return ""
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cache.src.ID
}

// Stats describe where terrain comes from, for the settings page.
type Stats struct {
	Folder     string // the folder tiles are read from when not downloaded
	CacheDir   string // the current source's cache folder
	Source     Source
	Download   bool
	Tiles      int
	Bytes      int64
	MaxBytes   int64
	Pending    int
	Downloaded int // tiles downloaded since start
	LastError  string
	LastErrAt  time.Time
}

// Stats returns the current state.
func (d *DB) Stats() Stats {
	if d == nil {
		return Stats{}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	c := d.cache
	if c == nil {
		return Stats{Folder: d.dir, Tiles: len(d.files)}
	}
	return Stats{CacheDir: c.dir(), Source: c.src, Download: c.download, Tiles: len(d.files), Bytes: c.total,
		MaxBytes: c.max, Pending: len(c.pending), Downloaded: c.fetched, LastError: c.lastErr, LastErrAt: c.lastErrAt}
}
