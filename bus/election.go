package bus

import (
	"context"
	"math/rand"
	"strconv"
	"time"

	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
)

// SimHooks let an instance on the FS host become the gateway.
type SimHooks interface {
	// Connect tries to connect to a simulator on this host. It must fail
	// fast when none is running. The returned panel is added to the bus
	// only if this instance wins the election.
	Connect(ctx context.Context) (SimPanel, error)
}

// RealSimHooks is implemented by SimHooks that can also stand in for a
// simulator (the demo aircraft). ConnectReal connects to a real simulator
// only, never the stand-in. A follower uses it to take the gateway from a
// stand-in gateway: a real simulator anywhere in the cockpit always wins
// over the demo aircraft.
type RealSimHooks interface {
	SimHooks
	ConnectReal(ctx context.Context) (SimPanel, error)
}

// StandIn is implemented by a SimPanel that may stand in for a simulator.
// The gateway reports it in its heartbeat, so an instance with a real
// simulator claims the gateway from it.
type StandIn interface {
	StandIn() bool
}

func isStandIn(sp SimPanel) bool {
	s, ok := sp.(StandIn)
	return ok && s.StandIn()
}

// SimPanel is the sim connection as a panel.
type SimPanel interface {
	Panel
	// Connected reports whether the simulator connection is still up.
	Connected() bool
	// Close disconnects from the simulator.
	Close() error
}

// SimPanelKey is the panel key of the sim panel on the gateway.
const SimPanelKey = "sim"

// SimCompanions is a SimPanel that brings more panels with it, such as
// the simulator's sensors (GPS#1, ADC#1, AHRS#1). They join the bus when
// the sim panel does and leave with it, under keys "sim/<name>".
type SimCompanions interface {
	Companions() map[string]Panel
}

// companionKeys are the panel keys of a sim panel's companions.
func companionKeys(sp SimPanel) map[string]Panel {
	c, ok := sp.(SimCompanions)
	if !ok {
		return nil
	}
	out := map[string]Panel{}
	for name, p := range c.Companions() {
		out[SimPanelKey+"/"+name] = p
	}
	return out
}

// election is the gateway election state (see "Gateway election").
//
//	follower --no valid gateway, sim connects--> candidate --claim window--> gateway
//	   ^-------- better claim / higher epoch / sim lost ------------------------'
//
// "First claim wins": an instance that has heard a claim does not claim
// itself. Claims sent within the network latency of each other (the same
// epoch) are ranked by protocol minor (more capabilities), then lower
// instance id, which every instance computes the same way.
type election struct {
	in    *Instance
	role  Role
	epoch uint32 // our epoch (the gateway's epoch we follow, or our own)
	sim   SimStatus

	maxEpoch     uint32
	started      time.Time
	nextTry      time.Time
	claimAt      time.Time
	claimHeardAt time.Time
	best         claim // best competing claim in the current epoch
	pending      SimPanel
	active       SimPanel
	lostAt       time.Time
	incompatible map[uint64]time.Time
	discSince    map[uint64]time.Time // peers reporting SimDisconnected
	rnd          *rand.Rand
	relay        map[uint64]bool
}

type claim struct {
	epoch    uint32
	instance uint64
	minor    uint16
}

// better reports whether claim a outranks b (same epoch).
func (a claim) better(b claim) bool {
	if a.minor != b.minor {
		return a.minor > b.minor
	}
	return a.instance < b.instance
}

func (e *election) init(in *Instance) {
	e.in = in
	e.incompatible = map[uint64]time.Time{}
	e.discSince = map[uint64]time.Time{}
	e.relay = map[uint64]bool{}
	e.rnd = rand.New(rand.NewSource(int64(in.ID())))
	if in.cfg.Sim != nil {
		e.sim = SimAvailable
	}
}

// Role returns the instance's election role and epoch.
func (in *Instance) Role() (Role, uint32) {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.el.role, in.el.epoch
}

// GatewayID returns the instance id of the current gateway (0 if none).
func (in *Instance) GatewayID() uint64 {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.el.gatewayLocked()
}

func (e *election) gatewayLocked() uint64 {
	if e.role == RoleGateway {
		return e.in.ID()
	}
	if p := e.validGatewayLocked(time.Now()); p != nil {
		return p.id
	}
	return 0
}

