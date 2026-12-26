package bus

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
)

// Commands: unicast with ack, retry and de-duplication; large ones go
// over a reliable request. See "Commands issued by panels".

func (in *Instance) resolveLocked(sel Selector) (PanelInfo, bool) {
	list := in.listLocked()
	if sel.Addr == 0 && sel.Role == "sim" {
		// the current gateway's sim panel (there can briefly be two); with
		// no elected gateway (no election running), the first one
		gw := in.el.gatewayLocked()
		for _, p := range list {
			if p.Confirmed && p.HasRole("sim") && (p.Instance == gw || gw == 0) {
				return p, true
			}
		}
		return PanelInfo{}, false
	}
	for _, p := range list {
		if !p.Confirmed {
			continue
		}
		if sel.Addr != 0 && p.Addr == sel.Addr {
			return p, true
		}
		if sel.Addr == 0 && sel.Role != "" && p.HasRole(sel.Role) {
			return p, true
		}
	}
	return PanelInfo{}, false
}

func (in *Instance) command(ctx context.Context, from *localPanel, sel Selector, id labels.Cmd, rec []byte) (Result, error) {
	if len(rec) > codec.MaxRecord {
		return Result{Status: labels.StatusError}, ErrTooLarge
	}
	in.mu.Lock()
	if from.pending {
		in.mu.Unlock()
		return Result{}, ErrNotReady
	}
	target, ok := in.resolveLocked(sel)
	if !ok {
		in.mu.Unlock()
		return Result{Status: labels.StatusNoTarget}, ErrNoTarget
	}
	if target.Desc != nil && !target.Desc.AcceptsCmd(id) {
		in.mu.Unlock()
		return Result{Status: labels.StatusUnsupported}, ErrUnsupported
	}
	in.reqID++
	reqID := in.reqID
	fromAddr := from.addr
	epoch := in.el.epoch // the election goroutine changes it
	var peerUni, peerReq string
	if !target.Local {
		p := in.peers[target.Instance]
		if p == nil {
			in.mu.Unlock()
			return Result{Status: labels.StatusNoTarget}, ErrNoTarget
		}
		peerUni, peerReq = p.uni, p.req
	}
	in.mu.Unlock()

	fr := in.commandFrame(fromAddr, target.Addr, id, reqID, epoch, rec)
	if target.Local {
		f, _, _ := codec.ParseFrame(fr)
		return resultOf(decodeAck(in.runCommand(&f)))
	}
	if len(fr) > codec.MaxDatagram {
		resp, err := in.request(ctx, peerUni, peerReq, encodeRequest(reqCommand, target.Addr, 0, "", fr))
		if err != nil {
			return Result{}, err
		}
		r := decodeResponse(resp)
		return resultOf(decodeAck(r.data))
	}

	ch := make(chan Result, 1)
	in.mu.Lock()
	in.pending[reqID] = ch
	in.mu.Unlock()
	defer func() {
		in.mu.Lock()
		delete(in.pending, reqID)
		in.mu.Unlock()
	}()
	for try := 0; try < in.t.CmdTries; try++ {
		in.tr.Unicast(peerUni, fr)
		select {
		case r := <-ch:
			return resultOf(r)
		case <-ctx.Done():
			return Result{}, ctx.Err()
		case <-time.After(in.t.CmdRetry * time.Duration(try+1)):
		}
	}
	return Result{}, ErrTimeout
}

func resultOf(r Result) (Result, error) {
	switch r.Status {
	case labels.StatusUnsupported:
		return r, ErrUnsupported
	case labels.StatusNoTarget:
		return r, ErrNoTarget
	}
	return r, nil
}

func (in *Instance) commandFrame(from, to Addr, id labels.Cmd, reqID, epoch uint32, rec []byte) []byte {
	bl := codec.Begin(nil, codec.Header{Flags: codec.FlagCommand, Label: uint16(id), Src: uint8(from), Priority: 2, Epoch: uint16(epoch), ProtoMinor: in.cfg.ProtoMinor})
	w := codec.Writer{}
	w.U32(reqID)
	w.U8(uint8(to))
	w.U64(in.ID())
	bl.Add(1, w.B)
	bl.Add(2, rec)
	return bl.Finish()
}

func ackFrame(id labels.Cmd, from Addr, reqID uint32, inst uint64, r Result) []byte {
	if len(r.Rec) > codec.MaxRecord {
		// an answer cut short would be wrong: say it failed
		slog.Warn("bus: command answer too large", "cmd", id, "bytes", len(r.Rec))
		r = Result{Status: labels.StatusError}
	}
	bl := codec.Begin(nil, codec.Header{Flags: codec.FlagAck, Label: uint16(id), Src: uint8(from), Priority: 2})
	w := codec.Writer{}
	w.U32(reqID)
	w.U8(r.Status)
	w.U64(inst)
	bl.Add(1, w.B)
	bl.Add(2, r.Rec)
	return bl.Finish()
}

