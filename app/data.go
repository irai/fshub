package app

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/app/sysui"
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navbus"
)

// The Data page: the data fshub brings in for the panels, where each kind
// comes from, and a switch for each kind and each source. Like the services,
// the data serves the whole cockpit, so the switches are in the cockpit
// profile and every host follows them (navbus.Env.Apply). Each host reports
// the sources it has (cockpit.DataReport), so the page is the same on all.

// setData starts the id of a data switch: "data:airports",
// "data:airports/simulator".
const setData = "data:"

// keyData starts the store key of a host's own copy of a data switch.
const keyData = "data."

// dataSource is what the page says about a source.
type dataSource struct {
	id, title string
	// where is said of a source that is not a file.
	where string
	// idle is its state while no host has it. "" leaves it off the page then.
	idle   string
	credit string
}

// dataKind is a band of the page.
type dataKind struct {
	id, title, note string
	off             string // what is lost while it is off
	unit            string // what is counted
	none            string // said with no source to show
	sources         []dataSource
}

const (
	creditOurAirports = "OurAirports: public domain."
	creditMSFS        = "MS Flight Simulator: licensed with your copy of Microsoft Flight Simulator. Used in this cockpit only."
	creditXPlane      = "X-Plane: licensed with your copy of X-Plane. fshub reads the file and never copies it to another host."
	viaGateway        = "the simulator's own database, through the gateway"
	noFiles           = "No files"
	waitsForSim       = "Waits for the simulator"
)

var (
	srcOurAirports = dataSource{id: panels.SourceOurAirports, title: "OurAirports", idle: noFiles, credit: creditOurAirports}
	srcMSFS        = dataSource{id: panels.SourceSimulator, title: "MS Flight Simulator", where: viaGateway, idle: waitsForSim, credit: creditMSFS}
	srcBuiltin     = dataSource{id: panels.SourceBuiltin, title: "Built-in sample", where: "around Sydney, used when there are no OurAirports files",
		credit: "Built-in sample: made by hand for fshub, with approximate positions. Not for real navigation."}
)

// dataKinds are the bands of the page, in order. The sources of a kind are
// in the order they are used in.
var dataKinds = []dataKind{
	{id: panels.DataAirports, title: "Airports", note: "Airports, runways and frequencies", unit: "airports",
		off:     "Panels find and draw no airports, and list none as nearest.",
		sources: []dataSource{srcOurAirports, srcBuiltin, srcMSFS}},
	{id: panels.DataNavaids, title: "Navaids", note: "VORs and NDBs", unit: "navaids",
		off:     "Panels find and draw no VORs or NDBs. Tuning a radio still works. The simulator lists some navaids as fixes too: those stay.",
		sources: []dataSource{srcMSFS, {id: panels.SourceXPlane, title: "X-Plane", credit: creditXPlane}, srcOurAirports, srcBuiltin}},
	{id: panels.DataFixes, title: "Fixes", note: "Enroute and terminal waypoints", unit: "fixes",
		off:     "Panels find and draw no fixes. A flight plan keeps the ones it has.",
		sources: []dataSource{{id: panels.SourceXPlane, title: "X-Plane", credit: creditXPlane}, srcBuiltin, srcMSFS}},
	{id: panels.DataVFR, title: "VFR waypoints", note: "Visual reporting and tracking points", unit: "waypoints",
		off: "Panels find and draw none of the waypoints of your file. The few that X-Plane and the simulator list among their fixes stay.",
		sources: []dataSource{{id: panels.SourceFile, title: "VFR waypoint file", idle: "Not imported",
			credit: "VFR waypoint file: see the terms of the file you supplied. fshub reads it and never copies it to another host."}}},
	{id: panels.DataProcedures, title: "Procedures", note: "Departures, arrivals and approaches", unit: "airports",
		off: "Panels offer no departures, arrivals or approaches. A procedure that is loaded stays in the flight plan.",
		sources: []dataSource{srcMSFS,
			{id: panels.SourceCIFP, title: "FAA CIFP", credit: "FAA CIFP: public domain."},
			{id: panels.SourceXPlane, title: "X-Plane", credit: creditXPlane}}},
	{id: panels.DataAirspace, title: "Airspace", note: "Boundaries on maps, and airspace alerts", unit: "airspaces",
		off:  "Maps draw no airspace, and no panel gives an airspace alert.",
		none: "No host has an airspace file. Start fshub with -airspace and an OpenAir file, or install X-Plane.",
		sources: []dataSource{{id: panels.SourceFile, title: "Airspace file", credit: "Airspace file: see the terms of the file you chose."},
			{id: panels.SourceXPlane, title: "X-Plane", credit: "X-Plane: licensed with your copy of X-Plane. Hosts get only the airspace near the aircraft, never the file."}}},
	{id: panels.DataTerrain, title: "Terrain", note: "Terrain on maps, terrain alerts and synthetic vision", unit: "tiles",
		off:     "Maps draw no terrain, synthetic vision is off and no panel gives a terrain alert. Nothing is downloaded.",
		sources: terrainSources()},
	{id: panels.DataTraffic, title: "Traffic", note: "Other aircraft near yours",
		off:     "Maps draw no other aircraft, and no panel gives a traffic alert.",
		sources: []dataSource{{id: panels.SourceSimulator, title: "The simulator", where: "its other aircraft, through the gateway", idle: waitsForSim, credit: "Traffic comes from the simulator as you fly. Nothing is kept."}}},
}