// validGatewayLocked returns the peer that is a working gateway with the
// highest epoch, or nil.
func (e *election) validGatewayLocked(now time.Time) *peer {
	var best *peer
	for _, p := range e.in.peers {
		if p.hb.Role != RoleGateway || now.Sub(p.seen) > e.in.t.GatewayLost {
			continue
		}
		switch p.hb.Sim {
		case SimConnected:
		case SimDisconnected:
			if t, ok := e.discSince[p.id]; ok && now.Sub(t) > e.in.t.SimLostGrace {
				continue
			}
		default:
			continue
		}
		if best == nil || p.hb.Epoch > best.hb.Epoch || (p.hb.Epoch == best.hb.Epoch && p.id < best.id) {
			best = p
		}
	}
	return best
}

func (e *election) run(ctx context.Context) {
	in := e.in
	in.mu.Lock()
	e.started = time.Now()
	in.mu.Unlock()
	tk := time.NewTicker(in.t.Tick)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			e.stepDown("shutdown")
			return
		case now := <-tk.C:
			e.step(ctx, now)
		}
	}
}

func (e *election) step(ctx context.Context, now time.Time) {
	in := e.in
	in.mu.Lock()
	hooks := in.cfg.Sim
	switch e.role {
	case RoleFollower:
		if hooks == nil {
			if gw := e.validGatewayLocked(now); gw != nil {
				e.epoch = gw.hb.Epoch
			} else {
				e.epoch = e.maxEpoch
			}
			in.mu.Unlock()
			return
		}
		connect := hooks.Connect
		if gw := e.validGatewayLocked(now); gw != nil {
			e.epoch = gw.hb.Epoch
			// a stand-in gateway (the demo aircraft) gives way to a real
			// simulator on any host
			r, ok := hooks.(RealSimHooks)
			if !ok || !gw.hb.StandIn {
				in.mu.Unlock()
				return
			}
			connect = r.ConnectReal
		} else {
			e.epoch = e.maxEpoch
		}
		if now.Sub(e.started) < in.t.Listen || now.Before(e.nextTry) ||
			now.Sub(e.claimHeardAt) < 2*in.t.ClaimWindow {
			in.mu.Unlock()
			return
		}
		in.mu.Unlock()
		sp, err := connect(ctx)
		in.mu.Lock()
		if err != nil {
			jitter := time.Duration(e.rnd.Int63n(int64(in.t.SimRetry)))
			e.nextTry = now.Add(in.t.SimRetry + jitter)
			in.mu.Unlock()
			return
		}
		// someone may have won while we connected; only a real simulator
		// claims over a stand-in gateway
		gw := e.validGatewayLocked(time.Now())
		if (gw != nil && (!gw.hb.StandIn || isStandIn(sp))) || time.Since(e.claimHeardAt) < in.t.ClaimWindow {
			in.mu.Unlock()
			sp.Close()
			return
		}
		if gw != nil {
			in.log.Info("bus: a simulator found, taking the gateway from the demo aircraft", "gateway", gw.hb.Host)
		}
		e.role = RoleCandidate
		e.epoch = e.maxEpoch + 1
		e.maxEpoch = e.epoch
		e.claimAt = time.Now()
		e.best = claim{e.epoch, in.ID(), in.cfg.ProtoMinor}
		e.pending = sp
		fr := e.claimFrameLocked()
		in.log.Info("bus: simulator found, claiming the gateway", "epoch", e.epoch)
		in.mu.Unlock()
		in.tr.Broadcast(fr)
		return
	case RoleCandidate:
		if e.best.instance != in.ID() {
			sp := e.pending
			e.pending = nil
			e.role = RoleFollower
			e.nextTry = now.Add(in.t.SimRetry)
			in.log.Info("bus: another instance claimed the gateway first", "epoch", e.epoch)
			in.mu.Unlock()
			if sp != nil {
				sp.Close()
			}
			return
		}
		if now.Sub(e.claimAt) < in.t.ClaimWindow {
			fr := e.claimFrameLocked() // repeat: claims may be lost
			in.mu.Unlock()
			in.tr.Broadcast(fr)
			return
		}
		e.role = RoleGateway
		e.sim = SimConnected
		e.active, e.pending = e.pending, nil
		e.lostAt = time.Time{}
		sp := e.active
		in.lastHB = time.Time{} // announce at once
		in.log.Info("bus: this instance is the gateway", "epoch", e.epoch)
		in.mu.Unlock()
		in.AddPanel(SimPanelKey, sp)
		for k, p := range companionKeys(sp) {
			in.AddPanel(k, p)
		}
		return
	case RoleGateway:
		// a higher-epoch gateway, or a better one in our epoch, wins
		for _, p := range in.peers {
			if p.hb.Role == RoleGateway && (p.hb.Epoch > e.epoch || (p.hb.Epoch == e.epoch && claimOf(p).better(claim{e.epoch, in.ID(), in.cfg.ProtoMinor}))) {
				in.mu.Unlock()
				e.stepDown("a gateway with a higher epoch exists")
				return
			}
		}
		if e.active != nil && !e.active.Connected() {
			if e.lostAt.IsZero() {
				e.lostAt = now
				e.sim = SimDisconnected
				in.lastHB = time.Time{}
				in.log.Warn("bus: simulator connection lost")
			}
			if now.Sub(e.lostAt) > in.t.SimLostGrace {
				in.mu.Unlock()
				e.stepDown("simulator lost")
				return
			}
		}
	}
	in.mu.Unlock()
}

