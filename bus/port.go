package bus

import (
	"bytes"
	"context"
	"sort"

	"github.com/irai/fshub/bus/labels"
)

// port is a local panel's Port.
type port struct {
	in *Instance
	lp *localPanel
}

func (p *port) Addr() Addr {
	p.in.mu.Lock()
	defer p.in.mu.Unlock()
	return p.lp.addr
}

func (p *port) Descriptor() Descriptor {
	p.in.mu.Lock()
	defer p.in.mu.Unlock()
	return p.lp.desc
}

func (p *port) Publish(l labels.Label, st Status, rec []byte, items ...[]byte) {
	in := p.in
	in.mu.Lock()
	defer in.mu.Unlock()
	pb := p.lp.pubs[l]
	if pb == nil {
		pb = &pub{}
		p.lp.pubs[l] = pb
	}
	// a change is measured against what was last sent, so values creeping
	// inside the deadband one publish at a time still go out once they
	// add up
	if pb.sent == nil || pb.sentSt != st || !sameItems(pb.sentItems, items) || !labels.WithinDeadband(l, pb.sent, rec) {
		pb.dirty = true
	}
	pb.st = st
	pb.rec = append(pb.rec[:0:0], rec...)
	if pb.rec == nil {
		pb.rec = []byte{}
	}
	pb.items = nil
	for _, it := range items {
		pb.items = append(pb.items, append([]byte(nil), it...))
	}
}

func sameItems(a, b [][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !bytes.Equal(a[i], b[i]) {
			return false
		}
	}
	return true
}

func (p *port) Subscribe(ls ...labels.Label) <-chan Signal {
	ch := make(chan Signal, 32)
	w := &watcher{labels: map[labels.Label]bool{}, owner: p.lp}
	w.fn = func(s Signal) {
		select {
		case ch <- s:
		default:
			select { // full: drop the oldest
			case <-ch:
			default:
			}
			select {
			case ch <- s:
			default:
			}
		}
	}
	p.in.mu.Lock()
	for _, l := range ls {
		w.labels[l] = true
		p.lp.subs[l] = true
	}
	p.in.watchers = append(p.in.watchers, w)
	p.in.mu.Unlock()
	return ch
}

func (p *port) Latest(l labels.Label, src Addr) (Signal, bool) {
	p.in.mu.Lock()
	p.lp.subs[l] = true // asking for it is wanting it
	p.in.mu.Unlock()
	return p.in.Latest(l, src)
}

// Wanted implements DemandPort.
func (p *port) Wanted(l labels.Label) bool {
	p.in.mu.Lock()
	defer p.in.mu.Unlock()
	return p.in.wantedLocked(l, p.lp)
}

func (p *port) Command(ctx context.Context, to Selector, id labels.Cmd, rec []byte) (Result, error) {
	return p.in.command(ctx, p.lp, to, id, rec)
}

func (p *port) Serve(id labels.Cmd, fn func(Cmd) Result) {
	p.in.mu.Lock()
	p.lp.handlers[id] = fn
	p.in.mu.Unlock()
}

func (p *port) Objects() Objects { return objects{p} }

func (p *port) Directory() Directory { return dir{p.in} }

// dir is the Directory view of an instance.
type dir struct{ in *Instance }

func (d dir) List() []PanelInfo {
	in := d.in
	in.mu.Lock()
	defer in.mu.Unlock()
	return append([]PanelInfo(nil), in.listLocked()...)
}

// listLocked returns the directory snapshot, building it after a change.
// Callers must not change it. Panels look the directory up many times a
// second (sensors, the cockpit profile, crossfill), so it is built once
// per change, not per lookup.
func (in *Instance) listLocked() []PanelInfo {
	if in.dirSnap == nil {
		in.dirSnap = in.buildListLocked()
	}
	return in.dirSnap
}

func (in *Instance) buildListLocked() []PanelInfo {
	out := []PanelInfo{}
	for _, lp := range in.local {
		desc := lp.desc
		out = append(out, PanelInfo{Addr: lp.addr, Instance: in.ID(), Host: in.cfg.Host, TypeCode: desc.TypeCode, Short: desc.Short,
			Unit: lp.unit, Confirmed: !lp.pending, Local: true, Desc: &desc, DescHash: lp.descHash()})
	}
	for _, p := range in.peers {
		for _, hp := range p.hb.Panels {
			out = append(out, PanelInfo{Addr: hp.Addr, Instance: p.id, Host: p.hb.Host, TypeCode: hp.TypeCode, Short: hp.Short,
				Unit: int(hp.Unit), Confirmed: !hp.Pending, Desc: in.descCache[hp.DescHash], DescHash: hp.DescHash})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Short != out[j].Short {
			return out[i].Short < out[j].Short
		}
		if out[i].Unit != out[j].Unit {
			return out[i].Unit < out[j].Unit
		}
		return out[i].Addr < out[j].Addr
	})
	return out
}

func (d dir) Get(a Addr) (PanelInfo, bool) {
	d.in.mu.Lock()
	defer d.in.mu.Unlock()
	for _, p := range d.in.listLocked() {
		if p.Addr == a && p.Confirmed {
			return p, true
		}
	}
	return PanelInfo{}, false
}

func (d dir) ByRole(role string) []PanelInfo {
	d.in.mu.Lock()
	defer d.in.mu.Unlock()
	var out []PanelInfo
	for _, p := range d.in.listLocked() {
		if p.Confirmed && p.HasRole(role) {
			out = append(out, p)
		}
	}
	return out
}

func (d dir) Watch(fn func()) {
	d.in.mu.Lock()
	d.in.dirWatchers = append(d.in.dirWatchers, fn)
	d.in.mu.Unlock()
}
