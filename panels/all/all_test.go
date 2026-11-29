package all

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/unit"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/garmin/gns530"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/simtest"
)

// Every registered panel type has a stable code in bus/labels.
func TestRegisteredTypesHaveCodes(t *testing.T) {
	for _, i := range panels.List() {
		if _, ok := labels.TypeByName(i.Type); !ok {
			t.Errorf("panel type %q is not in bus/labels PanelTypes", i.Type)
		}
	}
}

type hooks struct{ s *simtest.FakeSim }

func (h hooks) Connect(context.Context) (bus.SimPanel, error) {
	p := sim.New(h.s)
	for _, e := range sim.DefaultExtensions() {
		p.AddExtension(e)
	}
	return p, nil
}

type rig struct {
	sim *simtest.FakeSim
	ins []*bus.Instance
}

func newRig(t *testing.T, n int) *rig {
	r := &rig{sim: simtest.New()}
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	for i := 0; i < n; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = hooks{r.sim}
		}
		in, _ := bus.New(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		r.ins = append(r.ins, in)
	}
	return r
}

func waitFor(t *testing.T, what string, d time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Phase 4 milestone: a GTN on another host (a Pi) flies the sim. Its
// solution goes over the bus to the one coupler on the gateway, which
// sets the simulator's CDI course (NAV1 OBS). It never writes the heading
// bug: that is the pilot's.
func TestRemoteGTNFliesTheSim(t *testing.T) { synctest.Test(t, testRemoteGTNFliesTheSim) }

func testRemoteGTNFliesTheSim(t *testing.T) {
	r := newRig(t, 2)
	env := &navbus.Env{DB: navdb.Demo()}
	gtn := gtn625.New(env, "screen")
	dest := env.DB.Find("YSCN", geo.LatLon{Lat: -34, Lon: 150.7})
	if len(dest) == 0 {
		t.Fatal("demo data has no YSCN")
	}
	gtn.U.Nav.DirectTo(dest[0]) // before the panel runs: the unit is not yet shared
	r.ins[1].AddPanel("screen", gtn)

	waitFor(t, "the gateway sets the CDI course from the GTN", 6*time.Second, func() bool {
		for _, s := range r.sim.SetsCopy() {
			if strings.HasPrefix(s, "set NAV_OBS 1 ") {
				return true
			}
		}
		return false
	})
	for _, s := range r.sim.SetsCopy() {
		if strings.HasPrefix(s, "set HEADING_BUG") {
			t.Fatalf("the coupler wrote the heading bug: %q", s)
		}
	}
	// the GTN sees it is the coupled nav source
	waitFor(t, "CDI source is the GTN", 3*time.Second, func() bool {
		s, ok := r.ins[1].Latest(labels.CDISource, 0)
		if !ok {
			return false
		}
		src := labels.DecodeCDISource(s.Rec).Src
		for _, p := range r.ins[1].Directory().List() {
			if p.Addr == bus.Addr(src) && p.Desc != nil && p.Desc.Type == gtn625.Type {
				return true
			}
		}
		return false
	})
}

// The GNS on a Pi tunes COM1 in the sim, and its CDI key moves the HSI to
// VLOC only when the GNS is the selected nav source.
func TestRemoteGNSRadiosAndCDI(t *testing.T) { synctest.Test(t, testRemoteGNSRadiosAndCDI) }

func testRemoteGNSRadiosAndCDI(t *testing.T) {
	r := newRig(t, 3)
	env := &navbus.Env{DB: navdb.Demo()}
	gtn := gtn625.New(env, "screen")
	gns := gns530.New(env, "screen")
	r.ins[1].AddPanel("screen", gtn)
	r.ins[2].AddPanel("screen", gns)
	waitFor(t, "both navigators and the sim on the bus", 4*time.Second, func() bool {
		return len(navbus.NavSources(r.ins[0].Directory())) == 2 && len(r.ins[2].Directory().ByRole("sim")) == 1
	})
	waitFor(t, "gns running", 3*time.Second, func() bool {
		_, port, ok := r.ins[2].Panel("screen")
		return ok && port != nil && port.Addr() != 0
	})
	waitFor(t, "the GNS has COM 1's frequencies", 5*time.Second, func() bool {
		c, ok := gns.Controls().Com()
		return ok && c.Standby == 121500
	})
	gns.Knob("LeftInner", 2) // two clicks of the small COM knob
	waitFor(t, "the COM standby two channels up", 5*time.Second, func() bool {
		// the GNS is a unit of COM 1: two 25 kHz steps from 121.500 are one
		// change to the system's standby, which the gateway sets
		for _, s := range r.sim.SetsCopy() {
			if s == "set COM_RADIO_STANDBY_SET 1 121550" {
				return true
			}
		}
		return false
	})
	gns.Key("ENT", false) // power-up pages: database, then self-test
	gns.Key("ENT", false)
	_, gnsPort, _ := r.ins[2].Panel("screen")
	_, gtnPort, _ := r.ins[1].Panel("screen")
	cdi := func() (labels.CDISourceRec, bool) {
		s, ok := r.ins[1].Latest(labels.CDISource, 0)
		if !ok || time.Since(s.At) > time.Second {
			return labels.CDISourceRec{}, false
		}
		return labels.DecodeCDISource(s.Rec), true
	}

	// the GTN drives the HSI: the GNS's CDI key switches only its own CDI,
	// as on the real unit, and does not take the HSI
	selectSrc := func(a bus.Addr) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, err := gtnPort.Command(ctx, bus.ToRole("sim"), labels.CmdNavSourceSelect, labels.NavSourceSelectCmd{HSI: 1, Src: uint8(a)}.Append(nil)); err != nil {
			t.Fatal(err)
		}
	}
	selectSrc(gtnPort.Addr())
	waitFor(t, "the GTN is the source", 3*time.Second, func() bool {
		c, ok := cdi()
		return ok && c.Src == uint8(gtnPort.Addr())
	})
	gns.Key("CDI", false) // GPS -> VLOC on the GNS only
	if gns.U.Source != unit.SourceVLOC {
		t.Fatal("GNS CDI not on VLOC")
	}
	time.Sleep(500 * time.Millisecond)
	if c, ok := cdi(); !ok || c.VLOC || c.Src != uint8(gtnPort.Addr()) {
		t.Fatalf("the GNS CDI key changed the HSI source: %+v", c)
	}
	gns.Key("CDI", false) // back to GPS

	// the source switch gives the HSI to the GNS; now its CDI key moves the
	// HSI to its NAV radio
	selectSrc(gnsPort.Addr())
	waitFor(t, "the GNS is the source", 3*time.Second, func() bool {
		c, ok := cdi()
		return ok && c.Src == uint8(gnsPort.Addr()) && !c.VLOC
	})
	gns.Key("CDI", false)
	waitFor(t, "HSI switched to NAV1 and the GNS is the source", 3*time.Second, func() bool {
		c, ok := cdi()
		return ok && c.VLOC && c.Src == uint8(gnsPort.Addr())
	})
}
