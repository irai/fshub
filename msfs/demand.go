package msfs

import (
	"log/slog"
	"sync"
	"time"

	"github.com/irai/fshub/simconnect"
)

// Demand: each data group is one SimConnect request on the user aircraft.
// The sim panel tells the handler how often each group is wanted
// (fs.DemandSetter), from what panels on the bus use. Re-issuing
// RequestDataOnSimObject with the same request id changes the request in
// place, so a group's rate follows demand with no new request.

// frameHz is the visual frame rate assumed when turning a rate into a
// frame interval. MSFS runs at 30 to 60 frames a second; at 30 a group
// simply arrives at half the rate asked for.
const frameHz = 60

type demandState struct {
	mu      sync.Mutex
	set     [numGroups]bool    // false: the default below
	hz      [numGroups]float64 // wanted rate, when set
	rid     [numGroups]uint32  // request id, once started
	started bool
}

// defaults are the rates used before the sim panel says otherwise: what
// fshub asked for before demand existed.
var defaults = [numGroups]struct{ period, interval uint32 }{
	groupCore:       {simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, 4},
	groupAircraft:   {simconnect.SIMOBJECT_PERIOD_SECOND, 0},
	groupEngine:     {simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, 4},
	groupRadio:      {simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, 8},
	groupAutopilot:  {simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, 8},
	groupGear:       {simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, 8},
	groupWeather:    {simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, 8},
	groupNavigation: {simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, 4},
	groupFlightPlan: {simconnect.SIMOBJECT_PERIOD_SECOND, 0},
	groupGPSLeg:     {simconnect.SIMOBJECT_PERIOD_SECOND, 0},
	groupAudio:      {simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, 8},
}

// periodFor turns a wanted rate into a SimConnect period and interval
// (the number of periods skipped between updates).
func periodFor(hz float64) (period, interval uint32) {
	switch {
	case hz <= 0:
		return simconnect.SIMOBJECT_PERIOD_NEVER, 0
	case hz <= 1:
		return simconnect.SIMOBJECT_PERIOD_SECOND, 0
	}
	n := int(frameHz/hz + 0.5)
	if n < 1 {
		n = 1
	}
	return simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, uint32(n - 1)
}

// defineFor is the data definition of a group (traffic has none here: it is
// asked for by type, in traffic.go).
func (s *FS2020) defineFor(g int) uint32 {
	switch g {
	case groupCore:
		return s.coreInstrumentsVarsId
	case groupAircraft:
		return s.aircraftVarsID
	case groupEngine:
		return s.engineVarsID
	case groupRadio:
		return s.radioVarsID
	case groupAutopilot:
		return s.autopilotVarsID
	case groupGear:
		return s.landingGearVarsID
	case groupWeather:
		return s.weatherVarsID
	case groupNavigation:
		return s.navigationVarsID
	case groupFlightPlan:
		return s.flightPlanVarsID
	case groupGPSLeg:
		return s.gpsLegVarsID
	case groupAudio:
		return s.audio.varsID
	}
	return 0
}

// startDemand makes the first request for every group (ListenAndServe).
func (s *FS2020) startDemand() {
	d := &s.demand
	d.mu.Lock()
	defer d.mu.Unlock()
	for g := 0; g < numGroups; g++ {
		if g == groupTraffic {
			continue
		}
		d.rid[g] = s.simConnect.NewRequestID()
		s.requestLocked(g)
	}
	d.started = true
}

// requestLocked (re)issues a group's request at its current rate.
func (s *FS2020) requestLocked(g int) {
	d := &s.demand
	period, interval := defaults[g].period, defaults[g].interval
	if d.set[g] {
		period, interval = periodFor(d.hz[g])
	}
	if err := s.simConnect.RequestDataOnSimObject(d.rid[g], s.defineFor(g), simconnect.OBJECT_ID_USER, period,
		simconnect.DATA_REQUEST_FLAG_CHANGED, 0, interval, 0); err != nil {
		slog.Error("msfs: data request", "group", groupNames[g], "error", err)
	}
}

// SetDemand implements fs.DemandSetter.
func (s *FS2020) SetDemand(group string, hz float64) {
	g := -1
	for i, n := range groupNames {
		if n == group {
			g = i
		}
	}
	if g < 0 {
		return
	}
	if g == groupTraffic {
		s.traffic.off.Store(hz <= 0)
		return
	}
	d := &s.demand
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.set[g] && d.hz[g] == hz {
		return
	}
	d.set[g], d.hz[g] = true, hz
	if d.started {
		slog.Debug("msfs: data group rate", "group", group, "hz", hz)
		s.requestLocked(g)
	}
}

// Changes implements fs.ChangeCounter.
func (s *FS2020) Changes() uint64 { return s.changes.Load() }

// AircraftTitle implements fs.AircraftTitler.
func (s *FS2020) AircraftTitle() string {
	t, _ := s.aircraftTitle.Load().(string)
	return t
}

// CoreSampleTime implements fs.SampleTimer.
func (s *FS2020) CoreSampleTime() time.Time {
	if ms := s.coreAt.Load(); ms != 0 {
		return time.UnixMilli(ms)
	}
	return time.Time{}
}
