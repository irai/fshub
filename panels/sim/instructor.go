package sim

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/navbus"
)

// Instructor serves the instructor's simulator controls: SIM_POSITION moves
// the user aircraft, SIM_PAUSE pauses and resumes the simulator, and
// SIM_FAILURE fails or restores a system, with
// SIM_FAILURES publishing what is failed. Each is offered only when the
// simulator handler can do it (fs.Positioner, fs.Pauser, fs.FailureSetter), and
// advertised as a capability, so the instructor station shows only the
// controls that work.
type Instructor struct{}

// Capabilities of the instructor service.
const (
	CapPosition      = navbus.CapSimPosition
	CapPause         = navbus.CapSimPause
	CapFailurePrefix = navbus.CapSimFailurePrefix
)

// failuresEvery is how often SIM_FAILURES is sent with no change.
var failuresEvery = time.Second

// Describe implements Extension.
func (Instructor) Describe(d *bus.Descriptor) {}

// DescribeSim implements SimDescriber.
func (Instructor) DescribeSim(p *Panel, d *bus.Descriptor) {
	if _, ok := p.Sim.(fs.Positioner); ok {
		d.Accepts = append(d.Accepts, labels.CmdSimPosition)
		d.Caps = append(d.Caps, CapPosition)
	}
	if _, ok := p.Sim.(fs.Pauser); ok {
		d.Accepts = append(d.Accepts, labels.CmdSimPause)
		d.Caps = append(d.Caps, CapPause)
	}
	// the GPS receiver's failures are the gateway's own, whatever the
	// simulator (sensors.go)
	d.Accepts = append(d.Accepts, labels.CmdSimFailure)
	d.Publishes = append(d.Publishes, bus.LabelRate{Label: labels.SimFailures, MaxHz: labels.Info(labels.SimFailures).MaxHz})
	names := []string{FailGPSSBAS, FailGPSIntegrity}
	if f, ok := p.Sim.(fs.FailureSetter); ok {
		names = append(f.Failures(), names...)
	}
	for _, name := range names {
		if _, ok := labels.SimFailureByName(name); ok {
			d.Caps = append(d.Caps, CapFailurePrefix+strings.ToLower(name))
		}
	}
}

// Run implements Extension.
func (Instructor) Run(ctx context.Context, p *Panel, port bus.Port) {
	if pos, ok := p.Sim.(fs.Positioner); ok {
		port.Serve(labels.CmdSimPosition, func(c bus.Cmd) bus.Result {
			return simPosition(pos, c, p.Sim.GetCoreInstruments().IAS)
		})
	}
	if pz, ok := p.Sim.(fs.Pauser); ok {
		port.Serve(labels.CmdSimPause, func(c bus.Cmd) bus.Result {
			if err := pz.SetPaused(labels.DecodeSimPause(c.Rec).Paused); err != nil {
				return fail(err)
			}
			return bus.OK
		})
	}
	f, _ := p.Sim.(fs.FailureSetter) // nil: only the GPS receiver's failures
	changed := make(chan struct{}, 1)
	port.Serve(labels.CmdSimFailure, func(c bus.Cmd) bus.Result {
		r := simFailure(p, f, c)
		select {
		case changed <- struct{}{}:
		default:
		}
		return r
	})
	tk := time.NewTicker(failuresEvery)
	defer tk.Stop()
	for {
		publishFailures(p, f, port)
		select {
		case <-ctx.Done():
			return
		case <-p.done:
			return
		case <-tk.C:
		case <-changed:
		}
	}
}

// minMoveIASKt is the lowest airspeed a move leaves the aircraft at. A
// move puts it in the air, so a slower one stalls it: on 2026-12-01 a move
// of an aircraft MSFS held at 0 kt, keeping that airspeed, left it at
// 0 kt at 23,600 ft, and it stalled.
const minMoveIASKt = 50

// simPosition moves the aircraft. iasNow is the simulator's airspeed,
// which an IASKt of 0 keeps.
func simPosition(pos fs.Positioner, c bus.Cmd, iasNow float64) bus.Result {
	m := labels.DecodeSimPosition(c.Rec)
	if math.IsNaN(m.Lat) || math.IsNaN(m.Lon) || math.Abs(m.Lat) > 90 || math.Abs(m.Lon) > 180 ||
		math.IsNaN(float64(m.AltFt)) || m.AltFt < -1500 || m.AltFt > 60000 ||
		math.IsNaN(float64(m.HeadingTrue)) || math.IsNaN(float64(m.IASKt)) || m.IASKt < 0 || m.IASKt > 600 {
		return bus.Result{Status: labels.StatusError, Rec: []byte("position out of range")}
	}
	switch {
	case m.IASKt > 0 && m.IASKt < minMoveIASKt:
		return bus.Result{Status: labels.StatusError, Rec: []byte(fmt.Sprintf("airspeed %.0f kt is too slow to fly: give at least %d kt", m.IASKt, minMoveIASKt))}
	case m.IASKt == 0 && !(iasNow >= minMoveIASKt):
		return bus.Result{Status: labels.StatusError, Rec: []byte(fmt.Sprintf("the aircraft is at %.0f kt, too slow to keep: give an airspeed of at least %d kt", iasNow, minMoveIASKt))}
	}
	err := pos.SetPosition(fs.Position{Lat: m.Lat, Lon: m.Lon, AltFt: float64(m.AltFt),
		HeadingTrue: math.Mod(float64(m.HeadingTrue)+360, 360), IASKt: float64(m.IASKt)})
	if err != nil {
		return fail(err)
	}
	return bus.OK
}

func simFailure(p *Panel, f fs.FailureSetter, c bus.Cmd) bus.Result {
	m := labels.DecodeSimFailure(c.Rec)
	name, ok := labels.SimFailureNameOf(m.Failure)
	if ok && p.SetGPSFailure(name, m.Failed) {
		return bus.OK
	}
	if !ok || f == nil || !supports(f, name) {
		return bus.Result{Status: labels.StatusUnsupported}
	}
	k := fs.FailureKey{Name: name}
	if name == fs.FailEngine {
		if m.Index < 1 {
			return bus.Result{Status: labels.StatusError, Rec: []byte("engine number from 1")}
		}
		k.Index = int(m.Index)
	}
	if err := f.SetFailure(k, m.Failed); err != nil {
		return fail(err)
	}
	return bus.OK
}

func supports(f fs.FailureSetter, name string) bool {
	for _, n := range f.Failures() {
		if n == name {
			return true
		}
	}
	return false
}

func publishFailures(p *Panel, f fs.FailureSetter, port bus.Port) {
	var rec labels.SimFailuresRec
	if f != nil {
		for _, k := range f.ActiveFailures() {
			if num, ok := labels.SimFailureByName(k.Name); ok {
				rec.Active = append(rec.Active, labels.SimFailureCmd{Failure: num, Index: uint8(k.Index), Failed: true})
			}
		}
	}
	for _, name := range p.gpsFailures() {
		if num, ok := labels.SimFailureByName(name); ok {
			rec.Active = append(rec.Active, labels.SimFailureCmd{Failure: num, Failed: true})
		}
	}
	port.Publish(labels.SimFailures, bus.Normal, rec.Append(nil))
}
