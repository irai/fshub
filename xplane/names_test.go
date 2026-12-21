package xplane

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// xplaneLists is the folder that holds X-Plane's own lists of datarefs and
// commands (DataRefs.txt and Commands.txt in Resources/plugins of an
// X-Plane install). The lists are X-Plane's files, so they are not in this
// repository: set XPLANE_DIR to the X-Plane folder to run these tests.
func xplaneLists(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("XPLANE_DIR")
	if dir == "" {
		t.Skip("XPLANE_DIR not set: the dataref and command lists come from an X-Plane install")
	}
	return filepath.Join(dir, "Resources", "plugins")
}

// xplaneNames reads the dataref or command names (the first field of each
// line) from one of X-Plane's lists.
func xplaneNames(t *testing.T, file string) map[string]bool {
	t.Helper()
	f, err := os.Open(filepath.Join(xplaneLists(t), file))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	names := map[string]bool{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		if fields := strings.Fields(sc.Text()); len(fields) > 0 && strings.HasPrefix(fields[0], "sim/") {
			names[fields[0]] = true
		}
	}
	return names
}

// Every dataref and command the package names must be in X-Plane's lists
// (DataRefs.txt and Commands.txt): X-Plane ignores a wrong
// name without an error, so a typo shows only as a control that does
// nothing (found 2026-11-26: servos_off, fdir_off and two GPS datarefs that
// do not exist).
func TestNamesExist(t *testing.T) {
	known := xplaneNames(t, "DataRefs.txt")
	for n := range xplaneNames(t, "Commands.txt") {
		known[n] = true
	}
	quoted := regexp.MustCompile(`"(sim/[^"]+)"`)
	index := regexp.MustCompile(`\[(\d+|%d)\]$`)
	files, _ := filepath.Glob("*.go")
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			for _, m := range quoted.FindAllStringSubmatch(line, -1) {
				name := index.ReplaceAllString(m[1], "")
				name = strings.ReplaceAll(name, "%d", "1") // a numbered radio, battery or engine
				if strings.Contains(name, "%s") {
					name = strings.ReplaceAll(name, "%s", tfNames[0])
				}
				if !known[name] {
					t.Errorf("%s:%d: %s is not in X-Plane's dataref or command list", file, i+1, m[1])
				}
			}
		}
	}
}

// Array elements are named in the package with an index; the names built
// at run time must be known too.
func TestBuiltNamesExist(t *testing.T) {
	known := xplaneNames(t, "DataRefs.txt")
	index := regexp.MustCompile(`\[\d+\]$`)
	var all []dataRef
	all = append(all, aircraftDataRefs...)
	all = append(all, varTCASNum)
	for _, d := range all {
		if n := index.ReplaceAllString(d.name, ""); !known[n] {
			t.Errorf("%s is not in X-Plane's dataref list", d.name)
		}
	}
	for _, a := range []string{"throttle_ratio", "mixture_ratio", "prop_ratio", "throttle_beta_rev_ratio"} {
		for _, n := range []string{"sim/cockpit2/engine/actuators/" + a, "sim/cockpit2/engine/actuators/" + a + "_all"} {
			if !known[n] {
				t.Errorf("%s is not in X-Plane's dataref list", n)
			}
		}
	}
}

func TestTitle(t *testing.T) {
	var b [titleLen]byte
	copy(b[:], "Cessna 172 SP")
	if got := xplaneTitle(b); got != "Cessna 172 SP" {
		t.Errorf("title %q", got)
	}
	for i, d := range varTitle {
		if c, ok := titleChar(d.id); !ok || c != i {
			t.Errorf("titleChar(%d) = %d, %v; want %d", d.id, c, ok, i)
		}
	}
	if _, ok := titleChar(varNumEngines.id); ok {
		t.Error("an engine dataref read as a title character")
	}
}
