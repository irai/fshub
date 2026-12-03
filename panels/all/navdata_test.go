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

// The gateway's copy is the master: a host copies from the gateway's
// navdata panel, not from another host that also serves data. With no
// navdata panel on the gateway it takes any other host's, which is how a
// gateway with no data gets it from a host started with -data.
func TestNavDataComesFromTheGateway(t *testing.T) { synctest.Test(t, testNavDataComesFromTheGateway) }

func testNavDataComesFromTheGateway(t *testing.T) {
	r := newRig(t, 3) // instance 0 is the gateway
	gw, other, dst := t.TempDir(), t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(gw, "airports.csv"), []byte("id,ident\n1,GATE\n"), 0o644)
	os.WriteFile(filepath.Join(other, "airports.csv"), []byte("id,ident\n1,OTHR\n"), 0o644)
	waitFor(t, "the gateway's sim panel", 4*time.Second, func() bool { return len(r.ins[2].Directory().ByRole("sim")) == 1 })

	// only another host serves: the gateway itself would copy from it
	r.ins[1].AddPanel("navdata", &navdata.Server{Dir: other})
	waitFor(t, "the other host's data panel", 4*time.Second, func() bool {
		_, ok := navdata.Pick(r.ins[0].Directory())
		return ok
	})
	if src, _ := navdata.Pick(r.ins[0].Directory()); src.Instance != r.ins[1].ID() {
		t.Fatalf("the gateway picked instance %x, want the host with data", src.Instance)
	}

	// the gateway serves too: the third host takes the gateway's copy
	r.ins[0].AddPanel("navdata", &navdata.Server{Dir: gw})
	waitFor(t, "the third host picks the gateway", 4*time.Second, func() bool {
		src, ok := navdata.Pick(r.ins[2].Directory())
		return ok && src.Instance == r.ins[0].ID()
	})
	if _, err := navdata.Fetch(context.Background(), r.ins[2], dst, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "airports.csv")); string(b) != "id,ident\n1,GATE\n" {
		t.Fatalf("airports.csv = %q, want the gateway's", b)
	}
	// the gateway never picks its own panel
	if src, ok := navdata.Pick(r.ins[0].Directory()); !ok || src.Instance != r.ins[1].ID() {
		t.Fatalf("the gateway picked %x (ok=%v), want the other host", src.Instance, ok)
	}
}
