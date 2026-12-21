package terrain

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
)

// tileServer serves the skadi layout: 7x7 tiles (2-sample blocks reduce to
// nothing, so they are stored as they are) of 300 m with a 900 m sample,
// except over the "sea" at S35, which has no tiles.
type tileServer struct {
	*httptest.Server
	hits atomic.Int32
	mu   sync.Mutex
	got  []string
	// both is closed once two requests have arrived. With hold set, no
	// request is answered before that.
	hold bool
	both chan struct{}
}

func newTileServer(t *testing.T) *tileServer {
	t.Helper()
	s := &tileServer{both: make(chan struct{})}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.hits.Add(1)
		name := filepath.Base(r.URL.Path)
		s.mu.Lock()
		s.got = append(s.got, name)
		if len(s.got) == workers {
			close(s.both)
		}
		hold := s.hold
		s.mu.Unlock()
		if hold {
			select {
			case <-s.both:
			case <-r.Context().Done():
			}
		}
		if strings.HasPrefix(name, "S35") {
			http.Error(w, "no such key", http.StatusForbidden) // as S3 does
			return
		}
		tl := &tile{n: 7, h: make([]int16, 49)}
		for i := range tl.h {
			tl.h[i] = 300
		}
		tl.h[3*7+3] = 900
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		tl.writeSamples(zw)
		zw.Close()
		w.Write(buf.Bytes())
	}))
	old := awsTerrainURL
	awsTerrainURL = s.URL + "/skadi"
	t.Cleanup(func() { awsTerrainURL = old; s.Close() })
	return s
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for " + what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

var sydney = geo.LatLon{Lat: -33.5, Lon: 151.5}

func TestCacheDownloadsAroundTheAircraft(t *testing.T) {
	srv := newTileServer(t)
	// The first two requests must be the first two tiles queued. Without
	// this, one worker could fetch two tiles while the other's request for
	// the first was still on its way.
	srv.hold = true
	base := t.TempDir()
	d, err := OpenCache(base, CacheOptions{Download: true})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if d.Covered(sydney) {
		t.Fatal("covered before any download")
	}
	// the aircraft's tile and the 8 around it; S35 has none
	waitUntil(t, "downloads", func() bool { s := d.Stats(); return s.Tiles == 6 && s.Pending == 0 })
	if !d.Covered(sydney) {
		t.Fatal("not covered after download")
	}
	if v, ok := d.Elevation(geo.LatLon{Lat: -33.5, Lon: 151.5}); !ok || !near(v, 900*ftPerM) {
		t.Errorf("elevation = %v %v", v, ok)
	}
	if _, err := os.Stat(filepath.Join(base, DefaultSource, "S34E151.hgt.gz")); err != nil {
		t.Errorf("tile not cached: %v", err)
	}
	srv.mu.Lock()
	first := srv.got[:workers] // two downloads run at once
	srv.mu.Unlock()
	if first[0] != "S34E151.hgt.gz" && first[1] != "S34E151.hgt.gz" {
		t.Errorf("first downloads %v, want the aircraft's tile among them", first)
	}

	// a map view far away does not fetch
	before := srv.hits.Load()
	d.MaxNear(geo.LatLon{Lat: 10.5, Lon: 10.5})
	time.Sleep(50 * time.Millisecond)
	if srv.hits.Load() != before {
		t.Error("fetched a tile far from the aircraft")
	}
	// "no tile" is not asked for again
	d.Covered(sydney)
	time.Sleep(50 * time.Millisecond)
	if srv.hits.Load() != before {
		t.Error("asked again for a tile")
	}
	d.Close()

	// a new run uses the cache without downloading
	d2, err := OpenCache(base, CacheOptions{Download: true})
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Close()
	before = srv.hits.Load()
	if !d2.Covered(sydney) || d2.Tiles() != 6 {
		t.Fatalf("cached tiles not found: %d", d2.Tiles())
	}
	time.Sleep(50 * time.Millisecond)
	// only the three sea tiles, which are not remembered across runs
	if n := srv.hits.Load() - before; n != 3 {
		t.Errorf("%d requests on a warm cache, want 3 (the sea tiles)", n)
	}
}

