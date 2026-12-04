// Package terrain reads open terrain elevation data for the navigator's
// TERRAIN page and ESA/MSA data items.
//
// Tiles are SRTM-style .hgt files (as published by NASA/USGS, and the same
// layout used by the void-filled "viewfinderpanoramas" sets): one file per
// 1°x1° cell, named after its south-west corner (N34E150.hgt, S34E151.hgt),
// holding n x n big-endian int16 elevations in metres, row 0 at the north
// edge, -32768 for "no data". SRTM3 tiles have n = 1201 (3 arc-seconds),
// SRTM1 tiles n = 3601 (1 arc-second); any square size is accepted.
//
// Nothing is shipped. Tiles come from a folder the user points Open at, or
// are downloaded from a public Source and kept in a disk cache (OpenCache,
// cache.go). Tiles may be gzipped (N34E150.hgt.gz). Each tile also gets a
// coarse grid (the highest sample in each ~30 arc-second cell) so
// wide-range drawing and safe-altitude searches never miss a peak that
// falls between sample points.
package terrain

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/irai/fshub/gns/geo"
)

const (
	// Void is the SRTM "no data" sample value.
	Void = -32768

	ftPerM = 3.28084

	// coarseCellsPerDeg is the number of coarse grid cells per degree
	// (30 arc-second cells, about 0.5 NM north-south).
	coarseCellsPerDeg = 120

	// sampleStepDeg is the search spacing used by MaxWithin/MaxAlong: half a
	// coarse cell, so every cell the area touches is visited.
	sampleStepDeg = 15.0 / 3600
	sampleStepNM  = 0.25

	defaultFineTiles = 9
)

type key struct{ lat, lon int } // south-west corner

func keyOf(p geo.LatLon) key {
	return key{int(math.Floor(p.Lat)), int(math.Floor(p.Lon))}
}

type tile struct {
	n int
	h []int16 // n*n samples, row 0 north
}

type grid struct {
	n   int     // cells per side
	max []int16 // highest sample per cell (metres) or Void
}

// DB is a folder of terrain tiles, loaded on demand. It is safe for
// concurrent use.
type DB struct {
	mu     sync.Mutex
	dir    string
	files  map[key]string
	fine   map[key]*tile
	lru    []key
	coarse map[key]*grid
	bad    map[key]error
	cache  *cache // downloaded tiles (OpenCache), or nil for a folder

	// MaxFineTiles bounds how many full-resolution tiles stay in memory
	// (coarse grids are small and always kept).
	MaxFineTiles int
}

func newDB(dir string) *DB {
	return &DB{
		dir:          dir,
		files:        map[key]string{},
		fine:         map[key]*tile{},
		coarse:       map[key]*grid{},
		bad:          map[key]error{},
		MaxFineTiles: defaultFineTiles,
	}
}

// Open indexes the .hgt and .hgt.gz tiles in dir (searched recursively).
// It returns an error if dir holds no tiles. Nothing is downloaded.
func Open(dir string) (*DB, error) {
	d := newDB(dir)
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			return nil
		}
		if k, ok := parseName(e.Name()); ok {
			d.files[k] = path
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(d.files) == 0 {
		return nil, fmt.Errorf("terrain: no .hgt tiles in %s", dir)
	}
	return d, nil
}

// Tiles returns the number of tiles found (or cached).
func (d *DB) Tiles() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.files)
}

// TileName returns the .hgt file name for the tile containing p.
func TileName(p geo.LatLon) string { return tileBase(keyOf(p)) + ".hgt" }

// tileBase is the tile's name without extension: S34E151.
func tileBase(k key) string {
	ns, ew := 'N', 'E'
	lat, lon := k.lat, k.lon
	if lat < 0 {
		ns, lat = 'S', -lat
	}
	if lon < 0 {
		ew, lon = 'W', -lon
	}
	return fmt.Sprintf("%c%02d%c%03d", ns, lat, ew, lon)
}

