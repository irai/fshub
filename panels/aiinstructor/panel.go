// Package aiinstructor is the flight instructor panel (AI#n). The student
// picks a lesson on its page, sets the aircraft and the flight plan up in
// the simulator, and flies. The panel follows the flight and says what a
// flight instructor and ATC would: the calls to make, what ATC answers, and
// a correction when the aircraft leaves the planned track or altitude, is
// on the wrong frequency or has the wrong squawk.
//
// It only reads the bus (position, air data, radios, transponder, flight
// plans) and writes nothing to the simulator or to other panels. The
// checks are plain Go (monitor.go) and need no network. A voice model that
// listens to the student's calls and speaks for ATC is the next stage; it
// will choose words, never numbers. See README.md.
package aiinstructor

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/navbus"
)

// Type is the panel type name.
const Type = "fshub.aiinstructor"

func init() {
	panels.Register(panels.Info{Type: Type, Title: "Flight instructor (lessons)", User: true, Page: true,
		New: func(cfg panels.Config) (bus.Panel, error) {
			env, _ := cfg.Env.(*navbus.Env)
			dir := ""
			if d, err := os.UserConfigDir(); err == nil {
				dir = filepath.Join(d, "fshub", "lessons")
			}
			return New(env, dir), nil
		}})
}

// feedMax is how many lines of the feed the panel keeps.
const feedMax = 300

// Panel is the flight instructor. Its exported methods are safe for
// concurrent use.
type Panel struct {
	env *navbus.Env // navigation data to find waypoints in, or nil
	dir string      // the user's lessons folder, or ""

	mu      sync.Mutex
	port    bus.Port
	lessons []*Lesson
	notes   []string // lesson files that could not be used
	mon     *Monitor
	feed    []Event
	seq     int // number of feed lines ever added, so the page finds new ones
	st      State
	// the flight plans of the navigators on the bus, and where their
	// waypoints are
	plans   map[bus.Addr][]string
	planPos map[string]geo.LatLon
}

// New returns a flight instructor. env may be nil: waypoints are then
// found only in the student's flight plan and the lesson's own points. dir
// is the folder of the user's lessons, or "".
func New(env *navbus.Env, dir string) *Panel {
	p := &Panel{env: env, dir: dir, plans: map[bus.Addr][]string{}, planPos: map[string]geo.LatLon{}}
	p.lessons, p.notes = Load(dir)
	return p
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSoftware)
	d.Impl = "fshub flight instructor"
	d.Roles = []string{"flight-instructor"}
	return d
}

// reads are the labels the panel reads.
var reads = []labels.Label{labels.GPSPosition, labels.AirData, labels.SimInfo, labels.ComNav, labels.Xpdr, labels.SimFlightPlan}

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	ch := port.Subscribe(reads...) // so the sim panel sends them; read with Latest
	navbus.WatchPlans(port, p.setPlan)
	p.mu.Lock()
	p.port = port
	p.mu.Unlock()
	p.env.SyncSim(ctx, port) // the gateway's airports and fixes, to find a lesson's waypoints in
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ch:
		case now := <-t.C:
			p.tick(now, port)
		}
	}
}

// setPlan keeps a navigator's flight plan: its idents, to check what the
// student entered, and its positions, for waypoints this host's data lacks.
func (p *Panel) setPlan(owner bus.Addr, sp nav.SharedPlan) {
	wps := sp.Legs
	if len(wps) == 0 {
		wps = sp.Waypoints
	}
	if sp.Direct != nil {
		wps = append(append([]nav.SharedWaypoint{}, wps...), *sp.Direct)
	}
	ids := make([]string, 0, len(wps))
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, w := range wps {
		id := strings.ToUpper(strings.TrimSpace(w.Ident))
		if id == "" {
			continue
		}
		ids = append(ids, id)
		if w.Lat != 0 || w.Lon != 0 {
			p.planPos[id] = geo.LatLon{Lat: w.Lat, Lon: w.Lon}
		}
	}
	p.plans[owner] = ids
}

