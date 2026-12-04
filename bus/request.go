package bus

import (
	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
)

// Reliable requests (Transport.Request): object fetches, descriptors and
// commands too large for one datagram.
//
// A request is records 1 (kind, address, max schema, flags), 2 (name) and
// 3 (payload). A response is records 1 (status, schema, lossy, version) and
// 2 (data), or 3 (data as a long record) in place of 2.
//
// A record's length is a u16, so data over 64 KiB (the navigation data
// files, the world airport and waypoint lists) can't go in record 2. A
// requester that reads long data says so with reqFlagLong; the owner then
// sends such data as a long record (codec.AppendLong) under tag 3, which a
// reader that does not know it skips. A requester that has not said so gets
// StatusUnsupported for such data, never part of it.

const (
	reqObject     uint8 = 1
	reqDescriptor uint8 = 2
	reqCommand    uint8 = 3
)

// Request flags, in record 1 after the max schema. Readers ignore unknown
// bits.
const (
	// reqFlagLong: the requester reads response data as a long record
	// (tag respTagLong).
	reqFlagLong uint8 = 1 << 0
)

// Response record tags.
const (
	respTagHead uint16 = 1
	respTagData uint16 = 2
	respTagLong uint16 = 3
)

type request struct {
	kind      uint8
	addr      Addr
	maxSchema uint16
	flags     uint8
	name      string
	payload   []byte
}

func encodeRequest(kind uint8, addr Addr, maxSchema uint16, name string, payload []byte) []byte {
	w := codec.Writer{}
	w.U8(kind)
	w.U8(uint8(addr))
	w.U16(maxSchema)
	w.U8(reqFlagLong)
	b := codec.AppendRecord(nil, 1, w.B)
	b = codec.AppendRecord(b, 2, []byte(name))
	if payload != nil {
		// a command frame over 64 KiB is a long record: an owner that does
		// not know them sees a cut frame, which does not parse, and answers
		// StatusError
		b = codec.AppendLong(b, 3, payload)
	}
	return b
}

func decodeRequest(b []byte) (r request) {
	if v, ok := codec.FindRecord(b, 1); ok {
		rd := codec.NewReader(v)
		r.kind, r.addr, r.maxSchema = rd.U8(), Addr(rd.U8()), rd.U16()
		r.flags = rd.U8() // 0 from a requester that has no flags
	}
	if v, ok := codec.FindRecord(b, 2); ok {
		r.name = string(v)
	}
	r.payload, _ = codec.FindLong(b, 3)
	return r
}

type response struct {
	status  uint8
	schema  uint16
	lossy   bool
	version Version
	data    []byte
}

// encodeResponse encodes r for a requester with the given request flags.
func encodeResponse(r response, flags uint8) []byte {
	long := len(r.data) > codec.MaxRecord
	if long && flags&reqFlagLong == 0 {
		// it can't read all of it, and part of it would be wrong
		r = response{status: labels.StatusUnsupported}
		long = false
	}
	w := codec.Writer{}
	w.U8(r.status)
	w.U16(r.schema)
	w.Bool(r.lossy)
	w.U64(r.version.Lamport)
	w.U64(r.version.Instance)
	b := codec.AppendRecord(nil, respTagHead, w.B)
	if long {
		return codec.AppendLong(b, respTagLong, r.data)
	}
	return codec.AppendRecord(b, respTagData, r.data)
}

func decodeResponse(b []byte) (r response) {
	r.status = labels.StatusError
	if !codec.RecordsEnd(b) {
		// an owner from before long records let the data's length wrap:
		// what is there is only part of it
		return r
	}
	if v, ok := codec.FindRecord(b, respTagHead); ok {
		rd := codec.NewReader(v)
		r.status, r.schema, r.lossy = rd.U8(), rd.U16(), rd.Bool()
		r.version = Version{rd.U64(), rd.U64()}
	}
	var ok bool
	if r.data, ok = codec.FindRecord(b, respTagData); !ok {
		r.data, _ = codec.FindLong(b, respTagLong)
	}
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
				return encodeResponse(response{status: labels.StatusOK, data: lp.desc.Encode()}, r.flags)
			}
		}
		return encodeResponse(response{status: labels.StatusNoTarget}, r.flags)
	case reqObject:
		return encodeResponse(in.serveObject(r), r.flags)
	case reqCommand:
		f, _, err := codec.ParseFrame(r.payload)
		if err != nil {
			return encodeResponse(response{status: labels.StatusError}, r.flags)
		}
		ack := in.runCommand(&f)
		return encodeResponse(response{status: labels.StatusOK, data: ack}, r.flags)
	}
	return encodeResponse(response{status: labels.StatusUnsupported}, r.flags)
}
