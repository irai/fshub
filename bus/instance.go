package bus

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"log/slog"
	"os"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
)

// Config configures an instance.
type Config struct {
	InstanceID uint64 // 0: from the store, or random on first start
	Host       string // default: os.Hostname
	App        string // app name and version, e.g. "fshub 0.13.0"
	Transport  Transport
	Store      Store  // default: in memory
	Timing     Timing // default: DefaultTiming
	Logger     *slog.Logger
	// ProtoMinor overrides the protocol minor this instance claims; tests
	// use it to emulate an older host. 0 = codec.ProtoMinor.
	ProtoMinor uint16
	// Election hooks; nil: this instance never becomes the gateway.
	Sim SimHooks
	// Tap, if set, sees every datagram received (bus dump).
	Tap func(Packet)
}

// Instance is one fshub process on the bus.
type Instance struct {
	cfg Config
	t   Timing
	log *slog.Logger
	tr  Transport
	idv atomic.Uint64 // the instance id (ID); changes if another process has it
	// session is random per process. Two processes with one instance id
	// (two instances sharing a settings folder) tell each other apart by it.
	session uint64
	ctx     context.Context

	mu          sync.Mutex
	peers       map[uint64]*peer
	local       []*localPanel
	descCache   map[uint64]*Descriptor
	descFetch   map[uint64]bool
	latest      map[sigKey]Signal
	watchers    []*watcher
	dirWatchers []func()
	objCache    map[objKey]Object
	objWatch    []*objWatcher
	objFetching map[objKey]bool
	objAgain    map[objKey]bool   // fetch it at the next announce, whatever its version
	sessions    map[uint64]uint64 // the last session heard of each instance
	lamport     uint64
	lamportTop  uint64 // versions below it are reserved in the store (nextLamportLocked)
	reqID       uint32
	pending     map[uint32]chan Result
	dedupe      map[dedupeKey][]byte // nil value: in progress
	dedupeRing  []dedupeKey
	held        map[Addr]time.Time
	dirSnap     []PanelInfo // directory snapshot; nil after a change (listLocked)
	lastHB      time.Time
	runCtxReady chan struct{}

	el election
	fb fallback

	dialBackLogged map[string]bool // peers asked to connect back (dialback.go)
}

type peer struct {
	id   uint64
	hb   heartbeat
	seen time.Time
	from string
	uni  string
	req  string
}

type sigKey struct {
	l   labels.Label
	src Addr
}

type objKey struct {
	owner Addr
	name  string
}

type dedupeKey struct {
	inst uint64
	req  uint32
}

type watcher struct {
	labels map[labels.Label]bool
	all    bool
	fn     func(Signal)
	owner  *localPanel // not called for the owner's own signals
}

type objWatcher struct {
	lp        *localPanel
	name      string
	maxSchema uint16
	fn        func(Object)
}

type localPanel struct {
	key      string
	p        Panel
	desc     Descriptor
	addr     Addr
	unit     int
	pending  bool
	since    time.Time
	started  bool
	cancel   context.CancelFunc
	removed  bool
	pubs     map[labels.Label]*pub
	subs     map[labels.Label]bool
	handlers map[labels.Cmd]func(Cmd) Result
	owned    map[string]*ownedObj
	fail     map[labels.Label]Status
	seq      map[labels.Label]uint16
	port     *port

	hash     uint64 // desc.Hash() for hashUnit (descHash)
	hashUnit int
	hashSet  bool
}

// descHash is the descriptor's hash, computed again only when the unit
// (the one part that changes) does.
func (lp *localPanel) descHash() uint64 {
	if !lp.hashSet || lp.hashUnit != lp.desc.Unit {
		lp.hash, lp.hashUnit, lp.hashSet = lp.desc.Hash(), lp.desc.Unit, true
	}
	return lp.hash
}

type pub struct {
	rec   []byte
	items [][]byte
	st    Status
	dirty bool
	last  time.Time
	// what was last sent, for the deadband (labels.WithinDeadband)
	sent      []byte
	sentItems [][]byte
	sentSt    Status
}

type ownedObj struct {
	obj      Object
	hash     uint64
	down     Downgrader
	announce bool
	lastAnn  time.Time
}

