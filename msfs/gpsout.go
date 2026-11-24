package msfs

import (
	"encoding/binary"
	"errors"
	"log/slog"
	"math"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/simconnect"
)

var _ fs.GPSDriver = &FS2020{}

// External GPS output (fs.GPSDriver). MSFS SDK, Radio Navigation SimVars:
// "to correctly set those [GPS variables] that can be set, you should first
// use the SimVar GPS OVERRIDEN and set it to TRUE. If you don't set this
// SimVar, then any changes that are made to the other GPS variables will be
// overriden by the simulation GPS system moments after you set them."
// The docs do not mark which GPS variables are writable.
//
// Seen in MSFS 2024 (gns/checks/2026-11-22-sim-output.md): writes to these
// GPS variables ignore the definition's unit and store the number in the
// variable's native unit, so angles go out in radians and distances in
// metres.
var gpsOutputVars = []*simVar{
	{Name: "GPS OVERRIDDEN", Unit: "bool", DataType: simconnect.FLOAT64},
	{Name: "GPS IS ACTIVE WAY POINT", Unit: "bool", DataType: simconnect.FLOAT64},
	{Name: "GPS WP DESIRED TRACK", Unit: "radians", DataType: simconnect.FLOAT64},
	{Name: "GPS WP BEARING", Unit: "radians", DataType: simconnect.FLOAT64},
	{Name: "GPS WP DISTANCE", Unit: "meters", DataType: simconnect.FLOAT64},
	{Name: "GPS WP CROSS TRK", Unit: "meters", DataType: simconnect.FLOAT64},
	{Name: "GPS COURSE TO STEER", Unit: "radians", DataType: simconnect.FLOAT64},
	{Name: "GPS WP TRACK ANGLE ERROR", Unit: "radians", DataType: simconnect.FLOAT64},
}

const (
	degToRad = math.Pi / 180
	nmToM    = 1852
)

var gpsOverrideVar = &simVar{Name: "GPS OVERRIDDEN", Unit: "bool", DataType: simconnect.FLOAT64}

// setupGPSOutput registers the data definitions; called lazily on first use.
func (s *FS2020) setupGPSOutput() {
	if s.gpsOutVarsID != 0 {
		return
	}
	s.gpsOutVarsID = s.simConnect.NewDefineID()
	for _, e := range gpsOutputVars {
		s.simConnect.AddToDataDefinition(s.gpsOutVarsID, e.Name, e.Unit, e.DataType, 0, simconnect.UNUSED)
	}
	s.gpsOverrideVarID = s.simConnect.NewDefineID()
	s.simConnect.AddToDataDefinition(s.gpsOverrideVarID, gpsOverrideVar.Name, gpsOverrideVar.Unit, gpsOverrideVar.DataType, 0, simconnect.UNUSED)
}

// encodeGPSOutput packs o in gpsOutputVars order as little-endian float64s.
func encodeGPSOutput(o fs.GPSOutput) []byte {
	b2f := func(b bool) float64 {
		if b {
			return 1
		}
		return 0
	}
	vals := []float64{
		1, // GPS OVERRIDDEN
		b2f(o.Active),
		o.DesiredTrackMag * degToRad,
		o.BearingMag * degToRad,
		o.DistanceNM * nmToM,
		o.CrossTrackNM * nmToM,
		o.CourseToSteerMag * degToRad,
		o.TrackErrorDeg * degToRad,
	}
	buf := make([]byte, 8*len(vals))
	for i, v := range vals {
		binary.LittleEndian.PutUint64(buf[i*8:], math.Float64bits(v))
	}
	return buf
}

// SetGPSOutput overrides the simulator GPS with an external navigator's
// solution and makes the GPS drive NAV1 (HSI, autopilot NAV mode).
func (s *FS2020) SetGPSOutput(o fs.GPSOutput) error {
	if s.simConnect == nil {
		return ErrSimconnect
	}
	s.setupGPSOutput()
	if !s.gpsOverride {
		if err := s.transmitClientEvent(s.simEvents["GPS_DRIVES_NAV1"], 1); err != nil {
			return err
		}
		slog.Info("msfs: external GPS output on (GPS OVERRIDDEN)")
	}
	buf := encodeGPSOutput(o)
	if err := s.simConnect.SetDataOnSimObject(s.gpsOutVarsID, simconnect.OBJECT_ID_USER, 0, 1, uint32(len(buf)), buf); err != nil {
		s.txErrorCount++
		return errors.Join(ErrSimconnect, err)
	}
	s.gpsOverride = true
	s.gpsOverrideOn.Store(true)
	return nil
}

// ReleaseGPS clears GPS OVERRIDDEN so the simulator GPS resumes.
func (s *FS2020) ReleaseGPS() error {
	if s.simConnect == nil || !s.gpsOverride {
		return nil
	}
	s.setupGPSOutput()
	// MSFS 2024 often keeps reporting GPS OVERRIDDEN after it is cleared,
	// leaving the last values on the HSI: zero them first (no active
	// waypoint, centred needle), then clear the override.
	zero := encodeGPSOutput(fs.GPSOutput{})
	if err := s.simConnect.SetDataOnSimObject(s.gpsOutVarsID, simconnect.OBJECT_ID_USER, 0, 1, uint32(len(zero)), zero); err != nil {
		return errors.Join(ErrSimconnect, err)
	}
	buf := make([]byte, 8)
	if err := s.simConnect.SetDataOnSimObject(s.gpsOverrideVarID, simconnect.OBJECT_ID_USER, 0, 1, 8, buf); err != nil {
		return errors.Join(ErrSimconnect, err)
	}
	s.gpsOverride = false
	s.gpsOverrideOn.Store(false)
	slog.Info("msfs: external GPS output off")
	return nil
}
