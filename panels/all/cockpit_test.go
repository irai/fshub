package all

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/garmin/gns530"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim/simtest"
)

// withCockpit adds a cockpit panel to every instance of the rig, as the app
// does, and returns them.
func withCockpit(r *rig) []*cockpit.Panel {
	var cps []*cockpit.Panel
	for _, in := range r.ins {
		cp := cockpit.New(nil)
		in.AddPanel("cockpit", cp)
		cps = append(cps, cp)
	}
	return cps
}

// The cockpit profile decides whether navigators on different GPS systems
// share a plan. On one system they always do.
func TestProfileCrossfillMode(t *testing.T) { synctest.Test(t, testProfileCrossfillMode) }

func testProfileCrossfillMode(t *testing.T) {
	r := newRig(t, 3)
	cps := withCockpit(r)
	env := &navbus.Env{DB: navdb.Demo()}
	gtn := gtn625.New(env, "screen")
	gns := gns530.New(env, "screen")
	r.ins[1].AddPanel("screen", gtn)
	r.ins[2].AddPanel("screen", gns)
	waitFor(t, "both navigators described", 4*time.Second, func() bool {
		return len(r.ins[2].Directory().ByRole(navbus.RoleCrossfill)) == 2
	})
	time.Sleep(400 * time.Millisecond) // baselines taken

	// independent with both on GPS 1: one system, so still one plan
	waitFor(t, "edit accepted", 3*time.Second, func() bool {
		return cps[0].Edit(cockpit.Edit{Op: "group", Group: navbus.Family, Mode: cockpit.Independent}) == nil
	})
	waitFor(t, "every instance independent", 3*time.Second, func() bool {
		return cps[1].Profile().Group(navbus.Family).Mode == cockpit.Independent && cps[2].Profile().Group(navbus.Family).Mode == cockpit.Independent
	})
	gtn.U.LoadSharedPlan(plan(env.DB, "YSBK", "YSHW"))
	waitFor(t, "GNS on the same GPS system shares the plan", 3*time.Second, func() bool { return idents(gns.U.SharedPlan()) == "YSBK YSHW" })

	// GNS wired as GPS 2: independent now applies
	_, gnsPort, _ := r.ins[2].Panel("screen")
	gnsName := gnsPort.Descriptor().Name()
	waitFor(t, "edit accepted", 3*time.Second, func() bool {
		return cps[0].Edit(cockpit.Edit{Op: "system", Panel: gnsName, Function: avsys.GPS, System: 2}) == nil
	})
	waitFor(t, "every instance has it", 3*time.Second, func() bool {
		return cps[1].Profile().SystemOf(gnsName, avsys.GPS) == 2 && cps[2].Profile().SystemOf(gnsName, avsys.GPS) == 2
	})
	waitFor(t, "edit accepted", 3*time.Second, func() bool {
		return cps[0].Edit(cockpit.Edit{Op: "group", Group: navbus.Family, Mode: cockpit.Independent}) == nil
	})
	waitFor(t, "every instance independent", 3*time.Second, func() bool {
		return cps[1].Profile().Group(navbus.Family).Mode == cockpit.Independent && cps[2].Profile().Group(navbus.Family).Mode == cockpit.Independent
	})
	gtn.U.LoadSharedPlan(plan(env.DB, "YSBK", "YSCN"))
	time.Sleep(600 * time.Millisecond)
	if got := idents(gns.U.SharedPlan()); got == "YSBK YSCN" {
		t.Fatal("an independent GNS took the GTN's plan")
	}

	cps[2].Edit(cockpit.Edit{Op: "group", Group: navbus.Family, Mode: cockpit.Shared})
	waitFor(t, "every instance shared", 3*time.Second, func() bool {
		return cps[1].Profile().Group(navbus.Family).Mode == cockpit.Shared
	})
	gtn.U.LoadSharedPlan(plan(env.DB, "YSBK", "YSHW"))
	waitFor(t, "GNS shares the GTN's plan again", 3*time.Second, func() bool { return idents(gns.U.SharedPlan()) == "YSBK YSHW" })
}

// The gateway's coupler follows the nav source in the profile.
func TestProfileNavSource(t *testing.T) { synctest.Test(t, testProfileNavSource) }

func testProfileNavSource(t *testing.T) {
	r := newRig(t, 3)
	cps := withCockpit(r)
	env := &navbus.Env{DB: navdb.Demo()}
	gtn := gtn625.New(env, "screen")
	gns := gns530.New(env, "screen")
	r.ins[1].AddPanel("screen", gtn)
	r.ins[2].AddPanel("screen", gns)
	var gnsAddr bus.Addr
	waitFor(t, "GNS on the bus", 4*time.Second, func() bool {
		_, port, ok := r.ins[2].Panel("screen")
		if ok {
			gnsAddr = port.Addr()
		}
		return ok && gnsAddr != 0 && len(navbus.NavSources(r.ins[0].Directory())) == 2
	})
	name := ""
	for _, p := range r.ins[0].Directory().List() {
		if p.Addr == gnsAddr {
			name = p.Name()
		}
	}
	waitFor(t, "edit accepted", 3*time.Second, func() bool {
		return cps[1].Edit(cockpit.Edit{Op: "navsource", HSI: 1, Panel: name}) == nil
	})
	waitFor(t, "the coupler couples to "+name, 5*time.Second, func() bool {
		s, ok := r.ins[1].Latest(labels.CDISource, 0)
		return ok && bus.Addr(labels.DecodeCDISource(s.Rec).Src) == gnsAddr
	})
}

// gnc is a probe named like a GNC 355, for the radio binding.
type gnc struct{ ready chan bus.Port }

func (g *gnc) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor("garmin.gnc355", bus.KindSoftware)
	d.Subscribes = []labels.Label{labels.ComNav}
	return d
}
func (g *gnc) Run(ctx context.Context, port bus.Port) error {
	g.ready <- port
	<-ctx.Done()
	return nil
}

// A navigator bound to COM 2 reads and tunes COM 2.
func TestProfileCOM2(t *testing.T) { synctest.Test(t, testProfileCOM2) }

func testProfileCOM2(t *testing.T) {
	r := newRig(t, 2)
	cps := withCockpit(r)
	r.sim.Update(func(f *simtest.FakeSim) { f.Rad.Com2ActiveFreq, f.Rad.Com2StandbyFreq = "127.000", "119.200" })
	g := &gnc{ready: make(chan bus.Port, 1)}
	r.ins[1].AddPanel("gnc", g)
	port := <-g.ready
	waitFor(t, "edit accepted", 3*time.Second, func() bool {
		return cps[1].Edit(cockpit.Edit{Op: "radio", Panel: port.Descriptor().Name(), Com: 2}) == nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	com := &navbus.COM1{Sim: &navbus.SimQueue{Name: "test"}}
	com.Sim.Start(ctx, port)
	waitFor(t, "COM 2 read back", 4*time.Second, func() bool {
		a, s, ok := com.Tick(port)
		return ok && a == 127000 && s == 119200
	})
	com.SetStandby(122800)
	waitFor(t, "COM 2 standby set", 3*time.Second, func() bool {
		for _, s := range r.sim.SetsCopy() {
			if strings.HasPrefix(s, "set COM_RADIO_STANDBY_SET 2 122800") {
				return true
			}
		}
		return false
	})
}
