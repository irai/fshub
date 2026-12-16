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
	// the departure and the approach are flown on plates
	if dep := first.Plates["mecko1"]; dep.Kind != PlateDeparture || dep.Airport != "YSBK" {
		t.Errorf("departure plate %+v", dep)
	}
	on := map[string]int{}
	for _, p := range first.Parts {
		for _, s := range p.Steps {
			on[s.Plate]++
		}
	}
	if on["mecko1"] != 4 || on["rnp35"] != 2 {
		t.Errorf("steps on plates %v; want 4 on mecko1 and 2 on rnp35", on)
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
		"path without to":    `{"id":"x","title":"x","parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S","path":{"angle_deg":3,"to_alt_ft":900}}]}]}`,
		"path and level":     `{"id":"x","title":"x","parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S","to":"B","alt_ft":3000,"path":{"angle_deg":3,"to_alt_ft":900}}]}]}`,
		"path without from":  `{"id":"x","title":"x","parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S","to":"B","path":{"to_alt_ft":900,"from_alt_ft":3000}}]}]}`,
		"path climbs":        `{"id":"x","title":"x","parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S","from":"A","to":"B","path":{"to_alt_ft":3000,"from_alt_ft":900}}]}]}`,
		"path below minimum": `{"id":"x","title":"x","parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S","to":"B","min_alt_ft":1200,"path":{"angle_deg":3,"to_alt_ft":900}}]}]}`,
		"maximum below min":  `{"id":"x","title":"x","parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S","min_alt_ft":4000,"max_alt_ft":3000}]}]}`,
		"plan and leg":       `{"id":"x","title":"x","parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S","follow_plan":true,"to":"B"}]}]}`,
		"hold and level":     `{"id":"x","title":"x","parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S","hold_level":true,"alt_ft":3000}]}]}`,
		"heading 400":        `{"id":"x","title":"x","parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S","hdg_deg":400}]}]}`,
		"speeds crossed":     `{"id":"x","title":"x","limits":{"ias_min_kt":90},"parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S","limits":{"ias_max_kt":80}}]}]}`,
		"negative sink":      `{"id":"x","title":"x","limits":{"sink_max_fpm":-1000},"parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S"}]}]}`,
		"unknown plate":      `{"id":"x","title":"x","parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S","plate":"app"}]}]}`,
		"plate kind":         `{"id":"x","title":"x","plates":{"app":{"airport":"XMPA","kind":"sid","name":"X1"}},"parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S"}]}]}`,
		"plate with no name": `{"id":"x","title":"x","plates":{"app":{"airport":"XMPA","kind":"approach"}},"parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S"}]}]}`,
		"plate and a leg":    `{"id":"x","title":"x","plates":{"app":{"airport":"XMPA","kind":"approach","name":"RNAV 35"}},"parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S","plate":"app","to":"B"}]}]}`,
		"plate_to alone":     `{"id":"x","title":"x","parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S","plate_to":"B"}]}]}`,
		"QNH in inches":      `{"id":"x","title":"x","qnh_hpa":29.92,"parts":[{"id":"p","title":"P","steps":[{"id":"s","title":"S"}]}]}`,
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
	if s := get("/profile.json"); strings.TrimSpace(s) != `{"profiles":[]}` {
		t.Fatalf("profiles before a lesson: %s", s)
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

// approachLesson holds the student to an approach: a level segment, a 3
// degree path, a minimum, and the limits of a stable approach.
const approachLesson = `{"id":"kxmp-rnp","title":"An approach","qnh_hpa":1013,
 "limits":{"bank_max_deg":30},
 "parts":[{"id":"app","title":"Approach","steps":[
  {"id":"final","title":"Final","from":"FAF","to":"RW","track_nm":0.3,"min_alt_ft":700,
   "path":{"angle_deg":3,"to_alt_ft":750,"from_alt_ft":2500},
   "limits":{"ias_min_kt":70,"ias_max_kt":100,"sink_max_fpm":1000},
   "until":{"within_nm":0.5,"of":"RW"}},
  {"id":"landed","title":"Landing","until":{"ias_below":40}}]}]}`

// The fields of an approach parse, and the page says what the step holds
// the student to.
func TestApproachLesson(t *testing.T) {
	l, err := ParseStrict([]byte(approachLesson))
	if err != nil {
		t.Fatal(err)
	}
	s := &l.Parts[0].Steps[0]
	if lim := l.LimitsFor(s); lim != (Limits{IASMinKt: 70, IASMaxKt: 100, BankMaxDeg: 30, SinkMaxFPM: 1000}) {
		t.Fatalf("limits = %+v", lim)
	}
	if !l.Checks(s) || !l.Checks(&l.Parts[0].Steps[1]) || l.Tolerances.PathFt != Defaults.PathFt {
		t.Fatalf("checks or tolerances wrong: %+v", l.Tolerances)
	}
	got := strings.Join(targets(l, s), " | ")
	want := "Not below 700 ft | Descent path 3° to 750 ft at RW | Speed 70 to 100 kt | Bank 30° or less | Descent 1000 ft/min or less | QNH 1013 | Planned track FAF to RW"
	if got != want {
		t.Fatalf("targets = %s", got)
	}
	if e := NewMonitor(l, 0, testResolver).Ends(l.Parts[0].Steps[1].Until); e != "you are slower than 40 kt" {
		t.Fatalf("ends = %q", e)
	}
}

// An instructor uploads a lesson from the page: it is checked strictly,
// kept in the lessons folder, listed as the user's, and can be downloaded
// and replaced. A bad file is refused with what is wrong, and nothing is
// kept.
func TestUpload(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "lessons") // not there yet
	p := New(nil, dir)
	srv := httptest.NewServer(p.Handler())
	t.Cleanup(srv.Close)
	upload := func(src string) (int, string) {
		r, err := http.Post(srv.URL+"/upload", "application/json", strings.NewReader(src))
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	for name, c := range map[string]struct{ src, want string }{
		"misspelt field": {strings.Replace(approachLesson, "min_alt_ft", "min_alt_feet", 1), `unknown field "min_alt_feet"`},
		"bad path":       {strings.Replace(approachLesson, `"to":"RW",`, "", 1), `a path needs "to"`},
		"id not a name":  {strings.Replace(approachLesson, "kxmp-rnp", "../evil", 1), "names the file"},
		"too large":      {`{"id":"big","title":"` + strings.Repeat("x", maxLesson) + `"}`, "larger than 1 MB"},
	} {
		if code, msg := upload(c.src); code != http.StatusBadRequest || !strings.Contains(msg, c.want) {
			t.Errorf("%s: %d %q", name, code, msg)
		}
	}
	if files, _ := filepath.Glob(filepath.Join(filepath.Dir(dir), "*", "*")); len(files) != 0 {
		t.Fatalf("a refused lesson left files: %v", files)
	}

	if code, msg := upload(approachLesson); code != http.StatusNoContent {
		t.Fatalf("upload: %d %s", code, msg)
	}
	if _, err := os.Stat(filepath.Join(dir, "kxmp-rnp.json")); err != nil {
		t.Fatal(err)
	}
	user := func() (title string, isUser bool) {
		for _, l := range p.Snapshot().Lessons {
			if l.ID == "kxmp-rnp" {
				return l.Title, l.User
			}
		}
		return "", false
	}
	if title, isUser := user(); title != "An approach" || !isUser {
		t.Fatalf("the uploaded lesson is not listed as the user's: %q %v", title, isUser)
	}
	// uploaded again under another title: the same file is replaced
	if code, _ := upload(strings.Replace(approachLesson, "An approach", "The approach", 1)); code != http.StatusNoContent {
		t.Fatalf("second upload: %d", code)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if title, _ := user(); title != "The approach" || len(files) != 1 {
		t.Fatalf("title %q, files %v", title, files)
	}

	// the lesson comes back as a file that uploads again
	r, err := http.Get(srv.URL + "/lesson.json?id=kxmp-rnp")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if !strings.Contains(r.Header.Get("Content-Disposition"), `filename="kxmp-rnp.json"`) {
		t.Fatalf("headers = %v", r.Header)
	}
	if code, msg := upload(string(b)); code != http.StatusNoContent {
		t.Fatalf("the downloaded lesson does not upload: %d %s\n%s", code, msg, b)
	}
	if r, _ := http.Get(srv.URL + "/lesson.json?id=nope"); r.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown lesson: %d", r.StatusCode)
	}
}

// The debrief is served while a lesson runs and after it is stopped, until
// the next one starts.
func TestDebriefEndpoint(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mine.json"), []byte(userLesson), 0o644); err != nil {
		t.Fatal(err)
	}
	p := New(nil, dir)
	srv := httptest.NewServer(p.Handler())
	t.Cleanup(srv.Close)
	status := func() int {
		r, err := http.Get(srv.URL + "/debrief.json")
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if status() != http.StatusNotFound {
		t.Fatal("a debrief before any lesson")
	}
	if err := p.Start("mine", ""); err != nil {
		t.Fatal(err)
	}
	if status() != http.StatusOK || p.Snapshot().Debrief == nil {
		t.Fatal("no debrief while the lesson runs")
	}
	p.Stop()
	v := p.Snapshot()
	if status() != http.StatusOK || v.Run != nil || v.Debrief == nil || v.Debrief.LessonID != "mine" {
		t.Fatalf("no debrief after the stop: %+v", v.Debrief)
	}
	if last := v.Feed[len(v.Feed)-1].Text; last != "Lesson stopped. Nothing was checked." {
		t.Fatalf("feed ends %q", last)
	}
}
