package install

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func pkg(version string) fstest.MapFS {
	return fstest.MapFS{
		"manifest.json":             {Data: []byte(`{"creator":"fshub","title":"fshub bridge","package_version":"` + version + `"}`)},
		"layout.json":               {Data: []byte(`{"content":[]}`)},
		"modules/fshub_bridge.wasm": {Data: []byte("wasm " + version)},
	}
}

// community makes <tmp>/Packages/Community, as MSFS lays it out.
func community(t *testing.T) string {
	c := filepath.Join(t.TempDir(), "Packages", "Community")
	if err := os.MkdirAll(c, 0o755); err != nil {
		t.Fatal(err)
	}
	return c
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// noLeftovers checks that only our package (and what was there) remains:
// MSFS would load a stray copy with a manifest as a second package.
func noLeftovers(t *testing.T, c string, want ...string) {
	t.Helper()
	for _, dir := range []string{c, filepath.Dir(c)} {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			ok := e.Name() == "Community" && dir != c
			for _, w := range want {
				ok = ok || (dir == c && e.Name() == w)
			}
			if !ok {
				t.Errorf("unexpected %s in %s", e.Name(), dir)
			}
		}
	}
}

func TestInstallFresh(t *testing.T) {
	c := community(t)
	r, err := Install(pkg("0.1.0"), c)
	if err != nil {
		t.Fatal(err)
	}
	if r.Action != Installed || r.Version != "0.1.0" {
		t.Fatalf("result %+v", r)
	}
	if got := readFile(t, filepath.Join(c, "fshub-bridge", "modules", "fshub_bridge.wasm")); got != "wasm 0.1.0" {
		t.Fatalf("wasm = %q", got)
	}
	noLeftovers(t, c, "fshub-bridge")

	// a second start finds it current
	r, err = Install(pkg("0.1.0"), c)
	if err != nil || r.Action != Current {
		t.Fatalf("second run: %+v %v", r, err)
	}
}

func TestInstallUpdatesOlder(t *testing.T) {
	c := community(t)
	dest := filepath.Join(c, "fshub-bridge")
	writeFile(t, filepath.Join(dest, "manifest.json"), `{"creator":"fshub","package_version":"0.1.9"}`)
	writeFile(t, filepath.Join(dest, "modules", "stale.wasm"), "old")
	r, err := Install(pkg("0.1.10"), c)
	if err != nil {
		t.Fatal(err)
	}
	if r.Action != Updated || r.Old != "0.1.9" {
		t.Fatalf("result %+v", r)
	}
	if _, err := os.Stat(filepath.Join(dest, "modules", "stale.wasm")); !os.IsNotExist(err) {
		t.Fatal("files of the old version remain")
	}
	if got := readFile(t, filepath.Join(dest, "modules", "fshub_bridge.wasm")); got != "wasm 0.1.10" {
		t.Fatalf("wasm = %q", got)
	}
	noLeftovers(t, c, "fshub-bridge")
}

func TestInstallKeepsNewerAndOthers(t *testing.T) {
	tests := []struct {
		name     string
		manifest string // "" = folder with no manifest
		want     Action
	}{
		{"newer installed", `{"creator":"fshub","package_version":"0.2.0"}`, Current},
		{"another creator", `{"creator":"someone","package_version":"9.0.0"}`, Skipped},
		{"no manifest", "", Skipped},
	}
	for _, tt := range tests {
		c := community(t)
		dest := filepath.Join(c, "fshub-bridge")
		marker := filepath.Join(dest, "theirs.txt")
		writeFile(t, marker, "keep")
		if tt.manifest != "" {
			writeFile(t, filepath.Join(dest, "manifest.json"), tt.manifest)
		}
		r, err := Install(pkg("0.1.0"), c)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if r.Action != tt.want {
			t.Errorf("%s: action %v, want %v", tt.name, r.Action, tt.want)
		}
		if readFile(t, marker) != "keep" {
			t.Errorf("%s: folder was changed", tt.name)
		}
	}
	// other packages in Community are never touched
	c := community(t)
	writeFile(t, filepath.Join(c, "realsimgear-msfs-connector", "manifest.json"), "{}")
	if _, err := Install(pkg("0.1.0"), c); err != nil {
		t.Fatal(err)
	}
	noLeftovers(t, c, "fshub-bridge", "realsimgear-msfs-connector")
}

func TestNewer(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"0.2.0", "0.1.0", true},
		{"0.1.10", "0.1.9", true},
		{"0.1.0", "0.1.0", false},
		{"0.1", "0.1.0", false},
		{"1.0.0", "0.9.9", true},
		{"0.1.0", "0.2.0", false},
	}
	for _, tt := range tests {
		if got := newer(tt.a, tt.b); got != tt.want {
			t.Errorf("newer(%q, %q) = %v", tt.a, tt.b, got)
		}
	}
}

// Both the Store and the Steam UserCfg.opt are read; a Community folder
// that doesn't exist is left out.
func TestCommunityDirs(t *testing.T) {
	root := t.TempDir()
	local, roaming := filepath.Join(root, "local"), filepath.Join(root, "roaming")
	store := filepath.Join(root, "store-packages")
	steam := filepath.Join(root, "steam-packages")
	os.MkdirAll(filepath.Join(store, "Community"), 0o755)
	os.MkdirAll(filepath.Join(steam, "Community"), 0o755)
	writeFile(t, filepath.Join(local, "Packages", "Microsoft.Limitless_8wekyb3d8bbwe", "LocalCache", "UserCfg.opt"),
		"Version 1\r\n{Graphics\r\n}\r\nInstalledPackagesPath \""+store+"\"\r\n")
	writeFile(t, filepath.Join(roaming, "Microsoft Flight Simulator 2024", "UserCfg.opt"),
		"InstalledPackagesPath \""+steam+"\"\n")
	env := map[string]string{"LOCALAPPDATA": local, "APPDATA": roaming}
	got := CommunityDirs(func(k string) string { return env[k] })
	want := []string{filepath.Join(store, "Community"), filepath.Join(steam, "Community")}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("CommunityDirs = %v, want %v", got, want)
	}

	os.RemoveAll(filepath.Join(steam, "Community"))
	if got := CommunityDirs(func(k string) string { return env[k] }); len(got) != 1 {
		t.Fatalf("missing Community folder listed: %v", got)
	}
	if got := CommunityDirs(func(string) string { return "" }); len(got) != 0 {
		t.Fatalf("no MSFS: %v", got)
	}
}
