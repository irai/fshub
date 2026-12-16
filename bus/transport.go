package bus

import (
	"context"
	"time"
)

// Packet is a received datagram.
type Packet struct {
	From string // sender's transport address
	Data []byte
}

// Transport moves datagrams and requests between instances. udpnet is the
// real one; memnet runs many instances in one process for tests.
type Transport interface {
	// Broadcast sends to every instance (multicast).
	Broadcast(b []byte) error
	// Unicast sends to one instance.
	Unicast(to string, b []byte) error
	// Recv delivers datagrams from other instances (never our own).
	Recv() <-chan Packet
	// Ports are advertised in heartbeats: the unicast and request ports.
	Ports() (udp, tcp uint16)
	// PeerAddr builds a peer's unicast and request addresses from the
	// address a heartbeat came from and the ports it advertised.
	PeerAddr(from string, udp, tcp uint16) (unicast, request string)
	// Serve sets the handler for reliable requests (object fetch,
	// descriptors, large commands).
	Serve(fn func(req []byte) []byte)
	// Request sends a reliable request and returns the response.
	Request(ctx context.Context, to string, req []byte) ([]byte, error)
	// Wireless reports whether this host's bus interface is Wi-Fi (asks
	// the gateway for unicast relay).
	Wireless() bool
	Close() error
}

// Timing holds the bus timers. Tests use FastTiming.
type Timing struct {
	Heartbeat    time.Duration // instance heartbeat period
	PeerTimeout  time.Duration // peer gone after this silence
	ClaimWait    time.Duration // address/unit proposal settles after this
	Tick         time.Duration // send scheduler period (batching window)
	CmdRetry     time.Duration // command retry interval
	CmdTries     int
	Announce     time.Duration // object re-announce period
	StaleFactor  float64       // a signal is stale after StaleFactor/MinHz
	Listen       time.Duration // election: listen before trying the sim
	ClaimWindow  time.Duration // election: claim settles after this
	GatewayLost  time.Duration // election: gateway lost after this silence
	SimLostGrace time.Duration // election: sim disconnected this long → re-elect
	SimRetry     time.Duration // election: retry connecting to the sim
	AddrHold     time.Duration // a departed panel's address stays reserved
	Fallback     time.Duration // no peer heard this long: broadcast discovery
}

// DefaultTiming is the production timing from the architecture doc.
func DefaultTiming() Timing {
	return Timing{
		Heartbeat:   500 * time.Millisecond,
		PeerTimeout: 4 * time.Second,
		ClaimWait:   time.Second,
		Tick:        20 * time.Millisecond,
		CmdRetry:    100 * time.Millisecond,
		CmdTries:    4,
		Announce:    time.Second,
		StaleFactor: 3,
		Listen:      1500 * time.Millisecond,
		ClaimWindow: 500 * time.Millisecond,
		// a Pi on Wi-Fi goes deaf for a second or two now and then (measured
		// 2026-12-16); that is not a lost gateway
		GatewayLost:  3 * time.Second,
		SimLostGrace: 5 * time.Second,
		SimRetry:     5 * time.Second,
		AddrHold:     10 * time.Minute,
		Fallback:     5 * time.Second,
	}
}

// FastTiming is DefaultTiming scaled down for tests.
func FastTiming() Timing {
	return Timing{
		Heartbeat:    20 * time.Millisecond,
		PeerTimeout:  120 * time.Millisecond,
		ClaimWait:    60 * time.Millisecond,
		Tick:         5 * time.Millisecond,
		CmdRetry:     15 * time.Millisecond,
		CmdTries:     6,
		Announce:     50 * time.Millisecond,
		StaleFactor:  3,
		Listen:       70 * time.Millisecond,
		ClaimWindow:  40 * time.Millisecond,
		GatewayLost:  100 * time.Millisecond,
		SimLostGrace: 150 * time.Millisecond,
		SimRetry:     60 * time.Millisecond,
		AddrHold:     500 * time.Millisecond,
		Fallback:     150 * time.Millisecond,
	}
}
