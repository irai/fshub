package demo

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
)

// Instructor controls (fs.Positioner, fs.Pauser, fs.FailureSetter), so the instructor
// station can be tried with no simulator. The failures act on what the
// demo reports, roughly as the real failure would:
//
//   - ENGINE: no power; the aircraft glides at 70 kt and 700 fpm down and
//     cannot hold or climb to the selected altitude;
//   - VACUUM: the vacuum gauge reads zero (the demo has no vacuum
//     instruments of its own to tumble);
//   - PITOT: the airspeed is stuck at its value when the tube blocked;
//   - STATIC: the altimeter is stuck and the VSI reads zero;
//   - ELECTRICAL: bus volts and amps read zero.

var _ fs.Positioner = (*Sim)(nil)
var _ fs.FailureSetter = (*Sim)(nil)
var _ fs.Pauser = (*Sim)(nil)

// Engine-out glide.
const (
	glideIAS = 70.0
	glideFPM = -700.0
)

// failures is the demo's failure state.
type failures struct {
	engine, vacuum, elec bool
	pitot, static        bool
	pitotIAS             float64 // IAS shown while the pitot tube is blocked
	staticAlt            float64 // altitude shown while the static port is blocked
}

// SetPosition implements fs.Positioner: the aircraft is put there in level
// flight, the autopilot holding the new altitude and heading.
func (s *Sim) SetPosition(p fs.Position) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pos = geo.LatLon{Lat: p.Lat, Lon: p.Lon}
	s.alt, s.altT, s.altRef, s.vs = p.AltFt, p.AltFt, p.AltFt, 0
	s.hdg = geo.Norm360(p.HeadingTrue)
	if s.magVarAt != nil { // the variation at the new place, now
		s.magVar, s.mvAt = s.magVarAt(s.pos), time.Now()
	}
	s.bug = geo.Norm360(s.hdg - s.magVar)
	if p.IASKt > 0 {
		s.ias = math.Max(minIAS, math.Min(maxIAS, p.IASKt))
		s.iasT = s.ias
	}
	s.roll = 0
	s.trk, s.gs = s.velocity()
	return nil
}

// SetPaused implements fs.Pauser: while paused the aircraft does not move.
func (s *Sim) SetPaused(paused bool) error {
	s.mu.Lock()
	s.paused = paused
	s.mu.Unlock()
	return nil
}

// Paused implements fs.Pauser.
func (s *Sim) Paused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused
}

// Failures implements fs.FailureSetter.
func (s *Sim) Failures() []string {
	return []string{fs.FailEngine, fs.FailVacuum, fs.FailPitot, fs.FailStatic, fs.FailElectrical}
}

// SetFailure implements fs.FailureSetter. The demo has one engine.
func (s *Sim) SetFailure(k fs.FailureKey, failed bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := &s.fail
	switch k.Name {
	case fs.FailEngine:
		if k.Index != 1 {
			return fmt.Errorf("demo: no engine %d", k.Index)
		}
		f.engine = failed
		if !failed {
			s.altT = math.Round(s.alt/altStepFt) * altStepFt // hold here once the engine is back
		}
	case fs.FailVacuum:
		f.vacuum = failed
	case fs.FailPitot:
		if failed && !f.pitot {
			f.pitotIAS = s.ias
		}
		f.pitot = failed
	case fs.FailStatic:
		if failed && !f.static {
			f.staticAlt = s.alt
		}
		f.static = failed
	case fs.FailElectrical:
		f.elec = failed
	default:
		return fmt.Errorf("demo: no failure %q", k.Name)
	}
	return nil
}

// ActiveFailures implements fs.FailureSetter.
func (s *Sim) ActiveFailures() []fs.FailureKey {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []fs.FailureKey
	f := s.fail
	for _, c := range []struct {
		on   bool
		name string
	}{{f.engine, fs.FailEngine}, {f.vacuum, fs.FailVacuum}, {f.pitot, fs.FailPitot}, {f.static, fs.FailStatic}, {f.elec, fs.FailElectrical}} {
		if c.on {
			k := fs.FailureKey{Name: c.name}
			if c.name == fs.FailEngine {
				k.Index = 1
			}
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
