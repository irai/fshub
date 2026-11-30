package msfs

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/simconnect"
)

// Instructor controls (fs.Positioner, fs.Pauser, fs.FailureSetter).
//
// Repositioning writes the "Initial Position" datum (MSFS SDK,
// SimConnect_SetDataOnSimObject and SIMCONNECT_DATA_INITPOSITION), which
// moves the user aircraft as the simulator's own slew-and-place does, then
// sets the heading indicator to the compass (HEADING_GYRO_SET).
//
// Pausing sends PAUSE_SET; the Pause system event says whether the
// simulator is paused.
//
// Failures use the SDK's failure events (TOGGLE_ENGINE1_FAILURE,
// TOGGLE_VACUUM_FAILURE, TOGGLE_PITOT_BLOCKAGE,
// TOGGLE_STATIC_PORT_BLOCKAGE, TOGGLE_ELECTRICAL_FAILURE). They are
// toggles, so the handler keeps the state it set and sends an event only
// when the state must change. The state is forgotten when a new flight
// loads, as the simulator clears failures then. A failure set from the
// simulator's own menu is not seen.

var _ fs.Positioner = &FS2020{}
var _ fs.FailureSetter = &FS2020{}
var _ fs.Pauser = &FS2020{}

// initPosAirspeedKeep is INITPOSITION_AIRSPEED_KEEP: keep the current
// airspeed.
const initPosAirspeedKeep = 0xFFFFFFFE // -2 as a DWORD

// failureEvents maps a failure to its toggle event; ENGINE uses
// engineFailureEvent.
var failureEvents = map[string]string{
	fs.FailVacuum:     "TOGGLE_VACUUM_FAILURE",
	fs.FailPitot:      "TOGGLE_PITOT_BLOCKAGE",
	fs.FailStatic:     "TOGGLE_STATIC_PORT_BLOCKAGE",
	fs.FailElectrical: "TOGGLE_ELECTRICAL_FAILURE",
}

func engineFailureEvent(n int) string { return fmt.Sprintf("TOGGLE_ENGINE%d_FAILURE", n) }

// instructorState is the handler's instructor state.
type instructorState struct {
	mu        sync.Mutex
	initPosID uint32               // "Initial Position" data definition
	events    map[string]*simEvent // failure events, mapped on first use
	active    map[fs.FailureKey]bool
	flight    uint64 // flightSeq when active was last written
}

// encodeInitPosition packs SIMCONNECT_DATA_INITPOSITION: Latitude,
// Longitude, Altitude (ft), Pitch, Bank, Heading (degrees) as doubles,
// then OnGround and Airspeed (kt) as DWORDs.
func encodeInitPosition(p fs.Position) []byte {
	b := make([]byte, 6*8+4+4)
	for i, v := range []float64{p.Lat, p.Lon, p.AltFt, 0, 0, p.HeadingTrue} {
		binary.LittleEndian.PutUint64(b[i*8:], math.Float64bits(v))
	}
	speed := uint32(initPosAirspeedKeep)
	if p.IASKt > 0 {
		speed = uint32(math.Round(p.IASKt))
	}
	binary.LittleEndian.PutUint32(b[48:], 0) // in flight
	binary.LittleEndian.PutUint32(b[52:], speed)
	return b
}

// SetPosition implements fs.Positioner.
func (s *FS2020) SetPosition(p fs.Position) error {
	if s.simConnect == nil {
		return ErrSimconnect
	}
	in := &s.instructor
	in.mu.Lock()
	if in.initPosID == 0 {
		in.initPosID = s.simConnect.NewDefineID()
		if err := s.simConnect.AddToDataDefinition(in.initPosID, "Initial Position", "", simconnect.INITPOSITION, 0, simconnect.UNUSED); err != nil {
			in.initPosID = 0
			in.mu.Unlock()
			return errors.Join(ErrSimconnect, err)
		}
	}
	id := in.initPosID
	in.mu.Unlock()
	buf := encodeInitPosition(p)
	if err := s.simConnect.SetDataOnSimObject(id, simconnect.OBJECT_ID_USER, 0, 1, uint32(len(buf)), buf); err != nil {
		return errors.Join(ErrSimconnect, err)
	}
	slog.Info("msfs: aircraft repositioned", "lat", p.Lat, "lon", p.Lon, "alt", p.AltFt, "hdg", p.HeadingTrue, "ias", p.IASKt)
	// The heading indicator is a gyro: it keeps the heading it had before
	// the move, so after a turn to a new heading it is out by the change
	// (seen 2026-12-01 in the FS2024 PA28: GYRO DRIFT ERROR -111°, the DG
	// on 060° with the compass on 171°). Set it to the compass, as the
	// pilot would. The move takes effect on a later frame, so wait for it.
	for _, d := range gyroSetAfter {
		time.AfterFunc(d, func() {
			if err := s.instructorEvent(gyroSetEvent, 0); err != nil {
				slog.Error("msfs: heading indicator", "error", err)
			}
		})
	}
	return nil
}

