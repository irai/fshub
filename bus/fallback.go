package bus

import (
	"time"

	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
)

// When multicast does not work (some Wi-Fi access points, firewalls) or
// the host is on Wi-Fi, instances fall back to unicast:
//
//   - An instance that has heard nobody for Timing.Fallback sends WHO to
//     the IPv4 broadcast address. Every instance that hears it adds the
//     asker as a unicast peer and answers with its heartbeat by unicast;
//     the asker adds the instances that answer. Broadcasts then also go to
//     those peers by unicast. An instance that knows only instances that
//     asked does not count them as heard, and asks once itself: they say
//     nothing about who else is there.
//   - An instance on Wi-Fi, or in fallback, asks for relay in its
//     heartbeat. The gateway re-sends every datagram it receives (signals,
//     heartbeats, announces; not commands, which are already unicast) to
//     those instances by unicast, which Wi-Fi delivers at full rate with
//     retries. Receivers drop the duplicates by sequence number. A relayed
//     frame is flagged, and a relayed heartbeat carries its sender's
//     address: the receiver would otherwise take the gateway's for it.

// Optional transport features (UDPNet and MemNet have them).
type (
	broadcaster  interface{ SendBroadcast([]byte) error }
	unicastPeers interface{ AddUnicastPeer(string) }
)

// unicastPeerTTL is how long a transport keeps sending to a unicast peer
// after the last AddUnicastPeer for it.
const unicastPeerTTL = 10 * time.Second

type fallback struct {
	start   time.Time
	lastWho time.Time
	active  bool
	// asked is the peers that sent WHO: they did not hear this instance by
	// multicast, so it keeps sending to them by unicast.
	asked map[uint64]bool
}

// heardNobodyLocked reports whether this instance has to look for others by
// broadcast. Peers that asked don't count until it has asked too: it knows
// them from their own WHO, and the others they found may not have heard of
// this instance.
func (in *Instance) heardNobodyLocked() bool {
	if in.fb.active {
		return len(in.peers) == 0
	}
	for id := range in.peers {
		if !in.fb.asked[id] {
			return false
		}
	}
	return true
}

func (in *Instance) addUnicastPeer(addr string) {
	if u, ok := in.tr.(unicastPeers); ok && addr != "" {
		u.AddUnicastPeer(addr)
	}
}

// fallbackTickLocked runs the discovery fallback; it returns a WHO frame
// to broadcast, or nil.
func (in *Instance) fallbackTickLocked(now time.Time) []byte {
	fb := &in.fb
	if fb.start.IsZero() {
		fb.start = now
	}
	var who []byte
	if in.heardNobodyLocked() && now.Sub(fb.start) >= in.t.Fallback && now.Sub(fb.lastWho) >= in.t.Fallback {
		if _, ok := in.tr.(broadcaster); ok {
			fb.lastWho = now
			if !fb.active {
				in.log.Info("bus: no other instance heard by multicast; trying broadcast discovery")
			}
			fb.active = true
			udp, tcp := in.tr.Ports()
			bl := codec.Begin(nil, codec.Header{Label: uint16(labels.Who), Src: codec.AddrInstance, Priority: 7, ProtoMinor: in.cfg.ProtoMinor})
			w := codec.Writer{}
			w.U64(in.ID())
			w.U16(udp)
			w.U16(tcp)
			bl.Add(1, w.B)
			who = bl.Finish()
		}
	}
	return who
}

// needsUnicastLocked reports whether what this instance sends must also go
// to peer p by unicast: every peer in fallback, a peer that asked for this
// instance by broadcast, and the gateway when this
// host or the gateway can't rely on multicast (the gateway relays to the
// others; nobody relays to the gateway). It is asked on each heartbeat,
// because the transport drops a unicast peer after unicastPeerTTL.
func (in *Instance) needsUnicastLocked(p *peer) bool {
	return in.fb.active || in.fb.asked[p.id] || p.hb.Role == RoleGateway && (in.el.wantRelayLocked() || p.hb.Relay)
}

func (e *election) wantRelayLocked() bool {
	return e.in.tr.Wireless() || e.in.fb.active
}

// relayTargetsLocked: as the gateway, the unicast addresses of instances
// that asked for relay.
func (e *election) relayTargetsLocked() []string {
	if e.role != RoleGateway {
		return nil
	}
	var out []string
	for id, want := range e.relay {
		if p := e.in.peers[id]; want && p != nil {
			out = append(out, p.uni)
		}
	}
	return out
}

func (e *election) handleWho(from string, f *codec.Frame) {
	in := e.in
	v, _ := f.Record(1)
	r := codec.NewReader(v)
	id, udp, tcp := r.U64(), r.U16(), r.U16()
	if id == in.ID() || id == 0 {
		return
	}
	uni, _ := in.tr.PeerAddr(from, udp, tcp)
	in.addUnicastPeer(uni)
	in.mu.Lock()
	if in.fb.asked == nil {
		in.fb.asked = map[uint64]bool{}
	}
	in.fb.asked[id] = true
	hb := in.heartbeatLocked()
	in.mu.Unlock()
	in.tr.Unicast(uni, hb.encode(uint16(hb.Epoch))) // read under the lock: the election goroutine changes it
}

// relay forwards a received datagram to the instances that asked for
// relay (gateway only), except its sender. Commands and acks are not
// relayed: they are already unicast to their target. Nor is WHO, which asks
// for an answer to the address it came from, DIAL_BACK, which is for the
// gateway alone, or a frame relayed before
// (there can briefly be two gateways).
func (in *Instance) relay(p Packet) {
	in.mu.Lock()
	targets := in.el.relayTargetsLocked()
	in.mu.Unlock()
	if len(targets) == 0 {
		return
	}
	var full [][]byte
	var out []byte
	b := p.Data
	for len(b) > 0 {
		f, rest, err := codec.ParseFrame(b)
		if err != nil {
			break
		}
		if f.Flags&(codec.FlagCommand|codec.FlagAck|codec.FlagRelayed) == 0 && labels.Label(f.Label) != labels.Who && labels.Label(f.Label) != labels.DialBack {
			fr := relayFrame(b[:len(b)-len(rest)], &f, p.From)
			if len(out)+len(fr) > codec.MaxDatagram && len(out) > 0 {
				full = append(full, out)
				out = nil
			}
			out = append(out, fr...)
		}
		b = rest
	}
	if len(out) > 0 {
		full = append(full, out)
	}
	for _, d := range full {
		for _, t := range targets {
			if t != p.From {
				in.tr.Unicast(t, d)
			}
		}
	}
}

// relayFrame is a copy of the frame raw (f decoded) as the gateway relays
// it: flagged, and a heartbeat with the address it came from. Older readers
// ignore both.
func relayFrame(raw []byte, f *codec.Frame, from string) []byte {
	h := f.Header
	h.Flags |= codec.FlagRelayed
	origin := labels.Label(h.Label) == labels.Heartbeat && h.Records < 255
	if origin {
		h.Records++
	}
	// the header is changed in place, so fields a later version added stay
	fr := append([]byte(nil), raw...)
	codec.PatchHeader(fr, h.Flags, h.Records)
	if origin {
		fr = codec.AppendRecord(fr, hbTagOrigin, []byte(from))
	}
	return fr
}
