// Package simtest has a fake simulator for tests of the sim panel and
// everything that talks to it over the bus.
package simtest

import (
	"fmt"
	"sync"

	"github.com/irai/fshub/fs"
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
	Sets []string
	GPS  []fs.GPSOutput
	Leg  fs.GPSLeg // active leg of the sim's own GPS plan (fs.GPSLegReporter)
	// Targets are the other aircraft (fs.TrafficReporter); TrafficOK false
	// means no list, as when the simulator has not answered
	Targets   []fs.TrafficTarget
	TrafficOK bool
	stop      chan struct{}
	once      sync.Once
}

// New returns a fake parked near Sydney.
func New() *FakeSim {
	return &FakeSim{stop: make(chan struct{}),
		CI:  fs.CoreInstruments{Latitude: -33.9, Longitude: 151.0, IAS: 100, HeadingIndicator: 90, IndicatedAltitute: 3500},
		Rad: fs.Radio{ComName: "COM1", Com1ActiveFreq: "118.100", Com1StandbyFreq: "121.500", Transponder: "1200", TransponderState: fs.TransponderStateStby},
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

// GPSLeg implements fs.GPSLegReporter.
func (f *FakeSim) GPSLeg() fs.GPSLeg {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.Leg
}

// Traffic implements fs.TrafficReporter.
func (f *FakeSim) Traffic() ([]fs.TrafficTarget, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fs.TrafficTarget(nil), f.Targets...), f.TrafficOK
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
	f.mu.Unlock()
	return nil
}
func (f *FakeSim) ReleaseGPS() error { return nil }

func (f *FakeSim) ListenAndServe() error { <-f.stop; return nil }
func (f *FakeSim) Close() error          { f.once.Do(func() { close(f.stop) }); return nil }

// SetsCopy returns the commands received so far.
func (f *FakeSim) SetsCopy() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.Sets...)
}

// GPSCopy returns the GPS outputs written so far.
func (f *FakeSim) GPSCopy() []fs.GPSOutput {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fs.GPSOutput(nil), f.GPS...)
}