func terrainSources() []dataSource {
	var out []dataSource
	for _, s := range terrain.Sources() {
		out = append(out, dataSource{id: s.ID, title: s.Title, idle: "Not used yet", credit: strings.Join(s.Credits, "\n") + "\nTerrain is for simulation only. It is not for navigation."})
	}
	return append(out, dataSource{id: panels.SourceFile, title: "Terrain folder", credit: "Terrain folder: see the terms of the tiles you chose."})
}

// knownData reports whether id is a switch of the page.
func knownData(id string) bool {
	return slices.ContainsFunc(dataKinds, func(k dataKind) bool {
		return id == k.id || slices.ContainsFunc(k.sources, func(s dataSource) bool { return id == panels.DataSource(k.id, s.id) })
	})
}

// ---- the switches ----

// dataOff is what is off in the cockpit.
func (a *App) dataOff() panels.DataOff {
	if cp, ok := a.cockpitPanel(); ok {
		return cp.Profile().DataOff()
	}
	return nil
}

// setDataSwitch switches a kind of data or a source for the whole cockpit.
func (a *App) setDataSwitch(id string, on bool) error {
	cp, ok := a.cockpitPanel()
	if !ok {
		return errors.New("fshub: no cockpit panel on this host")
	}
	if !knownData(id) {
		return errors.New("fshub: no data called " + id)
	}
	if cur, _ := cp.Profile().DataSwitch(id); cur != on {
		if err := cp.Edit(cockpit.Edit{Op: "data", Data: id, On: on}); err != nil {
			return err
		}
	}
	a.syncData()
	return nil
}

// syncData makes this host's data follow the switches in the cockpit
// profile. As with the services, each host keeps a copy of the switches: an
// older fshub that edits the profile drops them, and the gateway then puts
// back the ones that were off.
func (a *App) syncData() {
	cp, ok := a.cockpitPanel()
	if !ok {
		return
	}
	a.svcMu.Lock()
	prof := cp.Profile()
	for _, k := range dataKinds {
		ids := []string{k.id}
		for _, s := range k.sources {
			ids = append(ids, panels.DataSource(k.id, s.id))
		}
		for _, id := range ids {
			on, set := prof.DataSwitch(id)
			was, _ := a.Opts.Store.Get(keyData + id)
			switch {
			case set && was != onOff(on):
				a.Opts.Store.Set(keyData+id, onOff(on))
			case !set && was == onOff(false) && a.IsGateway() && profileSettled(cp):
				if err := cp.Edit(cockpit.Edit{Op: "data", Data: id}); err != nil {
					a.Opts.Logger.Error("fshub: data switch to the cockpit profile", "id", id, "error", err)
				}
			}
		}
	}
	a.svcMu.Unlock()
	a.applyData()
}

