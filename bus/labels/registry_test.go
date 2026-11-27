package labels

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite registry.lock and the golden corpus")

// registryLines renders every registry entry as one line.
func registryLines() []string {
	var out []string
	for _, l := range Table {
		out = append(out, fmt.Sprintf("label 0x%04X %s", uint16(l.Label), l.Name))
	}
	for _, c := range Commands {
		out = append(out, fmt.Sprintf("cmd 0x%04X %s", uint16(c.Cmd), c.Name))
	}
	for _, p := range PanelTypes {
		out = append(out, fmt.Sprintf("type 0x%04X %s %s", uint16(p.Code), p.Name, p.Short))
	}
	for _, v := range SimVars {
		out = append(out, fmt.Sprintf("simvar %d %s", v.Num, v.Name))
	}
	for _, s := range SysNames {
		out = append(out, fmt.Sprintf("sys %d %s", s.Num, s.Name))
	}
	for _, s := range SimFailureNames {
		out = append(out, fmt.Sprintf("failure %d %s", s.Num, s.Name))
	}
	return out
}

// TestRegistryLock enforces the append-only rule: every entry in
// registry.lock must still exist unchanged. New entries are fine; run
// `go test ./bus/labels -update` to add them to the lock.
func TestRegistryLock(t *testing.T) {
	current := registryLines()
	if *update {
		if err := os.WriteFile("registry.lock", []byte(strings.Join(current, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	have := map[string]bool{}
	for _, l := range current {
		have[l] = true
	}
	f, err := os.Open("registry.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !have[line] {
			t.Errorf("registry entry changed or removed: %q (registries are append-only)", line)
		}
	}
}

func TestRegistryUnique(t *testing.T) {
	seen := map[string]bool{}
	check := func(kind string, n uint16, name string) {
		k := fmt.Sprintf("%s %d", kind, n)
		if seen[k] {
			t.Errorf("duplicate %s number 0x%04X (%s)", kind, n, name)
		}
		seen[k] = true
		if n >= 0x8000 {
			t.Errorf("%s %s uses the private range 0x%04X", kind, name, n)
		}
	}
	for _, l := range Table {
		check("label", uint16(l.Label), l.Name)
	}
	for _, c := range Commands {
		check("cmd", uint16(c.Cmd), c.Name)
	}
	for _, p := range PanelTypes {
		check("type", uint16(p.Code), p.Name)
	}
	for _, v := range SimVars {
		check("simvar", v.Num, v.Name)
	}
	for _, s := range SysNames {
		check("sys", s.Num, s.Name)
	}
	for _, s := range SimFailureNames {
		check("failure", s.Num, s.Name)
	}
}