// New creates an instance. Call Run to join the bus.
func New(cfg Config) (*Instance, error) {
	if cfg.Transport == nil {
		return nil, ErrClosed
	}
	if cfg.Store == nil {
		cfg.Store = NewMemStore()
	}
	if cfg.Timing == (Timing{}) {
		cfg.Timing = DefaultTiming()
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Host == "" {
		cfg.Host, _ = os.Hostname()
	}
	if cfg.ProtoMinor == 0 {
		cfg.ProtoMinor = codec.ProtoMinor
	}
	id := cfg.InstanceID
	if id == 0 {
		if s, ok := cfg.Store.Get("instance"); ok {
			id, _ = strconv.ParseUint(s, 16, 64)
		}
	}
	if id == 0 {
		var b [8]byte
		rand.Read(b[:])
		id = binary.LittleEndian.Uint64(b[:]) | 1
		cfg.Store.Set("instance", strconv.FormatUint(id, 16))
	}
	in := &Instance{
		cfg: cfg, t: cfg.Timing, log: cfg.Logger, tr: cfg.Transport, session: randomID(),
		peers: map[uint64]*peer{}, descCache: map[uint64]*Descriptor{}, descFetch: map[uint64]bool{},
		latest: map[sigKey]Signal{}, objCache: map[objKey]Object{}, objFetching: map[objKey]bool{},
		objAgain: map[objKey]bool{}, sessions: map[uint64]uint64{},
		pending: map[uint32]chan Result{}, dedupe: map[dedupeKey][]byte{}, held: map[Addr]time.Time{},
		dialBackLogged: map[string]bool{},
		runCtxReady:    make(chan struct{}),
	}
	in.idv.Store(id)
	// Random, not from the instance id: a target remembers the last request
	// ids of this instance, so an instance that restarted and counted from
	// the same number had its first commands taken for retries: acknowledged
	// and not carried out.
	in.reqID = uint32(randomID())
	if s, ok := cfg.Store.Get(lamportKey); ok {
		in.lamport, _ = strconv.ParseUint(s, 10, 64)
		in.lamportTop = in.lamport
	}
	in.el.init(in)
	return in, nil
}

// randomID is a random non-zero id.
func randomID() uint64 {
	var b [8]byte
	rand.Read(b[:])
	return binary.LittleEndian.Uint64(b[:]) | 1
}

// sameIDLocked handles a heartbeat with this instance's own id from another
// process: two instances started with one settings folder (the instance id
// is saved there). Unchecked, they ignore each other as their own echo, so
// both can become gateway and their panels mix. One of them takes a new id
// for this run: the one with the higher session, or this one when the
// other is too old to send a session. The new id is not saved, because the
// settings are the other instance's too.
func (in *Instance) sameIDLocked(otherSession uint64) {
	if otherSession != 0 && in.session < otherSession {
		return // the other one changes
	}
	old := in.ID()
	id := randomID()
	in.idv.Store(id)
	in.lastHB = time.Time{} // announce the new id at once
	in.log.Warn("bus: another fshub uses this instance id (two instances sharing one settings folder); this one takes a new id for this run",
		"old", strconv.FormatUint(old, 16), "new", strconv.FormatUint(id, 16))
}

// ID is the instance id.
func (in *Instance) ID() uint64 { return in.idv.Load() }

// Timing returns the instance's timers.
func (in *Instance) Timing() Timing { return in.t }

// Run joins the bus and runs until ctx ends.
func (in *Instance) Run(ctx context.Context) error {
	in.mu.Lock()
	in.ctx = ctx
	in.mu.Unlock()
	close(in.runCtxReady)
	in.tr.Serve(in.serveRequest)
	go in.recvLoop(ctx)
	go in.el.run(ctx)
	tk := time.NewTicker(in.t.Tick)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			in.shutdown()
			return nil
		case now := <-tk.C:
			in.tick(now)
		}
	}
}

func (in *Instance) shutdown() {
	in.mu.Lock()
	for _, lp := range in.local {
		if lp.cancel != nil {
			lp.cancel()
		}
	}
	in.mu.Unlock()
	in.tr.Close()
}

