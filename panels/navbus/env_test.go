package navbus

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// TestLoadEnvFixFile: with no data folder (fshub started with no
// arguments), the fixes of FixFile are added to the demo data, so an
// enroute fix such as KADOM can be entered. A data folder with its own
// earth_fix.dat wins.
func TestLoadEnvFixFile(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	dir := t.TempDir()
	fix := filepath.Join(dir, "earth_fix.dat")
	if err := os.WriteFile(fix, []byte("I\n1101 Version\n\n-33.710805556 150.299611111 KADOM ENRT YM\n99\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ref := geo.LatLon{Lat: -33.9, Lon: 151.1}

	e, err := LoadEnv(EnvOptions{}, quiet)
	if err != nil {
		t.Fatal(err)
	}
	if l := e.DB.FindKind("KADOM", navdb.Intersection, ref); len(l) != 0 {
		t.Fatalf("demo data has KADOM: %v", l)
	}

	e, err = LoadEnv(EnvOptions{FixFile: fix}, quiet)
	if err != nil {
		t.Fatal(err)
	}
	if l := e.DB.FindKind("KADOM", navdb.Intersection, ref); len(l) != 1 {
		t.Fatalf("KADOM with FixFile: %v", l)
	}
	if l := e.DB.FindKind("YSSY", navdb.Airport, ref); len(l) != 1 {
		t.Fatalf("demo airports kept: %v", l)
	}

	// a data folder with its own earth_fix.dat: FixFile is not read again
	data := t.TempDir()
	os.WriteFile(filepath.Join(data, "airports.csv"), []byte("ident,type,name,latitude_deg,longitude_deg\n"), 0o644)
	os.WriteFile(filepath.Join(data, "navaids.csv"), []byte("ident,type\n"), 0o644)
	os.WriteFile(filepath.Join(data, "earth_fix.dat"), []byte("I\n1101 Version\n\n-33.83 150.93 PROSP ENRT YM\n99\n"), 0o644)
	e, err = LoadEnv(EnvOptions{DataDir: data, FixFile: fix}, quiet)
	if err != nil {
		t.Fatal(err)
	}
	if l := e.DB.FindKind("KADOM", navdb.Intersection, ref); len(l) != 0 {
		t.Fatalf("FixFile read beside the data folder's fixes: %v", l)
	}
	if l := e.DB.FindKind("PROSP", navdb.Intersection, ref); len(l) != 1 {
		t.Fatalf("data folder fixes: %v", l)
	}

	// a missing file is not fatal
	if _, err := LoadEnv(EnvOptions{FixFile: filepath.Join(dir, "none.dat")}, quiet); err != nil {
		t.Fatal(err)
	}
}
