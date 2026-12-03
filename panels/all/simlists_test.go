package all

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/aiinstructor"
	"github.com/irai/fshub/panels/garmin/gdu1210"
	"github.com/irai/fshub/panels/garmin/gi275"
	"github.com/irai/fshub/panels/instructor"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim/simtest"
)

// Every panel that reads the navigation database takes the gateway's world
// airport and waypoint lists, also on a host with no navigator: a GI 275, a
// GDU 1210, the instructor panel and the flight instructor, each alone on
// its own host.
func TestEveryDataPanelLoadsTheGatewayLists(t *testing.T) {
	synctest.Test(t, testEveryDataPanelLoadsTheGatewayLists)
}

func testEveryDataPanelLoadsTheGatewayLists(t *testing.T) {
	xmpa := geo.LatLon{Lat: -33.4, Lon: 149.6}
	r := newRig(t, 5)
	r.sim.Update(func(f *simtest.FakeSim) {
		f.Airports = map[string]*facility.Airport{"XMPA": {Ident: "XMPA", Region: "YM", Lat: xmpa.Lat, Lon: xmpa.Lon}}
		f.Waypoints = []facility.ListWaypoint{{Ident: "XMPFX", Region: "YM", Lat: -33.9, Lon: 149.2}}
	})
	envs := map[string]*navbus.Env{}
	add := func(i int, name string, mk func(env *navbus.Env) bus.Panel) {
		env := &navbus.Env{DB: navdb.Demo()}
		envs[name] = env
		r.ins[i].AddPanel("screen", mk(env))
	}
	add(1, "GI 275", func(env *navbus.Env) bus.Panel {
		p, err := panels.New(gi275.Type, panels.Config{Env: env, Store: bus.NewMemStore(), Options: map[string]string{"key": "screen"}})
		if err != nil {
			t.Fatal(err)
		}
		return p
	})
	add(2, "GDU 1210", func(env *navbus.Env) bus.Panel { return gdu1210.NewWithEnv(env) })
	add(3, "instructor", func(env *navbus.Env) bus.Panel { return instructor.New(env) })
	add(4, "flight instructor", func(env *navbus.Env) bus.Panel { return aiinstructor.New(env, "") })
	for name, env := range envs {
		waitFor(t, name+" has the gateway's airports and fixes", 30*time.Second, func() bool {
			return len(env.DB.Find("XMPA", xmpa)) == 1 && len(env.DB.Find("XMPFX", xmpa)) == 1
		})
	}
}