type ackInfo struct {
	reqID uint32
	inst  uint64
	res   Result
}

func parseAck(b []byte) (a ackInfo, ok bool) {
	f, _, err := codec.ParseFrame(b)
	if err != nil || f.Flags&codec.FlagAck == 0 {
		return a, false
	}
	v, _ := f.Record(1)
	r := codec.NewReader(v)
	a.reqID, a.res.Status, a.inst = r.U32(), r.U8(), r.U64()
	a.res.Rec, _ = f.Record(2)
	return a, true
}

func decodeAck(b []byte) Result {
	a, ok := parseAck(b)
	if !ok {
		return Result{Status: labels.StatusError}
	}
	return a.res
}

func (in *Instance) handleAck(f *codec.Frame) {
	v, _ := f.Record(1)
	r := codec.NewReader(v)
	reqID, status, inst := r.U32(), r.U8(), r.U64()
	if inst != in.ID() {
		return
	}
	rec, _ := f.Record(2)
	in.mu.Lock()
	ch := in.pending[reqID]
	in.mu.Unlock()
	if ch != nil {
		select {
		case ch <- Result{Status: status, Rec: append([]byte(nil), rec...)}:
		default:
		}
	}
}

func (in *Instance) handleCommand(from string, f *codec.Frame) {
	v, _ := f.Record(1)
	r := codec.NewReader(v)
	reqID := r.U32()
	r.U8()
	inst := r.U64()
	k := dedupeKey{inst, reqID}
	in.mu.Lock()
	if cached, seen := in.dedupe[k]; seen {
		in.mu.Unlock()
		if cached != nil {
			in.tr.Unicast(from, cached) // ack lost: acknowledge again, don't run twice
		}
		return
	}
	in.dedupe[k] = nil
	in.dedupeRing = append(in.dedupeRing, k)
	if len(in.dedupeRing) > 256 {
		delete(in.dedupe, in.dedupeRing[0])
		in.dedupeRing = in.dedupeRing[1:]
	}
	in.mu.Unlock()
	fc := *f
	fc.Body = append([]byte(nil), f.Body...)
	go func() {
		ack := in.runCommand(&fc)
		in.mu.Lock()
		if _, ok := in.dedupe[k]; ok {
			in.dedupe[k] = ack
		}
		in.mu.Unlock()
		in.tr.Unicast(from, ack)
	}()
}

// runCommand runs a command frame against a local panel and returns the
// ack frame.
func (in *Instance) runCommand(f *codec.Frame) []byte {
	v, _ := f.Record(1)
	r := codec.NewReader(v)
	reqID := r.U32()
	to := Addr(r.U8())
	inst := r.U64()
	rec, _ := f.Record(2)
	id := labels.Cmd(f.Label)
	c := Cmd{ID: id, From: Addr(f.Src), To: to, Rec: append([]byte(nil), rec...), Instance: inst}

	in.mu.Lock()
	var lp *localPanel
	for _, x := range in.local {
		if x.addr == to && !x.pending {
			lp = x
		}
	}
	if lp == nil {
		in.mu.Unlock()
		return ackFrame(id, to, reqID, inst, Result{Status: labels.StatusNoTarget})
	}
	fn := lp.handlers[id]
	switch id {
	case labels.CmdFail:
		fc := labels.DecodeFail(c.Rec)
		l := labels.Label(fc.Label)
		if Status(fc.Status) == Normal {
			delete(lp.fail, l)
		} else {
			lp.fail[l] = Status(fc.Status)
		}
		for _, p := range lp.pubs {
			p.dirty = true
		}
		in.log.Info("bus: failure set", "panel", lp.desc.Name(), "label", fc.Label, "status", fc.Status)
		in.mu.Unlock()
		if fn != nil {
			fn(c)
		}
		return ackFrame(id, to, reqID, inst, OK)
	case labels.CmdPanelSetup:
		ps := labels.DecodePanelSetup(c.Rec)
		if ps.Unit > 0 && int(ps.Unit) != lp.unit {
			lp.unit = int(ps.Unit)
			lp.desc.Unit = lp.unit
			in.cfg.Store.Set("unit/"+lp.key, strconv.Itoa(lp.unit))
			in.notifyDirLocked()
		}
		in.mu.Unlock()
		if fn != nil {
			return ackFrame(id, to, reqID, inst, fn(c))
		}
		return ackFrame(id, to, reqID, inst, OK)
	}
	in.mu.Unlock()
	if fn == nil {
		return ackFrame(id, to, reqID, inst, Result{Status: labels.StatusUnsupported})
	}
	return ackFrame(id, to, reqID, inst, fn(c))
}