// AddPanel adds a panel. key identifies it on this instance across restarts
// (it keeps its address and unit), e.g. "screen" or "usb:COM5".
func (in *Instance) AddPanel(key string, p Panel) {
	in.mu.Lock()
	defer in.mu.Unlock()
	for _, lp := range in.local {
		if lp.key == key {
			in.removeLocked(lp)
			break
		}
	}
	lp := &localPanel{
		key: key, p: p, desc: p.Descriptor(),
		pubs: map[labels.Label]*pub{}, subs: map[labels.Label]bool{},
		handlers: map[labels.Cmd]func(Cmd) Result{}, owned: map[string]*ownedObj{},
		fail: map[labels.Label]Status{}, seq: map[labels.Label]uint16{},
	}
	lp.port = &port{in: in, lp: lp}
	for _, l := range lp.desc.Subscribes {
		lp.subs[l] = true
	}
	in.local = append(in.local, lp)
	in.pickAddrLocked(lp)
	in.pickUnitLocked(lp)
	in.log.Debug("bus: panel added", "key", key, "type", lp.desc.Type, "addr", lp.addr, "unit", lp.unit)
	in.notifyDirLocked()
}

// RemovePanel stops and removes a panel.
func (in *Instance) RemovePanel(key string) {
	in.mu.Lock()
	defer in.mu.Unlock()
	for _, lp := range in.local {
		if lp.key == key {
			in.removeLocked(lp)
			in.notifyDirLocked()
			return
		}
	}
}

// RemovePanelIf stops and removes the panel under key only while it is still
// p, the panel the caller added. AddPanel replaces a panel with the same key,
// so a caller that cleans up late, such as the handler of a connection that
// ended after the panel reconnected, must not remove its replacement. p must
// be comparable (a pointer).
func (in *Instance) RemovePanelIf(key string, p Panel) {
	in.mu.Lock()
	defer in.mu.Unlock()
	for _, lp := range in.local {
		if lp.key == key {
			if lp.p == p {
				in.removeLocked(lp)
				in.notifyDirLocked()
			}
			return
		}
	}
}

func (in *Instance) removeLocked(lp *localPanel) {
	if lp.cancel != nil {
		lp.cancel()
	}
	lp.removed = true
	for i, x := range in.local {
		if x == lp {
			in.local = append(in.local[:i], in.local[i+1:]...)
			break
		}
	}
	for i := 0; i < len(in.watchers); i++ {
		if in.watchers[i].owner == lp {
			in.watchers = append(in.watchers[:i], in.watchers[i+1:]...)
			i--
		}
	}
	for i := 0; i < len(in.objWatch); i++ {
		if in.objWatch[i].lp == lp {
			in.objWatch = append(in.objWatch[:i], in.objWatch[i+1:]...)
			i--
		}
	}
	for name := range lp.owned {
		delete(in.objCache, objKey{lp.addr, name}) // its objects go with it
	}
	// send a heartbeat soon so peers drop it at once
	in.lastHB = time.Time{}
}

// Panel returns the local panel added under key.
func (in *Instance) Panel(key string) (Panel, Port, bool) {
	in.mu.Lock()
	defer in.mu.Unlock()
	for _, lp := range in.local {
		if lp.key == key {
			return lp.p, lp.port, true
		}
	}
	return nil, nil, false
}

// LocalKeys lists the keys of this instance's panels.
func (in *Instance) LocalKeys() []string {
	in.mu.Lock()
	defer in.mu.Unlock()
	var out []string
	for _, lp := range in.local {
		out = append(out, lp.key)
	}
	return out
}

// PeerInfo describes another instance.
type PeerInfo struct {
	ID         uint64
	Host       string
	App        string
	ProtoMajor uint8
	ProtoMinor uint16
	Role       Role
	Epoch      uint32
	Sim        SimStatus
	Addr       string
	Relay      bool
}

