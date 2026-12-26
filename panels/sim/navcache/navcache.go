// Package navcache is the gateway's copy on disk of the simulator's
// navigation database: every airport with its runways, frequencies and
// procedures, the navaids its approaches are flown on, and the world airport,
// waypoint and navaid lists. The sim panel fills it while the simulator is
// connected and serves it when no simulator runs, so navigators have the
// same data then.
//
// The data is licensed with the user's simulator. The store is a run-time
// artifact in the user's cache folder on the gateway: never in the
// repository, never in an export, and never copied to another host as a
// whole (AGENTS.md, "Simulator database cache").
//
// The records are in one append-only file, facilities.pack:
//
//	8 bytes   magic "FSHNAV1\n"
//	records   u32 body length | u32 CRC-32 (IEEE) of the body | body
//	body      u8 kind | u8 key length | key | i64 fetched (Unix seconds) |
//	          u64 generation | data
//
// all little endian. A put record's data is the gzipped JSON of the
// facility record; a delete and a touch record have none. A reader skips a
// kind it does not know. A later record of a key replaces the earlier one,
// and the file is rewritten without the dead records when they outweigh the
// live ones. A record cut short by a crash is dropped when the file is next
// opened.
package navcache

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/fs/facility"
)

const (
	packName      = "facilities.pack"
	airportsName  = "airports.json.gz"
	waypointsName = "waypoints.json.gz"
	navaidsName   = "navaids.json.gz"
	magic         = "FSHNAV1\n"

	kindPut    = 1 // data: gzipped JSON of the record
	kindDelete = 2 // the key is gone
	kindTouch  = 3 // the key's record is unchanged: new fetch time and generation

	recHeader = 8        // body length and CRC
	metaFixed = 2 + 16   // kind, key length, fetched, generation
	maxBody   = 64 << 20 // no record is near this: a larger length is damage

)

// compactMin: the file is rewritten when its dead records are more than
// this and more than the live ones.
var compactMin int64 = 8 << 20

// Store is the cache. Its methods are safe for concurrent use.
type Store struct {
	dir string

	mu       sync.Mutex
	f        *os.File
	end      int64 // where the next record goes
	idx      map[string]*entry
	live     int64 // bytes of the records in idx
	dead     int64 // bytes of replaced, deleted and touch records
	airports int
}

type entry struct {
	off  int64 // of the put record
	size int64 // of the put record, header included
	at   int64 // fetched, Unix seconds
	gen  uint64
}

// Open opens the cache in dir, creating it when it is not there. A file
// that is not a cache file is an error; a damaged tail is dropped.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("navcache: %w", err)
	}
	s := &Store{dir: dir}
	if err := s.open(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) open() error {
	f, err := os.OpenFile(filepath.Join(s.dir, packName), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return fmt.Errorf("navcache: %w", err)
	}
	s.f, s.idx, s.live, s.dead, s.airports = f, map[string]*entry{}, 0, 0, 0
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return fmt.Errorf("navcache: %w", err)
	}
	if fi.Size() < int64(len(magic)) {
		// new, or cut short before the first record
		if err := f.Truncate(0); err == nil {
			_, err = f.WriteAt([]byte(magic), 0)
		}
		if err != nil {
			f.Close()
			return fmt.Errorf("navcache: %w", err)
		}
		s.end = int64(len(magic))
		return nil
	}
	r := bufio.NewReaderSize(f, 1<<20)
	head := make([]byte, len(magic))
	if _, err := io.ReadFull(r, head); err != nil || string(head) != magic {
		f.Close()
		return errors.New("navcache: " + packName + " is not a navigation cache file")
	}
	pos := int64(len(magic))
	var hdr [recHeader]byte
	meta := make([]byte, metaFixed+255)
	for {
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			break
		}
		n := int64(binary.LittleEndian.Uint32(hdr[:]))
		if n < metaFixed || n > maxBody || pos+recHeader+n > fi.Size() {
			break
		}
		m := meta
		if int64(len(m)) > n {
			m = m[:n]
		}
		if _, err := io.ReadFull(r, m); err != nil {
			break
		}
		if _, err := r.Discard(int(n) - len(m)); err != nil {
			break
		}
		size := recHeader + n
		if kl := int(m[1]); 2+kl+16 <= len(m) {
			key := string(m[2 : 2+kl])
			at := int64(binary.LittleEndian.Uint64(m[2+kl:]))
			gen := binary.LittleEndian.Uint64(m[2+kl+8:])
			s.apply(m[0], key, pos, size, at, gen)
		} else {
			s.dead += size
		}
		pos += size
	}
	s.end = pos
	if pos < fi.Size() {
		// a record cut short: drop it, so the next one starts clean
		if err := f.Truncate(pos); err != nil {
			f.Close()
			return fmt.Errorf("navcache: %w", err)
		}
	}
	return nil
}

