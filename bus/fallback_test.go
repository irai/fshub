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
