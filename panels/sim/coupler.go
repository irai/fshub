package sim

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/link"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navbus"
)

// Coupler is the one GPS coupler in the cockpit. It runs on the gateway,
// follows the selected nav source's NAV_SOLUTION and GPS_STEERING, and
// drives the simulator's GPS and CDI course (gns/link). It never writes the
// heading bug, which is the pilot's. It serves NAV_SOURCE_SELECT and
// publishes CDI_SOURCE.
type Coupler struct{}

// Describe implements Extension.
func (Coupler) Describe(d *bus.Descriptor) {
	d.Accepts = append(d.Accepts, labels.CmdNavSourceSelect)
	d.Publishes = append(d.Publishes, bus.LabelRate{Label: labels.CDISource, MaxHz: 5})
	d.Subscribes = append(d.Subscribes, labels.NavSolution, labels.GPSSteering)
	d.Caps = append(d.Caps, "coupler", "cmd.nav_source_select")
}

// Run implements Extension.
func (Coupler) Run(ctx context.Context, p *Panel, port bus.Port) {
	c := &couplerState{p: p, port: port, cp: link.New(p.Sim)}
	port.Serve(labels.CmdNavSourceSelect, c.selectSource)
	port.Subscribe(labels.NavSolution, labels.GPSSteering)
	tk := time.NewTicker(200 * time.Millisecond)
	defer tk.Stop()
	defer func() {
		if err := c.cp.Release(); err != nil {
			slog.Error("sim: releasing the simulator GPS", "error", err)
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
			c.step()
		}
	}
}

type couplerState struct {
	p    *Panel
	port bus.Port
	cp   *link.Coupler

	mu      sync.Mutex
	src     bus.Addr // selected source, 0 = the #1 nav source
	vloc    bool
	selAt   time.Time // when src was selected here
	lastErr time.Time
}

// profileLag is how long a selection made here wins over the cockpit
// profile, while the profile edit it sent reaches every instance.
const profileLag = 3 * time.Second

func (c *couplerState) selectSource(cmd bus.Cmd) bus.Result {
	s := labels.DecodeNavSourceSelect(cmd.Rec)
	c.mu.Lock()
	c.src, c.vloc, c.selAt = bus.Addr(s.Src), s.VLOC, time.Now()
	c.mu.Unlock()
	// the profile keeps the choice, so a new gateway after a failover
	// couples to the same navigator
	if p, ok := c.port.Directory().Get(bus.Addr(s.Src)); ok {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			e := cockpit.Edit{Op: "navsource", HSI: max(1, int(s.HSI)), Panel: p.Name(), VLOC: s.VLOC}
			if err := cockpit.SendEdit(ctx, c.port, e); err != nil && !errors.Is(err, bus.ErrNoTarget) {
				slog.Warn("sim: saving the nav source in the cockpit profile", "error", err)
			}
		}()
	}
	if s.VLOC {
		// the NAV1 radio drives the simulator HSI
		if err := c.p.Sim.FSSet(fs.NavSource, 1, 0); err != nil {
			return fail(err)
		}
	}
	slog.Info("sim: nav source selected", "addr", s.Src, "vloc", s.VLOC)
	return bus.OK
}

// source returns the selected nav source's address.
func (c *couplerState) source() (bus.Addr, bool) {
	c.mu.Lock()
	src, vloc, selAt := c.src, c.vloc, c.selAt
	c.mu.Unlock()
	if time.Since(selAt) > profileLag {
		if ns, ok := cockpit.Current(c.port).NavSource(1); ok {
			if a, ok := cockpit.PanelAddr(c.port.Directory(), ns.Panel); ok {
				src, vloc = a, ns.VLOC
			}
		}
	}
	srcs := navbus.NavSources(c.port.Directory())
	for _, s := range srcs {
		if s.Addr == src {
			return src, vloc
		}
	}
	if len(srcs) > 0 {
		return srcs[0].Addr, vloc // the selected one left: #1
	}
	return 0, vloc
}

func (c *couplerState) step() {
	src, vloc := c.source()
	var in link.Input
	if src != 0 {
		ns, ok1 := c.port.Latest(labels.NavSolution, src)
		gs, ok2 := c.port.Latest(labels.GPSSteering, src)
		if ok1 && ok2 && time.Since(ns.At) < navbus.MaxAge && ns.Status == bus.Normal {
			in = navbus.Input(labels.DecodeNavSolution(ns.Rec), labels.DecodeGPSSteering(gs.Rec), c.p.Sim.GetCoreInstruments().HeadingIndicator)
		}
	}
	if vloc {
		in.VLOC = true
	}
	err := c.cp.Update(in)
	if err != nil && time.Since(c.lastErr) > 10*time.Second {
		c.lastErr = time.Now()
		slog.Error("sim: GPS coupling", "mode", in.Mode, "error", err)
	}
	c.port.Publish(labels.CDISource, bus.Normal, labels.CDISourceRec{HSI: 1, Src: uint8(src), VLOC: in.VLOC, LinkStatus: c.cp.Status()}.Append(nil))
}
