package bus

import (
	"context"
	"errors"
	"hash/fnv"
	"strconv"
	"time"

	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
)

// Objects: versioned documents owned by panels. The owner announces
// {name, version, hash}; others fetch the whole object over a reliable
// request, in a schema they understand.

type objects struct{ p *port }

func hash64(b []byte) uint64 {
	h := fnv.New64a()
	h.Write(b)
	return h.Sum64()
}

// The version counter outlives the process. An instance that restarted and
// counted from zero gave its objects versions below the ones its peers had
// from before, and they kept the old data until it caught up. To save the
// counter without a write per Put, versions are reserved in blocks: the
// store holds the end of the block, and the next run starts there.
const (
	lamportKey   = "lamport"
	lamportBlock = 1000
)

// nextLamportLocked is the version counter for a new Put.
func (in *Instance) nextLamportLocked() uint64 {
	in.lamport++
	if in.lamport >= in.lamportTop {
		in.lamportTop = in.lamport + lamportBlock
		in.cfg.Store.Set(lamportKey, strconv.FormatUint(in.lamportTop, 10))
	}
	return in.lamport
}

// supersedesLocked reports whether version v of the object k replaces the
// cached version cur: it is newer, or cur is what another instance's panel
// left at an address that is no longer that instance's. Versions of two
// different panels can't be compared.
func (in *Instance) supersedesLocked(k objKey, v, cur Version) bool {
	if v.Newer(cur) {
		return true
	}
	if v.Instance == cur.Instance {
		return false
	}
	if cur.Instance == in.ID() {
		for _, lp := range in.local {
			if lp.addr == k.owner {
				return false
			}
		}
		return true
	}
	if p := in.peers[cur.Instance]; p != nil {
		for _, hp := range p.hb.Panels {
			if hp.Addr == k.owner {
				return false
			}
		}
	}
	return true
}

// dropObjectsLocked forgets the objects of the panels an instance no longer
// has: a panel that left, or one that started again under the same address
// (pending), or every panel of a process that started again. A copy kept
// here would reach the next panel that watches the name, as if its owner
// were still there. back says that the instance was gone from this one's
// view: its objects are fetched again, as panels that started to watch
// meanwhile were not given them.
func (in *Instance) dropObjectsLocked(p *peer, back bool) {
	restarted := in.sessions[p.id] != p.hb.Session
	in.sessions[p.id] = p.hb.Session
	for k, obj := range in.objCache {
		if obj.Version.Instance != p.id {
			continue
		}
		if restarted || !p.has(k.owner) {
			delete(in.objCache, k)
			delete(in.objAgain, k)
		} else if back {
			in.objAgain[k] = true
		}
	}
}

// has reports whether a panel runs at an address of the instance.
func (p *peer) has(a Addr) bool {
	for _, hp := range p.hb.Panels {
		if hp.Addr == a {
			return !hp.Pending
		}
	}
	return false
}

// ownerHereLocked reports whether the panel that put a cached object is
// still on the bus.
func (in *Instance) ownerHereLocked(obj Object) bool {
	if obj.Version.Instance != in.ID() {
		p := in.peers[obj.Version.Instance]
		return p != nil && p.has(obj.Owner)
	}
	for _, lp := range in.local {
		if lp.addr == obj.Owner {
			return true
		}
	}
	return false
}

func (o objects) Put(name string, schema uint16, data []byte) {
	in, lp := o.p.in, o.p.lp
	in.mu.Lock()
	obj := Object{Owner: lp.addr, Name: name, Version: Version{in.nextLamportLocked(), in.ID()}, Schema: schema, Data: append([]byte(nil), data...)}
	ow := lp.owned[name]
	if ow == nil {
		ow = &ownedObj{}
		lp.owned[name] = ow
	}
	ow.obj, ow.hash, ow.announce = obj, hash64(data), true
	// panels on this instance get it directly
	var fns []func(Object)
	for _, w := range in.objWatch {
		if w.lp != lp && w.name == name && schema <= w.maxSchema {
			fns = append(fns, w.fn)
		}
	}
	in.objCache[objKey{lp.addr, name}] = obj
	in.mu.Unlock()
	for _, fn := range fns {
		go fn(obj)
	}
}

func (o objects) Own(name string) (Object, bool) {
	in, lp := o.p.in, o.p.lp
	in.mu.Lock()
	defer in.mu.Unlock()
	if ow := lp.owned[name]; ow != nil {
		return ow.obj, true
	}
	return Object{}, false
}

func (o objects) Get(owner Addr, name string) (Object, bool) {
	in := o.p.in
	in.mu.Lock()
	defer in.mu.Unlock()
	obj, ok := in.objCache[objKey{owner, name}]
	return obj, ok
}

func (o objects) Watch(name string, maxSchema uint16, fn func(Object)) {
	in, lp := o.p.in, o.p.lp
	in.mu.Lock()
	in.objWatch = append(in.objWatch, &objWatcher{lp: lp, name: name, maxSchema: maxSchema, fn: fn})
	var have []Object
	for k, obj := range in.objCache {
		if k.name == name && k.owner != lp.addr && obj.Schema <= maxSchema && in.ownerHereLocked(obj) {
			have = append(have, obj)
		}
	}
	in.mu.Unlock()
	for _, obj := range have {
		go fn(obj)
	}
}

func (o objects) SetDowngrader(name string, fn Downgrader) {
	in, lp := o.p.in, o.p.lp
	in.mu.Lock()
	ow := lp.owned[name]
	if ow == nil {
		ow = &ownedObj{}
		lp.owned[name] = ow
	}
	ow.down = fn
	in.mu.Unlock()
}