// read gathers the state from the bus.
func (p *Panel) read(port bus.Port) State {
	var st State
	if s, ok := port.Latest(labels.GPSPosition, 0); ok && s.Status == bus.Normal {
		g := labels.DecodeGPSPosition(s.Rec)
		st.Valid, st.Pos, st.AltFt = true, geo.LatLon{Lat: g.Lat, Lon: g.Lon}, float64(g.AltFt)
	}
	if s, ok := port.Latest(labels.AirData, 0); ok && s.Status == bus.Normal {
		d := labels.DecodeAirData(s.Rec)
		st.IASKt, st.VSFPM = float64(d.IAS), float64(d.VSFPM)
		if d.AltIndFt != 0 {
			st.AltFt = float64(d.AltIndFt) // the altimeter is what the student flies
		}
	}
	if s, ok := port.Latest(labels.SimInfo, 0); ok {
		st.MagVar = float64(labels.DecodeSimInfo(s.Rec).MagVar)
	}
	if s, ok := port.Latest(labels.ComNav, 0); ok {
		st.Com1 = labels.DecodeComNav(s.Rec).Com1A
	}
	if s, ok := port.Latest(labels.Xpdr, 0); ok {
		st.Squawk = labels.DecodeXpdr(s.Rec).Code
	}
	if s, ok := port.Latest(labels.SimFlightPlan, 0); ok {
		var ids []string
		for _, it := range s.Items() {
			ids = append(ids, strings.ToUpper(labels.DecodeSimLeg(it).Ident))
		}
		if len(ids) > 0 {
			st.Plans = append(st.Plans, ids)
		}
	}
	p.mu.Lock()
	for _, ids := range p.plans {
		st.Plans = append(st.Plans, ids)
	}
	p.mu.Unlock()
	return st
}

func (p *Panel) tick(now time.Time, port bus.Port) {
	st := p.read(port)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.st = st
	if p.mon != nil {
		p.add(p.mon.Tick(now, st)...)
	}
}

// add appends to the feed. The caller holds mu.
func (p *Panel) add(ev ...Event) {
	p.feed = append(p.feed, ev...)
	p.seq += len(ev)
	if n := len(p.feed) - feedMax; n > 0 {
		p.feed = append([]Event{}, p.feed[n:]...)
	}
}

// resolver finds waypoints for a lesson: its own points, then this host's
// navigation data, then the student's flight plan. The monitor calls it,
// and the monitor always runs with mu held, so it reads planPos directly.
func (p *Panel) resolver(l *Lesson) Resolver {
	return func(ident string, near geo.LatLon) (geo.LatLon, bool) {
		id := strings.ToUpper(strings.TrimSpace(ident))
		if pt, ok := l.Points[id]; ok {
			return geo.LatLon{Lat: pt.Lat, Lon: pt.Lon}, true
		}
		if p.env != nil && p.env.DB != nil {
			if ws := p.env.DB.Find(id, near); len(ws) > 0 {
				return ws[0].Pos, true
			}
		}
		pos, ok := p.planPos[id]
		return pos, ok
	}
}

// ErrNoLesson is returned by Start for an unknown lesson or part.
var ErrNoLesson = errors.New("aiinstructor: no such lesson or part")

// Start begins a lesson at one of its parts ("" is the first). A lesson
// already running is replaced.
func (p *Panel) Start(lessonID, partID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, l := range p.lessons {
		if l.ID != lessonID {
			continue
		}
		part := 0
		if partID != "" {
			part = -1
			for i := range l.Parts {
				if l.Parts[i].ID == partID {
					part = i
				}
			}
			if part < 0 {
				return ErrNoLesson
			}
		}
		p.mon = NewMonitor(l, part, p.resolver(l))
		p.feed = nil
		p.add(Event{At: time.Now(), Who: WhoInstructor, Text: "Lesson: " + l.Title + ". " + l.Parts[part].Title + "."})
		return nil
	}
	return ErrNoLesson
}

// Stop ends the running lesson. The feed stays for the debrief.
func (p *Panel) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mon != nil {
		p.add(Event{At: time.Now(), Who: WhoInstructor, Text: "Lesson stopped."})
	}
	p.mon = nil
}

// Next ends the current step: the student has done it, or skips it.
func (p *Panel) Next() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mon != nil {
		p.mon.Next()
		if p.mon.Done() {
			p.add(Event{At: time.Now(), Who: WhoInstructor, Text: "Lesson complete."})
		}
	}
}

// Back returns to the previous step.
func (p *Panel) Back() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mon != nil {
		p.mon.Back()
	}
}

// Reload reads the lesson files again, so an edited lesson can be used
// without restarting fshub. A running lesson keeps the version it started.
func (p *Panel) Reload() {
	ls, notes := Load(p.dir)
	p.mu.Lock()
	p.lessons, p.notes = ls, notes
	p.mu.Unlock()
}

// View is the page's state.
type View struct {
	Lessons []LessonView `json:"lessons"`
	Notes   []string     `json:"notes,omitempty"`
	Dir     string       `json:"dir,omitempty"`
	Run     *RunView     `json:"run,omitempty"`
	Bus     bool         `json:"bus"` // the panel has joined the bus
	Acft    AcftView     `json:"acft"`
	Feed    []Event      `json:"feed"`
	Seq     int          `json:"seq"`
}

// LessonView is a lesson in the list.
type LessonView struct {
	ID      string     `json:"id"`
	Title   string     `json:"title"`
	Summary string     `json:"summary,omitempty"`
	Parts   []PartView `json:"parts"`
}

