package bus

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus/labels"
)

// testPanel is a configurable panel for tests.
type testPanel struct {
	desc  Descriptor
	run   func(ctx context.Context, p Port) error
	mu    sync.Mutex
	port  Port
	ready chan struct{}
}

func newTestPanel(typ string, roles ...string) *testPanel {
	d := NewDescriptor(typ, KindSoftware)
	d.Roles = roles
	return &testPanel{desc: d, ready: make(chan struct{})}
}

func (t *testPanel) Descriptor() Descriptor { return t.desc }

func (t *testPanel) Run(ctx context.Context, p Port) error {
	t.mu.Lock()
	t.port = p
	t.mu.Unlock()
	close(t.ready)
	if t.run != nil {
		return t.run(ctx, p)
	}
	<-ctx.Done()
	return nil
}

func (t *testPanel) Port(tb testing.TB) Port {
	tb.Helper()
	select {
	case <-t.ready:
	case <-time.After(3 * time.Second):
		tb.Fatal("panel never started")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.port
}

type cockpit struct {
	net   *MemNet
	insts []*Instance
	stop  []context.CancelFunc
}

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func newCockpit(t testing.TB, n int, mod func(i int, c *Config)) *cockpit {
	t.Helper()
	c := &cockpit{net: NewMemNet()}
	for i := 0; i < n; i++ {
		c.add(t, i, mod)
	}
	t.Cleanup(func() {
		for _, s := range c.stop {
			s()
		}
	})
	return c
}

func (c *cockpit) add(t testing.TB, i int, mod func(i int, c *Config)) *Instance {
	cfg := Config{
		InstanceID: uint64(i + 1),
		Host:       fmt.Sprintf("host%d", i+1),
		App:        "test",
		Transport:  c.net.Endpoint(fmt.Sprintf("host%d", i+1)),
		Timing:     FastTiming(),
		Logger:     quietLogger(),
	}
	if mod != nil {
		mod(i, &cfg)
	}
	in, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go in.Run(ctx)
	c.insts = append(c.insts, in)
	c.stop = append(c.stop, cancel)
	return in
}

func eventually(t testing.TB, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestDiscoveryAndDirectory(t *testing.T) {
	c := newCockpit(t, 3, nil)
	for i, in := range c.insts {
		in.AddPanel("screen", newTestPanel("garmin.gtn625", "navigator"))
		_ = i
	}
	eventually(t, "every instance sees 3 GTNs with descriptors", func() bool {
		for _, in := range c.insts {
			list := in.Directory().ByRole("navigator")
			if len(list) != 3 {
				return false
			}
		}
		return true
	})
	// unique addresses and units 1..3
	list := c.insts[0].Directory().List()
	addrs, units := map[Addr]bool{}, map[int]bool{}
	for _, p := range list {
		addrs[p.Addr] = true
		units[p.Unit] = true
	}
	if len(addrs) != 3 || !units[1] || !units[2] || !units[3] {
		t.Fatalf("directory = %+v", list)
	}
	for _, p := range list {
		if p.Desc == nil || p.Desc.Type != "garmin.gtn625" {
			t.Fatalf("descriptor missing: %+v", p)
		}
	}
}

func TestAddressConflictLowerInstanceWins(t *testing.T) {
	stores := []*MemStore{NewMemStore(), NewMemStore()}
	stores[0].Set("addr/screen", "7")
	stores[1].Set("addr/screen", "7")
	stores[0].Set("unit/screen", "1")
	stores[1].Set("unit/screen", "1")
	c := newCockpit(t, 2, func(i int, cfg *Config) { cfg.Store = stores[i] })
	c.insts[0].AddPanel("screen", newTestPanel("garmin.gtn625"))
	c.insts[1].AddPanel("screen", newTestPanel("garmin.gtn625"))
	eventually(t, "conflict resolved", func() bool {
		l := c.insts[1].Directory().List()
		return len(l) == 2 && l[0].Confirmed && l[1].Confirmed && l[0].Addr != l[1].Addr && l[0].Unit != l[1].Unit
	})
	for _, p := range c.insts[0].Directory().List() {
		if p.Instance == 1 && (p.Addr != 7 || p.Unit != 1) {
			t.Fatalf("lower instance id lost its saved address/unit: %+v", p)
		}
	}
	if s, _ := stores[0].Get("addr/screen"); s != "7" {
		t.Fatalf("saved addr = %s", s)
	}
}

func TestSignalsReachSubscribers(t *testing.T) {
	c := newCockpit(t, 2, nil)
	prod := newTestPanel("fshub.sim")
	cons := newTestPanel("garmin.gtn625")
	cons.desc.Subscribes = []labels.Label{labels.GPSPosition}
	c.insts[0].AddPanel("sim", prod)
	c.insts[1].AddPanel("gtn", cons)
	pp := prod.Port(t)
	cp := cons.Port(t)
	ch := cp.Subscribe(labels.GPSPosition)
	pos := labels.GPSPositionRec{Lat: -33.9, Lon: 151.1, GSKt: 100, Fix: true}
	pp.Publish(labels.GPSPosition, Normal, pos.Append(nil))
	select {
	case s := <-ch:
		if got := labels.DecodeGPSPosition(s.Rec); got != pos {
			t.Fatalf("got %+v", got)
		}
		if s.Src != pp.Addr() {
			t.Fatalf("src %d, want %d", s.Src, pp.Addr())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no signal")
	}
	if s, ok := cp.Latest(labels.GPSPosition, 0); !ok || labels.DecodeGPSPosition(s.Rec) != pos {
		t.Fatal("Latest wrong")
	}
}

// Unwanted labels are only sent at the keep-alive rate.
func TestDemandDrivenRate(t *testing.T) { synctest.Test(t, testDemandDrivenRate) }

func testDemandDrivenRate(t *testing.T) {
	c := newCockpit(t, 2, nil)
	prod := newTestPanel("fshub.sim")
	c.insts[0].AddPanel("sim", prod)
	pp := prod.Port(t)
	var mu sync.Mutex
	n := 0
	c.insts[1].Watch(func(s Signal) { mu.Lock(); n++; mu.Unlock() }, labels.Attitude)
	stop := time.Now().Add(300 * time.Millisecond)
	i := 0
	for time.Now().Before(stop) {
		i++
		pp.Publish(labels.Attitude, Normal, labels.AttitudeRec{Roll: float32(i)}.Append(nil))
		time.Sleep(2 * time.Millisecond)
	}
	mu.Lock()
	unwanted := n
	mu.Unlock()
	if unwanted > 3 { // 1 Hz keep-alive: at most one or two in 300 ms
		t.Fatalf("unwanted attitude sent %d times", unwanted)
	}
	// now a subscriber appears on instance 2
	cons := newTestPanel("garmin.gdu")
	c.insts[1].AddPanel("gdu", cons)
	cons.Port(t).Subscribe(labels.Attitude)
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	n = 0
	mu.Unlock()
	stop = time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(stop) {
		i++
		pp.Publish(labels.Attitude, Normal, labels.AttitudeRec{Roll: float32(i)}.Append(nil))
		time.Sleep(2 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if n < 8 || n > 20 { // 50 Hz ceiling: ~15 in 300 ms
		t.Fatalf("wanted attitude sent %d times in 300 ms", n)
	}
}

func TestCommandsWithLossAreRunOnce(t *testing.T) { synctest.Test(t, testCommandsWithLossAreRunOnce) }

func testCommandsWithLossAreRunOnce(t *testing.T) {
	c := newCockpit(t, 2, nil)
	c.net.Loss = 0.3
	sim := newTestPanel("fshub.sim", "sim")
	sim.desc.Accepts = []labels.Cmd{labels.CmdSimInc}
	var mu sync.Mutex
	runs := map[float32]int{}
	sim.run = func(ctx context.Context, p Port) error {
		p.Serve(labels.CmdSimInc, func(cmd Cmd) Result {
			c := labels.DecodeSimSet(cmd.Rec)
			mu.Lock()
			runs[c.Value]++
			mu.Unlock()
			return OK
		})
		<-ctx.Done()
		return nil
	}
	knob := newTestPanel("fshub.ap")
	c.insts[0].AddPanel("sim", sim)
	c.insts[1].AddPanel("ap", knob)
	kp := knob.Port(t)
	sim.Port(t)
	eventually(t, "sim visible", func() bool { return len(c.insts[1].Directory().ByRole("sim")) == 1 })
	ok := 0
	for i := 0; i < 20; i++ {
		_, err := kp.Command(context.Background(), ToRole("sim"), labels.CmdSimInc, labels.SimSetCmd{Var: 1, Value: float32(i + 1)}.Append(nil))
		if err == nil {
			ok++
		}
	}
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	for v, n := range runs {
		if n != 1 {
			t.Fatalf("command %v ran %d times (a retry ran it again)", v, n)
		}
	}
	if len(runs) < ok {
		t.Fatalf("%d commands ran but %d were acknowledged", len(runs), ok)
	}
	if ok < 15 {
		t.Fatalf("only %d of 20 commands acknowledged at 30%% loss", ok)
	}
}

func TestUnsupportedCommand(t *testing.T) {
	c := newCockpit(t, 2, nil)
	sim := newTestPanel("fshub.sim", "sim")
	c.insts[0].AddPanel("sim", sim)
	sw := newTestPanel("fshub.switches")
	c.insts[1].AddPanel("sw", sw)
	p := sw.Port(t)
	eventually(t, "sim described", func() bool { return len(c.insts[1].Directory().ByRole("sim")) == 1 })
	if _, err := p.Command(context.Background(), ToRole("sim"), labels.CmdSimSet, nil); err != ErrUnsupported {
		t.Fatalf("err = %v, want ErrUnsupported (not in descriptor)", err)
	}
	if _, err := p.Command(context.Background(), ToRole("nav-source"), labels.CmdSimSet, nil); err != ErrNoTarget {
		t.Fatalf("err = %v, want ErrNoTarget", err)
	}
}

func TestLargeCommandUsesRequest(t *testing.T) {
	c := newCockpit(t, 2, nil)
	nav := newTestPanel("garmin.gtn625", "nav-source")
	nav.desc.Accepts = []labels.Cmd{labels.CmdEFBRouteOffer}
	got := make(chan int, 1)
	nav.run = func(ctx context.Context, p Port) error {
		p.Serve(labels.CmdEFBRouteOffer, func(c Cmd) Result {
			got <- len(labels.DecodeEFBRoute(c.Rec).Route)
			return OK
		})
		<-ctx.Done()
		return nil
	}
	sim := newTestPanel("fshub.sim", "sim")
	c.insts[0].AddPanel("gtn", nav)
	c.insts[1].AddPanel("sim", sim)
	nav.Port(t)
	sp := sim.Port(t)
	eventually(t, "nav visible", func() bool { return len(c.insts[1].Directory().ByRole("nav-source")) == 1 })
	route := make([]byte, 5000)
	if _, err := sp.Command(context.Background(), ToRole("nav-source"), labels.CmdEFBRouteOffer, labels.EFBRouteCmd{Route: route}.Append(nil)); err != nil {
		t.Fatal(err)
	}
	if n := <-got; n != 5000 {
		t.Fatalf("route %d bytes", n)
	}
}

func TestFailInjection(t *testing.T) {
	c := newCockpit(t, 2, nil)
	sim := newTestPanel("fshub.sim", "sim")
	c.insts[0].AddPanel("sim", sim)
	ios := newTestPanel("fshub.instructor")
	ios.desc.Subscribes = []labels.Label{labels.GPSPosition}
	c.insts[1].AddPanel("ios", ios)
	sp, ip := sim.Port(t), ios.Port(t)
	sp.Publish(labels.GPSPosition, Normal, labels.GPSPositionRec{Fix: true}.Append(nil))
	eventually(t, "position", func() bool { s, ok := ip.Latest(labels.GPSPosition, 0); return ok && s.Status == Normal })
	// a signal can arrive before the heartbeat that lists its panel, and a
	// command needs the panel in the directory
	eventually(t, "sim panel in the directory", func() bool { _, ok := c.insts[1].Directory().Get(sp.Addr()); return ok })
	if _, err := ip.Command(context.Background(), To(sp.Addr()), labels.CmdFail, labels.FailCmd{Label: uint16(labels.GPSPosition), Status: uint8(FailureWarning)}.Append(nil)); err != nil {
		t.Fatal(err)
	}
	eventually(t, "failure warning", func() bool { s, ok := ip.Latest(labels.GPSPosition, 0); return ok && s.Status == FailureWarning })
	ip.Command(context.Background(), To(sp.Addr()), labels.CmdFail, labels.FailCmd{Label: uint16(labels.GPSPosition), Status: uint8(Normal)}.Append(nil))
	eventually(t, "cleared", func() bool { s, ok := ip.Latest(labels.GPSPosition, 0); return ok && s.Status == Normal })
}

func TestObjectsSyncAndDowngrade(t *testing.T) {
	c := newCockpit(t, 3, nil)
	gtn := newTestPanel("garmin.gtn625")
	gns := newTestPanel("garmin.gns530")
	old := newTestPanel("garmin.gdu")
	c.insts[0].AddPanel("gtn", gtn)
	c.insts[1].AddPanel("gns", gns)
	c.insts[2].AddPanel("gdu", old)
	gp, np, op := gtn.Port(t), gns.Port(t), old.Port(t)

	gotNew := make(chan Object, 4)
	gotOld := make(chan Object, 4)
	np.Objects().Watch("fpl", 2, func(o Object) { gotNew <- o })
	op.Objects().Watch("fpl", 1, func(o Object) { gotOld <- o })
	gp.Objects().SetDowngrader("fpl", func(data []byte, from, to uint16) ([]byte, bool, bool) {
		return data[:2], true, to == 1
	})
	gp.Objects().Put("fpl", 2, []byte("v2-with-holds"))

	select {
	case o := <-gotNew:
		if string(o.Data) != "v2-with-holds" || o.Schema != 2 || o.Lossy {
			t.Fatalf("new reader got %+v", o)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("new reader got nothing")
	}
	select {
	case o := <-gotOld:
		if string(o.Data) != "v2" || o.Schema != 1 || !o.Lossy {
			t.Fatalf("old reader got %+v", o)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("old reader got nothing")
	}

	// concurrent edits converge: the higher version wins everywhere
	np.Objects().Put("fpl", 2, []byte("from-gns"))
	var last Object
	gp.Objects().Watch("fpl", 2, func(o Object) { last = o })
	eventually(t, "gtn sees the gns edit", func() bool {
		o, ok := gp.Objects().Get(np.Addr(), "fpl")
		return ok && string(o.Data) == "from-gns"
	})
	_ = last
}

func TestPeerLossRemovesPanels(t *testing.T) {
	c := newCockpit(t, 2, nil)
	c.insts[0].AddPanel("a", newTestPanel("garmin.gtn625"))
	c.insts[1].AddPanel("b", newTestPanel("garmin.gns530"))
	eventually(t, "both seen", func() bool { return len(c.insts[0].Directory().List()) == 2 })
	c.stop[1]()
	eventually(t, "peer timed out", func() bool { return len(c.insts[0].Directory().List()) == 1 })
}

func TestRemovePanelIsQuick(t *testing.T) {
	c := newCockpit(t, 2, nil)
	c.insts[0].AddPanel("a", newTestPanel("garmin.gtn625"))
	eventually(t, "seen", func() bool { return len(c.insts[1].Directory().List()) == 1 })
	c.insts[0].RemovePanel("a")
	eventually(t, "removed", func() bool { return len(c.insts[1].Directory().List()) == 0 })
}

// A late clean-up of a replaced panel leaves its replacement on the bus.
func TestRemovePanelIf(t *testing.T) {
	in := newCockpit(t, 1, nil).insts[0]
	old, cur := newTestPanel("garmin.gtn625"), newTestPanel("garmin.gtn625")
	in.AddPanel("a", old)
	in.AddPanel("a", cur)
	in.RemovePanelIf("a", old)
	if p, _, ok := in.Panel("a"); !ok || p != Panel(cur) {
		t.Fatal("removing the replaced panel removed its replacement")
	}
	in.RemovePanelIf("a", cur)
	if _, _, ok := in.Panel("a"); ok {
		t.Fatal("panel still registered")
	}
}

// An instance claiming an older minor and a newer one interoperate: the
// newer one's extra record fields and labels are ignored by the older.
func TestMixedMinorVersions(t *testing.T) {
	c := newCockpit(t, 2, func(i int, cfg *Config) {
		if i == 1 {
			cfg.ProtoMinor = 8 // a "newer" host
		}
	})
	prod := newTestPanel("fshub.sim")
	cons := newTestPanel("garmin.gtn625")
	c.insts[1].AddPanel("sim", prod)
	c.insts[0].AddPanel("gtn", cons)
	pp, cp := prod.Port(t), cons.Port(t)
	ch := cp.Subscribe(labels.GPSPosition)
	// a newer record: known fields followed by fields this version lacks
	rec := append(labels.GPSPositionRec{Lat: 1, Lon: 2, Fix: true}.Append(nil), 9, 9, 9, 9)
	pp.Publish(labels.GPSPosition, Normal, rec)
	pp.Publish(labels.Label(0x7FF0), Normal, []byte{1, 2, 3}) // a label we don't know
	select {
	case s := <-ch:
		if g := labels.DecodeGPSPosition(s.Rec); g.Lat != 1 || g.Lon != 2 || !g.Fix {
			t.Fatalf("got %+v", g)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("nothing received")
	}
	eventually(t, "peer minor seen", func() bool {
		ps := c.insts[0].Peers()
		return len(ps) == 1 && ps[0].ProtoMinor == 8
	})
}

func TestReorderAndLossStillConverge(t *testing.T) {
	c := newCockpit(t, 2, nil)
	c.net.Loss = 0.2
	c.net.MaxDelay = 10 * time.Millisecond
	prod := newTestPanel("fshub.sim")
	cons := newTestPanel("garmin.gtn625")
	c.insts[0].AddPanel("sim", prod)
	c.insts[1].AddPanel("gtn", cons)
	pp, cp := prod.Port(t), cons.Port(t)
	cp.Subscribe(labels.AirData)
	for i := 1; i <= 50; i++ {
		pp.Publish(labels.AirData, Normal, labels.AirDataRec{IAS: float32(i)}.Append(nil))
		time.Sleep(3 * time.Millisecond)
	}
	eventually(t, "latest value arrives", func() bool {
		s, ok := cp.Latest(labels.AirData, 0)
		return ok && labels.DecodeAirData(s.Rec).IAS == 50
	})
}

// The objects of a panel go with it: one that starts to watch later, or the
// next panel at its address, does not bring them back.
func TestObjectsLeaveWithTheirOwner(t *testing.T) {
	c := newCockpit(t, 2, nil)
	owner, reader := newTestPanel("garmin.gtn625"), newTestPanel("garmin.gns530")
	c.insts[0].AddPanel("a", owner)
	c.insts[1].AddPanel("b", reader)
	op, rp := owner.Port(t), reader.Port(t)
	rp.Objects().Watch("fpl", 2, func(Object) {})
	op.Objects().Put("fpl", 2, []byte("old"))
	addr := op.Addr()
	eventually(t, "the reader has it", func() bool { _, ok := rp.Objects().Get(addr, "fpl"); return ok })

	// the same key, so the same address
	again := newTestPanel("garmin.gtn625")
	c.insts[0].AddPanel("a", again)
	if a := again.Port(t).Addr(); a != addr {
		t.Fatalf("the new panel is at %d, want %d", a, addr)
	}
	eventually(t, "the copies are gone", func() bool {
		_, here := again.Port(t).Objects().Get(addr, "fpl")
		_, there := rp.Objects().Get(addr, "fpl")
		return !here && !there
	})
	got := make(chan Object, 1)
	late := newTestPanel("garmin.gdu")
	c.insts[1].AddPanel("c", late)
	late.Port(t).Objects().Watch("fpl", 2, func(o Object) { got <- o })
	select {
	case o := <-got:
		t.Fatalf("a watcher got %q of a panel that left", o.Data)
	case <-time.After(300 * time.Millisecond):
	}
}

// A panel that starts to watch while the owner's host is away gets the
// object when that host is back, though its version has not changed.
func TestObjectsAfterAnAbsence(t *testing.T) {
	c := newCockpit(t, 2, nil)
	owner, reader := newTestPanel("garmin.gtn625"), newTestPanel("garmin.gns530")
	c.insts[0].AddPanel("a", owner)
	c.insts[1].AddPanel("b", reader)
	op, rp := owner.Port(t), reader.Port(t)
	rp.Objects().Watch("fpl", 2, func(Object) {})
	op.Objects().Put("fpl", 2, []byte("plan"))
	eventually(t, "the reader has it", func() bool { _, ok := rp.Objects().Get(op.Addr(), "fpl"); return ok })
	c.net.Partition(func(a, b string) bool { return true })
	eventually(t, "the owner is away", func() bool { return len(c.insts[1].Peers()) == 0 })
	late := newTestPanel("garmin.gdu")
	c.insts[1].AddPanel("c", late)
	got := make(chan Object, 4)
	late.Port(t).Objects().Watch("fpl", 2, func(o Object) { got <- o })
	select {
	case <-got:
		t.Fatal("a watcher got the object of a panel that is away")
	case <-time.After(100 * time.Millisecond):
	}
	c.net.Partition(nil)
	select {
	case o := <-got:
		if string(o.Data) != "plan" {
			t.Fatalf("got %q", o.Data)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("nothing after the owner came back")
	}
}
