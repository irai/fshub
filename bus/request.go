package bus

import (
	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
)

// Reliable requests (Transport.Request): object fetches, descriptors and
// commands too large for one datagram.

const (
	reqObject     uint8 = 1
	reqDescriptor uint8 = 2
	reqCommand    uint8 = 3
)

type request struct {
	kind      uint8
	addr      Addr
	maxSchema uint16
	name      string
	payload   []byte
}

func encodeRequest(kind uint8, addr Addr, maxSchema uint16, name string, payload []byte) []byte {
	w := codec.Writer{}
	w.U8(kind)
	w.U8(uint8(addr))
	w.U16(maxSchema)
	b := codec.AppendRecord(nil, 1, w.B)
	b = codec.AppendRecord(b, 2, []byte(name))
	if payload != nil {
		b = codec.AppendRecord(b, 3, payload)
	}
	return b
}

func decodeRequest(b []byte) (r request) {
	if v, ok := codec.FindRecord(b, 1); ok {
		rd := codec.NewReader(v)
		r.kind, r.addr, r.maxSchema = rd.U8(), Addr(rd.U8()), rd.U16()
	}
	if v, ok := codec.FindRecord(b, 2); ok {
		r.name = string(v)
	}
	r.payload, _ = codec.FindRecord(b, 3)
	return r
}

type response struct {
	status  uint8
	schema  uint16
	lossy   bool
	version Version
	data    []byte
}

func encodeResponse(r response) []byte {
	w := codec.Writer{}
	w.U8(r.status)
	w.U16(r.schema)
	w.Bool(r.lossy)
	w.U64(r.version.Lamport)
	w.U64(r.version.Instance)
	b := codec.AppendRecord(nil, 1, w.B)
	return codec.AppendRecord(b, 2, r.data)
}

func decodeResponse(b []byte) (r response) {
	r.status = labels.StatusError
	if v, ok := codec.FindRecord(b, 1); ok {
		rd := codec.NewReader(v)
		r.status, r.schema, r.lossy = rd.U8(), rd.U16(), rd.Bool()
		r.version = Version{rd.U64(), rd.U64()}
	}
	r.data, _ = codec.FindRecord(b, 2)
	return r
}

func (in *Instance) serveRequest(b []byte) []byte {
	r := decodeRequest(b)
	switch r.kind {
	case reqDescriptor:
		in.mu.Lock()
		defer in.mu.Unlock()
		for _, lp := range in.local {
			if lp.addr == r.addr {
				return encodeResponse(response{status: labels.StatusOK, data: lp.desc.Encode()})
			}
		}
		return encodeResponse(response{status: labels.StatusNoTarget})
	case reqObject:
		return encodeResponse(in.serveObject(r))
	case reqCommand:
		f, _, err := codec.ParseFrame(r.payload)
		if err != nil {
			return encodeResponse(response{status: labels.StatusError})
		}
		ack := in.runCommand(&f)
		return encodeResponse(response{status: labels.StatusOK, data: ack})
	}
	return encodeResponse(response{status: labels.StatusUnsupported})
}