// apply brings the index up to date with one record.
func (s *Store) apply(kind byte, key string, off, size, at int64, gen uint64) {
	old := s.idx[key]
	switch kind {
	case kindPut:
		if old != nil {
			s.live -= old.size
			s.dead += old.size
		} else if isAirport(key) {
			s.airports++
		}
		s.idx[key] = &entry{off: off, size: size, at: at, gen: gen}
		s.live += size
	case kindDelete:
		if old != nil {
			s.live -= old.size
			s.dead += old.size
			delete(s.idx, key)
			if isAirport(key) {
				s.airports--
			}
		}
		s.dead += size
	case kindTouch:
		if old != nil {
			old.at, old.gen = at, gen
		}
		s.dead += size
	default:
		s.dead += size // a kind of a later fshub: skipped
	}
}

// Close closes the cache file.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.f == nil {
		return nil
	}
	err := s.f.Close()
	s.f = nil
	return err
}

// Len returns the number of airports in the cache.
func (s *Store) Len() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.airports
}

func airportKey(ident string) string { return "A:" + strings.ToUpper(strings.TrimSpace(ident)) }

func navaidKey(ident, region string) string {
	return "N:" + strings.ToUpper(strings.TrimSpace(ident)) + ":" + strings.ToUpper(strings.TrimSpace(region))
}

func isAirport(key string) bool { return strings.HasPrefix(key, "A:") }

// append writes one record at the end of the file and applies it.
func (s *Store) append(kind byte, key string, at int64, gen uint64, data []byte) error {
	if s.f == nil {
		return errors.New("navcache: closed")
	}
	if len(key) > 255 {
		return errors.New("navcache: key too long")
	}
	n := metaFixed + len(key) + len(data)
	b := make([]byte, recHeader, recHeader+n)
	b = append(b, kind, byte(len(key)))
	b = append(b, key...)
	b = binary.LittleEndian.AppendUint64(b, uint64(at))
	b = binary.LittleEndian.AppendUint64(b, gen)
	b = append(b, data...)
	binary.LittleEndian.PutUint32(b, uint32(n))
	binary.LittleEndian.PutUint32(b[4:], crc32.ChecksumIEEE(b[recHeader:]))
	if _, err := s.f.WriteAt(b, s.end); err != nil {
		return fmt.Errorf("navcache: %w", err)
	}
	s.apply(kind, key, s.end, int64(len(b)), at, gen)
	s.end += int64(len(b))
	return nil
}

// body reads and checks the body of the record at e.
func (s *Store) body(e *entry) ([]byte, error) {
	if s.f == nil {
		return nil, errors.New("navcache: closed")
	}
	b := make([]byte, e.size)
	if _, err := s.f.ReadAt(b, e.off); err != nil {
		return nil, fmt.Errorf("navcache: %w", err)
	}
	if crc32.ChecksumIEEE(b[recHeader:]) != binary.LittleEndian.Uint32(b[4:]) {
		return nil, errors.New("navcache: damaged record")
	}
	return b[recHeader:], nil
}

// get returns the JSON of a key's record; ok is false when the cache has
// none (a damaged record counts as none, and is fetched again).
func (s *Store) get(key string) (js []byte, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.idx[key]
	if e == nil {
		return nil, false
	}
	b, err := s.body(e)
	if err != nil {
		return nil, false
	}
	zr, err := gzip.NewReader(bytes.NewReader(b[metaFixed+int(b[1]):]))
	if err != nil {
		return nil, false
	}
	js, err = io.ReadAll(zr)
	return js, err == nil
}