func claimOf(p *peer) claim { return claim{p.hb.Epoch, p.id, p.hb.ProtoMinor} }

// stepDown stops being the gateway or a candidate.
func (e *election) stepDown(why string) {
	in := e.in
	in.mu.Lock()
	was := e.role
	sp, pend := e.active, e.pending
	e.active, e.pending = nil, nil
	e.role = RoleFollower
	if in.cfg.Sim != nil {
		e.sim = SimAvailable
	}
	e.nextTry = time.Now().Add(in.t.SimRetry)
	in.lastHB = time.Time{}
	in.mu.Unlock()
	if was == RoleGateway {
		in.log.Info("bus: no longer the gateway", "reason", why)
		in.RemovePanel(SimPanelKey)
		if sp != nil {
			for k := range companionKeys(sp) {
				in.RemovePanel(k)
			}
		}
	}
	if sp != nil {
		sp.Close()
	}
	if pend != nil {
		pend.Close()
	}
}

func (e *election) claimFrameLocked() []byte {
	in := e.in
	bl := codec.Begin(nil, codec.Header{Label: uint16(labels.Claim), Src: codec.AddrInstance, Priority: 0, Epoch: uint16(e.epoch), ProtoMinor: in.cfg.ProtoMinor})
	w := codec.Writer{}
	w.U32(e.epoch)
	w.U64(in.ID())
	w.U16(in.cfg.ProtoMinor)
	bl.Add(1, w.B)
	return bl.Finish()
}

func (e *election) handleClaim(f *codec.Frame) {
	v, _ := f.Record(1)
	r := codec.NewReader(v)
	c := claim{r.U32(), r.U64(), r.U16()}
	in := e.in
	if c.instance == in.ID() {
		return
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	e.claimHeardAt = time.Now()
	if c.epoch > e.maxEpoch {
		e.maxEpoch = c.epoch
	}
	switch e.role {
	case RoleCandidate:
		if c.epoch > e.epoch || (c.epoch == e.epoch && c.better(e.best)) {
			e.best = c
		}
	case RoleGateway:
		// a late claim for an epoch we already won: our heartbeat answers it
		in.lastHB = time.Time{}
	}
}

func (e *election) onHeartbeatLocked(p *peer) {
	if p.hb.Epoch > e.maxEpoch {
		e.maxEpoch = p.hb.Epoch
	}
	if p.hb.Role == RoleGateway && p.hb.Sim == SimDisconnected {
		if _, ok := e.discSince[p.id]; !ok {
			e.discSince[p.id] = time.Now()
		}
	} else {
		delete(e.discSince, p.id)
	}
	if e.role == RoleCandidate && p.hb.Role == RoleGateway && p.hb.Epoch >= e.epoch {
		e.best = claimOf(p) // a gateway is already up: give way
	}
	e.relay[p.id] = p.hb.Relay
}

// acceptSignal drops sim data from an instance that is not the current
// gateway (split brain after a partition).
func (e *election) acceptSignal(f *codec.Frame) bool {
	in := e.in
	in.mu.Lock()
	defer in.mu.Unlock()
	for _, p := range in.peers {
		for _, hp := range p.hb.Panels {
			if hp.Addr != Addr(f.Src) || hp.TypeCode != simTypeCode {
				continue
			}
			gw := e.gatewayLocked()
			return gw == 0 || gw == p.id
		}
	}
	return true
}

var simTypeCode = func() labels.TypeCode {
	t, _ := labels.TypeByName("fshub.sim")
	return t.Code
}()

// Status is a one-line description of the election state for UIs.
func (in *Instance) Status() string {
	in.mu.Lock()
	defer in.mu.Unlock()
	e := &in.el
	s := e.role.String() + " epoch " + strconv.Itoa(int(e.epoch))
	if gw := e.gatewayLocked(); gw != 0 && gw != in.ID() {
		if p := in.peers[gw]; p != nil {
			s += ", gateway " + p.hb.Host
		}
	}
	if len(e.incompatible) > 0 {
		s += ", " + strconv.Itoa(len(e.incompatible)) + " instance(s) need an fshub update (protocol major)"
	}
	return s
}