// gyroSetEvent sets the heading indicator to the compass (zero drift).
const gyroSetEvent = "HEADING_GYRO_SET"

// gyroSetAfter is when, after a move, the heading indicator is set: once
// the simulator has placed the aircraft, and again in case that took
// longer.
var gyroSetAfter = []time.Duration{500 * time.Millisecond, 2 * time.Second}

// instructorEvent sends an event, mapping it on first use.
func (s *FS2020) instructorEvent(name string, value uint32) error {
	if s.shutdown {
		return ErrSimconnect
	}
	s.instructor.mu.Lock()
	defer s.instructor.mu.Unlock()
	return s.instructorEventLocked(name, value)
}

// instructorEventLocked is instructorEvent with the instructor lock held.
func (s *FS2020) instructorEventLocked(name string, value uint32) error {
	if s.simConnect == nil {
		return ErrSimconnect
	}
	in := &s.instructor
	if in.events == nil {
		in.events = map[string]*simEvent{}
	}
	e := in.events[name]
	if e == nil {
		e = &simEvent{Name: name, DefineID: s.simConnect.NewEventID()}
		if err := s.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name); err != nil {
			return errors.Join(ErrSimconnect, err)
		}
		in.events[name] = e
	}
	return s.transmitClientEvent(e, value)
}

// SetPaused implements fs.Pauser with PAUSE_SET (1 pauses, 0 resumes).
func (s *FS2020) SetPaused(paused bool) error {
	v := uint32(0)
	if paused {
		v = 1
	}
	if err := s.instructorEvent("PAUSE_SET", v); err != nil {
		return err
	}
	slog.Info("msfs: pause", "paused", paused)
	return nil
}

// Paused implements fs.Pauser, from the simulator's Pause event.
func (s *FS2020) Paused() bool { return s.paused.Load() }

// Failures implements fs.FailureSetter.
func (s *FS2020) Failures() []string {
	return []string{fs.FailEngine, fs.FailVacuum, fs.FailPitot, fs.FailStatic, fs.FailElectrical}
}

// SetFailure implements fs.FailureSetter.
func (s *FS2020) SetFailure(k fs.FailureKey, failed bool) error {
	if s.simConnect == nil {
		return ErrSimconnect
	}
	name := failureEvents[k.Name]
	if k.Name == fs.FailEngine {
		if k.Index < 1 || k.Index > 4 {
			return fmt.Errorf("msfs: no engine %d", k.Index)
		}
		name = engineFailureEvent(k.Index)
	} else {
		k.Index = 0
	}
	if name == "" {
		return fmt.Errorf("msfs: no failure %q", k.Name)
	}
	in := &s.instructor
	in.mu.Lock()
	defer in.mu.Unlock()
	in.resetIfNewFlightLocked(s.flightSeq.Load())
	if in.active[k] == failed {
		return nil
	}
	if err := s.instructorEventLocked(name, 0); err != nil {
		return err
	}
	if failed {
		in.active[k] = true
	} else {
		delete(in.active, k)
	}
	slog.Info("msfs: failure", "failure", k.Name, "index", k.Index, "failed", failed)
	return nil
}

// ActiveFailures implements fs.FailureSetter.
func (s *FS2020) ActiveFailures() []fs.FailureKey {
	in := &s.instructor
	in.mu.Lock()
	defer in.mu.Unlock()
	in.resetIfNewFlightLocked(s.flightSeq.Load())
	out := make([]fs.FailureKey, 0, len(in.active))
	for k := range in.active {
		out = append(out, k)
	}
	return out
}

// resetIfNewFlightLocked forgets the failures when a new flight has loaded.
func (in *instructorState) resetIfNewFlightLocked(seq uint64) {
	if in.active == nil || in.flight != seq {
		in.active, in.flight = map[fs.FailureKey]bool{}, seq
	}
}
