package bus

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
)

// serving is a test panel that accepts id and hands each command to fn.
func serving(typ, role string, id labels.Cmd, fn func(Cmd)) *testPanel {
	p := newTestPanel(typ, role)
	p.desc.Accepts = []labels.Cmd{id}
	p.run = func(ctx context.Context, port Port) error {
		port.Serve(id, func(c Cmd) Result { fn(c); return OK })
		<-ctx.Done()
		return nil
	}
	return p
}

// A host on Wi-Fi gets the other hosts' heartbeats from the gateway. It must
// still reach those hosts at their own address, not the gateway's, whether
// or not it also hears them itself.
func TestRelayedHeartbeatKeepsTheSendersAddress(t *testing.T) {
	for _, cut := range []bool{false, true} {
		name := "multicast heard too"
		if cut {
			name = "relay only"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				sim := &fakeSim{running: true}
				c := newCockpit(t, 0, nil)
				defer func() {
					for _, s := range c.stop {
						s()
					}
				}()
				if cut {
					c.net.CutMulticast = func(from, to string) bool { return from == "host2" && to == "host3" }
				}
				c.net.Endpoint("host3")
				c.net.SetWireless("host3", true)
				gw := c.add(t, 0, func(_ int, cfg *Config) { cfg.Sim = fakeHooks{sim: sim} })
				c.add(t, 1, nil)
				eventually(t, "gateway", func() bool { return len(gateways(c)) == 1 })
				pi := c.add(t, 2, nil)
				c.insts[1].AddPanel("t", serving("fshub.switches", "probe", labels.CmdKey, func(Cmd) {}))
				src := newTestPanel("garmin.gtn625")
				pi.AddPanel("s", src)
				sp := src.Port(t)
				eventually(t, "host2's panel seen", func() bool { return len(pi.Directory().ByRole("probe")) == 1 })
				for i := 0; i < 100; i++ {
					time.Sleep(7 * time.Millisecond)
					addr := map[uint64]string{}
					for _, p := range pi.Peers() {
						addr[p.ID] = p.Addr
					}
					if addr[1] != "host1" || addr[2] != "host2" {
						t.Fatalf("peer addresses %v", addr)
					}
					if id := pi.GatewayID(); id != gw.ID() {
						t.Fatalf("gateway %x", id)
					}
					if _, err := sp.Command(context.Background(), ToRole("probe"), labels.CmdKey, nil); err != nil {
						t.Fatalf("command %d to host2: %v", i, err)
					}
				}
			})
		})
	}
}

// The relayed copy of a frame keeps what it does not know, such as header
// fields and records from a later version.
func TestRelayFrame(t *testing.T) {
	hb := (&heartbeat{Instance: 7, ProtoMajor: 1, Host: "h"}).encode(3)
	raw := append([]byte(nil), hb[:codec.HeaderLen]...)
	raw[3] += 2 // a longer header
	raw = append(raw, 0xAA, 0xBB)
	raw = append(raw, hb[codec.HeaderLen:]...)
	raw = codec.AppendRecord(raw, 99, []byte("new"))
	raw[16]++
	f, _, err := codec.ParseFrame(raw)
	if err != nil {
		t.Fatal(err)
	}
	fr := relayFrame(raw, &f, "10.0.0.2:5000")
	g, rest, err := codec.ParseFrame(fr)
	if err != nil || len(rest) != 0 {
		t.Fatalf("relayed frame: %v, %d bytes left", err, len(rest))
	}
	if g.Flags&codec.FlagRelayed == 0 || fr[20] != 0xAA || fr[21] != 0xBB {
		t.Fatalf("header %+v", g.Header)
	}
	if v, _ := g.Record(99); string(v) != "new" {
		t.Fatalf("unknown record lost: %q", v)
	}
	if h := decodeHeartbeat(&g); h.Origin != "10.0.0.2:5000" || h.Instance != 7 || h.Host != "h" {
		t.Fatalf("heartbeat %+v", h)
	}
	if f.Flags&codec.FlagRelayed != 0 || raw[4]&codec.FlagRelayed != 0 {
		t.Fatal("the received datagram was changed")
	}
}

