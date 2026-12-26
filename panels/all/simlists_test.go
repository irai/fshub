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
	"github.com/irai/fshub/panels/garmin/gdu1210"
	"github.com/irai/fshub/panels/garmin/gi275"
	"github.com/irai/fshub/panels/instructor"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim/simtest"
)

// Every panel that reads the navigation database takes the gateway's world
// airport, waypoint and navaid lists, also on a host with no navigator: a GI 275, a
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
		f.Waypoints = []facility.ListWaypoint{{Ident: "XMPFX", Region: "YM", Lat: -33.9, Lon: 149.2}, {Ident: "XVD", Region: "YM", Lat: -33.5, Lon: 149.5}}
		f.Navaids = []facility.ListNavaid{
			{Ident: "XVD", Region: "YM", Type: facility.NavaidVORDME, Lat: -33.5, Lon: 149.5, FreqKHz: 112300},
			{Ident: "XNB", Region: "YM", Type: facility.NavaidNDB, Lat: -33.6, Lon: 149.5, FreqKHz: 362},
			{Ident: "XNEW", Region: "YM", Type: "a later type", Lat: -33.6, Lon: 149.5}}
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
	add(3, "instructor", func(env *navbus.Env) bus.Panel { return instructor.New(env, "") })
	for name, env := range envs {
		waitFor(t, name+" has the gateway's airports and fixes", 30*time.Second, func() bool {
			return len(env.DB.Find("XMPA", xmpa)) == 1 && len(env.DB.Find("XMPFX", xmpa)) == 1
		})
		waitFor(t, name+" has the gateway's navaids", 30*time.Second, func() bool {
			vor, ndb := env.DB.Find("XVD", xmpa), env.DB.Find("XNB", xmpa)
			return len(vor) == 1 && vor[0].Kind == navdb.VOR && vor[0].FreqKHz == 112300 && len(ndb) == 1 && ndb[0].Kind == navdb.NDB
		})
		if len(env.DB.Find("XNEW", xmpa)) != 0 {
			t.Errorf("%s: a navaid of a type it does not know", name)
		}
	}
}
