package navdata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var goodFiles = map[string]string{
	"airports.csv":            "ident,type,name,latitude_deg,longitude_deg\nXMPA,small_airport,Example,-33.9,151.0\n",
	"navaids.csv":             "ident,name,type,frequency_khz,latitude_deg,longitude_deg\nXMP,Example,VOR-DME,115400,-33.9,151.0\n",
	"runways.csv":             "airport_ident,length_ft\nXMPA,3000\n",
	"airport-frequencies.csv": "airport_ident,type,frequency_mhz\nXMPA,TWR,120.5\n",
}

func serve(t *testing.T, files map[string]string) string {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := files[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(b))
	}))
	t.Cleanup(s.Close)
	return s.URL + "/"
}

func TestDownload(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fshub", "navdata") // neither is there yet
	var last int64
	if err := Download(context.Background(), http.DefaultClient, serve(t, goodFiles), dir, func(n int64) { last = n }); err != nil {
		t.Fatal(err)
	}
	size := 0
	for f, want := range goodFiles {
		b, _ := os.ReadFile(filepath.Join(dir, f))
		if string(b) != want {
			t.Errorf("%s: %q", f, b)
		}
		size += len(want)
	}
	if !Have(dir) || last != int64(size) {
		t.Errorf("have %t, progress %d of %d", Have(dir), last, size)
	}
}

// A download that fails leaves the files that are there, and nothing else.
func TestDownloadFails(t *testing.T) {
	with := func(name, body string) map[string]string {
		m := map[string]string{}
		for k, v := range goodFiles {
			m[k] = v
		}
		if m[name] = body; body == "" {
			delete(m, name)
		}
		return m
	}
	for name, files := range map[string]map[string]string{
		"one is missing": with("runways.csv", ""),
		"a web page":     with("airports.csv", "<html>Please sign in to the hotel network</html>"),
		"no navaids":     with("navaids.csv", "ident,type\n"),
	} {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			dir := filepath.Join(parent, "navdata")
			os.Mkdir(dir, 0o755)
			os.WriteFile(filepath.Join(dir, "airports.csv"), []byte("old"), 0o644)
			if err := Download(context.Background(), http.DefaultClient, serve(t, files), dir, nil); err == nil {
				t.Fatal("no error")
			}
			b, _ := os.ReadFile(filepath.Join(dir, "airports.csv"))
			l, _ := os.ReadDir(parent)
			if string(b) != "old" || len(l) != 1 {
				t.Fatalf("airports.csv %q, %d folders", b, len(l))
			}
		})
	}
}
