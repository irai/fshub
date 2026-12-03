package navcache

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/irai/fshub/fs/facility"
)

// kxmp is a fictional airport with one approach.
func kxmp(runways int) *facility.Airport {
	a := &facility.Airport{Ident: "KXMP", Region: "K1", Name: "EXAMPLE", Lat: 40, Lon: -100, ElevFt: 1200,
		Approaches: []*facility.Approach{{Type: facility.ApproachILS, Runway: "04",
			Final: []facility.Leg{{Type: "CF", FixIdent: "FAFXX", FixLat: 39.9, FixLon: -100.1, FAF: true, Origin: "IXMP", OriginRegion: "K1"}}}}}
	for i := 0; i < runways; i++ {
		a.Runways = append(a.Runways, facility.Runway{Primary: "04", Secondary: "22", LengthFt: 5000 + float64(i)})
	}
	return a
}

func open(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestStoreKeepsRecordsAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	t0 := time.Unix(1_800_000_000, 0)
	s := open(t, dir)
	if _, err := s.AirportFacility("KXMP", 0); !errors.Is(err, facility.ErrNotFound) {
		t.Fatalf("empty cache: %v", err)
	}
	if err := s.PutAirport(kxmp(1), 7, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.PutNavaid("IXMP", "K1", &facility.Navaid{Ident: "IXMP", FreqKHz: 109100}, 7, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAirportList([]byte("list")); err != nil {
		t.Fatal(err)
	}
	s.Close()

	s = open(t, dir)
	a, err := s.AirportFacility("kxmp", 0)
	if err != nil || a.Name != "EXAMPLE" || len(a.Approaches) != 1 || a.Approaches[0].Final[0].FixIdent != "FAFXX" {
		t.Fatalf("airport after reopen: %+v, %v", a, err)
	}
	if n, err := s.NavaidFacility("IXMP", "K1", 0); err != nil || n.FreqKHz != 109100 {
		t.Fatalf("navaid after reopen: %+v, %v", n, err)
	}
	if s.Len() != 1 || len(s.AirportIdents()) != 1 || string(s.AirportList()) != "list" || !s.HasAirportList() || s.HasWaypointList() {
		t.Fatalf("len %d, idents %v, list %q", s.Len(), s.AirportIdents(), s.AirportList())
	}

	// fresh only in its generation and from its fetch time on
	if !s.AirportFresh("KXMP", 7, t0) || !s.AirportFresh("KXMP", 0, t0) {
		t.Fatal("not fresh in its own generation")
	}
	if s.AirportFresh("KXMP", 8, t0) || s.AirportFresh("KXMP", 7, t0.Add(time.Second)) || s.AirportFresh("NONE", 7, t0) {
		t.Fatal("fresh in another generation, after its fetch time, or when not there")
	}

	// the same airport in a new generation is marked, not written again
	fi, _ := os.Stat(filepath.Join(dir, packName))
	t1 := t0.Add(48 * time.Hour)
	if err := s.PutAirport(kxmp(1), 8, t1); err != nil {
		t.Fatal(err)
	}
	fi2, _ := os.Stat(filepath.Join(dir, packName))
	if grew := fi2.Size() - fi.Size(); grew <= 0 || grew > 64 {
		t.Fatalf("an unchanged airport grew the file by %d bytes", grew)
	}
	s.Close()
	s = open(t, dir)
	if !s.AirportFresh("KXMP", 8, t1) {
		t.Fatal("the mark was lost on reopen")
	}

	// a changed airport replaces the old one; a deleted one is gone
	if err := s.PutAirport(kxmp(2), 8, t1); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.AirportFacility("KXMP", 0); a == nil || len(a.Runways) != 2 {
		t.Fatalf("changed airport: %+v", a)
	}
	if err := s.DeleteAirport("KXMP"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = open(t, dir)
	if _, err := s.AirportFacility("KXMP", 0); !errors.Is(err, facility.ErrNotFound) || s.Len() != 0 {
		t.Fatalf("deleted airport: %v, len %d", err, s.Len())
	}
}

// An airport the simulator lists but has no record of is remembered as
// missing: not found, yet fresh, so the crawl does not ask again.
func TestStoreMarksMissingAirports(t *testing.T) {
	s := open(t, t.TempDir())
	now := time.Unix(1_800_000_000, 0)
	if err := s.MarkAirportMissing("HELI", 3, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AirportFacility("HELI", 0); !errors.Is(err, facility.ErrNotFound) {
		t.Fatalf("missing airport: %v", err)
	}
	if !s.AirportFresh("HELI", 3, now) {
		t.Fatal("a missing airport is not fresh")
	}
}

// A record cut short by a crash is dropped; the ones before it stay and new
// ones are written after them.
func TestStoreDropsATornTail(t *testing.T) {
	dir := t.TempDir()
	now := time.Unix(1_800_000_000, 0)
	s := open(t, dir)
	s.PutAirport(kxmp(1), 1, now)
	s.Close()
	path := filepath.Join(dir, packName)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.Write([]byte{200, 0, 0, 0, 1, 2, 3, 4, kindPut, 4, 'A', ':'}) // says 200 bytes, has 4
	f.Close()

	s = open(t, dir)
	if _, err := s.AirportFacility("KXMP", 0); err != nil {
		t.Fatalf("the record before the torn one: %v", err)
	}
	b := kxmp(1)
	b.Ident = "KXMQ"
	if err := s.PutAirport(b, 1, now); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = open(t, dir)
	if s.Len() != 2 {
		t.Fatalf("after a torn tail: %d airports, want 2", s.Len())
	}
}

func TestStoreRejectsAnotherFile(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, packName), []byte("something else entirely"), 0o644)
	if _, err := Open(dir); err == nil {
		t.Fatal("opened a file that is not a cache")
	}
}

// Replaced records are removed once they outweigh the live ones.
func TestStoreCompacts(t *testing.T) {
	old := compactMin
	compactMin = 1
	defer func() { compactMin = old }()
	dir := t.TempDir()
	now := time.Unix(1_800_000_000, 0)
	s := open(t, dir)
	for i := 1; i <= 20; i++ {
		if err := s.PutAirport(kxmp(i), uint64(i), now.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	one := open(t, t.TempDir())
	one.PutAirport(kxmp(20), 20, now)
	fi1, _ := os.Stat(filepath.Join(one.dir, packName))
	fi, _ := os.Stat(filepath.Join(dir, packName))
	if fi.Size() > 3*fi1.Size() {
		t.Fatalf("20 versions of one airport take %d bytes; one takes %d", fi.Size(), fi1.Size())
	}
	s.Close()
	s = open(t, dir)
	a, err := s.AirportFacility("KXMP", 0)
	if err != nil || len(a.Runways) != 20 || !s.AirportFresh("KXMP", 20, now.Add(20*time.Hour)) {
		t.Fatalf("after compaction: %+v, %v", a, err)
	}
}
