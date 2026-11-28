//go:build integration

// The real network transport opens sockets on the LAN interface, so Windows
// asks for firewall permission for each new test executable. It runs with
// the integration tests (install\test.ps1 -Tags integration), where the
// executable path is fixed and permission is asked once; the default run
// stays on loopback and in-memory transports.

package bus

import (
	"context"
	"testing"
	"time"

	"github.com/irai/fshub/bus/labels"
)

// Two instances on real sockets on this machine: discovery, descriptors
// over TCP and a command over unicast UDP. The multicast variant is
// skipped where the host firewall or routing blocks multicast to itself
// (Windows blocks it for unlisted programs; the installer adds the rule).
func TestUDPNetLoopback(t *testing.T) {
	t.Run("multicast", func(t *testing.T) { udpPair(t, false) })
	t.Run("unicast peers", func(t *testing.T) { udpPair(t, true) })
}

func udpPair(t *testing.T, unicast bool) {
	var ins []*Instance
	var trs []*UDPNet
	port := 45900 + int(time.Now().UnixNano()%90)
	for i := 0; i < 2; i++ {
		tr, err := ListenUDP(UDPConfig{Port: port, NoMulticast: unicast})
		if err != nil {
			t.Skipf("no multicast: %v", err)
		}
		trs = append(trs, tr)
		if unicast && i == 1 {
			trs[0].AddUnicastPeer(tr.uc.LocalAddr().String())
			tr.AddUnicastPeer(trs[0].uc.LocalAddr().String())
		}
		in, err := New(Config{InstanceID: uint64(i + 1), Transport: tr, Timing: FastTiming(), Logger: quietLogger()})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		ins = append(ins, in)
	}
	sim := newTestPanel("fshub.sim", "sim")
	sim.desc.Accepts = []labels.Cmd{labels.CmdSimSet}
	got := make(chan float32, 1)
	sim.run = func(ctx context.Context, p Port) error {
		p.Serve(labels.CmdSimSet, func(c Cmd) Result { got <- labels.DecodeSimSet(c.Rec).Value; return OK })
		<-ctx.Done()
		return nil
	}
	sw := newTestPanel("fshub.switches")
	ins[0].AddPanel("sim", sim)
	ins[1].AddPanel("sw", sw)
	sp := sw.Port(t)
	deadline := time.Now().Add(3 * time.Second)
	for len(ins[1].Directory().ByRole("sim")) == 0 {
		if time.Now().After(deadline) {
			t.Skip("instances did not find each other over multicast on this host")
		}
		time.Sleep(10 * time.Millisecond)
	}
	var err error
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		// an address clash can briefly put the panel back to "joining"
		if _, err = sp.Command(context.Background(), ToRole("sim"), labels.CmdSimSet, labels.SimSetCmd{Var: 6, Value: 1}.Append(nil)); err != ErrNotReady {
			break
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	if v := <-got; v != 1 {
		t.Fatalf("value %v", v)
	}
}
