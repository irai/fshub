package aircraft

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/irai/fshub/bus/labels"
)

func TestGenericNamesAreRegistered(t *testing.T) {
	for name, b := range Generic().Systems {
		if _, ok := labels.SysByName(name); !ok {
			t.Errorf("%s is not in labels.SysNames", name)
		}
		if b.MSFS == nil && b.XPlane == nil {
			t.Errorf("%s binds nothing", name)
		}
	}
}

func TestChooseAndLoad(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "dakota.json"), []byte(`{"match":["Dakota"],"systems":{"LIGHT_LANDING":{"msfs":{"read":"(L:LANDING_SW)","write":"{v} (>L:LANDING_SW)"}}}}`), 0o644)
	os.WriteFile(filepath.Join(dir, "broken.json"), []byte(`{`), 0o644)
	files, errs := Load(dir)
	if len(files) != 1 || len(errs) != 1 || files[0].Name != "dakota" {
		t.Fatalf("Load: %+v %v", files, errs)
	}
	p := Choose("Piper PA-28-236 Dakota Asobo", files)
	if p.Name != "dakota" || p.Systems["LIGHT_LANDING"].MSFS.Write != "{v} (>L:LANDING_SW)" {
		t.Fatalf("Dakota profile %+v", p.Systems["LIGHT_LANDING"])
	}
	if p.Systems["LIGHT_TAXI"].MSFS == nil {
		t.Fatal("entries the file leaves out come from Generic")
	}
	if g := Choose("Cessna 172", files); g.Name != "Generic" {
		t.Fatalf("Cessna got %s", g.Name)
	}
	if none, _ := Load(filepath.Join(dir, "nope")); len(none) != 0 {
		t.Fatal("missing folder")
	}
}

func TestCode(t *testing.T) {
	for tmpl, want := range map[string]string{"{v} (>K:X)": "1 (>K:X)", "{n} 0 >": "1 0 >"} {
		if got := Code(tmpl, 1); got != want {
			t.Errorf("Code(%q) = %q, want %q", tmpl, got, want)
		}
	}
	if got := Code("{v}", 0.25); got != "0.25" {
		t.Errorf("0.25 -> %q", got)
	}
	if got := Code("{v}", -1); got != "-1" {
		t.Errorf("-1 -> %q", got)
	}
}
