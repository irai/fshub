package all

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/panels/navdata"
)

// A Pi without data copies the OurAirports files from the host that has
// them, and never the X-Plane fix file.
func TestNavDataSharing(t *testing.T) { synctest.Test(t, testNavDataSharing) }

func testNavDataSharing(t *testing.T) {
	r := newRig(t, 2)
	src, dst := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(src, "airports.csv"), []byte("id,ident\n1,YSBK\n"), 0o644)
	os.WriteFile(filepath.Join(src, "navaids.csv"), []byte("id,ident\n"), 0o644)
	os.WriteFile(filepath.Join(src, "earth_fix.dat"), []byte("licensed"), 0o644)
	r.ins[0].AddPanel("navdata", &navdata.Server{Dir: src})

	changed, err := navdata.Fetch(context.Background(), r.ins[1], dst, 5*time.Second)
	if err != nil || !changed {
		t.Fatalf("fetch: changed=%v err=%v", changed, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "airports.csv")); string(b) != "id,ident\n1,YSBK\n" {
		t.Fatalf("airports.csv = %q", b)
	}
	if _, err := os.Stat(filepath.Join(dst, "earth_fix.dat")); err == nil {
		t.Fatal("earth_fix.dat was shared")
	}
	changed, err = navdata.Fetch(context.Background(), r.ins[1], dst, 5*time.Second)
	if err != nil || changed {
		t.Fatalf("second fetch: changed=%v err=%v (should be up to date)", changed, err)
	}
}
