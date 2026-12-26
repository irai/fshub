// Package simtest has a fake simulator for tests of the sim panel and
// everything that talks to it over the bus.
package simtest

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/fs/facility"
)

// FakeSim is an fs.FlightSimulatorInterface with settable state and a
// record of the variables set.
type FakeSim struct {
	fs.FSEmpty
	mu   sync.Mutex
	CI   fs.CoreInstruments
	Nav  fs.Navigation
	AP   fs.Autopilot
	Rad  fs.Radio
	Aud  fs.AudioState // the audio panel (audio.go)
	Sets []string
	GPS  []fs.GPSOutput
	Leg  fs.GPSLeg // active leg of the sim's own GPS plan (fs.GPSLegReporter)
	// Targets are the other aircraft (fs.TrafficReporter); TrafficOK false
	// means no list, as when the simulator has not answered
	Targets   []fs.TrafficTarget
	TrafficOK bool
	// Airports answer AirportFacility (the simulator's navigation
	// database); an ident not in the map is not found.
	Airports map[string]*facility.Airport
	// Waypoints is the world waypoint list (facility.WaypointLister).
	Waypoints []facility.ListWaypoint
	// Navaids is the world navaid list (facility.NavaidLister).
	Navaids []facility.ListNavaid
	// Stats is what LinkStats reports (fs.LinkStatsReporter).
	Stats fs.LinkStats
	// Demand is the last rate set for each data group (fs.DemandSetter).
	Demand map[string]float64
	// Title is the aircraft title (fs.AircraftTitler).
	Title string
	// Systems is what AircraftSystems reports (fs.SystemsReporter); zero is
	// two COM, two NAV and one transponder.
	Systems fs.AircraftSystems
	// MSFSGPS makes the GPS behave as MSFS's does under fshub's override
	// (msfs/gpsout.go, msfs/flightplan.go): SetGPSOutput shows on the HSI
	// (Nav), and the sim's own leg can't be read while it is overridden.
	MSFSGPS bool
	// Overridden is whether the GPS is overridden now; Releases counts
	// ReleaseGPS calls.
	Overridden bool
	Releases   int
	stop       chan struct{}
	once       sync.Once
}

// New returns a fake parked near Sydney.
func New() *FakeSim {
	return &FakeSim{stop: make(chan struct{}),
		CI:  fs.CoreInstruments{Latitude: -33.9, Longitude: 151.0, IAS: 100, HeadingIndicator: 90, IndicatedAltitute: 3500, GPSAltitude: 3500},
		Rad: fs.Radio{ComName: "COM1", Com1ActiveFreq: "118.100", Com1StandbyFreq: "121.500", Transponder: "1200", TransponderState: fs.TransponderStateStby},
		Aud: fs.AudioState{Transmitter: 1, Listen: fs.AudioCOM1, SensKnown: true, Known: fs.AudioCOM1 | fs.AudioCOM2 | fs.AudioNAV1 | fs.AudioNAV2 |
			fs.AudioDME | fs.AudioADF1 | fs.AudioMarker},
	}
}

func (f *FakeSim) Name() string { return "FAKE" }

// Update changes state under the lock.
func (f *FakeSim) Update(fn func(f *FakeSim)) {
	f.mu.Lock()
	fn(f)
	f.mu.Unlock()
}

func (f *FakeSim) GetCoreInstruments() fs.CoreInstruments {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.CI
}

// LinkStats implements fs.LinkStatsReporter.
func (f *FakeSim) LinkStats() fs.LinkStats {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := f.Stats
	st.Groups = map[string]uint64{}
	for k, v := range f.Stats.Groups {
		st.Groups[k] = v
	}
	return st
}

// AircraftTitle implements fs.AircraftTitler.
func (f *FakeSim) AircraftTitle() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.Title
}

// AircraftSystems implements fs.SystemsReporter.
func (f *FakeSim) AircraftSystems() fs.AircraftSystems {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Systems == (fs.AircraftSystems{}) {
		return fs.AircraftSystems{COM: 2, NAV: 2, XPDR: 1}
	}
	return f.Systems
}

// SetDemand implements fs.DemandSetter.
func (f *FakeSim) SetDemand(group string, hz float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Demand == nil {
		f.Demand = map[string]float64{}
	}
	f.Demand[group] = hz
}

// DemandOf returns the rate last set for a group, and whether one was.
func (f *FakeSim) DemandOf(group string) (float64, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	hz, ok := f.Demand[group]
	return hz, ok
}

