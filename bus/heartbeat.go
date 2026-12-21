package bus

import (
	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
)

// Role is an instance's election state.
type Role uint8

const (
	RoleFollower Role = iota
	RoleCandidate
	RoleGateway
)

func (r Role) String() string {
	return [...]string{"follower", "candidate", "gateway"}[r%3]
}

// SimStatus is what an instance knows about the simulator.
type SimStatus uint8

const (
	SimNone         SimStatus = iota // no local simulator
	SimAvailable                     // a local simulator is running (candidate)
	SimConnected                     // connected (gateway)
	SimDisconnected                  // gateway lost the simulator
)

// heartbeat is an instance's periodic announcement.
type heartbeat struct {
	Instance   uint64
	ProtoMajor uint8
	ProtoMinor uint16
	AlsoMajor  uint8 // an older major this instance also speaks (0 none)
	Role       Role
	Epoch      uint32
	Sim        SimStatus
	UDPPort    uint16
	TCPPort    uint16
	Relay      bool // asks the gateway for unicast relay
	StandIn    bool // the gateway's simulator is a stand-in (demo aircraft)
	// Session is random per process (0 from older senders): it tells two
	// processes with one instance id apart (Instance.sameIDLocked).
	Session    uint64
	Host       string
	App        string
	Panels     []hbPanel
	Subscribed []labels.Label
	// Origin is the transport address a relayed heartbeat came from. The
	// gateway adds it (relayFrame): the datagram itself has the gateway's.
	Origin string
}

type hbPanel struct {
	Addr     Addr
	Pending  bool // address or unit still being proposed
	TypeCode labels.TypeCode
	Unit     uint8
	DescHash uint64
	Short    string
}

const (
	hbTagFixed  = 1
	hbTagHost   = 2
	hbTagApp    = 3
	hbTagPanel  = 4
	hbTagSubs   = 5
	hbTagOrigin = 6 // relayed heartbeats only
)

func (h *heartbeat) encode(epoch uint16) []byte {
	bl := codec.Begin(nil, codec.Header{Label: uint16(labels.Heartbeat), Src: codec.AddrInstance, Priority: 6, Epoch: epoch, ProtoMinor: h.ProtoMinor})
	w := codec.Writer{}
	w.U64(h.Instance)
	w.U8(h.ProtoMajor)
	w.U16(h.ProtoMinor)
	w.U8(h.AlsoMajor)
	w.U8(uint8(h.Role))
	w.U32(h.Epoch)
	w.U8(uint8(h.Sim))
	w.U16(h.UDPPort)
	w.U16(h.TCPPort)
	w.Bool(h.Relay)
	w.Bool(h.StandIn) // added in the fixed record's tail: older readers stop before it
	w.U64(h.Session)  // likewise
	bl.Add(hbTagFixed, w.B)
	bl.Add(hbTagHost, []byte(h.Host))
	bl.Add(hbTagApp, []byte(h.App))
	for _, p := range h.Panels {
		w := codec.Writer{}
		w.U8(uint8(p.Addr))
		w.Bool(p.Pending)
		w.U16(uint16(p.TypeCode))
		w.U8(p.Unit)
		w.U64(p.DescHash)
		w.Str(p.Short)
		bl.Add(hbTagPanel, w.B)
	}
	if len(h.Subscribed) > 0 {
		w := codec.Writer{}
		for _, l := range h.Subscribed {
			w.U16(uint16(l))
		}
		bl.Add(hbTagSubs, w.B)
	}
	return bl.Finish()
}

func decodeHeartbeat(f *codec.Frame) (h heartbeat) {
	b := f.Body
	for len(b) > 0 {
		tag, v, rest, err := codec.NextRecord(b)
		if err != nil {
			break
		}
		b = rest
		r := codec.NewReader(v)
		switch tag {
		case hbTagFixed:
			h.Instance = r.U64()
			h.ProtoMajor = r.U8()
			h.ProtoMinor = r.U16()
			h.AlsoMajor = r.U8()
			h.Role = Role(r.U8())
			h.Epoch = r.U32()
			h.Sim = SimStatus(r.U8())
			h.UDPPort = r.U16()
			h.TCPPort = r.U16()
			h.Relay = r.Bool()
			h.StandIn = r.Bool() // false when missing (older sender)
			h.Session = r.U64()  // 0 when missing
		case hbTagHost:
			h.Host = string(v)
		case hbTagApp:
			h.App = string(v)
		case hbTagPanel:
			p := hbPanel{Addr: Addr(r.U8()), Pending: r.Bool(), TypeCode: labels.TypeCode(r.U16()), Unit: r.U8(), DescHash: r.U64()}
			p.Short = r.Str()
			h.Panels = append(h.Panels, p)
		case hbTagOrigin:
			h.Origin = string(v)
		case hbTagSubs:
			for r.More() {
				h.Subscribed = append(h.Subscribed, labels.Label(r.U16()))
			}
		}
	}
	return h
}
