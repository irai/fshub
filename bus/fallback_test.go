package bus

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus/labels"
)

// Multicast is blocked on the LAN: instances find each other by broadcast
// and keep working over unicast.
func TestFallbackWhenMulticastBlocked(t *testing.T) {
	c := newCockpit(t, 0, nil)
	c.net.BlockMulticast = true
	for i := 0; i < 3; i++ {
		c.add(t, i, nil)
	}
	for i, in := range c.insts {
		in.AddPanel("p", newTestPanel("garmin.gtn625"))
		_ = i
	}
	eventually(t, "everyone sees every panel", func() bool {
		for _, in := range c.insts {
			if len(in.Directory().List()) != 3 {
				return false
			}
		}
		return true
	})
}

// The same with hosts that start one after another. The first to ask by
// broadcast is then known to the others before they have asked, and they
// must still find each other, and stay in contact for as long as they run.
func TestFallbackWhenHostsStartApart(t *testing.T) {
	for _, gap := range []time.Duration{0, 5, 30, 60, 100, 140, 160, 300, 1000} {
		gap *= time.Millisecond
		t.Run(gap.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c := newCockpit(t, 0, nil)
				defer func() {
					for _, s := range c.stop {
						s()
					}
				}()
				c.net.BlockMulticast = true
				for i := 0; i < 3; i++ {
					c.add(t, i, nil).AddPanel("p", newTestPanel("garmin.gtn625"))
					time.Sleep(gap)
				}
				all := func() bool {
					for _, in := range c.insts {
						if len(in.Directory().List()) != 3 {
							return false
						}
					}
					return true
				}
				eventually(t, "everyone sees every panel", all)
				for i := 0; i < 600; i++ { // three times unicastPeerTTL
					time.Sleep(50 * time.Millisecond)
					if !all() {
						t.Fatalf("lost an instance after %v", time.Duration(i+1)*50*time.Millisecond)
					}
				}
			})
		})
	}
}

// A host on Wi-Fi asks for relay; the gateway re-sends the other
// instances' signals to it by unicast.
func TestGatewayRelaysToWiFiHost(t *testing.T) { synctest.Test(t, testGatewayRelaysToWiFiHost) }

func testGatewayRelaysToWiFiHost(t *testing.T) {
	sim := &fakeSim{running: true}
	c := newCockpit(t, 3, func(i int, cfg *Config) {
		if i == 0 {
			cfg.Sim = fakeHooks{sim: sim}
		}
	})
	eventually(t, "gateway", func() bool { return len(gateways(c)) == 1 })
	c.net.SetWireless("host3", true)
	// host3 now hears multicast only from nobody: simulate lossy Wi-Fi
	// multicast by cutting host2 -> host3 multicast; relay must carry it
	c.net.Partition(func(a, b string) bool { return a == "host2" && b == "host3" })
	prod := newTestPanel("garmin.gtn625")
	c.insts[1].AddPanel("gtn", prod)
	pp := prod.Port(t)
	var mu sync.Mutex
	got := 0
	c.insts[2].Watch(func(s Signal) { mu.Lock(); got++; mu.Unlock() }, labels.NavSolution)
	for i := 0; i < 50; i++ {
		pp.Publish(labels.NavSolution, Normal, labels.NavSolutionRec{DISNM: float32(i)}.Append(nil))
		time.Sleep(5 * time.Millisecond)
	}
	eventually(t, "host3 receives host2's signals through the gateway", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return got > 0
	})
}

// A Pi on Wi-Fi whose multicast does not reach the gateway must stay on the
// gateway's list for as long as it runs: its unicast path to the gateway is
// kept up, not added once and left to lapse (PI4, 2026-12-16).
func TestWiFiHostKeepsUnicastToGateway(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sim := &fakeSim{running: true}
		c := newCockpit(t, 0, nil)
		c.net.CutMulticast = func(from, to string) bool { return from == "host2" && to == "host1" }
		c.net.Endpoint("host2")
		c.net.SetWireless("host2", true)
		c.add(t, 0, func(_ int, cfg *Config) { cfg.Sim = fakeHooks{sim: sim} })
		c.add(t, 2, nil) // another host, so nobody is alone and looks for peers
		c.add(t, 1, nil)
		gw := c.insts[0]
		sees := func() bool {
			for _, p := range gw.Peers() {
				if p.Host == "host2" {
					return true
				}
			}
			return false
		}
		eventually(t, "the gateway sees the Wi-Fi host", sees)
		for i := 0; i < 300; i++ {
			time.Sleep(100 * time.Millisecond)
			if !sees() {
				t.Fatalf("the gateway lost the Wi-Fi host after %v", time.Duration(i+1)*100*time.Millisecond)
			}
		}
	})
}

// Heartbeats are two datagrams a second among many. On lossy Wi-Fi several
// in a row can be lost while the gateway's other data arrives: the gateway
// is there. When everything stops, it is gone.
func TestAnyDatagramKeepsThePeer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sim := &fakeSim{running: true}
		c := newCockpit(t, 2, func(i int, cfg *Config) {
			if i == 0 {
				cfg.Sim = fakeHooks{sim: sim}
			}
		})
		gw, pi := c.insts[0], c.insts[1]
		eventually(t, "the follower sees the gateway", func() bool { return pi.GatewayID() == gw.ID() })
		c.net.Partition(func(a, b string) bool { return a == "host1" })
		for i := 0; i < 50; i++ {
			fr := gw.signalFrame(200, labels.Attitude, Normal, uint16(i+1), labels.AttitudeRec{}.Append(nil), nil)
			pi.handleDatagram(Packet{From: "host1", Data: fr})
			time.Sleep(20 * time.Millisecond)
			if pi.GatewayID() != gw.ID() {
				t.Fatalf("gateway lost after %v with its data still arriving", time.Duration(i+1)*20*time.Millisecond)
			}
		}
		time.Sleep(2 * FastTiming().PeerTimeout)
		if id := pi.GatewayID(); id != 0 {
			t.Fatalf("gateway %x still there after silence", id)
		}
	})
}
