package bus

import (
	"context"
	"net"
	"strconv"

	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
)

// A reliable request needs a TCP connection to the owner, and a firewall on
// the owner's host can block it while everything sent by UDP still gets
// through: Windows then drops the connection attempt without an answer. A
// host in that state shows live data, but gets no descriptors, no airport
// records and no waypoint lists (2026-12-26: a Pi with only the demo
// waypoints, because the gateway's firewall rule was for public networks).
//
// So a requester that can't connect sends DIAL_BACK by unicast UDP: record 1
// holds its instance id, a token and its TCP port. The owner connects to that
// port at the address the datagram came from, sends the token, and answers
// requests on that connection as on one it accepted. An owner that does not
// know DIAL_BACK ignores it, and the request fails as it did before.

// dialBacker is a Transport that can have the owner connect (UDPNet).
type dialBacker interface {
	// RequestBack is Request, and calls ask to have the owner connect back
	// with the token when connecting to it does not work.
	RequestBack(ctx context.Context, to string, req []byte, ask func(token uint64)) ([]byte, error)
	// DialBack connects to a requester and serves it.
	DialBack(to string, token uint64)
}

// request sends a reliable request to a peer with the unicast address uni
// and the request address req.
func (in *Instance) request(ctx context.Context, uni, req string, b []byte) ([]byte, error) {
	d, ok := in.tr.(dialBacker)
	if !ok || uni == "" {
		return in.tr.Request(ctx, req, b)
	}
	_, tcp := in.tr.Ports()
	return d.RequestBack(ctx, req, b, func(token uint64) {
		in.mu.Lock()
		first := !in.dialBackLogged[uni]
		in.dialBackLogged[uni] = true
		in.mu.Unlock()
		if first {
			in.log.Warn("bus: can't connect to another host (is fshub allowed through its firewall?), asking it to connect to this one", "addr", req)
		}
		bl := codec.Begin(nil, codec.Header{Label: uint16(labels.DialBack), Src: codec.AddrInstance, Priority: 7, ProtoMinor: in.cfg.ProtoMinor})
		w := codec.Writer{}
		w.U64(in.ID())
		w.U64(token)
		w.U16(tcp)
		bl.Add(1, w.B)
		in.tr.Unicast(uni, bl.Finish())
	})
}

// handleDialBack connects to a requester that can't connect to this
// instance.
func (in *Instance) handleDialBack(from string, f *codec.Frame) {
	d, ok := in.tr.(dialBacker)
	if !ok || f.Flags&codec.FlagRelayed != 0 {
		return // a relayed one is for the gateway, and from is not the asker
	}
	v, _ := f.Record(1)
	r := codec.NewReader(v)
	id, token, tcp := r.U64(), r.U64(), r.U16()
	host, _, err := net.SplitHostPort(from)
	if err != nil || id == in.ID() || token == 0 || tcp == 0 {
		return
	}
	in.mu.Lock()
	known := in.peers[id] != nil
	in.mu.Unlock()
	if !known {
		return // only for instances on the bus
	}
	go d.DialBack(net.JoinHostPort(host, strconv.Itoa(int(tcp))), token)
}
