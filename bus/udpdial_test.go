package bus

import (
	"bytes"
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

// loopNet is a UDPNet on 127.0.0.1 only, with no multicast: Broadcast goes
// to its unicast peers.
func loopNet(t *testing.T) *UDPNet {
	t.Helper()
	n := newUDPNet(UDPConfig{NoMulticast: true})
	n.localIPs["127.0.0.1"] = true
	var err error
	if n.uc, err = net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}); err != nil {
		t.Fatal(err)
	}
	n.group = n.uc.LocalAddr().(*net.UDPAddr) // its own echo: dropped
	if n.ln, err = net.Listen("tcp4", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	go n.read(n.uc)
	go n.acceptLoop()
	t.Cleanup(func() { n.Close() })
	return n
}

// blocked is a dial that a firewall drops: no answer until it is given up.
func blocked(ctx context.Context, _ string) (net.Conn, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// A panel on a host that can't open a TCP connection to the gateway (its
// firewall drops them) still gets the gateway's descriptors, and objects of
// any size, because the gateway connects back.
func TestRequestsWithIncomingTCPBlocked(t *testing.T) {
	gw, pi := loopNet(t), loopNet(t)
	pi.dial = blocked
	gw.AddUnicastPeer(pi.uc.LocalAddr().String())
	pi.AddUnicastPeer(gw.uc.LocalAddr().String())
	tm := DefaultTiming()
	tm.Heartbeat, tm.ClaimWait = 50*time.Millisecond, 100*time.Millisecond
	var ins []*Instance
	for i, tr := range []*UDPNet{gw, pi} {
		in, err := New(Config{InstanceID: uint64(i + 1), Transport: tr, Timing: tm, Logger: quietLogger()})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		ins = append(ins, in)
	}
	list := bytes.Repeat([]byte("waypoint"), 500_000) // 4 MB, as the world list
	sim := newTestPanel("fshub.sim", "sim")
	sim.run = func(ctx context.Context, p Port) error {
		p.Objects().Put("fac/waypoints", 1, list)
		<-ctx.Done()
		return nil
	}
	ins[0].AddPanel("sim", sim)
	deadline := time.Now().Add(8 * time.Second)
	for len(ins[1].Directory().ByRole("sim")) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the sim panel's descriptor did not arrive")
		}
		time.Sleep(10 * time.Millisecond)
	}
	addr := ins[1].Directory().ByRole("sim")[0].Addr
	for i := 0; i < 2; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		start := time.Now()
		o, err := ins[1].FetchObject(ctx, addr, "fac/waypoints", 1)
		cancel()
		if err != nil || !bytes.Equal(o.Data, list) {
			t.Fatalf("object: %d bytes, %v", len(o.Data), err)
		}
		if d := time.Since(start); i == 1 && d > dialBackAfter {
			t.Errorf("a host known to connect back was asked only after %v", d)
		}
	}
	pi.mu.Lock()
	left := len(pi.waiting)
	pi.mu.Unlock()
	if left != 0 {
		t.Errorf("%d requests still waiting", left)
	}
}

// An owner that is reached directly is never asked to connect back, and one
// that is gone fails the request with the dial's own error.
func TestConnectDirect(t *testing.T) {
	a, b := loopNet(t), loopNet(t)
	b.Serve(func(req []byte) []byte { return append([]byte("re:"), req...) })
	asked := 0
	ask := func(uint64) { asked++ }
	got, err := a.RequestBack(context.Background(), b.ln.Addr().String(), []byte("x"), ask)
	if err != nil || string(got) != "re:x" || asked != 0 {
		t.Fatalf("direct: %q %v, asked %d times", got, err, asked)
	}
	gone := errors.New("refused")
	a.dial = func(context.Context, string) (net.Conn, error) { return nil, gone }
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := a.RequestBack(ctx, "127.0.0.1:1", nil, ask); !errors.Is(err, gone) || asked == 0 {
		t.Fatalf("gone: %v, asked %d times", err, asked)
	}
}

// DIAL_BACK from an instance that is not on the bus is ignored: this host
// connects only to instances it knows.
func TestDialBackFromStranger(t *testing.T) {
	gw := loopNet(t)
	dialed := make(chan string, 1)
	gw.dial = func(_ context.Context, to string) (net.Conn, error) { dialed <- to; return nil, errors.New("no") }
	in, _ := New(Config{InstanceID: 1, Transport: gw, Timing: DefaultTiming(), Logger: quietLogger()})
	other, _ := New(Config{InstanceID: 2, Transport: loopNet(t), Timing: DefaultTiming(), Logger: quietLogger()})
	var frame []byte
	other.tr = captureUnicast{other.tr.(*UDPNet), &frame}
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	other.tr.(captureUnicast).dial = blocked
	other.request(ctx, "127.0.0.1:9", "127.0.0.1:9", nil)
	if frame == nil {
		t.Fatal("no DIAL_BACK sent")
	}
	in.handleDatagram(Packet{From: "127.0.0.1:9", Data: frame})
	select {
	case to := <-dialed:
		t.Fatalf("connected to a stranger at %s", to)
	case <-time.After(100 * time.Millisecond):
	}
	in.peers[2] = &peer{id: 2, seen: time.Now()}
	in.handleDatagram(Packet{From: "127.0.0.1:9", Data: frame})
	select {
	case <-dialed:
	case <-time.After(2 * time.Second):
		t.Fatal("did not connect back to a known instance")
	}
}

// captureUnicast keeps the last datagram sent by unicast.
type captureUnicast struct {
	*UDPNet
	last *[]byte
}

func (c captureUnicast) Unicast(_ string, b []byte) error { *c.last = b; return nil }
