package bus

import (
	"context"
	"time"

	"github.com/irai/fshub/bus/codec"
)

// SimHooks connect the election to a simulator (phase 2).
type SimHooks interface{}

// election is the gateway election state. Phase 1: every instance is a
// follower.
type election struct {
	in           *Instance
	role         Role
	epoch        uint32
	sim          SimStatus
	incompatible map[uint64]time.Time
}

func (e *election) init(in *Instance) {
	e.in = in
	e.incompatible = map[uint64]time.Time{}
}

func (e *election) run(ctx context.Context)               {}
func (e *election) handleClaim(f *codec.Frame)            {}
func (e *election) handleWho(from string, f *codec.Frame) {}
func (e *election) acceptSignal(f *codec.Frame) bool      { return true }
func (e *election) onHeartbeatLocked(p *peer)             {}
func (e *election) relayTargetsLocked() []string          { return nil }
func (e *election) wantRelayLocked() bool                 { return false }
