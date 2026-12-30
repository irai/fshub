package all

import (
	"context"
	"fmt"
	"image"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/simtest"
)

var quietLog = slog.New(slog.NewTextHandler(io.Discard, nil))

var dataKinds = []string{panels.DataAirports, panels.DataNavaids, panels.DataFixes, panels.DataVFR, panels.DataProcedures,
	panels.DataAirspace, panels.DataTerrain, panels.DataTraffic}

// Every panel starts, runs, draws and takes keys with each kind of data off,
// with all of them off, and while they go off and come back.
func TestPanelsWithoutData(t *testing.T) {
	var types []panels.Info
	for _, i := range panels.List() {
		if i.User && i.Screen {
			types = append(types, i)
		}
	}
	all := panels.DataOff{}
	cases := map[string]panels.DataOff{"all": all}
	for _, k := range dataKinds {
		all[k] = true
		cases[k] = panels.DataOff{k: true}
	}
	for name, off := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { testPanelsWithoutData(t, types, off) })
		})
	}
}

func testPanelsWithoutData(t *testing.T, types []panels.Info, off panels.DataOff) {
	r := newRig(t, 2)
	r.sim.Update(func(f *simtest.FakeSim) {
		f.TrafficOK = true
		f.Targets = []fs.TrafficTarget{{ID: "NEAR", Lat: -33.91, Lon: 151.01, AltFt: 3000}}
	})
	env := navbus.LoadEnv(navbus.EnvOptions{Off: off, TerrainDB: hills(t), Airspace: airspaceFile(t)}, quietLog)
	var screens []bus.Screen
	var inputs []bus.Input
	for _, i := range types {
		p, err := i.New(panels.Config{Env: env, Options: map[string]string{"key": i.Type}, Store: bus.NewMemStore()})
		if err != nil {
			t.Fatalf("%s does not start: %v", i.Type, err)
		}
		r.ins[1].AddPanel(i.Type, p)
		if s, ok := p.(bus.Screen); ok {
			screens = append(screens, s)
		}
		if in, ok := p.(bus.Input); ok {
			inputs = append(inputs, in)
		}
	}
	use := func() {
		time.Sleep(3 * time.Second)
		for _, s := range screens {
			if im := s.Draw(); im == nil || im.Bounds() == (image.Rectangle{}) {
				t.Fatalf("%T draws nothing", s)
			}
		}
		for _, in := range inputs {
			for _, at := range [][2]int{{60, 60}, {200, 150}, {300, 250}} {
				in.Touch(at[0], at[1])
			}
		}
		for _, s := range screens {
			s.Draw()
		}
	}
	use()
	env.Apply(nil, quietLog) // all on
	use()
	if len(env.DB.Find("YSSY", geo.LatLon{})) != 1 || env.Airspaces() == nil || env.TerrainNow() == nil {
		t.Fatal("the data did not come back")
	}
	env.Apply(off, quietLog)
	use()
	for _, k := range dataKinds {
		if off[k] && dataLeft(env, k) {
			t.Errorf("%s is off and still there", k)
		}
	}
}

func dataLeft(env *navbus.Env, kind string) bool {
	left := func(kinds ...navdb.Kind) bool {
		for ks, n := range env.DB.Counts() {
			for _, k := range kinds {
				if ks.Kind == k && n > 0 {
					return true
				}
			}
		}
		return false
	}
	switch kind {
	case panels.DataAirports:
		return left(navdb.Airport)
	case panels.DataNavaids:
		return left(navdb.VOR, navdb.NDB)
	case panels.DataFixes:
		return left(navdb.Intersection)
	case panels.DataAirspace:
		return env.Airspaces() != nil || env.OwnAirspace() != nil
	case panels.DataTerrain:
		return env.TerrainNow() != nil
	}
	return false
}

