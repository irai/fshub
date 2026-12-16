package bus

import (
	"context"
	"errors"
	"math/rand"
	"sync"
	"time"
)

// MemNet is an in-process network of instances for tests. It can drop,
// delay (reorder) and partition.
type MemNet struct {
	mu        sync.Mutex
	eps       map[string]*memEP
	Loss      float64       // probability a datagram is dropped
	MaxDelay  time.Duration // random delay per datagram (reorders)
	partition func(a, b string) bool
	rnd       *rand.Rand
	// BlockMulticast makes Broadcast reach only the endpoints added with
	// AddUnicastPeer (a LAN where multicast is blocked); SendBroadcast
	// still reaches everyone.
	BlockMulticast bool
	// CutMulticast, if set, drops multicast (not unicast) from one endpoint
	// to another while it returns true: an access point that loses it one
	// way. Set it before instances start.
	CutMulticast func(from, to string) bool
}

// NewMemNet returns an empty network.
func NewMemNet() *MemNet {
	return &MemNet{eps: map[string]*memEP{}, rnd: rand.New(rand.NewSource(1))}
}

// Partition makes datagrams between a and b disappear while cut returns
// true. nil heals the network.
func (n *MemNet) Partition(cut func(a, b string) bool) {
	n.mu.Lock()
	n.partition = cut
	n.mu.Unlock()
}

// Endpoint creates (or returns) the transport named name.
func (n *MemNet) Endpoint(name string) Transport {
	n.mu.Lock()
	defer n.mu.Unlock()
	if ep, ok := n.eps[name]; ok {
		return ep
	}
	ep := &memEP{net: n, name: name, rx: make(chan Packet, 4096)}
	n.eps[name] = ep
	return ep
}

type memEP struct {
	net      *MemNet
	name     string
	rx       chan Packet
	mu       sync.Mutex
	serve    func([]byte) []byte
	closed   bool
	extra    map[string]time.Time // unicast peers, as in UDPNet
	wireless bool
}

func (e *memEP) deliver(to *memEP, b []byte) {
	n := e.net
	n.mu.Lock()
	cut := n.partition != nil && n.partition(e.name, to.name)
	drop := n.Loss > 0 && n.rnd.Float64() < n.Loss
	var delay time.Duration
	if n.MaxDelay > 0 {
		delay = time.Duration(n.rnd.Int63n(int64(n.MaxDelay)))
	}
	n.mu.Unlock()
	if cut || drop {
		return
	}
	p := Packet{From: e.name, Data: append([]byte(nil), b...)}
	send := func() {
		to.mu.Lock()
		closed := to.closed
		to.mu.Unlock()
		if closed {
			return
		}
		select {
		case to.rx <- p:
		default: // receiver overloaded: drop, like a real socket
		}
	}
	if delay > 0 {
		time.AfterFunc(delay, send)
	} else {
		send()
	}
}

func (e *memEP) Broadcast(b []byte) error {
	e.mu.Lock()
	extra := map[string]bool{}
	for k, seen := range e.extra {
		if time.Since(seen) > unicastPeerTTL {
			delete(e.extra, k)
			continue
		}
		extra[k] = true
	}
	e.mu.Unlock()
	e.net.mu.Lock()
	var peers []*memEP
	for name, p := range e.net.eps {
		blocked := e.net.BlockMulticast || e.net.CutMulticast != nil && e.net.CutMulticast(e.name, name)
		if p != e && (!blocked || extra[name]) {
			peers = append(peers, p)
		}
	}
	e.net.mu.Unlock()
	for _, p := range peers {
		e.deliver(p, b)
	}
	return nil
}

func (e *memEP) Unicast(to string, b []byte) error {
	e.net.mu.Lock()
	p := e.net.eps[to]
	e.net.mu.Unlock()
	if p == nil {
		return errors.New("memnet: no endpoint " + to)
	}
	e.deliver(p, b)
	return nil
}

func (e *memEP) Recv() <-chan Packet { return e.rx }

func (e *memEP) Ports() (uint16, uint16) { return 1, 1 }

func (e *memEP) PeerAddr(from string, udp, tcp uint16) (string, string) { return from, from }

func (e *memEP) Serve(fn func([]byte) []byte) {
	e.mu.Lock()
	e.serve = fn
	e.mu.Unlock()
}

func (e *memEP) Request(ctx context.Context, to string, req []byte) ([]byte, error) {
	n := e.net
	n.mu.Lock()
	p := n.eps[to]
	cut := n.partition != nil && p != nil && n.partition(e.name, to)
	n.mu.Unlock()
	if p == nil || cut {
		return nil, errors.New("memnet: unreachable " + to)
	}
	p.mu.Lock()
	fn, closed := p.serve, p.closed
	p.mu.Unlock()
	if fn == nil || closed {
		return nil, errors.New("memnet: no server at " + to)
	}
	type res struct{ b []byte }
	ch := make(chan res, 1)
	go func() { ch <- res{fn(append([]byte(nil), req...))} }()
	select {
	case r := <-ch:
		return r.b, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (e *memEP) Wireless() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.wireless
}

func (e *memEP) Close() error {
	e.mu.Lock()
	e.closed = true
	e.mu.Unlock()
	e.net.mu.Lock()
	delete(e.net.eps, e.name)
	e.net.mu.Unlock()
	return nil
}

// AddUnicastPeer makes Broadcast also reach addr.
func (e *memEP) AddUnicastPeer(addr string) {
	e.mu.Lock()
	if e.extra == nil {
		e.extra = map[string]time.Time{}
	}
	e.extra[addr] = time.Now()
	e.mu.Unlock()
}

// SendBroadcast reaches every endpoint (IPv4 broadcast on the LAN).
func (e *memEP) SendBroadcast(b []byte) error {
	e.net.mu.Lock()
	var peers []*memEP
	for _, p := range e.net.eps {
		if p != e {
			peers = append(peers, p)
		}
	}
	e.net.mu.Unlock()
	for _, p := range peers {
		e.deliver(p, b)
	}
	return nil
}

// SetWireless marks an endpoint as Wi-Fi (it asks for relay).
func (n *MemNet) SetWireless(name string, w bool) {
	n.mu.Lock()
	if ep := n.eps[name]; ep != nil {
		ep.mu.Lock()
		ep.wireless = w
		ep.mu.Unlock()
	}
	n.mu.Unlock()
}
