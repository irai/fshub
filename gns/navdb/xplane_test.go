package navdb

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/irai/fshub/gns/geo"
)

// TestXPlaneFixFile: the earth_fix.dat of the install X-Plane records,
// Custom Data before default data, and "" with no X-Plane.
func TestXPlaneFixFile(t *testing.T) {
	settings, root := t.TempDir(), t.TempDir()
	if got := xplaneFixFile([]string{settings}); got != "" {
		t.Fatalf("no X-Plane: %q", got)
	}
	write := func(p string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("I\n1101 Version\n\n-33.710805556 150.299611111 KADOM ENRT YM\n99\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// X-Plane writes the folder with a trailing slash and a newline
	if err := os.WriteFile(filepath.Join(settings, "x-plane_install_12.txt"), []byte(root+"/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := xplaneFixFile([]string{settings}); got != "" {
		t.Fatalf("X-Plane without fixes: %q", got)
	}
	def := filepath.Join(root, "Resources", "default data", "earth_fix.dat")
	write(def)
	if got := xplaneFixFile([]string{settings}); got != def {
		t.Fatalf("default data: %q", got)
	}
	custom := filepath.Join(root, "Custom Data", "earth_fix.dat")
	write(custom)
	if got := xplaneFixFile([]string{settings}); got != custom {
		t.Fatalf("custom data: %q", got)
	}
	// the airspace file X-Plane ships is found the same way
	air := filepath.Join("airspaces", "airspace.txt")
	if got := xplaneFile([]string{settings}, air); got != "" {
		t.Fatalf("X-Plane without airspace: %q", got)
	}
	airDef := filepath.Join(root, "Resources", "default data", air)
	write(airDef)
	if got := xplaneFile([]string{settings}, air); got != airDef {
		t.Fatalf("airspace in default data: %q", got)
	}

	db := Demo()
	if err := LoadXPlaneFixFile(db, custom); err != nil {
		t.Fatal(err)
	}
	if l := db.FindKind("kadom", Intersection, geo.LatLon{Lat: -33.9, Lon: 151.1}); len(l) != 1 || l[0].Source != SourceXPlaneFix {
		t.Fatalf("KADOM after loading: %v", l)
	}
	if err := LoadXPlaneFixFile(db, filepath.Join(root, "missing.dat")); err == nil {
		t.Fatal("missing file: no error")
	}
}