func airspaceFile(t *testing.T) string {
	path := filepath.Join(t.TempDir(), "airspace.txt")
	if err := os.WriteFile(path, []byte("AC CTR\nAN XMP\nAL SFC\nAH 2500 MSL\nV X=34:00:00 S 151:00:00 E\nDC 10\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// Turning one source off uncovers the same waypoint of another one: the
// airport the open data hid comes from the simulator's list.
func TestDataSourceUncoversAnother(t *testing.T) {
	data := t.TempDir()
	os.WriteFile(filepath.Join(data, "airports.csv"), []byte("ident,type,name,latitude_deg,longitude_deg\nXMPA,small_airport,Example,-33.9,151.0\n"), 0o644)
	os.WriteFile(filepath.Join(data, "navaids.csv"), []byte("ident,type\n"), 0o644)
	env := navbus.LoadEnv(navbus.EnvOptions{DataDir: data}, quietLog)
	source := func() (navdb.Source, int) {
		l := env.DB.Find("XMPA", geo.LatLon{})
		if len(l) == 0 {
			return 0, 0
		}
		return l[0].Source, len(l)
	}
	list := func() {
		env.DB.AddPartial([]*navdb.Waypoint{{Ident: "XMPA", Source: navdb.SourceSimulator, Pos: geo.LatLon{Lat: -33.9, Lon: 151}}})
	}
	list()
	if s, n := source(); s != navdb.SourceOpenData || n != 1 {
		t.Fatal(s, n)
	}
	env.Apply(panels.DataOff{"airports/ourairports": true}, quietLog)
	list()
	if s, n := source(); s != navdb.SourceSimulator || n != 1 {
		t.Fatal(s, n)
	}
	env.Apply(nil, quietLog)
	if s, n := source(); s != navdb.SourceOpenData || n != 1 {
		t.Fatal(s, n)
	}
	if env.Fault("airports/ourairports") != "" {
		t.Fatal(env.Fault("airports/ourairports"))
	}
}

// VFR waypoints have a switch of their own. The same fix of another source is
// back when they go off, and the switch of the fixes leaves them.
func TestVFRWaypointSwitch(t *testing.T) {
	dir := t.TempDir()
	fix, vfr := filepath.Join(dir, "earth_fix.dat"), filepath.Join(dir, "vfr.csv")
	os.WriteFile(fix, []byte("I\n1101 Version\n\n-34.001 151.0 XMPV ENRT YM\n99\n"), 0o644)
	os.WriteFile(vfr, []byte("code,name,lat,lon\nXMPV,EXAMPLE TANK,-34.0,151.0\n"), 0o644)
	env := navbus.LoadEnv(navbus.EnvOptions{FixFile: fix, VFRFile: vfr}, quietLog)
	for i, c := range []struct {
		off  panels.DataOff
		want []navdb.Source
	}{
		{nil, []navdb.Source{navdb.SourceVFR}},
		{panels.DataOff{panels.DataVFR: true}, []navdb.Source{navdb.SourceXPlaneFix}},
		{panels.DataOff{panels.DataFixes: true}, []navdb.Source{navdb.SourceVFR}},
		{panels.DataOff{"vfr/file": true}, []navdb.Source{navdb.SourceXPlaneFix}},
		{panels.DataOff{panels.DataFixes: true, panels.DataVFR: true}, nil},
		{nil, []navdb.Source{navdb.SourceVFR}},
	} {
		env.Apply(c.off, quietLog)
		var got []navdb.Source
		for _, w := range env.DB.Find("XMPV", geo.LatLon{}) {
			got = append(got, w.Source)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("case %d: from %v, want %v", i, got, c.want)
		}
	}
}

// A VOR that the simulator, X-Plane and the open data have is one VOR, of the
// first of them that is on. Each source uncovers the next one when it goes
// off, on a host whose panels run, and takes its place back.
func TestNavaidSources(t *testing.T) { synctest.Test(t, testNavaidSources) }

func testNavaidSources(t *testing.T) {
	pos := geo.LatLon{Lat: -34.2, Lon: 151.2} // XVD in earth_nav.dat
	data := t.TempDir()
	os.WriteFile(filepath.Join(data, "airports.csv"), []byte("ident,type\n"), 0o644)
	os.WriteFile(filepath.Join(data, "navaids.csv"), []byte("ident,name,type,frequency_khz,latitude_deg,longitude_deg\nXVD,Open Hill,VOR,112500,-34.2,151.2\n"), 0o644)
	r := newRig(t, 2)
	r.sim.Update(func(f *simtest.FakeSim) {
		f.Waypoints = []facility.ListWaypoint{{Ident: "XVD", Lat: pos.Lat, Lon: pos.Lon}}
		f.Navaids = []facility.ListNavaid{{Ident: "XVD", Type: facility.NavaidVOR, Lat: pos.Lat, Lon: pos.Lon, FreqKHz: 112400}}
	})
	env := navbus.LoadEnv(navbus.EnvOptions{DataDir: data, NavFile: "../../gns/navdb/testdata/earth_nav.dat"}, quietLog)
	p, err := panels.New("garmin.gi275", panels.Config{Env: env, Options: map[string]string{"key": "screen"}, Store: bus.NewMemStore()})
	if err != nil {
		t.Fatal(err)
	}
	r.ins[1].AddPanel("screen", p)
	const sim, xp, open = "navaids/simulator", "navaids/xplane", "navaids/ourairports"
	for i, c := range []struct {
		off  panels.DataOff
		freq float64
		name string
	}{
		{nil, 112400, "EXAMPLE HILL"},
		{panels.DataOff{sim: true}, 112300, "EXAMPLE HILL"},
		{panels.DataOff{sim: true, xp: true}, 112500, "Open Hill"},
		{panels.DataOff{xp: true}, 112400, "Open Hill"},
		{panels.DataOff{xp: true, open: true}, 112400, ""},
		{panels.DataOff{open: true}, 112400, "EXAMPLE HILL"},
		{panels.DataOff{panels.DataNavaids: true}, 0, ""},
		{nil, 112400, "EXAMPLE HILL"},
	} {
		env.Apply(c.off, quietLog)
		var l []*navdb.Waypoint
		waitFor(t, fmt.Sprintf("case %d", i), 30*time.Second, func() bool {
			l = l[:0]
			for _, w := range env.DB.Find("XVD", pos) {
				if w.Kind == navdb.VOR {
					l = append(l, w)
				}
			}
			if c.freq == 0 {
				return len(l) == 0
			}
			return len(l) == 1 && l[0].FreqKHz == c.freq
		})
		if c.freq == 0 {
			continue
		}
		if l[0].Name != c.name {
			t.Errorf("case %d: called %q", i, l[0].Name)
		}
		time.Sleep(10 * time.Second)
		if n := len(env.DB.Find("XVD", pos)); n != 1 {
			t.Errorf("case %d: %d waypoints at the VOR", i, n)
		}
	}
}

// A file that can't be read is a fault of its source, not of the panels.
func TestDataFaults(t *testing.T) {
	none := filepath.Join(t.TempDir(), "none")
	env := navbus.LoadEnv(navbus.EnvOptions{DataDir: none, CIFP: none, NavFile: none, TerrainDir: none, Airspace: none, VFRFile: none}, quietLog)
	for _, id := range []string{"airports/ourairports", "navaids/ourairports", "navaids/xplane", "procedures/cifp", "terrain/file", "airspace/file", "vfr/file"} {
		if env.Fault(id) == "" {
			t.Errorf("%s: no fault", id)
		}
	}
	if env.DB == nil || env.TerrainNow() != nil || env.Airspaces() != nil {
		t.Fatal("data from no file")
	}
}

// The gateway stops sending traffic while it is off, from any host's
// profile.
func TestTrafficOff(t *testing.T) { synctest.Test(t, testTrafficOff) }

func testTrafficOff(t *testing.T) {
	r := newRig(t, 2)
	r.sim.Update(func(f *simtest.FakeSim) {
		f.TrafficOK = true
		f.Targets = []fs.TrafficTarget{{ID: "NEAR", Lat: -33.91, Lon: 151.01, AltFt: 3000}}
	})
	var cps []*cockpit.Panel
	for _, in := range r.ins {
		cp := cockpit.New(nil)
		in.AddPanel("cockpit", cp)
		cps = append(cps, cp)
	}
	watch := &trafficWatcher{}
	r.ins[1].AddPanel("watch", watch)
	fresh := func() bool {
		if watch.port == nil {
			return false
		}
		s, ok := watch.port.Latest(labels.Traffic, 0)
		return ok && s.Status == bus.Normal && time.Since(s.At) < 2*time.Second
	}
	waitFor(t, "traffic", 10*time.Second, fresh)
	if err := cps[1].Edit(cockpit.Edit{Op: "data", Data: panels.DataTraffic}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "no traffic", 10*time.Second, func() bool { return !fresh() })
	cps[1].Edit(cockpit.Edit{Op: "data", Data: panels.DataTraffic, On: true})
	waitFor(t, "traffic again", 10*time.Second, fresh)
	cps[0].Edit(cockpit.Edit{Op: "data", Data: "traffic/simulator"})
	waitFor(t, "none from its one source", 10*time.Second, func() bool { return !fresh() })
}

type trafficWatcher struct{ port bus.Port }

func (w *trafficWatcher) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor("garmin.gdu1210", bus.KindSoftware)
	d.Subscribes = []labels.Label{labels.Traffic}
	return d
}

func (w *trafficWatcher) Run(ctx context.Context, port bus.Port) error {
	w.port = port
	<-ctx.Done()
	return nil
}

// The gateway's airspace goes from the other hosts when its file is switched
// off, and comes back with it.
func TestGatewayAirspaceOff(t *testing.T) { synctest.Test(t, testGatewayAirspaceOff) }

func testGatewayAirspaceOff(t *testing.T) {
	fake := simtest.New()
	ci := fake.GetCoreInstruments()
	hook := &switchedAirspace{s: fake, set: zones(t, map[string]geo.LatLon{"XMP A": {Lat: ci.Latitude, Lon: ci.Longitude}})}
	net := bus.NewMemNet()
	start := func(id int, hooks bus.SimHooks) *bus.Instance {
		in, err := bus.New(bus.Config{InstanceID: uint64(id), Transport: net.Endpoint(string(rune('a' + id))), Timing: bus.FastTiming(), Logger: quietLog, Sim: hooks})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		return in
	}
	start(1, hook)
	env := &navbus.Env{DB: navdb.Demo(), SimProcs: true}
	info, _ := panels.Lookup("garmin.gtn625")
	p, err := info.New(panels.Config{Env: env, Options: map[string]string{"key": "screen"}, Store: bus.NewMemStore()})
	if err != nil {
		t.Fatal(err)
	}
	start(2, nil).AddPanel("screen", p)
	has := func(n int) func() bool { return func() bool { return env.Airspaces().Len() == n } }
	waitFor(t, "the gateway's airspace", 10*time.Second, has(1))
	hook.off.Store(true)
	waitFor(t, "none from the gateway", 10*time.Second, has(0))
	hook.off.Store(false)
	waitFor(t, "the gateway's airspace again", 10*time.Second, has(1))
}

// switchedAirspace is a gateway whose airspace file can be switched off.
type switchedAirspace struct {
	s   *simtest.FakeSim
	set *airspace.Set
	off atomic.Bool
}

func (h *switchedAirspace) Connect(context.Context) (bus.SimPanel, error) {
	p := sim.New(h.s)
	p.AddExtension(sim.Airspace{Source: func() *airspace.Set {
		if h.off.Load() {
			return nil
		}
		return h.set
	}})
	return p, nil
}