// PartView is a part the student can start from.
type PartView struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// RunView is the running lesson.
type RunView struct {
	Lesson   string         `json:"lesson"`
	Part     string         `json:"part"`
	PartN    int            `json:"partN"`
	Parts    int            `json:"parts"`
	Step     string         `json:"step"`
	StepN    int            `json:"stepN"`
	Steps    int            `json:"steps"`
	Do       string         `json:"do,omitempty"`
	Calls    []Call         `json:"calls,omitempty"`
	Targets  []string       `json:"targets,omitempty"`
	Ends     string         `json:"ends"`
	Findings []Finding      `json:"findings,omitempty"`
	Missing  []string       `json:"missing,omitempty"`
	Raised   map[string]int `json:"raised,omitempty"`
	Done     bool           `json:"done"`
}

// AcftView is the aircraft as the instructor sees it.
type AcftView struct {
	Valid  bool    `json:"valid"`
	AltFt  float64 `json:"altFt"`
	IASKt  float64 `json:"iasKt"`
	Com1   string  `json:"com1"`
	Squawk string  `json:"squawk"`
	Plans  int     `json:"plans"`
}

// Snapshot returns the page's state.
func (p *Panel) Snapshot() View {
	p.mu.Lock()
	defer p.mu.Unlock()
	v := View{Notes: p.notes, Dir: p.dir, Bus: p.port != nil, Feed: append([]Event{}, p.feed...), Seq: p.seq,
		Acft: AcftView{Valid: p.st.Valid, AltFt: p.st.AltFt, IASKt: p.st.IASKt, Com1: p.st.Com1, Squawk: p.st.Squawk, Plans: len(p.st.Plans)}}
	for _, l := range p.lessons {
		lv := LessonView{ID: l.ID, Title: l.Title, Summary: l.Summary}
		for _, pt := range l.Parts {
			lv.Parts = append(lv.Parts, PartView{ID: pt.ID, Title: pt.Title})
		}
		v.Lessons = append(v.Lessons, lv)
	}
	if m := p.mon; m != nil {
		l := m.L
		pi, si := m.Position()
		part := &l.Parts[pi]
		r := &RunView{Lesson: l.Title, Part: part.Title, PartN: pi + 1, Parts: len(l.Parts), StepN: si + 1, Steps: len(part.Steps),
			Findings: m.Findings(), Missing: m.Missing, Raised: m.Raised, Done: m.Done()}
		if s := m.Step(); s != nil {
			r.Step, r.Do, r.Ends = s.Title, l.Text(s.Do), m.Ends(s.Until)
			for _, c := range s.Calls {
				r.Calls = append(r.Calls, Call{Who: c.Who, Text: l.Text(c.Text)})
			}
			r.Targets = targets(l, s)
		}
		v.Run = r
	}
	return v
}

// targets lists what the step holds the student to.
func targets(l *Lesson, s *Step) []string {
	var out []string
	if s.AltFt > 0 {
		out = append(out, upper1(l.Authority(s))+" level "+feet(s.AltFt))
	}
	if s.MinAltFt > 0 {
		out = append(out, "Not below "+feet(s.MinAltFt))
	}
	if s.To != "" {
		from := "present position"
		if s.From != "" {
			from = s.From
		}
		out = append(out, upper1(l.Authority(s))+" track "+from+" to "+s.To)
	}
	if f, ok := l.Frequencies[s.Com]; ok {
		if f.MHz != "" {
			out = append(out, f.Name+" "+f.MHz)
		} else {
			out = append(out, f.Name+" (frequency not in the lesson)")
		}
	}
	if s.Squawk && l.Squawk != "" {
		out = append(out, "Squawk "+l.Squawk)
	}
	return out
}

//go:embed index.html
var indexHTML []byte

// Handler serves the instructor's page. URLs are relative, so it can be
// mounted under any prefix.
func (p *Panel) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})
	mux.HandleFunc("/state.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(p.Snapshot())
	})
	post := func(path string, fn func(r *http.Request) error) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				http.Error(w, "POST only", http.StatusMethodNotAllowed)
				return
			}
			if err := fn(r); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
	}
	post("/start", func(r *http.Request) error { return p.Start(r.FormValue("lesson"), r.FormValue("part")) })
	post("/stop", func(*http.Request) error { p.Stop(); return nil })
	post("/next", func(*http.Request) error { p.Next(); return nil })
	post("/back", func(*http.Request) error { p.Back(); return nil })
	post("/reload", func(*http.Request) error { p.Reload(); return nil })
	return mux
}

// upper1 capitalises the first letter of an ASCII word.
func upper1(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
