package sim

import (
	"context"
	"errors"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/fsconv"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/sensor"
)

// Sensor panels: the simulator's GPS receiver, air data computer and
// attitude and heading reference, each a panel of its own on the gateway
// (GPS#1, ADC#1, AHRS#1). They publish GPS_POSITION, AIR_DATA and ATTITUDE
// from the simulator, so a panel reads a named sensor, the instructor fails
// one sensor at a time (AHRS#1 fails, air data still works), and a second
// unit of a kind can be added later. They come and go with the sim panel
// (bus.SimCompanions).

// Sensor panel types and the roles panels find them by.
const (
	TypeGPS  = "fshub.gps"
	TypeADC  = "fshub.adc"
	TypeAHRS = "fshub.ahrs"

	RoleGPS  = sensor.RoleGPS
	RoleADC  = sensor.RoleADC
	RoleAHRS = sensor.RoleAHRS
)

func init() {
	for _, i := range []struct{ typ, title string }{
		{TypeGPS, "Simulator GPS receiver"}, {TypeADC, "Simulator air data computer"}, {TypeAHRS, "Simulator attitude and heading reference"},
	} {
		panels.Register(panels.Info{Type: i.typ, Title: i.title, New: func(panels.Config) (bus.Panel, error) {
			return nil, errors.New("sim: sensor panels are created with the sim panel")
		}})
	}
}

// sensorRate is how often a sensor looks for new simulator data. The bus
// sends each label no faster than its own maximum (ATTITUDE 50 Hz).
const sensorRate = 20 * time.Millisecond

// Sensor is one of the simulator's sensors as a panel.
type Sensor struct {
	typ, role string
	label     labels.Label
	p         *Panel
}

// Companions implements bus.SimCompanions.
func (p *Panel) Companions() map[string]bus.Panel {
	return map[string]bus.Panel{
		"gps":  &Sensor{TypeGPS, RoleGPS, labels.GPSPosition, p},
		"adc":  &Sensor{TypeADC, RoleADC, labels.AirData, p},
		"ahrs": &Sensor{TypeAHRS, RoleAHRS, labels.Attitude, p},
	}
}

// Descriptor implements bus.Panel.
func (s *Sensor) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(s.typ, bus.KindSim)
	d.Impl = "fshub sim (" + s.p.Sim.Name() + ")"
	d.Roles = []string{s.role}
	d.Publishes = []bus.LabelRate{{Label: s.label, MaxHz: labels.Info(s.label).MaxHz}}
	d.Caps = []string{"sensor.sim"}
	return d
}

// Run implements bus.Panel.
func (s *Sensor) Run(ctx context.Context, port bus.Port) error {
	g := s.p.changes(sensorRate)
	defer g.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-s.p.done:
			return nil
		case <-g.C():
			if g.Due() {
				s.publish(port)
			}
		}
	}
}

// GPS receiver failures the instructor can set (SIM_FAILURE). The
// simulators have no such failures: the receiver is this sensor panel, so
// the sim panel keeps them. Like the simulator's own failures they are
// lost when the gateway moves.
const (
	FailGPSSBAS      = "GPS_SBAS"      // SBAS corrections lost
	FailGPSIntegrity = "GPS_INTEGRITY" // the position's integrity is lost
)

// Protection levels the GPS sensor reports, metres. A healthy SBAS
// receiver is well inside the LPV limits (40 m, 50 m). Without SBAS the
// receiver's own integrity check (RAIM) bounds the horizontal error well
// enough for LNAV (0.3 NM) and gives no vertical bound. With integrity
// lost nothing is bounded.
const (
	hplSBAS, vplSBAS = 8, 12
	hplRAIM          = 250
	noBound          = 99999
)

// SetGPSFailure fails or restores a GPS receiver failure. It reports false
// for a name that is not one.
func (p *Panel) SetGPSFailure(name string, failed bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch name {
	case FailGPSSBAS:
		p.gpsNoSBAS = failed
	case FailGPSIntegrity:
		p.gpsNoIntegrity = failed
	default:
		return false
	}
	return true
}

// gpsFailures lists the GPS receiver failures in effect.
func (p *Panel) gpsFailures() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []string
	if p.gpsNoSBAS {
		out = append(out, FailGPSSBAS)
	}
	if p.gpsNoIntegrity {
		out = append(out, FailGPSIntegrity)
	}
	return out
}

// gpsIntegrity is what the GPS sensor reports about its own position
// (labels.GPSPositionRec).
func (p *Panel) gpsIntegrity() (flags uint8, hpl, vpl float32) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case p.gpsNoIntegrity:
		return labels.GPSIntegrityKnown, noBound, noBound
	case p.gpsNoSBAS:
		return labels.GPSIntegrityKnown, hplRAIM, noBound
	}
	return labels.GPSIntegrityKnown | labels.GPSIntegritySBAS, hplSBAS, vplSBAS
}

// sampleMs is when the simulator sent the core data, or now.
func (s *Sensor) sampleMs() uint64 {
	if st, ok := s.p.Sim.(fs.SampleTimer); ok {
		if t := st.CoreSampleTime(); !t.IsZero() {
			return uint64(t.UnixMilli())
		}
	}
	return uint64(time.Now().UnixMilli())
}

func (s *Sensor) publish(port bus.Port) {
	h := s.p.Sim
	ci := h.GetCoreInstruments()
	// no position yet: the simulator has sent nothing, or the aircraft is
	// not loaded
	valid := !(ci.Latitude == 0 && ci.Longitude == 0)
	st := bus.Normal
	if !valid {
		st = bus.NoComputedData
	}
	ms := s.sampleMs()
	switch s.label {
	case labels.GPSPosition:
		fix := s.p.updateTrack(ci)
		gs, trk := s.p.Track()
		r := fsconv.ToGPSPosition(ci, gs, trk, fix)
		r.SampleMs = ms
		r.Integrity, r.HPLm, r.VPLm = s.p.gpsIntegrity()
		port.Publish(labels.GPSPosition, st, r.Append(nil))
	case labels.AirData:
		r := fsconv.ToAirData(ci, h.GetWeather())
		r.SampleMs = ms
		port.Publish(labels.AirData, st, r.Append(nil))
	case labels.Attitude:
		r := fsconv.ToAttitude(ci)
		r.SampleMs = ms
		port.Publish(labels.Attitude, st, r.Append(nil))
	}
}
