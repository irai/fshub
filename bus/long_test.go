package bus

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
)

// An object over 64 KiB (a navigation data file, the world airport list)
// reaches another instance whole. Before long records its length wrapped
// and the reader got the first part only, with no error.
func TestFetchLargeObject(t *testing.T) {
	c := newCockpit(t, 2, nil)
	owner := newTestPanel("fshub.navdata")
	reader := newTestPanel("garmin.gtn625")
	c.insts[0].AddPanel("navdata", owner)
	c.insts[1].AddPanel("gtn", reader)
	op, rp := owner.Port(t), reader.Port(t)
	eventually(t, "owner visible", func() bool { return len(c.insts[1].Directory().List()) == 2 })

	data := make([]byte, 200<<10)
	for i := range data {
		data[i] = byte(i * 13)
	}
	op.Objects().Put("big", 1, data)
	o, err := c.insts[1].FetchObject(context.Background(), op.Addr(), "big", 1)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(o.Data, data) {
		t.Fatalf("fetched %d bytes, want %d", len(o.Data), len(data))
	}
	eventually(t, "watcher has it", func() bool {
		o, ok := rp.Objects().Get(op.Addr(), "big")
		return ok && len(o.Data) == len(data)
	})
}

// A requester from before long records (no flags) is told the data is not
// for it, not sent part of it; small data still reaches it as before.
func TestOldRequesterGetsNoPartialData(t *testing.T) {
	c := newCockpit(t, 1, nil)
	owner := newTestPanel("fshub.navdata")
	c.insts[0].AddPanel("navdata", owner)
	op := owner.Port(t)
	op.Objects().Put("big", 1, make([]byte, codec.MaxRecord+1))
	op.Objects().Put("small", 1, []byte("abc"))

	old := func(name string) response {
		w := codec.Writer{}
		w.U8(reqObject)
		w.U8(uint8(op.Addr()))
		w.U16(1) // max schema; no flags
		req := codec.AppendRecord(nil, 1, w.B)
		req = codec.AppendRecord(req, 2, []byte(name))
		resp := c.insts[0].serveRequest(req)
		// read it as the old code did: record 2 only
		r := decodeResponse(resp)
		r.data, _ = codec.FindRecord(resp, respTagData)
		return r
	}
	if r := old("big"); r.status != labels.StatusUnsupported || len(r.data) != 0 {
		t.Fatalf("old requester got status %d and %d bytes", r.status, len(r.data))
	}
	if r := old("small"); r.status != labels.StatusOK || string(r.data) != "abc" {
		t.Fatalf("old requester got status %d and %q", r.status, r.data)
	}
}

// A response from an owner whose data length wrapped is an error, not
// part of the data.
func TestWrappedResponseIsError(t *testing.T) {
	w := codec.Writer{}
	w.U8(labels.StatusOK)
	b := codec.AppendRecord(nil, respTagHead, w.B)
	data := make([]byte, codec.MaxRecord+100)
	for i := range data {
		data[i] = 0xff // as a record header: a long record past the end
	}
	b = append(b, byte(respTagData), 0, 99, 0) // the length as it wrapped
	b = append(b, data...)
	if r := decodeResponse(b); r.status != labels.StatusError {
		t.Fatalf("status %d, want error", r.status)
	}
}

// A command record too large for the bus is refused at the sender.
func TestCommandTooLarge(t *testing.T) {
	c := newCockpit(t, 1, nil)
	p := newTestPanel("fshub.instructor")
	c.insts[0].AddPanel("ios", p)
	ip := p.Port(t)
	_, err := ip.Command(context.Background(), To(ip.Addr()), labels.CmdSimSet, make([]byte, codec.MaxRecord+1))
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}