// Peers lists the other instances heard recently.
func (in *Instance) Peers() []PeerInfo {
	in.mu.Lock()
	defer in.mu.Unlock()
	var out []PeerInfo
	for _, p := range in.peers {
		out = append(out, PeerInfo{p.id, p.hb.Host, p.hb.App, p.hb.ProtoMajor, p.hb.ProtoMinor, p.hb.Role, p.hb.Epoch, p.hb.Sim, p.uni, p.hb.Relay})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Self describes this instance as Peers describes the others. Addr is "".
func (in *Instance) Self() PeerInfo {
	in.mu.Lock()
	defer in.mu.Unlock()
	return PeerInfo{ID: in.ID(), Host: in.cfg.Host, App: in.cfg.App, ProtoMajor: codec.ProtoMajor, ProtoMinor: in.cfg.ProtoMinor,
		Role: in.el.role, Epoch: in.el.epoch, Sim: in.el.sim, Relay: in.el.wantRelayLocked()}
}

// Failure is a failure set on a local panel with FAIL: the status forced on
// one label, or on all of them (Label 0: the whole panel has failed).
type Failure struct {
	Addr   Addr
	Label  labels.Label
	Status Status
}

// Failures lists the failures set on this instance's panels, by address
// and label.
func (in *Instance) Failures() []Failure {
	in.mu.Lock()
	defer in.mu.Unlock()
	var out []Failure
	for _, lp := range in.local {
		for l, st := range lp.fail {
			out = append(out, Failure{lp.addr, l, st})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Addr != out[j].Addr {
			return out[i].Addr < out[j].Addr
		}
		return out[i].Label < out[j].Label
	})
	return out
}

// PanelFailed reports whether the local panel under key has failed as a
// whole (FAIL on label 0).
func (in *Instance) PanelFailed(key string) bool {
	in.mu.Lock()
	defer in.mu.Unlock()
	for _, lp := range in.local {
		if lp.key == key {
			_, ok := lp.fail[0]
			return ok
		}
	}
	return false
}

// Directory returns the cockpit's panel directory.
func (in *Instance) Directory() Directory { return dir{in} }

// ---- addresses and units ----

func (in *Instance) usedAddrsLocked(except *localPanel) map[Addr]bool {
	used := map[Addr]bool{0: true, 255: true}
	for _, p := range in.peers {
		for _, hp := range p.hb.Panels {
			used[hp.Addr] = true
		}
	}
	for _, lp := range in.local {
		if lp != except {
			used[lp.addr] = true
		}
	}
	return used
}

func (in *Instance) pickAddrLocked(lp *localPanel) {
	in.dirSnap = nil
	old := lp.addr
	defer in.moveOwnedLocked(lp, old)
	used := in.usedAddrsLocked(lp)
	lp.pending, lp.since = true, time.Now()
	if s, ok := in.cfg.Store.Get("addr/" + lp.key); ok {
		if a, err := strconv.Atoi(s); err == nil && !used[Addr(a)] && lp.addr != Addr(a) {
			lp.addr = Addr(a)
			return
		}
	}
	now := time.Now()
	for a := 1; a < 255; a++ {
		if used[Addr(a)] {
			continue
		}
		if t, ok := in.held[Addr(a)]; ok && now.Sub(t) < in.t.AddrHold {
			continue
		}
		lp.addr = Addr(a)
		return
	}
	lp.addr = 0 // full
}

// moveOwnedLocked files a panel's own objects under its new address after
// it picked another one (an address clash), and announces them again, so
// readers find them by the address the panel now has.
func (in *Instance) moveOwnedLocked(lp *localPanel, old Addr) {
	if lp.addr == old {
		return
	}
	for name, ow := range lp.owned {
		delete(in.objCache, objKey{old, name})
		if ow.obj.Data == nil && ow.obj.Version == (Version{}) {
			continue // a downgrader set before any Put
		}
		ow.obj.Owner = lp.addr
		in.objCache[objKey{lp.addr, name}] = ow.obj
		ow.announce = true
	}
}

func (in *Instance) pickUnitLocked(lp *localPanel) {
	in.dirSnap = nil
	used := map[int]bool{}
	for _, p := range in.peers {
		for _, hp := range p.hb.Panels {
			if hp.Short == lp.desc.Short {
				used[int(hp.Unit)] = true
			}
		}
	}
	for _, o := range in.local {
		if o != lp && o.desc.Short == lp.desc.Short {
			used[o.unit] = true
		}
	}
	lp.pending, lp.since = true, time.Now()
	if s, ok := in.cfg.Store.Get("unit/" + lp.key); ok {
		if u, err := strconv.Atoi(s); err == nil && u > 0 && !used[u] {
			lp.unit = u
			lp.desc.Unit = u
			return
		}
	}
	for u := 1; ; u++ {
		if !used[u] {
			lp.unit = u
			lp.desc.Unit = u
			return
		}
	}
}

// resolveConflictsLocked re-picks addresses and units a lower instance id
// also claims.
func (in *Instance) resolveConflictsLocked() {
	for _, p := range in.peers {
		if p.id > in.ID() {
			continue
		}
		for _, hp := range p.hb.Panels {
			for _, lp := range in.local {
				if hp.Addr == lp.addr {
					in.log.Info("bus: panel address taken, picking another", "panel", lp.desc.Name(), "addr", lp.addr)
					in.pickAddrLocked(lp)
				}
				if hp.Short == lp.desc.Short && int(hp.Unit) == lp.unit {
					in.log.Info("bus: unit number taken, picking another", "panel", lp.desc.Name())
					in.pickUnitLocked(lp)
				}
			}
		}
	}
}

// ---- the scheduler ----

func (in *Instance) tick(now time.Time) {
	var batch []byte
	var full [][]byte // datagrams ready to send, sent once the lock is released
	add := func(fr []byte) {
		if len(batch)+len(fr) > codec.MaxDatagram && len(batch) > 0 {
			full = append(full, batch)
			batch = nil
		}
		batch = append(batch, fr...)
	}
	var local []Signal
	var start []*localPanel
	in.mu.Lock()
	ctx := in.ctx
	in.resolveConflictsLocked()
	for _, lp := range in.local {
		if lp.pending && now.Sub(lp.since) >= in.t.ClaimWait && lp.addr != 0 {
			lp.pending = false
			in.cfg.Store.Set("addr/"+lp.key, strconv.Itoa(int(lp.addr)))
			in.cfg.Store.Set("unit/"+lp.key, strconv.Itoa(lp.unit))
			in.log.Info("bus: panel on the bus", "panel", lp.desc.Name(), "type", lp.desc.Type, "addr", lp.addr)
			in.notifyDirLocked()
		}
		if !lp.pending && !lp.started && ctx != nil {
			lp.started = true
			start = append(start, lp)
		}
		if lp.pending {
			continue
		}
		for l, p := range lp.pubs {
			info := labels.Info(l)
			since := now.Sub(p.last)
			due := false
			if p.dirty && in.wantedLocked(l, lp) && since >= hz(info.MaxHz) {
				due = true
			}
			if info.MinHz > 0 && since >= hz(info.MinHz) {
				due = true
			}
			// flight data someone uses is sent again at the heartbeat rate
			// even when it does not change. In smooth air the attitude stays
			// in its deadband, and at 1 Hz a short network stall was enough
			// for an autopilot to take it as lost.
			if info.Priority <= flightPriority && since >= in.t.Heartbeat && in.wantedLocked(l, lp) {
				due = true
			}
			if !due {
				continue
			}
			st := p.st
			if f, ok := lp.fail[l]; ok {
				st = f
			} else if f, ok := lp.fail[0]; ok {
				st = f
			}
			seq := lp.seq[l] + 1
			lp.seq[l] = seq
			fr := in.signalFrame(lp.addr, l, st, seq, p.rec, p.items)
			add(fr)
			p.dirty, p.last = false, now
			p.sent, p.sentItems, p.sentSt = p.rec, p.items, p.st
			local = append(local, Signal{Label: l, Src: lp.addr, Status: st, Rec: p.rec, Body: frameBody(fr), At: now, Seq: seq})
		}
		for _, o := range lp.owned {
			if o.announce || now.Sub(o.lastAnn) >= in.t.Announce {
				add(in.announceFrame(lp.addr, o))
				o.announce, o.lastAnn = false, now
			}
		}
	}
	if now.Sub(in.lastHB) >= in.t.Heartbeat {
		in.lastHB = now
		hb := in.heartbeatLocked()
		add(hb.encode(uint16(in.el.epoch)))
	}
	changed := false
	for id, p := range in.peers {
		if now.Sub(p.seen) > in.t.PeerTimeout {
			in.log.Info("bus: instance gone", "host", p.hb.Host, "id", strconv.FormatUint(id, 16))
			for _, hp := range p.hb.Panels {
				in.held[hp.Addr] = now
			}
			delete(in.peers, id)
			delete(in.fb.asked, id)
			changed = true
		}
	}
	relay := in.el.relayTargetsLocked()
	who := in.fallbackTickLocked(now)
	if changed {
		in.notifyDirLocked()
	}
	in.mu.Unlock()

	if len(batch) > 0 {
		full = append(full, batch)
	}
	for _, b := range full {
		in.tr.Broadcast(b)
		for _, to := range relay {
			in.tr.Unicast(to, b)
		}
	}
	if who != nil {
		if b, ok := in.tr.(broadcaster); ok {
			b.SendBroadcast(who)
		}
	}
	for _, s := range local {
		in.dispatchSignal(s, true)
	}
	for _, lp := range start {
		cctx, cancel := context.WithCancel(ctx)
		in.mu.Lock()
		lp.cancel = cancel
		removed := lp.removed
		in.mu.Unlock()
		if removed {
			cancel()
			continue
		}
		go func(lp *localPanel) {
			if err := lp.p.Run(cctx, lp.port); err != nil && cctx.Err() == nil {
				in.log.Error("bus: panel stopped", "panel", lp.desc.Name(), "error", err)
			}
		}(lp)
	}
}

// flightPriority is the lowest priority (highest number) of the labels an
// autopilot flies by: attitude, air data, position, steering, servos.
const flightPriority = 2

func hz(f float32) time.Duration {
	if f <= 0 {
		return time.Hour
	}
	return time.Duration(float64(time.Second) / float64(f))
}

func frameBody(fr []byte) []byte {
	f, _, err := codec.ParseFrame(fr)
	if err != nil {
		return nil
	}
	return f.Body
}

func (in *Instance) signalFrame(src Addr, l labels.Label, st Status, seq uint16, rec []byte, items [][]byte) []byte {
	info := labels.Info(l)
	bl := codec.Begin(nil, codec.Header{Label: uint16(l), Src: uint8(src), Status: st, Priority: info.Priority, Seq: seq, Epoch: uint16(in.el.epoch), ProtoMinor: in.cfg.ProtoMinor})
	bl.Add(labels.TagValue, rec)
	for _, it := range items {
		bl.Add(labels.TagItem, it)
	}
	return bl.Finish()
}

// wantedLocked: someone other than the producer subscribes to l.
func (in *Instance) wantedLocked(l labels.Label, producer *localPanel) bool {
	for _, lp := range in.local {
		if lp != producer && lp.subs[l] {
			return true
		}
	}
	for _, p := range in.peers {
		for _, s := range p.hb.Subscribed {
			if s == l {
				return true
			}
		}
	}
	return false
}

func (in *Instance) heartbeatLocked() heartbeat {
	udp, tcp := in.tr.Ports()
	hb := heartbeat{
		Instance: in.ID(), Session: in.session, ProtoMajor: codec.ProtoMajor, ProtoMinor: in.cfg.ProtoMinor,
		Role: in.el.role, Epoch: in.el.epoch, Sim: in.el.sim, UDPPort: udp, TCPPort: tcp,
		Relay: in.el.wantRelayLocked(), Host: in.cfg.Host, App: in.cfg.App,
		StandIn: in.el.role == RoleGateway && in.el.active != nil && isStandIn(in.el.active),
	}
	subs := map[labels.Label]bool{}
	for _, lp := range in.local {
		hb.Panels = append(hb.Panels, hbPanel{Addr: lp.addr, Pending: lp.pending, TypeCode: lp.desc.TypeCode, Unit: uint8(lp.unit), DescHash: lp.descHash(), Short: lp.desc.Short})
		for l := range lp.subs {
			subs[l] = true
		}
	}
	for l := range subs {
		hb.Subscribed = append(hb.Subscribed, l)
	}
	sort.Slice(hb.Subscribed, func(i, j int) bool { return hb.Subscribed[i] < hb.Subscribed[j] })
	return hb
}

// ---- receiving ----

func (in *Instance) recvLoop(ctx context.Context) {
	rx := in.tr.Recv()
	for {
		select {
		case <-ctx.Done():
			return
		case p, ok := <-rx:
			if !ok {
				return
			}
			in.handleDatagram(p)
		}
	}
}

func (in *Instance) handleDatagram(p Packet) {
	if in.cfg.Tap != nil {
		in.cfg.Tap(p)
	}
	in.heard(p.From)
	in.relay(p)
	b := p.Data
	for len(b) > 0 {
		f, rest, err := codec.ParseFrame(b)
		if err != nil {
			return // unknown frame version or garbage: ignore the rest
		}
		b = rest
		in.handleFrame(p.From, &f)
	}
}

// heard marks the peer that sends from this address as alive. Any datagram
// will do, not only a heartbeat: on lossy Wi-Fi a few heartbeats in a row
// are lost often enough, and a gateway whose attitude still arrives has not
// gone.
func (in *Instance) heard(from string) {
	in.mu.Lock()
	defer in.mu.Unlock()
	for _, p := range in.peers {
		if p.from == from {
			p.seen = time.Now()
			return
		}
	}
}

func (in *Instance) handleFrame(from string, f *codec.Frame) {
	switch {
	case f.Flags&codec.FlagCommand != 0:
		in.handleCommand(from, f)
		return
	case f.Flags&codec.FlagAck != 0:
		in.handleAck(f)
		return
	}
	switch labels.Label(f.Label) {
	case labels.Heartbeat:
		in.handleHeartbeat(from, f)
	case labels.Claim:
		in.el.handleClaim(f)
	case labels.ObjectAnnounce:
		in.handleAnnounce(f)
	case labels.Who:
		in.el.handleWho(from, f)
	case labels.DialBack:
		in.handleDialBack(from, f)
	default:
		if f.Src == codec.AddrInstance {
			return
		}
		if !in.el.acceptSignal(f) {
			return
		}
		rec, _ := f.Record(labels.TagValue)
		in.dispatchSignal(Signal{Label: labels.Label(f.Label), Src: Addr(f.Src), Status: f.Status, Rec: rec, Body: f.Body, At: time.Now(), Seq: f.Seq}, false)
	}
}

func (in *Instance) handleHeartbeat(from string, f *codec.Frame) {
	hb := decodeHeartbeat(f)
	if hb.Instance == in.ID() && hb.Session != in.session {
		in.mu.Lock()
		in.sameIDLocked(hb.Session)
		in.mu.Unlock()
		return // the next heartbeat from it counts as a peer's
	}
	if hb.Instance == in.ID() || hb.Instance == 0 {
		return
	}
	if hb.ProtoMajor != codec.ProtoMajor && hb.AlsoMajor != codec.ProtoMajor {
		in.mu.Lock()
		in.el.incompatible[hb.Instance] = time.Now()
		in.mu.Unlock()
		return // a major we don't speak: ignore, the UI reports it
	}
	if f.Flags&codec.FlagRelayed != 0 {
		// it came from the gateway, which says where it had it from
		from = hb.Origin
	}
	in.mu.Lock()
	p := in.peers[hb.Instance]
	isNew := p == nil
	if isNew {
		if from == "" {
			in.mu.Unlock()
			return // no address to reach it at
		}
		p = &peer{id: hb.Instance}
		in.peers[hb.Instance] = p
		in.log.Info("bus: instance found", "host", hb.Host, "app", hb.App, "id", strconv.FormatUint(hb.Instance, 16))
		// the same sender under another id took a new one (sameIDLocked):
		// its old entry would be kept alive by what it sends now
		for id, q := range in.peers {
			if q != p && q.from == from {
				delete(in.peers, id)
			}
		}
	}
	oldPanels := p.hb.Panels
	p.hb, p.seen = hb, time.Now()
	in.dropObjectsLocked(p, isNew)
	if from != "" {
		p.from = from
		p.uni, p.req = in.tr.PeerAddr(from, hb.UDPPort, hb.TCPPort)
	}
	var fetch []hbPanel
	for _, hp := range hb.Panels {
		if _, ok := in.descCache[hp.DescHash]; !ok && !in.descFetch[hp.DescHash] && !hp.Pending {
			in.descFetch[hp.DescHash] = true
			fetch = append(fetch, hp)
		}
	}
	changed := isNew || !samePanels(oldPanels, hb.Panels)
	if in.needsUnicastLocked(p) {
		in.addUnicastPeer(p.uni)
	}
	in.el.onHeartbeatLocked(p)
	if changed {
		in.resolveConflictsLocked()
		in.notifyDirLocked()
	}
	uni, req := p.uni, p.req
	in.mu.Unlock()

	for _, hp := range fetch {
		go in.fetchDescriptor(uni, req, hp)
	}
}

func samePanels(a, b []hbPanel) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (in *Instance) fetchDescriptor(uni, req string, hp hbPanel) {
	ctx, cancel := context.WithTimeout(in.baseCtx(), 2*time.Second)
	defer cancel()
	resp, err := in.request(ctx, uni, req, encodeRequest(reqDescriptor, hp.Addr, 0, "", nil))
	in.mu.Lock()
	defer in.mu.Unlock()
	delete(in.descFetch, hp.DescHash)
	if err != nil {
		return
	}
	r := decodeResponse(resp)
	if r.status != labels.StatusOK {
		return
	}
	d, err := DecodeDescriptor(r.data)
	if err != nil {
		return
	}
	in.descCache[hp.DescHash] = &d
	in.notifyDirLocked()
}

func (in *Instance) baseCtx() context.Context {
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.ctx == nil {
		return context.Background()
	}
	return in.ctx
}

// dispatchSignal stores a signal and calls watchers. local: from a panel
// on this instance (not delivered back to its producer).
func (in *Instance) dispatchSignal(s Signal, local bool) {
	k := sigKey{s.Label, s.Src}
	in.mu.Lock()
	if old, ok := in.latest[k]; ok && !local {
		if int16(s.Seq-old.Seq) <= 0 && s.At.Sub(old.At) < 500*time.Millisecond {
			in.mu.Unlock()
			return // duplicate or reordered older frame
		}
	}
	in.latest[k] = s
	var fns []func(Signal)
	for _, w := range in.watchers {
		if local && w.owner != nil && w.owner.addr == s.Src {
			continue
		}
		if w.all || w.labels[s.Label] {
			fns = append(fns, w.fn)
		}
	}
	in.mu.Unlock()
	for _, fn := range fns {
		fn(s)
	}
}

// Watch calls fn for every signal with one of the labels (all if none).
// fn runs on the receive goroutine and must not block.
func (in *Instance) Watch(fn func(Signal), ls ...labels.Label) {
	w := &watcher{labels: map[labels.Label]bool{}, fn: fn, all: len(ls) == 0}
	for _, l := range ls {
		w.labels[l] = true
	}
	in.mu.Lock()
	in.watchers = append(in.watchers, w)
	in.mu.Unlock()
}

// Latest returns the newest value of l from src (0: any source).
func (in *Instance) Latest(l labels.Label, src Addr) (Signal, bool) {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.latestLocked(l, src)
}

func (in *Instance) latestLocked(l labels.Label, src Addr) (Signal, bool) {
	if src != 0 {
		s, ok := in.latest[sigKey{l, src}]
		return s, ok
	}
	var best Signal
	found := false
	for k, s := range in.latest {
		if k.l == l && (!found || s.At.After(best.At)) {
			best, found = s, true
		}
	}
	return best, found
}

// Fresh reports whether a signal is recent enough to use: newer than
// StaleFactor periods of the label's minimum rate.
func (in *Instance) Fresh(s Signal) bool {
	info := labels.Info(s.Label)
	maxAge := time.Duration(in.t.StaleFactor * float64(hz(info.MinHz)))
	if info.MinHz <= 0 {
		maxAge = 3 * time.Second
	}
	if in.t.Heartbeat < DefaultTiming().Heartbeat {
		maxAge = maxAge / 10 // fast test timing
	}
	return time.Since(s.At) <= maxAge
}

func (in *Instance) notifyDirLocked() {
	in.dirSnap = nil
	fns := append([]func(){}, in.dirWatchers...)
	go func() {
		for _, fn := range fns {
			fn()
		}
	}()
}
