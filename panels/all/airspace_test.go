package all

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/simtest"
)

// airspaceHooks is a gateway with an airspace file.
type airspaceHooks struct {
	s   *simtest.FakeSim
	set *airspace.Set
}

func (h airspaceHooks) Connect(context.Context) (bus.SimPanel, error) {
	p := sim.New(h.s)
	for _, e := range sim.DefaultExtensions() {
		if _, ok := e.(sim.Airspace); ok {
			e = sim.Airspace{Source: func() *airspace.Set { return h.set }}
		}
		p.AddExtension(e)
	}
	return p, nil
}

// zones is an airspace file with a made-up control zone of 10 NM radius at
// each position.
func zones(t *testing.T, at map[string]geo.LatLon) *airspace.Set {
	t.Helper()
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(at)) {
		fmt.Fprintf(&b, "AC CTR\nAN %s\nAL SFC\nAH 2500 MSL\nV X=%.4f S %.4f E\nDC 10\n", name, -at[name].Lat, at[name].Lon)
	}
	s, err := airspace.Parse(strings.NewReader(b.String()))
	if err != nil || s.Len() != len(at) {
		t.Fatalf("%d zones, %v %v", s.Len(), err, s.Warnings)
	}
	return s
}

// Every host that is not the gateway and has no airspace file, whatever
// panel it shows, gets the airspace around the aircraft from the gateway,
// and more as the aircraft moves on. A host with a file keeps its own.
func TestAirspaceReachesOtherHosts(t *testing.T) { synctest.Test(t, testAirspaceReachesOtherHosts) }

func testAirspaceReachesOtherHosts(t *testing.T) {
	fake := simtest.New()
	ci := fake.GetCoreInstruments()
	home := geo.LatLon{Lat: ci.Latitude, Lon: ci.Longitude}
	away := geo.LatLon{Lat: home.Lat + 10, Lon: home.Lon} // 600 NM
	file := zones(t, map[string]geo.LatLon{"XMP A": home, "XMP B": away})
	own := zones(t, map[string]geo.LatLon{"XMP OWN": home})
	names := func(s *airspace.Set) (out string) {
		if s != nil {
			for _, a := range s.All {
				out += a.Name + ";"
			}
		}
		return out
	}

	types := []string{"garmin.gtn635", "garmin.gtn625", "garmin.gnc355", "garmin.gns530", "garmin.g1000mfd", "garmin.gdu1210", "garmin.gi275"}
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	start := func(id int, hooks bus.SimHooks) *bus.Instance {
		in, err := bus.New(bus.Config{InstanceID: uint64(id), Transport: net.Endpoint(string(rune('a' + id))), Timing: bus.FastTiming(), Logger: quiet, Sim: hooks})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		return in
	}
	start(1, airspaceHooks{fake, file})
	var envs []*navbus.Env
	add := func(id int, typ string, env *navbus.Env) {
		info, ok := panels.Lookup(typ)
		if !ok {
			t.Fatalf("no panel type %s", typ)
		}
		p, err := info.New(panels.Config{Env: env, Options: map[string]string{"key": "screen"}, Store: bus.NewMemStore()})
		if err != nil {
			t.Fatal(err)
		}
		start(id, nil).AddPanel("screen", p)
	}
	for i, typ := range types {
		env := &navbus.Env{DB: navdb.Demo(), SimProcs: true}
		envs = append(envs, env)
		add(i+2, typ, env)
	}
	withFile := &navbus.Env{DB: navdb.Demo(), SimProcs: true, Airspace: own}
	add(len(types)+2, "garmin.gtn625", withFile)

	for i, typ := range types {
		waitFor(t, "airspace on the "+typ+" host", 10*time.Second, func() bool { return names(envs[i].Airspaces()) == "XMP A;" })
	}
	first := envs[0].Airspaces().All[0]
	if names(withFile.Airspaces()) != "XMP OWN;" {
		t.Errorf("a host with its own file has %q", names(withFile.Airspaces()))
	}

	// 300 NM on, both are in reach; the one it had is the same airspace
	fake.Update(func(f *simtest.FakeSim) { f.CI.Latitude = home.Lat + 5 })
	for i, typ := range types {
		waitFor(t, "more airspace on the "+typ+" host", 10*time.Second, func() bool {
			return names(envs[i].Airspaces()) == "XMP A;XMP B;"
		})
	}
	if envs[0].Airspaces().All[0] != first {
		t.Error("an airspace the host already had was replaced: its alert would be given again")
	}
}