// applyData gives this host's navigation data the switches, in the
// background: reading files again takes seconds. A change made meanwhile is
// taken at the next call.
func (a *App) applyData() {
	if !a.envLoad.mu.TryLock() {
		return // it is loading: the next call, a second later
	}
	env := a.envLoad.env
	a.envLoad.mu.Unlock()
	if env == nil || maps.Equal(env.Off(), a.dataOff()) || !a.data.applying.TryLock() {
		return
	}
	go func() {
		defer a.data.applying.Unlock()
		env.Apply(a.dataOff(), a.Opts.Logger)
	}()
}

// ---- what this host has ----

// dataEvery is how often a host looks again at the data it has.
const dataEvery = 5 * time.Second

// dataState is the last look at the data of this host.
type dataState struct {
	applying sync.Mutex

	mu    sync.Mutex
	at    time.Time
	env   *navbus.Env // what the last look was at
	epoch uint64
	last  []cockpit.DataReport
}

// dataReports lists the sources of data this host has. Counting them walks
// the whole database, so the answer is kept for a while.
func (a *App) dataReports() []cockpit.DataReport {
	var env *navbus.Env
	if a.envLoad.mu.TryLock() {
		env = a.envLoad.env
		a.envLoad.mu.Unlock()
	}
	d := &a.data
	d.mu.Lock()
	defer d.mu.Unlock()
	var epoch uint64
	if env != nil {
		epoch = env.Epoch()
	}
	if time.Since(d.at) < dataEvery && env == d.env && epoch == d.epoch {
		return d.last
	}
	d.last = a.readData(env)
	d.at, d.env, d.epoch = time.Now(), env, epoch
	return d.last
}

func (a *App) readData(env *navbus.Env) []cockpit.DataReport {
	o := a.envOptions()
	var counts map[navdb.KindSource]int
	if env != nil {
		counts = env.DB.Counts()
	}
	var out []cockpit.DataReport
	add := func(kind, source, where string, n int) *cockpit.DataReport {
		r := cockpit.DataReport{ID: panels.DataSource(kind, source), N: n, Where: where}
		if env != nil {
			r.Err = env.Fault(r.ID)
		}
		out = append(out, r)
		return &out[len(out)-1]
	}

	// waypoints
	for _, k := range []struct {
		kind string
		of   []navdb.Kind
	}{{panels.DataAirports, []navdb.Kind{navdb.Airport}}, {panels.DataNavaids, []navdb.Kind{navdb.VOR, navdb.NDB}}, {panels.DataFixes, []navdb.Kind{navdb.Intersection}}} {
		count := func(s navdb.Source) (n int) {
			for _, of := range k.of {
				n += counts[navdb.KindSource{Kind: of, Source: s}]
			}
			return n
		}
		if k.kind == panels.DataFixes {
			file := o.FixFile
			if own := filepath.Join(o.DataDir, "earth_fix.dat"); o.DataDir != "" && isFile(own) {
				file = own
			}
			if file != "" {
				add(k.kind, panels.SourceXPlane, file, count(navdb.SourceXPlaneFix))
			}
		} else if o.DataDir != "" {
			add(k.kind, panels.SourceOurAirports, o.DataDir, count(navdb.SourceOpenData))
		}
		if o.DataDir == "" && env != nil { // only on a host that uses it
			add(k.kind, panels.SourceBuiltin, "", count(navdb.SourceDemo))
		}
		if k.kind == panels.DataNavaids && o.NavFile != "" {
			add(k.kind, panels.SourceXPlane, o.NavFile, count(navdb.SourceXPlaneFix))
		}
		if n := count(navdb.SourceSimulator); n > 0 {
			add(k.kind, panels.SourceSimulator, "", n)
		}
	}

	if o.VFRFile != "" {
		add(panels.DataVFR, panels.SourceFile, o.VFRFile, counts[navdb.KindSource{Kind: navdb.Intersection, Source: navdb.SourceVFR}])
	}

	// procedures
	if p, _, ok := a.Instance.Panel(bus.SimPanelKey); ok {
		d := p.Descriptor()
		if d.HasCap(navbus.CapProcs) {
			n := 0
			if c := a.simNavCache(); c != nil {
				n = c.Len()
			}
			add(panels.DataProcedures, panels.SourceSimulator, "", n)
		}
		add(panels.DataTraffic, panels.SourceSimulator, "", 0)
	}
	if o.CIFP != "" {
		n := 0
		if env != nil {
			n = env.CIFPAirports()
		}
		add(panels.DataProcedures, panels.SourceCIFP, o.CIFP, n)
	}
	if o.XPlaneCIFP != "" {
		add(panels.DataProcedures, panels.SourceXPlane, o.XPlaneCIFP, 0)
	}

	// airspace
	for _, f := range []struct{ source, path string }{{panels.SourceFile, o.Airspace}, {panels.SourceXPlane, o.XPlaneAirspace}} {
		if f.path == "" {
			continue
		}
		n := 0
		if env != nil {
			n = env.AirspaceOf(panels.DataSource(panels.DataAirspace, f.source)).Len()
		}
		add(panels.DataAirspace, f.source, f.path, n)
	}
	return append(out, a.terrainReport()...)
}