// What the gateway sends in one tick can take several datagrams. A relay
// host gets all of them.
func TestRelayHostGetsEveryDatagram(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sim := &fakeSim{running: true}
		c := newCockpit(t, 0, nil)
		defer func() {
			for _, s := range c.stop {
				s()
			}
		}()
		c.net.CutMulticast = func(from, to string) bool { return from == "host1" && to == "host2" }
		c.net.Endpoint("host2")
		c.net.SetWireless("host2", true)
		gw := c.add(t, 0, func(_ int, cfg *Config) { cfg.Sim = fakeHooks{sim: sim} })
		pi := c.add(t, 1, nil)
		eventually(t, "gateway followed", func() bool { return pi.GatewayID() == gw.ID() })
		var ls []labels.Label
		for i := 0; i < 12; i++ {
			ls = append(ls, labels.Label(0x7F00+i))
		}
		prod, cons := newTestPanel("fshub.gps"), newTestPanel("garmin.gtn625")
		cons.desc.Subscribes = ls
		gw.AddPanel("p", prod)
		pi.AddPanel("c", cons)
		pp := prod.Port(t)
		cons.Port(t)
		time.Sleep(200 * time.Millisecond)
		for r := 1; r <= 20; r++ {
			for _, l := range ls {
				rec := make([]byte, 200)
				rec[0] = byte(r)
				pp.Publish(l, Normal, rec)
			}
			time.Sleep(110 * time.Millisecond) // these labels go at 10 Hz
			for _, l := range ls {
				if s, ok := pi.Latest(l, pp.Addr()); !ok || s.Rec[0] != byte(r) {
					t.Fatalf("round %d: label %#x did not arrive", r, uint16(l))
				}
			}
		}
	})
}

// A host that restarts sends new commands. The target must not take them
// for retries of the ones from before.
func TestCommandsAfterRestartAreCarriedOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newCockpit(t, 1, nil)
		defer func() {
			for _, s := range c.stop {
				s()
			}
		}()
		var mu sync.Mutex
		ran := map[float32]int{}
		c.insts[0].AddPanel("sim", serving("fshub.sim", "sim", labels.CmdSimSet, func(cmd Cmd) {
			mu.Lock()
			ran[labels.DecodeSimSet(cmd.Rec).Value]++
			mu.Unlock()
		}))
		for run := 0; run < 2; run++ {
			in := c.add(t, 1, nil) // the same instance id each time
			k := newTestPanel("fshub.switches")
			in.AddPanel("k", k)
			kp := k.Port(t)
			eventually(t, "sim visible", func() bool { return len(in.Directory().ByRole("sim")) == 1 })
			for i := 0; i < 4; i++ {
				v := float32(100*run + i)
				if _, err := kp.Command(context.Background(), ToRole("sim"), labels.CmdSimSet, labels.SimSetCmd{Var: 1, Value: v}.Append(nil)); err != nil {
					t.Fatal(err)
				}
				mu.Lock()
				n := ran[v]
				mu.Unlock()
				if n != 1 {
					t.Fatalf("run %d: command %v acknowledged, carried out %d times", run, v, n)
				}
			}
			c.stop[len(c.stop)-1]()
			time.Sleep(300 * time.Millisecond)
		}
	})
}

// An owner that restarts puts new data. Readers must take it over what they
// have from before, and so must they when another host's panel now has the
// address.
func TestObjectAfterOwnerRestart(t *testing.T) {
	for _, other := range []bool{false, true} {
		name := "same host"
		if other {
			name = "address reused by another host"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c := newCockpit(t, 1, nil)
				defer func() {
					for _, s := range c.stop {
						s()
					}
				}()
				rd := newTestPanel("garmin.gdu")
				c.insts[0].AddPanel("rd", rd)
				rp := rd.Port(t)
				rp.Objects().Watch("probe", 1, func(Object) {})
				put := func(i int, st Store, n int, val string) {
					in := c.add(t, i, func(_ int, cfg *Config) { cfg.Store = st })
					o := newTestPanel("garmin.gtn625")
					in.AddPanel("o", o)
					op := o.Port(t)
					for ; n > 0; n-- {
						op.Objects().Put("probe", 1, []byte(val))
					}
					if op.Addr() != 9 {
						t.Fatalf("addr %d, want 9", op.Addr())
					}
					eventually(t, val+" read", func() bool {
						got, _ := rp.Objects().Get(9, "probe")
						return string(got.Data) == val
					})
				}
				store := func() Store { s := NewMemStore(); s.Set("addr/o", "9"); return s }
				first := store()
				// several blocks of versions, so the store is not only
				// written on the first
				put(1, first, 2500, "before")
				c.stop[len(c.stop)-1]()
				time.Sleep(300 * time.Millisecond)
				if other {
					put(2, store(), 1, "after")
				} else {
					put(1, first, 1, "after")
				}
			})
		})
	}
}