// GPSLeg implements fs.GPSLegReporter.
func (f *FakeSim) GPSLeg() fs.GPSLeg {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.MSFSGPS && f.Overridden {
		return fs.GPSLeg{Hidden: true} // as msfs GPSLeg: can't be read while overridden
	}
	return f.Leg
}

// Traffic implements fs.TrafficReporter.
func (f *FakeSim) Traffic() ([]fs.TrafficTarget, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fs.TrafficTarget(nil), f.Targets...), f.TrafficOK
}

// AirportFacility makes the fake a simnav.Source, as MSFS is.
func (f *FakeSim) AirportFacility(ident string, _ time.Duration) (*facility.Airport, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.Airports[ident]
	if a == nil {
		return nil, fmt.Errorf("%w: %s", facility.ErrNotFound, ident)
	}
	cp := *a
	return &cp, nil
}

// AllAirports is the world airport list (MSFS 2024): the Airports idents,
// in no particular order.
func (f *FakeSim) AllAirports(time.Duration) ([]facility.ListAirport, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []facility.ListAirport
	for id, a := range f.Airports {
		out = append(out, facility.ListAirport{Ident: id, Region: a.Region, Lat: a.Lat, Lon: a.Lon, ElevFt: a.ElevFt})
	}
	return out, nil
}

// AllWaypoints is the world waypoint list (MSFS 2024): Waypoints.
func (f *FakeSim) AllWaypoints(time.Duration) ([]facility.ListWaypoint, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]facility.ListWaypoint(nil), f.Waypoints...), nil
}

// AllNavaids is the world navaid list (MSFS 2024): Navaids.
func (f *FakeSim) AllNavaids(time.Duration) ([]facility.ListNavaid, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]facility.ListNavaid(nil), f.Navaids...), nil
}

// NavaidFacility implements simnav.Source: the fake has no navaids.
func (f *FakeSim) NavaidFacility(ident, _ string, _ time.Duration) (*facility.Navaid, error) {
	return nil, fmt.Errorf("%w: %s", facility.ErrNotFound, ident)
}

func (f *FakeSim) GetNavigation() fs.Navigation {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.Nav
}
func (f *FakeSim) GetAutopilot() fs.Autopilot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.AP
}
func (f *FakeSim) GetRadio() fs.Radio {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.Rad
}
func (f *FakeSim) record(s string) {
	f.mu.Lock()
	f.Sets = append(f.Sets, s)
	f.mu.Unlock()
}
func (f *FakeSim) FSSet(v fs.Variable, i uint32, val float32) error {
	f.record(fmt.Sprintf("set %s %d %v", v.Name, i, val))
	return nil
}
func (f *FakeSim) FSInc(v fs.Variable, i uint32, val float32) error {
	f.record(fmt.Sprintf("inc %s %d %v", v.Name, i, val))
	return nil
}
func (f *FakeSim) FSSetString(v fs.Variable, i uint32, val string) error {
	f.record(fmt.Sprintf("sets %s %d %s", v.Name, i, val))
	return nil
}

// SetGPSOutput and ReleaseGPS make the fake an fs.GPSDriver.
func (f *FakeSim) SetGPSOutput(o fs.GPSOutput) error {
	f.mu.Lock()
	f.GPS = append(f.GPS, o)
	if f.MSFSGPS {
		f.Overridden = true
		needle := 0.0
		if o.CDIScaleNM > 0 {
			needle = math.Max(-127, math.Min(127, -o.CrossTrackNM/o.CDIScaleNM*127))
		}
		f.Nav.Source, f.Nav.DesiredTrackMag, f.Nav.CdiNeedle, f.Nav.CdiValid = "GPS", o.DesiredTrackMag, int32(needle), o.Active
	}
	f.mu.Unlock()
	return nil
}

// ReleaseGPS implements fs.GPSDriver.
func (f *FakeSim) ReleaseGPS() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Releases++
	if f.MSFSGPS {
		f.Overridden = false
		f.Nav.CdiNeedle, f.Nav.CdiValid = 0, false
	}
	return nil
}

func (f *FakeSim) ListenAndServe() error { <-f.stop; return nil }
func (f *FakeSim) Close() error          { f.once.Do(func() { close(f.stop) }); return nil }

// SetsCopy returns the commands received so far.
func (f *FakeSim) SetsCopy() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.Sets...)
}
