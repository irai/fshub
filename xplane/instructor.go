package xplane

import (
	"encoding/binary"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/irai/fshub/fs"
)

// Instructor controls (fs.Positioner, fs.Pauser, fs.FailureSetter).
//
// Repositioning sends a VEHX message ("Exchanging Data with X-Plane":
// place aircraft p at a latitude, longitude, elevation and attitude),
// clears the flight model override VEHX turns on, then sets the velocity
// datarefs so the aircraft flies on along the new heading at the speed
// asked for, and the directional gyros' drift to zero.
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

var xplaneVEHX = []byte{'V', 'E', 'H', 'X', 0x00}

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

// dgDriftRefs are the differences between the aircraft's heading and each
// kind of directional gyro.
var dgDriftRefs = []string{
	"sim/cockpit/gyros/dg_drift_vac_deg",
	"sim/cockpit/gyros/dg_drift_vac2_deg",
	"sim/cockpit/gyros/dg_drift_ele_deg",
	"sim/cockpit/gyros/dg_drift_ele2_deg",
}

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

// encodeVEHX builds a VEHX message for the user aircraft (p = 0): lat, lon
// and elevation (m) as doubles, then true heading, pitch and roll as
// floats.
func encodeVEHX(p fs.Position) []byte {
	b := make([]byte, 5+4+3*8+3*4)
	copy(b, xplaneVEHX)
	binary.LittleEndian.PutUint32(b[5:], 0)
	binary.LittleEndian.PutUint64(b[9:], math.Float64bits(p.Lat))
	binary.LittleEndian.PutUint64(b[17:], math.Float64bits(p.Lon))
	binary.LittleEndian.PutUint64(b[25:], math.Float64bits(p.AltFt*0.3048))
	binary.LittleEndian.PutUint32(b[33:], math.Float32bits(float32(p.HeadingTrue)))
	binary.LittleEndian.PutUint32(b[37:], 0) // pitch
	binary.LittleEndian.PutUint32(b[41:], 0) // roll
	return b
}

// SetPosition implements fs.Positioner.
func (h *XPlane12) SetPosition(p fs.Position) error {
	if h.conn == nil {
		return ErrNotRunning
	}
	if _, err := h.conn.WriteTo(encodeVEHX(p), &udp49000BroadcastAddr); err != nil {
		return err
	}
	// VEHX takes the aircraft over: X-Plane sets override_planepath and
	// stops flying it, so it hangs in the air with the clock stopped (seen
	// 2026-11-28 after an instructor reposition). Give it back to the
	// flight model at the new place.
	time.Sleep(100 * time.Millisecond)
	if err := h.sendDREF("sim/operation/override/override_planepath[0]", 0); err != nil {
		return err
	}
	// velocity along the new heading, in X-Plane's local frame (x east,
	// y up, z south); with no speed given, the ground speed it had
	ms := p.IASKt / 1.943844
	if p.IASKt <= 0 {
		ms = float64(h.rref.groundSpeedMS)
	}
	r := p.HeadingTrue * math.Pi / 180
	for _, d := range []struct {
		name string
		v    float64
	}{
		{"sim/flightmodel/position/local_vx", ms * math.Sin(r)},
		{"sim/flightmodel/position/local_vy", 0},
		{"sim/flightmodel/position/local_vz", -ms * math.Cos(r)},
	} {
		if err := h.sendDREF(d.name, float32(d.v)); err != nil {
			return err
		}
	}
	// A directional gyro keeps the heading it had before the move; set it
	// to the compass, as the pilot would (as on MSFS, msfs/instructor.go).
	for _, ref := range dgDriftRefs {
		if err := h.sendDREF(ref, 0); err != nil {
			return err
		}
	}
	slog.Info("xplane: aircraft repositioned", "lat", p.Lat, "lon", p.Lon, "alt", p.AltFt, "hdg", p.HeadingTrue, "ias", p.IASKt)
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