func (o objects) Fetch(ctx context.Context, owner Addr, name string, maxSchema uint16) (Object, error) {
	return o.p.in.fetchObject(ctx, owner, name, maxSchema)
}

func (in *Instance) announceFrame(src Addr, o *ownedObj) []byte {
	bl := codec.Begin(nil, codec.Header{Flags: codec.FlagAnnounce, Label: uint16(labels.ObjectAnnounce), Src: uint8(src), Priority: 6, Epoch: uint16(in.el.epoch), ProtoMinor: in.cfg.ProtoMinor})
	w := codec.Writer{}
	w.U64(o.obj.Version.Lamport)
	w.U64(o.obj.Version.Instance)
	w.U16(o.obj.Schema)
	w.U32(uint32(len(o.obj.Data)))
	w.U64(o.hash)
	bl.Add(1, w.B)
	bl.Add(2, []byte(o.obj.Name))
	return bl.Finish()
}

func (in *Instance) handleAnnounce(f *codec.Frame) {
	v, _ := f.Record(1)
	r := codec.NewReader(v)
	ver := Version{r.U64(), r.U64()}
	name, _ := f.Record(2)
	k := objKey{Addr(f.Src), string(name)}
	in.mu.Lock()
	if ver.Lamport > in.lamport {
		in.lamport = ver.Lamport
	}
	if ver.Instance == in.ID() { // our own (relayed or stale): ignore
		in.mu.Unlock()
		return
	}
	var maxSchema uint16
	want := false
	for _, w := range in.objWatch {
		if w.name == k.name {
			if !want || w.maxSchema < maxSchema {
				maxSchema = w.maxSchema
			}
			want = true
		}
	}
	cur, have := in.objCache[k]
	if !want || (have && !in.objAgain[k] && !in.supersedesLocked(k, ver, cur.Version)) || in.objFetching[k] {
		in.mu.Unlock()
		return
	}
	in.objFetching[k] = true
	in.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(in.baseCtx(), 3*time.Second)
		defer cancel()
		in.fetchObject(ctx, k.owner, k.name, maxSchema)
		in.mu.Lock()
		delete(in.objFetching, k)
		in.mu.Unlock()
	}()
}

// FetchObject fetches an object from its owner panel (the app uses it for
// instance-level data such as shared navigation files).
func (in *Instance) FetchObject(ctx context.Context, owner Addr, name string, maxSchema uint16) (Object, error) {
	return in.fetchObject(ctx, owner, name, maxSchema)
}

func (in *Instance) fetchObject(ctx context.Context, owner Addr, name string, maxSchema uint16) (Object, error) {
	in.mu.Lock()
	var uni, req string
	var localObj *Object
	for _, lp := range in.local {
		if lp.addr == owner {
			if ow := lp.owned[name]; ow != nil {
				o := ow.obj
				localObj = &o
			}
		}
	}
	if localObj == nil {
		for _, p := range in.peers {
			for _, hp := range p.hb.Panels {
				if hp.Addr == owner {
					uni, req = p.uni, p.req
				}
			}
		}
	}
	in.mu.Unlock()
	if localObj != nil {
		return *localObj, nil
	}
	if req == "" {
		return Object{}, ErrNoTarget
	}
	resp, err := in.request(ctx, uni, req, encodeRequest(reqObject, owner, maxSchema, name, nil))
	if err != nil {
		return Object{}, err
	}
	rs := decodeResponse(resp)
	if rs.status != labels.StatusOK {
		return Object{}, errors.New("bus: object " + name + " not available")
	}
	obj := Object{Owner: owner, Name: name, Version: rs.version, Schema: rs.schema, Lossy: rs.lossy, Data: append([]byte(nil), rs.data...)}
	k := objKey{owner, name}
	in.mu.Lock()
	cur, have := in.objCache[k]
	newer := !have || in.objAgain[k] || in.supersedesLocked(k, obj.Version, cur.Version)
	var fns []func(Object)
	if newer {
		delete(in.objAgain, k)
		in.objCache[k] = obj
		for _, w := range in.objWatch {
			if w.name == name && obj.Schema <= w.maxSchema {
				fns = append(fns, w.fn)
			}
		}
	}
	if obj.Version.Lamport > in.lamport {
		in.lamport = obj.Version.Lamport
	}
	in.mu.Unlock()
	for _, fn := range fns {
		fn(obj)
	}
	return obj, nil
}

func (in *Instance) serveObject(r request) response {
	in.mu.Lock()
	var ow *ownedObj
	for _, lp := range in.local {
		if lp.addr == r.addr {
			ow = lp.owned[r.name]
		}
	}
	if ow == nil || ow.obj.Data == nil && ow.obj.Version == (Version{}) {
		in.mu.Unlock()
		return response{status: labels.StatusNoTarget}
	}
	obj, down := ow.obj, ow.down
	in.mu.Unlock()
	if obj.Schema <= r.maxSchema || r.maxSchema == 0 {
		return response{status: labels.StatusOK, schema: obj.Schema, version: obj.Version, data: obj.Data}
	}
	if down == nil {
		return response{status: labels.StatusUnsupported}
	}
	data, lossy, ok := down(obj.Data, obj.Schema, r.maxSchema)
	if !ok {
		return response{status: labels.StatusUnsupported}
	}
	return response{status: labels.StatusOK, schema: r.maxSchema, lossy: lossy, version: obj.Version, data: data}
}