// parseName decodes N34E150.hgt or N34E150.hgt.gz (case-insensitive).
func parseName(name string) (key, bool) {
	s := strings.TrimSuffix(strings.ToUpper(name), ".GZ")
	if len(s) != 11 || !strings.HasSuffix(s, ".HGT") {
		return key{}, false
	}
	lat, err1 := strconv.Atoi(s[1:3])
	lon, err2 := strconv.Atoi(s[4:7])
	if err1 != nil || err2 != nil {
		return key{}, false
	}
	switch s[0] {
	case 'N':
	case 'S':
		lat = -lat
	default:
		return key{}, false
	}
	switch s[3] {
	case 'E':
	case 'W':
		lon = -lon
	default:
		return key{}, false
	}
	return key{lat, lon}, true
}

// Covered reports whether a tile exists for p. With downloads on, it is
// also where p is taken as the aircraft's position: the tiles around it
// are fetched, so call it as the aircraft moves.
func (d *DB) Covered(p geo.LatLon) bool {
	if d == nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	k := keyOf(p)
	if c := d.cache; c != nil {
		c.near, c.nearSet = k, true
		d.want(k) // the tile under the aircraft first
		for dl := -1; dl <= 1; dl++ {
			for dn := -1; dn <= 1; dn++ {
				d.want(key{k.lat + dl, wrapLon(k.lon + dn)})
			}
		}
	}
	_, ok := d.files[k]
	if !ok {
		_, ok = d.coarse[k] // its file was evicted, but the data is still here
	}
	return ok
}

// tile returns the full-resolution tile k, loading it if needed (d.mu held).
func (d *DB) tile(k key) *tile {
	if t, ok := d.fine[k]; ok {
		d.used(k)
		return t
	}
	path, ok := d.files[k]
	if !ok {
		d.want(k)
		return nil
	}
	if d.bad[k] != nil {
		return nil
	}
	t, err := readHGT(path)
	if err != nil {
		if d.dropDamaged(k, err) {
			return nil
		}
		d.bad[k] = err
		return nil
	}
	d.used(k)
	if _, ok := d.coarse[k]; !ok {
		d.coarse[k] = t.coarse()
	}
	d.fine[k] = t
	d.lru = append(d.lru, k)
	for len(d.lru) > max(d.MaxFineTiles, 1) {
		delete(d.fine, d.lru[0])
		d.lru = d.lru[1:]
	}
	return t
}

func (d *DB) grid(k key) *grid {
	if g, ok := d.coarse[k]; ok {
		d.used(k)
		return g
	}
	if d.tile(k) == nil {
		return nil
	}
	return d.coarse[k]
}

// maxTileBytes bounds a tile read or download (a 1" tile is 25.9 MB).
const maxTileBytes = 64 << 20

// readHGT reads a tile file, gunzipping a .gz one.
func readHGT(path string) (*tile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if strings.HasSuffix(strings.ToLower(path), ".gz") {
		if b, err = gunzip(bytes.NewReader(b)); err != nil {
			return nil, fmt.Errorf("terrain: %s: %w", path, err)
		}
	}
	t, err := parseHGT(b)
	if err != nil {
		return nil, fmt.Errorf("terrain: %s: %w", path, err)
	}
	return t, nil
}

func gunzip(r io.Reader) ([]byte, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	b, err := io.ReadAll(io.LimitReader(zr, maxTileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxTileBytes {
		return nil, errors.New("tile too large")
	}
	return b, nil
}

// parseHGT decodes the samples of a square tile.
func parseHGT(b []byte) (*tile, error) {
	n := int(math.Round(math.Sqrt(float64(len(b) / 2))))
	if n < 2 || n*n*2 != len(b) {
		return nil, fmt.Errorf("%d bytes is not a square tile of int16 samples", len(b))
	}
	t := &tile{n: n, h: make([]int16, n*n)}
	for i := range t.h {
		t.h[i] = int16(binary.BigEndian.Uint16(b[2*i:]))
	}
	return t, nil
}

// reduce returns the tile with n samples a side, each the highest of the
// samples around it, so peaks are kept. It is used to store 1" downloads
// at 3" (a ninth of the disk and memory), which is finer than the pages
// draw. A tile that can't be reduced evenly is returned as it is.
func (t *tile) reduce(n int) *tile {
	if t.n <= n || n < 2 || (t.n-1)%(n-1) != 0 {
		return t
	}
	f := (t.n - 1) / (n - 1)
	out := &tile{n: n, h: make([]int16, n*n)}
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			m := int16(Void)
			for i := max(r*f-f/2, 0); i <= min(r*f+f/2, t.n-1); i++ {
				for j := max(c*f-f/2, 0); j <= min(c*f+f/2, t.n-1); j++ {
					if v := t.h[i*t.n+j]; v != Void && (m == Void || v > m) {
						m = v
					}
				}
			}
			out.h[r*n+c] = m
		}
	}
	return out
}