// terrainReport is the terrain this host has opened. A host with no panel
// that uses it has none.
func (a *App) terrainReport() []cockpit.DataReport {
	if dir := a.Opts.Env.TerrainDir; dir != "" && !a.terr.done.Load() {
		return []cockpit.DataReport{{ID: panels.DataSource(panels.DataTerrain, panels.SourceFile), Where: dir}}
	}
	if !a.terr.done.Load() {
		return nil
	}
	db, err := a.Terrain()
	if err != nil {
		src := panels.SourceFile
		if a.Opts.Env.TerrainDir == "" {
			src = terrain.DefaultSource
		}
		return []cockpit.DataReport{{ID: panels.DataSource(panels.DataTerrain, src), Err: err.Error()}}
	}
	s := db.Stats()
	r := cockpit.DataReport{ID: panels.DataSource(panels.DataTerrain, navbus.TerrainSource(db)), N: s.Tiles, Where: s.CacheDir}
	switch {
	case s.Folder != "":
		r.Where = s.Folder
	case s.LastError != "" && time.Since(s.LastErrAt) < 10*time.Minute:
		r.Err = s.LastError
	}
	return []cockpit.DataReport{r}
}

// ---- the page ----

// hostReport is a source of data on a host.
type hostReport struct {
	cockpit.DataReport
	host string
}

// dataPage is the Data page: a band for each kind of data.
func (a *App) dataPage() ([]sysui.Section, bool) {
	cp, ok := a.cockpitPanel()
	if !ok || cp.Port() == nil {
		return nil, false
	}
	port, prof := cp.Port(), cp.Profile()
	has := map[string][]hostReport{}
	_, fetch := a.navFetcher(port)
	given := a.navFetchState() == nil // a host has its files from -data
	for _, h := range a.everyHost(port) {
		for _, r := range h.Data {
			if h.id != a.Instance.ID() {
				given = given || h.NavFetch == nil && r.ID == panels.DataSource(panels.DataAirports, panels.SourceOurAirports)
			}
			has[r.ID] = append(has[r.ID], hostReport{r, h.host})
		}
	}
	users := dataUsers(port.Directory())
	out := []sysui.Section{{Section: cockpit.Section{Title: "Data",
		Note: "The data fshub brings in for the panels on every host. Turn off one kind of data, or one of its sources. The panels keep working without it."}}}
	for _, k := range dataKinds {
		b := k.band(prof, has, users[k.id])
		for i := range b.Sources {
			src := &b.Sources[i]
			if k.id == panels.DataVFR {
				a.vfrRow(src, b.On)
			}
			if b.On && src.On && src.ID == setData+panels.DataSource(k.id, panels.SourceOurAirports) {
				navFetchRow(src, fetch, given)
				if src.Bad {
					b.State, b.Bad = "Needs attention", true
				}
			}
		}
		if k.id == panels.DataTerrain {
			b.Items = a.terrainItems(b, has)
		}
		out = append(out, sysui.Section{Band: b})
	}
	return out, true
}

// dataUsers lists the panels on the bus that use each kind of data.
func dataUsers(dir bus.Directory) map[string][]string {
	out := map[string][]string{}
	for _, p := range dir.List() {
		if p.Desc == nil {
			continue
		}
		info, ok := panels.Lookup(p.Desc.Type)
		if !ok {
			continue
		}
		for _, k := range info.Data {
			if !slices.Contains(out[k], info.ShortTitle()) {
				out[k] = append(out[k], info.ShortTitle())
			}
		}
	}
	for _, l := range out {
		slices.Sort(l)
	}
	return out
}

