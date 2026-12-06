package xplane

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"sync"

	"github.com/irai/fshub/fs"
)

// Instructor controls (fs.Positioner, fs.Pauser, fs.FailureSetter).
//
// Repositioning starts a new flight in the air through X-Plane's web API
// (webapi.go), with the loaded aircraft, the date and time, and the engines
// running.
//
// Pausing sends the pause_on and pause_off commands; sim/time/paused says
// whether X-Plane is paused.
//
// Failures write the failure datarefs (sim/operation/failures/rel_*):
// 6 fails the system now, 0 makes it always work. The datarefs are also
// read back once a second, so a failure set from X-Plane's own failure
// screen shows too.

var _ fs.Positioner = &XPlane12{}
var _ fs.FailureSetter = &XPlane12{}
var _ fs.Pauser = &XPlane12{}

// X-Plane failure_enum values.
const (
	failWorking = 0 // always working
	failNow     = 6 // inoperative
)

// failure datarefs. ENGINE is per engine (engine n is rel_engfai(n-1)).
var (
	varFailEngine = [4]dataRef{
		{id: newDataRefID(), freq: 1, name: "sim/operation/failures/rel_engfai0"},
		{id: newDataRefID(), freq: 1, name: "sim/operation/failures/rel_engfai1"},
		{id: newDataRefID(), freq: 1, name: "sim/operation/failures/rel_engfai2"},
		{id: newDataRefID(), freq: 1, name: "sim/operation/failures/rel_engfai3"},
	}
	varFailVacuum = dataRef{id: newDataRefID(), freq: 1, name: "sim/operation/failures/rel_vacuum"}
	varFailPitot  = dataRef{id: newDataRefID(), freq: 1, name: "sim/operation/failures/rel_pitot"}
	varFailStatic = dataRef{id: newDataRefID(), freq: 1, name: "sim/operation/failures/rel_static"}
	varFailElec   = dataRef{id: newDataRefID(), freq: 1, name: "sim/operation/failures/rel_esys"} // bus 1
)

// failureRefs maps each failure dataref to its key.
var failureRefs = map[int32]fs.FailureKey{
	varFailVacuum.id: {Name: fs.FailVacuum},
	varFailPitot.id:  {Name: fs.FailPitot},
	varFailStatic.id: {Name: fs.FailStatic},
	varFailElec.id:   {Name: fs.FailElectrical},
}

// varPaused says whether X-Plane is paused; it is changed with the
// sim/operation/pause_on and pause_off commands.
var varPaused = dataRef{id: newDataRefID(), freq: 2, name: "sim/time/paused"}

func init() {
	aircraftDataRefs = append(aircraftDataRefs, varPaused, varFailVacuum, varFailPitot, varFailStatic, varFailElec)
	for i, d := range varFailEngine {
		aircraftDataRefs = append(aircraftDataRefs, d)
		failureRefs[d.id] = fs.FailureKey{Name: fs.FailEngine, Index: i + 1}
	}
}

// xpFailures is the failure state read from X-Plane.
type xpFailures struct {
	mu     sync.Mutex
	active map[fs.FailureKey]bool
}

// failureValue stores a failure dataref; false if id is not one.
func (h *XPlane12) failureValue(id int32, value float32) bool {
	k, ok := failureRefs[id]
	if !ok {
		return false
	}
	f := &h.failures
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.active == nil {
		f.active = map[fs.FailureKey]bool{}
	}
	if value == failNow {
		f.active[k] = true
	} else {
		delete(f.active, k)
	}
	return true
}

// failureRef is the dataref of a failure.
func failureRef(k fs.FailureKey) (string, error) {
	switch k.Name {
	case fs.FailEngine:
		if k.Index < 1 || k.Index > len(varFailEngine) {
			return "", fmt.Errorf("xplane: no engine %d", k.Index)
		}
		return varFailEngine[k.Index-1].name, nil
	case fs.FailVacuum:
		return varFailVacuum.name, nil
	case fs.FailPitot:
		return varFailPitot.name, nil
	case fs.FailStatic:
		return varFailStatic.name, nil
	case fs.FailElectrical:
		return varFailElec.name, nil
	}
	return "", fmt.Errorf("xplane: no failure %q", k.Name)
}

// Failures implements fs.FailureSetter.
func (h *XPlane12) Failures() []string {
	return []string{fs.FailEngine, fs.FailVacuum, fs.FailPitot, fs.FailStatic, fs.FailElectrical}
}

// SetFailure implements fs.FailureSetter.
func (h *XPlane12) SetFailure(k fs.FailureKey, failed bool) error {
	if k.Name != fs.FailEngine {
		k.Index = 0
	}
	ref, err := failureRef(k)
	if err != nil {
		return err
	}
	v := float32(failWorking)
	if failed {
		v = failNow
	}
	if err := h.sendDREF(ref, v); err != nil {
		return err
	}
	// show it at once; the next RREF confirms it
	f := &h.failures
	f.mu.Lock()
	if f.active == nil {
		f.active = map[fs.FailureKey]bool{}
	}
	if failed {
		f.active[k] = true
	} else {
		delete(f.active, k)
	}
	f.mu.Unlock()
	slog.Info("xplane: failure", "failure", k.Name, "index", k.Index, "failed", failed)
	return nil
}

// ActiveFailures implements fs.FailureSetter.
func (h *XPlane12) ActiveFailures() []fs.FailureKey {
	f := &h.failures
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]fs.FailureKey, 0, len(f.active))
	for k := range f.active {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Index < out[j].Index
	})
	return out
}

// tasMS is the true airspeed, in m/s, of iasKt at altFt: about 2% more per
// 1000 ft, near enough for a start speed.
func tasMS(iasKt, altFt float64) float64 {
	return iasKt * (1 + 0.02*math.Max(altFt, 0)/1000) / 1.943844
}

// SetPosition implements fs.Positioner. X-Plane starts a new flight in the
// air at p with the loaded aircraft (webapi.go), flying at the airspeed
// asked for or, with none, the one it had. X-Plane answers once it has
// loaded the flight, about 20 s later.
func (h *XPlane12) SetPosition(p fs.Position) error {
	if h.conn == nil {
		return ErrNotRunning
	}
	ias := p.IASKt
	if ias <= 0 {
		ias = h.coreInstruments.IAS
	}
	ctx, cancel := context.WithTimeout(context.Background(), webFlightTimeout)
	defer cancel()
	if err := startInAir(ctx, p, tasMS(ias, p.AltFt)); err != nil {
		return err
	}
	slog.Info("xplane: aircraft repositioned", "lat", p.Lat, "lon", p.Lon, "alt", p.AltFt, "hdg", p.HeadingTrue, "ias", ias)
	return nil
}

// pausedValue stores sim/time/paused; false if id is not it.
func (h *XPlane12) pausedValue(id int32, value float32) bool {
	if id != varPaused.id {
		return false
	}
	h.paused.Store(value >= 1)
	return true
}

// SetPaused implements fs.Pauser.
func (h *XPlane12) SetPaused(paused bool) error {
	if h.conn == nil {
		return ErrNotRunning
	}
	cmd := "sim/operation/pause_off"
	if paused {
		cmd = "sim/operation/pause_on"
	}
	if err := h.sendCMND(cmd); err != nil {
		return err
	}
	h.paused.Store(paused) // show it at once; the next RREF confirms it
	slog.Info("xplane: pause", "paused", paused)
	return nil
}

// Paused implements fs.Pauser.
func (h *XPlane12) Paused() bool { return h.paused.Load() }