// writeSamples writes the tile's samples in .hgt order.
func (t *tile) writeSamples(w io.Writer) error {
	bw := bufio.NewWriter(w)
	var b [2]byte
	for _, v := range t.h {
		binary.BigEndian.PutUint16(b[:], uint16(v))
		if _, err := bw.Write(b[:]); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// coarse builds the max-per-cell grid.
func (t *tile) coarse() *grid {
	block := (t.n - 1) / coarseCellsPerDeg
	if block < 1 {
		block = 1
	}
	cn := (t.n - 1) / block
	g := &grid{n: cn, max: make([]int16, cn*cn)}
	for r := 0; r < cn; r++ {
		for c := 0; c < cn; c++ {
			m := int16(Void)
			for i := r * block; i <= (r+1)*block && i < t.n; i++ {
				for j := c * block; j <= (c+1)*block && j < t.n; j++ {
					if v := t.h[i*t.n+j]; v != Void && (m == Void || v > m) {
						m = v
					}
				}
			}
			g.max[r*cn+c] = m
		}
	}
	return g
}

// Elevation returns the terrain elevation at p in feet MSL, interpolated
// between the four surrounding samples. ok is false outside the tiles or on
// a void.
func (d *DB) Elevation(p geo.LatLon) (ft float64, ok bool) {
	if d == nil {
		return 0, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	k := keyOf(p)
	return d.tile(k).elevation(k, p)
}

// Sampler returns a function with the same answers as Elevation, for
// drawing, which looks up thousands of points a frame, most of them in one
// tile. It takes the lock only when a point is in another tile than the
// one before: a tile's samples never change once loaded, so it reads them
// without the lock. A tile loaded or dropped after that is seen by the next
// Sampler. The function is not safe for concurrent use; make one per frame.
func (d *DB) Sampler() func(geo.LatLon) (float64, bool) {
	if d == nil {
		return d.Elevation
	}
	var (
		k    key
		t    *tile
		have bool
	)
	return func(p geo.LatLon) (float64, bool) {
		if pk := keyOf(p); !have || pk != k {
			d.mu.Lock()
			k, t, have = pk, d.tile(pk), true
			d.mu.Unlock()
		}
		return t.elevation(k, p)
	}
}

// elevation interpolates the tile's samples at p, in tile k. A nil tile
// has no data.
func (t *tile) elevation(k key, p geo.LatLon) (ft float64, ok bool) {
	if t == nil {
		return 0, false
	}
	m := float64(t.n - 1)
	y := (float64(k.lat+1) - p.Lat) * m
	x := (p.Lon - float64(k.lon)) * m
	i := min(int(y), t.n-2)
	j := min(int(x), t.n-2)
	fy, fx := y-float64(i), x-float64(j)
	// weights are padded slightly so a point sitting on a void sample still
	// takes its valid neighbours
	var sum, wsum float64
	for _, s := range [4]struct {
		i, j int
		w    float64
	}{{i, j, (1 - fy) * (1 - fx)}, {i, j + 1, (1 - fy) * fx}, {i + 1, j, fy * (1 - fx)}, {i + 1, j + 1, fy * fx}} {
		v := t.h[s.i*t.n+s.j]
		if v == Void {
			continue
		}
		sum += float64(v) * (s.w + 1e-6)
		wsum += s.w + 1e-6
	}
	if wsum == 0 {
		return 0, false
	}
	return sum / wsum * ftPerM, true
}

// MaxNear returns the highest terrain, in feet, in the coarse (~30 arc-
// second) cell containing p. Use it when one screen cell spans more than a
// few samples.
func (d *DB) MaxNear(p geo.LatLon) (ft float64, ok bool) {
	if d == nil {
		return 0, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.maxNear(p)
}

func (d *DB) maxNear(p geo.LatLon) (float64, bool) {
	k := keyOf(p)
	g := d.grid(k)
	if g == nil {
		return 0, false
	}
	r := min(int((float64(k.lat+1)-p.Lat)*float64(g.n)), g.n-1)
	c := min(int((p.Lon-float64(k.lon))*float64(g.n)), g.n-1)
	v := g.max[r*g.n+c]
	if v == Void {
		return 0, false
	}
	return float64(v) * ftPerM, true
}

// MaxWithin returns the highest terrain, in feet, within radiusNM of c.
// ok is false when no part of the circle has data.
func (d *DB) MaxWithin(c geo.LatLon, radiusNM float64) (ft float64, ok bool) {
	if d == nil {
		return 0, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.maxWithin(c, radiusNM)
}

func (d *DB) maxWithin(c geo.LatLon, radiusNM float64) (best float64, ok bool) {
	take := func(p geo.LatLon) {
		if v, vok := d.maxNear(p); vok && (!ok || v > best) {
			best, ok = v, true
		}
	}
	take(c)
	dLat := radiusNM / 60
	dLon := radiusNM * geo.LonPerNM(c.Lat)
	for lat := c.Lat - dLat; lat <= c.Lat+dLat; lat += sampleStepDeg {
		for lon := c.Lon - dLon; lon <= c.Lon+dLon; lon += sampleStepDeg {
			p := geo.LatLon{Lat: lat, Lon: lon}
			if geo.Distance(c, p) <= radiusNM {
				take(p)
			}
		}
	}
	return best, ok
}

// MaxAlong returns the highest terrain, in feet, within halfWidthNM of the
// path (great-circle legs between consecutive points, plus circles of that
// radius around each point).
func (d *DB) MaxAlong(path []geo.LatLon, halfWidthNM float64) (best float64, ok bool) {
	if d == nil || len(path) == 0 {
		return 0, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	merge := func(v float64, vok bool) {
		if vok && (!ok || v > best) {
			best, ok = v, true
		}
	}
	for _, p := range path {
		merge(d.maxWithin(p, halfWidthNM))
	}
	for i := 1; i < len(path); i++ {
		a, b := path[i-1], path[i]
		L := geo.Distance(a, b)
		if L < sampleStepNM {
			continue
		}
		brg := geo.Bearing(a, b)
		for s := 0.0; s <= L; s += sampleStepNM {
			pt := geo.Destination(a, brg, s)
			crs := geo.Bearing(pt, b)
			if s >= L-sampleStepNM {
				crs = geo.Bearing(a, b) // near b the bearing is unstable; the end circle covers it anyway
			}
			merge(d.maxNear(pt))
			for o := sampleStepNM; o <= halfWidthNM; o += sampleStepNM {
				merge(d.maxNear(geo.Destination(pt, crs+90, o)))
				merge(d.maxNear(geo.Destination(pt, crs-90, o)))
			}
		}
	}
	return best, ok
}

// SafeAltitude returns the altitude clearing the highest terrain the way
// Grid MORAs do (pilot guide glossary): by 1000 ft where the highest point is
// 5000 ft MSL or lower, by 2000 ft above that, rounded up to 100 ft.
func SafeAltitude(highestFt float64) float64 {
	clear := 1000.0
	if highestFt > 5000 {
		clear = 2000
	}
	return math.Ceil((math.Max(highestFt, 0)+clear)/100-1e-9) * 100
}

// WriteHGT writes an n x n tile to path, with elevation(row, col) in metres
// (row 0 north). It is meant for tests and synthetic data.
func WriteHGT(path string, n int, elevation func(row, col int) int16) error {
	if n < 2 {
		return errors.New("terrain: tile must be at least 2x2")
	}
	t := &tile{n: n, h: make([]int16, n*n)}
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			t.h[r*n+c] = elevation(r, c)
		}
	}
	var buf bytes.Buffer
	var w io.Writer = &buf
	var zw *gzip.Writer
	if strings.HasSuffix(strings.ToLower(path), ".gz") {
		zw = gzip.NewWriter(&buf)
		w = zw
	}
	if err := t.writeSamples(w); err != nil {
		return err
	}
	if zw != nil {
		if err := zw.Close(); err != nil {
			return err
		}
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