// band is the kind's part of the page, from the switches and from what the
// hosts have.
func (k dataKind) band(prof cockpit.Profile, has map[string][]hostReport, users []string) *sysui.Band {
	b := &sysui.Band{ID: setData + k.id, Title: k.title, Note: k.note, Off: k.off, None: k.none, Users: users}
	b.On, _ = prof.DataSwitch(k.id)
	on, bad := 0, false
	first := true // no source before this one is in use
	for _, s := range k.sources {
		id := panels.DataSource(k.id, s.id)
		rs := has[id]
		bs := sysui.BandSource{ID: setData + id, Title: s.title}
		bs.On, _ = prof.DataSwitch(id)
		if len(rs) == 0 && s.idle == "" && bs.On {
			continue
		}
		if k.id != panels.DataTerrain || s.id == panels.SourceFile {
			bs.Where = k.where(s, rs) // downloaded terrain is on every host
		}
		if s.credit != "" && !slices.Contains(b.Credits, s.credit) {
			b.Credits = append(b.Credits, strings.Split(s.credit, "\n")...)
		}
		if bs.On {
			on++
			if b.On {
				bs.State, bs.Bad = k.state(s, rs, prof, first)
				if bs.Bad && bs.Where == "" {
					bs.Where = faults(rs)
				}
				bad = bad || bs.Bad
				first = first && (len(rs) == 0 || bs.Bad)
			}
		}
		b.Sources = append(b.Sources, bs)
	}
	switch {
	case !b.On: // the switch says so
	case bad:
		b.State, b.Bad = "Needs attention", true
	case len(b.Sources) == 0:
		b.State = "No source"
	case on == 0:
		b.State = "All sources off"
	case len(b.Sources) > 1:
		b.State = fmt.Sprintf("%d of %d sources on", on, len(b.Sources))
	}
	return b
}

// where says what a source gives and where it is.
func (k dataKind) where(s dataSource, rs []hostReport) string {
	var parts []string
	n, path := 0, ""
	var hosts []string
	for _, r := range rs {
		n = max(n, r.N)
		if path == "" {
			path = r.Where
		}
		hosts = append(hosts, r.host)
	}
	if n > 0 && k.unit != "" {
		parts = append(parts, thousands(n)+" "+k.unit)
	}
	switch {
	case s.where != "":
		parts = append(parts, s.where)
	case len(hosts) == 1 && path != "":
		parts = append(parts, path+" on "+hosts[0])
	case len(hosts) > 0:
		parts = append(parts, "on "+strings.Join(hosts, ", "))
	}
	t := strings.Join(parts, ", ")
	if t != "" {
		t = strings.ToUpper(t[:1]) + t[1:]
	}
	return t
}

// faults are what is wrong on each host.
func faults(rs []hostReport) string {
	var out []string
	for _, r := range rs {
		if r.Err != "" {
			out = append(out, r.host+": "+r.Err)
		}
	}
	return strings.Join(out, "; ")
}

// state says how a source that is on is doing, and whether that is a fault.
func (k dataKind) state(s dataSource, rs []hostReport, prof cockpit.Profile, first bool) (string, bool) {
	if len(rs) == 0 {
		return s.idle, false
	}
	for _, r := range rs {
		if r.Err != "" {
			if k.id == panels.DataTerrain && s.id != panels.SourceFile {
				return "Can't download on " + r.host, true
			}
			return "Can't read the file", true
		}
	}
	navaids, _ := prof.DataSwitch(panels.DataNavaids)
	if k.id == panels.DataProcedures && s.id == panels.SourceXPlane && !(navaids && prof.DataOn(panels.DataFixes, panels.SourceXPlane)) {
		return "Needs navaids and X-Plane's fixes", false
	}
	for _, r := range rs {
		if r.State != "" {
			return r.State, false
		}
	}
	switch {
	case k.id == panels.DataTerrain:
		return "In use", false
	case !first && k.id == panels.DataAirspace:
		return "Not needed", false
	case !first:
		return "Fills gaps", false
	}
	return "In use", false
}

// thousands writes 41210 as 41,210.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
