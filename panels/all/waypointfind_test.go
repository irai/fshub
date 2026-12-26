package all

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim/simtest"
)

// noLists is the transport of a host that never gets an object of the
// gateway's navigation data.
type noLists struct{ bus.Transport }

func (n noLists) Request(ctx context.Context, to string, req []byte) ([]byte, error) {
	if bytes.Contains(req, []byte("fac/")) {
		return nil, errors.New("blocked")
	}
	return n.Transport.Request(ctx, to, req)
}

// A navigator on a host that has only the demo data, and never gets the
// gateway's lists, still finds a fix and an airport: each ident is looked up
// at the gateway as it is spelled, and when it is entered. The waypoints are
// made up.
func TestWaypointFoundAtGateway(t *testing.T) { synctest.Test(t, testWaypointFoundAtGateway) }

func testWaypointFoundAtGateway(t *testing.T) {
	near, far := geo.LatLon{Lat: -33.8, Lon: 151}, geo.LatLon{Lat: 48, Lon: 11}
	r := &rig{sim: simtest.New()}
	r.sim.Airports = map[string]*facility.Airport{"XMPA": xmpAirport("XMPA", -33.4, 149.6, 1)}
	r.sim.Waypoints = []facility.ListWaypoint{
		{Ident: "XMPFX", Region: "ED", Lat: far.Lat, Lon: far.Lon},
		{Ident: "XMPFX", Region: "YM", Lat: near.Lat, Lon: near.Lon},
	}
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	for i, tr := range []bus.Transport{net.Endpoint("0"), noLists{net.Endpoint("1")}} {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: tr, Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = hooks{r.sim}
		}
		in, err := bus.New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		r.ins = append(r.ins, in)
	}
	env := &navbus.Env{DB: navdb.Demo(), SimProcs: true}
	r.ins[1].AddPanel("screen", gtn625.New(env, "screen"))
	waitFor(t, "gateway sim panel", 4*time.Second, func() bool { return len(r.ins[1].Directory().ByRole("sim")) == 1 })
	time.Sleep(20 * time.Second) // the lists would be here by now
	if l := env.DB.Find("XMPFX", near); len(l) != 0 {
		t.Fatalf("XMPFX before it is asked for: %+v", l[0])
	}

	// spelled: the match shows at a redraw soon after
	env.DB.SpellNFind("XMPF")
	waitFor(t, "XMPFX while it is spelled", time.Second, func() bool {
		w := env.DB.SpellNFind("XMPF")
		return w != nil && w.Ident == "XMPFX"
	})
	env.DB.SpellNFind("XMPA")
	waitFor(t, "XMPA while it is spelled", time.Second, func() bool {
		w := env.DB.SpellNFind("XMPA", navdb.Airport)
		return w != nil && w.Ident == "XMPA"
	})

	// entered whole, with nothing spelled before
	env2 := &navbus.Env{DB: navdb.Demo(), SimProcs: true}
	r.ins[1].AddPanel("second", gtn625.New(env2, "second"))
	time.Sleep(5 * time.Second)
	if l := env2.DB.FindOrFetch("XMPFX", near, nil); len(l) != 2 || geo.Distance(l[0].Pos, near) > 1 || l[0].Kind != navdb.Intersection {
		t.Fatalf("XMPFX entered: %+v", l)
	}
	if l := env2.DB.FindOrFetch("NOSUCH", near, nil); len(l) != 0 {
		t.Fatalf("NOSUCH: %+v", l[0])
	}
}