func TestCacheDownloadOff(t *testing.T) {
	srv := newTileServer(t)
	d, err := OpenCache(t.TempDir(), CacheOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.Covered(sydney)
	d.Elevation(sydney)
	time.Sleep(50 * time.Millisecond)
	if srv.hits.Load() != 0 {
		t.Fatal("downloaded with downloads off")
	}
	d.SetDownload(true)
	d.Covered(sydney)
	waitUntil(t, "download", func() bool { return d.Tiles() > 0 })
}

func TestCacheEvictsLeastRecentlyUsed(t *testing.T) {
	newTileServer(t)
	base := t.TempDir()
	dir := filepath.Join(base, DefaultSource)
	os.MkdirAll(dir, 0o755)
	// three old tiles: S10E010 used a week ago, S10E011 two days ago,
	// S10E012 a day ago
	for i, age := range []time.Duration{7 * 24 * time.Hour, 48 * time.Hour, 24 * time.Hour} {
		p := filepath.Join(dir, tileBase(key{-10, 10 + i})+".hgt.gz")
		if err := WriteHGT(p, 7, func(r, c int) int16 { return 10 }); err != nil {
			t.Fatal(err)
		}
		when := time.Now().Add(-age)
		os.Chtimes(p, when, when)
	}
	d, err := OpenCache(base, CacheOptions{Download: true})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	size := d.Stats().Bytes/3 + 10 // tiles differ by a few bytes
	// a limit of three tiles: downloading the fourth removes the oldest
	d.SetMaxBytes(3 * size)
	d.mu.Lock()
	d.nearAt(key{-34, 151})
	d.want(key{-34, 151})
	d.mu.Unlock()
	waitUntil(t, "download", func() bool { return d.Stats().Downloaded == 1 })
	if d.Covered(geo.LatLon{Lat: -9.5, Lon: 10.5}) {
		t.Error("the least recently used tile was kept")
	}
	if !d.Covered(geo.LatLon{Lat: -9.5, Lon: 12.5}) {
		t.Error("a more recently used tile was removed")
	}
	if s := d.Stats(); s.Tiles != 3 || s.Bytes > s.MaxBytes {
		t.Errorf("tiles %d bytes %d max %d", s.Tiles, s.Bytes, s.MaxBytes)
	}

	// using a tile keeps it: S10E011 is now the newest of the old ones
	d.Elevation(geo.LatLon{Lat: -9.5, Lon: 11.5})
	d.SetMaxBytes(2 * size)
	if !d.Covered(geo.LatLon{Lat: -9.5, Lon: 11.5}) || d.Covered(geo.LatLon{Lat: -9.5, Lon: 12.5}) {
		t.Error("a used tile was removed before an unused one")
	}
}

// nearAt sets the aircraft's tile without fetching around it (d.mu held).
func (d *DB) nearAt(k key) { d.cache.near, d.cache.nearSet = k, true }

func TestCacheDamagedTileIsReplaced(t *testing.T) {
	srv := newTileServer(t)
	base := t.TempDir()
	dir := filepath.Join(base, DefaultSource)
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "S34E151.hgt.gz"), []byte("not gzip"), 0o644)
	os.WriteFile(filepath.Join(dir, "S34E152-123.tmp"), []byte("partial"), 0o644)
	d, err := OpenCache(base, CacheOptions{Download: true})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := os.Stat(filepath.Join(dir, "S34E152-123.tmp")); err == nil {
		t.Error("partial download kept")
	}
	d.mu.Lock()
	d.nearAt(key{-34, 151})
	d.mu.Unlock()
	if _, ok := d.Elevation(sydney); ok {
		t.Fatal("elevation from a damaged tile")
	}
	if srv.hits.Load() != 0 {
		t.Fatal("downloaded at once; it should wait before trying again")
	}
	d.mu.Lock()
	delete(d.cache.retry, key{-34, 151})
	d.mu.Unlock()
	d.Elevation(sydney)
	waitUntil(t, "replacement", func() bool { _, ok := d.Elevation(sydney); return ok })
}

func TestCacheSourceAndClear(t *testing.T) {
	newTileServer(t)
	base := t.TempDir()
	d, err := OpenCache(base, CacheOptions{Download: true, Source: "no-such-source"})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if s := d.Stats(); s.Source.ID != DefaultSource || len(s.Source.Credits) == 0 {
		t.Fatalf("source %q", s.Source.ID)
	}
	if err := d.SetSource("no-such-source"); err == nil {
		t.Error("unknown source accepted")
	}
	d.Covered(sydney)
	waitUntil(t, "downloads", func() bool { s := d.Stats(); return s.Tiles == 6 && s.Pending == 0 })
	if err := d.ClearCache(); err != nil {
		t.Fatal(err)
	}
	if s := d.Stats(); s.Tiles != 0 || s.Bytes != 0 {
		t.Errorf("after clear: %+v", s)
	}
	if left, _ := os.ReadDir(filepath.Join(base, DefaultSource)); len(left) != 0 {
		t.Errorf("%d files left", len(left))
	}
	var folder *DB
	if folder.SetDownload(true) == nil {
		t.Error("nil DB accepted a setting")
	}
}

func TestReduceKeepsPeaks(t *testing.T) {
	src := &tile{n: 7, h: make([]int16, 49)}
	src.h[1*7+2] = 500 // next to output sample (0, 1)... rows 0-1, cols 2-4
	src.h[4*7+4] = Void
	out := src.reduce(3)
	if out.n != 3 {
		t.Fatalf("n = %d", out.n)
	}
	if out.h[0*3+1] != 500 {
		t.Errorf("peak lost: %v", out.h)
	}
	if out.h[1*3+1] != 0 {
		t.Errorf("void not skipped: %v", out.h)
	}
	if odd := (&tile{n: 8, h: make([]int16, 64)}).reduce(3); odd.n != 8 {
		t.Error("uneven tile reduced")
	}
}

func TestGzipTilesInAFolder(t *testing.T) {
	dir := t.TempDir()
	if err := WriteHGT(filepath.Join(dir, "S34E151.hgt.gz"), 11, func(r, c int) int16 { return 250 }); err != nil {
		t.Fatal(err)
	}
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := d.Elevation(sydney); !ok || !near(v, 250*ftPerM) {
		t.Errorf("elevation = %v %v", v, ok)
	}
	if s := d.Stats(); s.Folder != dir || s.Tiles != 1 {
		t.Errorf("stats %+v", s)
	}
}