// put stores v under key, fetched now in generation gen. A record the cache
// already has with the same content is only marked as fetched again.
func (s *Store) put(key string, v any, gen uint64, now time.Time) error {
	js, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("navcache: %w", err)
	}
	if old, ok := s.get(key); ok && bytes.Equal(old, js) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if e := s.idx[key]; e != nil && e.gen == gen && now.Unix()-e.at < 3600 {
			return nil // fetched again within the hour: nothing to record
		}
		return s.append(kindTouch, key, now.Unix(), gen, nil)
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write(js)
	if err := zw.Close(); err != nil {
		return fmt.Errorf("navcache: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.append(kindPut, key, now.Unix(), gen, buf.Bytes()); err != nil {
		return err
	}
	return s.compactLocked()
}

func (s *Store) delete(key string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.idx[key] == nil {
		return nil
	}
	return s.append(kindDelete, key, now.Unix(), 0, nil)
}

// compactLocked rewrites the file without its dead records once they
// outweigh the live ones.
func (s *Store) compactLocked() error {
	if s.dead < compactMin || s.dead < s.live {
		return nil
	}
	path := filepath.Join(s.dir, packName)
	tmp, err := os.Create(path + ".tmp")
	if err != nil {
		return fmt.Errorf("navcache: %w", err)
	}
	w := bufio.NewWriterSize(tmp, 1<<20)
	w.WriteString(magic)
	keys := make([]string, 0, len(s.idx))
	for k := range s.idx {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		e := s.idx[k]
		b, err := s.body(e)
		if err != nil {
			continue // a damaged record is left behind
		}
		// the record with the fetch time and generation its touch records gave it
		kl := int(b[1])
		binary.LittleEndian.PutUint64(b[2+kl:], uint64(e.at))
		binary.LittleEndian.PutUint64(b[2+kl+8:], e.gen)
		var hdr [recHeader]byte
		binary.LittleEndian.PutUint32(hdr[:], uint32(len(b)))
		binary.LittleEndian.PutUint32(hdr[4:], crc32.ChecksumIEEE(b))
		w.Write(hdr[:])
		w.Write(b)
	}
	err = w.Flush()
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path + ".tmp")
		return fmt.Errorf("navcache: %w", err)
	}
	// Windows can't rename over an open file
	s.f.Close()
	s.f = nil
	if err := os.Rename(path+".tmp", path); err != nil {
		os.Remove(path + ".tmp")
		if oerr := s.open(); oerr != nil {
			return oerr
		}
		return fmt.Errorf("navcache: %w", err)
	}
	return s.open()
}

// AirportFacility returns an airport of the cache, or facility.ErrNotFound.
// With NavaidFacility it makes the cache a facility.Source, so the sim
// panel answers from it as it does from the simulator. The timeout is not
// used.
func (s *Store) AirportFacility(ident string, _ time.Duration) (*facility.Airport, error) {
	js, ok := s.get(airportKey(ident))
	if !ok {
		return nil, fmt.Errorf("%w: %s", facility.ErrNotFound, ident)
	}
	var a facility.Airport
	if err := json.Unmarshal(js, &a); err != nil || a.Ident == "" {
		// damaged, or marked as one the simulator does not have
		return nil, fmt.Errorf("%w: %s", facility.ErrNotFound, ident)
	}
	return &a, nil
}

// MarkAirportMissing records that the simulator lists the airport but has
// no facility record of it, so it is not asked for again until the
// simulator's database changes.
func (s *Store) MarkAirportMissing(ident string, gen uint64, now time.Time) error {
	if strings.TrimSpace(ident) == "" {
		return nil
	}
	return s.put(airportKey(ident), (*facility.Airport)(nil), gen, now)
}

// NavaidFacility returns a navaid of the cache, or facility.ErrNotFound.
func (s *Store) NavaidFacility(ident, region string, _ time.Duration) (*facility.Navaid, error) {
	js, ok := s.get(navaidKey(ident, region))
	if !ok {
		return nil, fmt.Errorf("%w: %s", facility.ErrNotFound, ident)
	}
	var n facility.Navaid
	if err := json.Unmarshal(js, &n); err != nil {
		return nil, fmt.Errorf("%w: %s", facility.ErrNotFound, ident)
	}
	return &n, nil
}

