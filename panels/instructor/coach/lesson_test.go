package coach

import (
	"errors"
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

// A lesson runs from the part it is started at, with Next, Back and Stop.
func TestRunLesson(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mine.json"), []byte(userLesson), 0o644); err != nil {
		t.Fatal(err)
	}
	p := New(nil, dir)
	if err := p.Start("nope", ""); !errors.Is(err, ErrNoLesson) {
		t.Fatalf("start of an unknown lesson: %v", err)
	}
	if _, ok := p.Debrief(); ok {
		t.Fatal("a debrief before any lesson")
	}
	if err := p.Start("mine", "two"); err != nil {
		t.Fatal(err)
	}
	v := p.Snapshot()
	if v.Run == nil || v.Run.PartN != 2 || v.Run.Step != "Fly" || v.Run.Ends != "you press Next" || v.Debrief == nil {
		t.Fatalf("run = %+v", v.Run)
	}
	p.Back()
	if v = p.Snapshot(); v.Run.PartN != 1 || v.Run.Do != "Hello ." {
		t.Fatalf("after back: %+v", v.Run)
	}
	p.Next()
	p.Next()
	if v = p.Snapshot(); !v.Run.Done || !strings.Contains(v.Feed[len(v.Feed)-1].Text, "Lesson complete") {
		t.Fatalf("after the last next: %+v, feed %v", v.Run, v.Feed)
	}
	p.Stop()
	if v = p.Snapshot(); v.Run != nil || v.Debrief == nil || v.Debrief.LessonID != "mine" {
		t.Fatalf("after stop: %+v, %+v", v.Run, v.Debrief)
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

// A lesson with a field nobody knows is used, with a note of what is wrong:
// a misspelt check would otherwise never be made, and nobody would know.
func TestMisspeltField(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.json"), []byte(strings.Replace(approachLesson, "min_alt_ft", "min_alt_feet", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	v := New(nil, dir).Snapshot()
	if len(v.Notes) != 1 || !strings.Contains(v.Notes[0], `unknown field "min_alt_feet"`) {
		t.Fatalf("notes = %v", v.Notes)
	}
	for _, l := range v.Lessons {
		if l.ID == "kxmp-rnp" && l.User {
			return
		}
	}
	t.Fatal("the lesson is not listed")
}

// A built-in lesson is copied to the lessons folder to be changed, and the
// copy takes its place. A file that is there is never written over.
func TestSaveCopy(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "lessons") // not there yet
	p := New(nil, dir)
	const id = "ysbk-ybth-rnp35"
	name, err := p.SaveCopy(id)
	if err != nil || filepath.Dir(name) != dir {
		t.Fatalf("%q, %v", name, err)
	}
	found := false
	v := p.Snapshot()
	for _, l := range v.Lessons {
		found = found || l.ID == id && l.User
	}
	if !found || len(v.Notes) != 0 {
		t.Fatalf("the copy is not used: %+v, notes %v", v.Lessons, v.Notes)
	}
	if _, err := p.SaveCopy(id); err == nil {
		t.Fatal("wrote over the instructor's file")
	}
	if _, err := p.SaveCopy("nope"); !errors.Is(err, ErrNoLesson) {
		t.Fatalf("unknown lesson: %v", err)
	}
	if _, err := New(nil, "").SaveCopy(id); err == nil {
		t.Fatal("saved with no folder")
	}
}

// The debrief of a stopped lesson is kept, and saved to a file.
func TestSaveDebrief(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mine.json"), []byte(userLesson), 0o644); err != nil {
		t.Fatal(err)
	}
	p := New(nil, dir)
	out := filepath.Join(t.TempDir(), "debriefs")
	if _, err := p.SaveDebrief(out); err == nil {
		t.Fatal("saved a debrief before any lesson")
	}
	if err := p.Start("mine", ""); err != nil {
		t.Fatal(err)
	}
	p.Stop()
	if f := p.Snapshot().Feed; f[len(f)-1].Text != "Lesson stopped. Nothing was checked." {
		t.Fatalf("feed ends %q", f[len(f)-1].Text)
	}
	name, err := p.SaveDebrief(out)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(name)
	if err != nil || !strings.Contains(string(b), `"lessonId": "mine"`) || strings.Contains(string(b), "rofiles") {
		t.Fatalf("%v: %s", err, b)
	}
}
