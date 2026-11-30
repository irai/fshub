package aiinstructor

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every built-in lesson parses, and the first one is there.
func TestBuiltinLessons(t *testing.T) {
	ls, notes := Load("")
	if len(notes) != 0 {
		t.Fatalf("built-in lessons with errors: %v", notes)
	}
	var first *Lesson
	for _, l := range ls {
		if l.ID == "ysbk-ybth-rnp35" {
			first = l
		}
	}
	if first == nil {
		t.Fatal("the Bankstown to Bathurst lesson is missing")
	}
	if len(first.Parts) != 4 || first.Tolerances.SettleSec != Defaults.SettleSec {
		t.Fatalf("parts %d, tolerances %+v", len(first.Parts), first.Tolerances)
	}
	// no placeholder is left unfilled
	for _, p := range first.Parts {
		for _, s := range p.Steps {
			for _, c := range s.Calls {
				if txt := first.Text(c.Text); strings.ContainsAny(txt, "{}") {
					t.Errorf("%s/%s: unfilled placeholder in %q", p.ID, s.ID, txt)
				}
			}
		}
	}
}

func TestParseRejects(t *testing.T) {
	for name, src := range map[string]string{
		"not JSON":           `{`,
		"no id":              `{"title":"x","parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S"}]}]}`,
		"no parts":           `{"id":"x","title":"x"}`,
		"no steps":           `{"id":"x","title":"x","parts":[{"id":"p","title":"P"}]}`,
		"unknown frequency":  `{"id":"x","title":"x","parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S","com":"tower"}]}]}`,
		"duplicate step":     `{"id":"x","title":"x","parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S"},{"id":"s","title":"S"}]}]}`,
		"within without of":  `{"id":"x","title":"x","parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S","until":{"within_nm":5}}]}]}`,
		"cleared below min":  `{"id":"x","title":"x","parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S","alt_ft":3000,"min_alt_ft":4000}]}]}`,
		"unknown caller":     `{"id":"x","title":"x","parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S","calls":[{"who":"tower","text":"hi"}]}]}]}`,
		"negative tolerance": `{"id":"x","title":"x","tolerances":{"alt_ft":-1},"parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S"}]}]}`,
	} {
		if _, err := Parse([]byte(src)); !errors.Is(err, ErrLesson) {
			t.Errorf("%s: err = %v, want ErrLesson", name, err)
		}
	}
}

const userLesson = `{"id":"mine","title":"A circuit","parts":[
 {"id":"one","title":"First","steps":[{"id":"s","title":"Brief","do":"Hello {callsign}."}]},
 {"id":"two","title":"Second","steps":[{"id":"s","title":"Fly"}]}]}`

// A user's lesson is listed with the built-in ones, a bad file is
// reported, and a user's lesson replaces a built-in one with its id.
func TestLoadUserLessons(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("mine.json", userLesson)
	write("bad.json", `{"id":"bad"}`)
	write("override.json", strings.Replace(userLesson, `"mine"`, `"ysbk-ybth-rnp35"`, 1))
	ls, notes := Load(dir)
	if len(notes) != 1 || !strings.HasPrefix(notes[0], "bad.json: ") {
		t.Fatalf("notes = %v", notes)
	}
	titles := map[string]string{}
	for _, l := range ls {
		titles[l.ID] = l.Title
	}
	if titles["mine"] != "A circuit" || titles["ysbk-ybth-rnp35"] != "A circuit" {
		t.Fatalf("lessons = %v", titles)
	}
}

// The page's endpoints: list, start at a part, next, back, stop.
func TestHandler(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mine.json"), []byte(userLesson), 0o644); err != nil {
		t.Fatal(err)
	}
	p := New(nil, dir)
	srv := httptest.NewServer(p.Handler())
	t.Cleanup(srv.Close)
	get := func(path string) string {
		r, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}
	post := func(path string, v url.Values) int {
		r, err := http.PostForm(srv.URL+path, v)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if !strings.Contains(get("/"), "<title>Flight instructor</title>") {
		t.Fatal("no page")
	}
	if s := get("/state.json"); !strings.Contains(s, `"id":"mine"`) || strings.Contains(s, `"run"`) {
		t.Fatalf("state before a lesson: %s", s)
	}
	if c := post("/start", url.Values{"lesson": {"nope"}}); c != http.StatusBadRequest {
		t.Fatalf("start of an unknown lesson: %d", c)
	}
	if r, _ := http.Get(srv.URL + "/next"); r.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /next: %d", r.StatusCode)
	}
	if c := post("/start", url.Values{"lesson": {"mine"}, "part": {"two"}}); c != http.StatusNoContent {
		t.Fatalf("start: %d", c)
	}
	v := p.Snapshot()
	if v.Run == nil || v.Run.PartN != 2 || v.Run.Step != "Fly" || v.Run.Ends != "you press Next" {
		t.Fatalf("run = %+v", v.Run)
	}
	post("/back", nil)
	if v = p.Snapshot(); v.Run.PartN != 1 || v.Run.Do != "Hello ." {
		t.Fatalf("after back: %+v", v.Run)
	}
	post("/next", nil)
	post("/next", nil)
	if v = p.Snapshot(); !v.Run.Done || !strings.Contains(v.Feed[len(v.Feed)-1].Text, "Lesson complete") {
		t.Fatalf("after the last next: %+v, feed %v", v.Run, v.Feed)
	}
	post("/stop", nil)
	if v = p.Snapshot(); v.Run != nil {
		t.Fatal("still running after stop")
	}
}