var _ facility.Source = (*Store)(nil)

// PutAirport stores an airport fetched from the simulator at now, in
// generation gen (the sim panel's mark of the simulator's database).
func (s *Store) PutAirport(a *facility.Airport, gen uint64, now time.Time) error {
	if a == nil || strings.TrimSpace(a.Ident) == "" {
		return nil
	}
	return s.put(airportKey(a.Ident), a, gen, now)
}

// PutNavaid stores a navaid under the ident and region it was asked for.
func (s *Store) PutNavaid(ident, region string, n *facility.Navaid, gen uint64, now time.Time) error {
	if n == nil || strings.TrimSpace(ident) == "" {
		return nil
	}
	return s.put(navaidKey(ident, region), n, gen, now)
}

// DeleteAirport removes an airport the simulator no longer has.
func (s *Store) DeleteAirport(ident string) error { return s.delete(airportKey(ident), time.Now()) }

// DeleteNavaid removes a navaid the simulator no longer has.
func (s *Store) DeleteNavaid(ident, region string) error {
	return s.delete(navaidKey(ident, region), time.Now())
}

// AirportFresh reports whether the cache has the airport as fetched in
// generation gen and not before since. Generation 0 (the simulator's
// database could not be marked) matches any.
func (s *Store) AirportFresh(ident string, gen uint64, since time.Time) bool {
	return s.fresh(airportKey(ident), gen, since)
}

// NavaidFresh is AirportFresh for a navaid.
func (s *Store) NavaidFresh(ident, region string, gen uint64, since time.Time) bool {
	return s.fresh(navaidKey(ident, region), gen, since)
}

func (s *Store) fresh(key string, gen uint64, since time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.idx[key]
	return e != nil && (gen == 0 || e.gen == gen) && e.at >= since.Unix()
}

// HasAirportList reports whether the world airport list is stored.
func (s *Store) HasAirportList() bool { return s.hasFile(airportsName) }

// HasWaypointList reports whether the world waypoint list is stored.
func (s *Store) HasWaypointList() bool { return s.hasFile(waypointsName) }

// HasNavaidList reports whether the world navaid list is stored.
func (s *Store) HasNavaidList() bool { return s.hasFile(navaidsName) }

func (s *Store) hasFile(name string) bool {
	if s == nil {
		return false
	}
	fi, err := os.Stat(filepath.Join(s.dir, name))
	return err == nil && fi.Size() > 0
}

// AirportIdents returns the idents of the cached airports, sorted.
func (s *Store) AirportIdents() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, s.airports)
	for k := range s.idx {
		if isAirport(k) {
			out = append(out, k[2:])
		}
	}
	sort.Strings(out)
	return out
}

// AirportList returns the world airport list as the sim panel puts it on
// the bus (gzipped JSON of []facility.ListAirport), or nil.
func (s *Store) AirportList() []byte { return s.readFile(airportsName) }

// SetAirportList stores the world airport list.
func (s *Store) SetAirportList(gz []byte) error { return s.writeFile(airportsName, gz) }

// WaypointList returns the world waypoint list as the sim panel puts it on
// the bus (gzipped JSON of []facility.ListWaypoint), or nil.
func (s *Store) WaypointList() []byte { return s.readFile(waypointsName) }

// SetWaypointList stores the world waypoint list.
func (s *Store) SetWaypointList(gz []byte) error { return s.writeFile(waypointsName, gz) }

// NavaidList returns the world navaid list as the sim panel puts it on the
// bus (gzipped JSON of []facility.ListNavaid), or nil.
func (s *Store) NavaidList() []byte { return s.readFile(navaidsName) }

// SetNavaidList stores the world navaid list.
func (s *Store) SetNavaidList(gz []byte) error { return s.writeFile(navaidsName, gz) }

func (s *Store) readFile(name string) []byte {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil || len(b) == 0 {
		return nil
	}
	return b
}

func (s *Store) writeFile(name string, b []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.dir, name)
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, b) {
		return nil
	}
	if err := os.WriteFile(path+".tmp", b, 0o644); err != nil {
		return fmt.Errorf("navcache: %w", err)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return fmt.Errorf("navcache: %w", err)
	}
	return nil
}
