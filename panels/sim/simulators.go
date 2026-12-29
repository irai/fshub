package sim

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/msfs"
	"github.com/irai/fshub/xplane"
)

// Simulators are the simulators fshub connects to, in the order it looks
// for them. Adding one takes its own package and a line here. The demo
// aircraft is not in the list: it is a simulator like these once connected,
// but it flies only when the pilot turns it on and none of these runs
// (Hooks.NewDemo).
var Simulators = []fs.Simulator{
	msfs.Simulator,
	xplane.Simulator,
}

func (h Hooks) simulators() []fs.Simulator {
	if h.Simulators != nil {
		return h.Simulators
	}
	return Simulators
}

// running returns the first simulator that runs on this host and its state,
// or fs.SimNotRunning.
func (h Hooks) running(ctx context.Context) (fs.Simulator, fs.SimState) {
	for _, s := range h.simulators() {
		if st := s.State(ctx); st != fs.SimNotRunning {
			return s, st
		}
	}
	return fs.Simulator{}, fs.SimNotRunning
}

// connectReal connects to the first simulator that is ready. It returns nil
// and no error when none runs on this host, and an error when one runs but
// can't be connected yet.
func (h Hooks) connectReal(ctx context.Context) (fs.FlightSimulatorInterface, error) {
	var found, why string
	for _, s := range h.simulators() {
		st := s.State(ctx)
		if st == fs.SimNotRunning {
			continue
		}
		if h.RealFound != nil {
			h.RealFound(s.Title)
		}
		if st == fs.SimReady {
			c, err := s.Connect(ctx)
			if err == nil {
				return c, nil
			}
			slog.Debug("sim: connect", "sim", s.Title, "error", err)
			st = fs.SimNoAnswer
		}
		if found == "" {
			found, why = s.Title, waitCode(s, st)
		}
	}
	h.waiting(why)
	if found != "" {
		return nil, fmt.Errorf("sim: %s is running, but not connected", found)
	}
	return nil, nil
}

// waitStates are the states of a simulator that runs but is not connected,
// as they are sent to the other hosts. They never change meaning.
var waitStates = map[fs.SimState]string{fs.SimNoFlight: "flight", fs.SimNoAnswer: "answer"}

// waitCode is why s is not connected, for cockpit.HostState.SimWait:
// "xplane.flight".
func waitCode(s fs.Simulator, st fs.SimState) string { return s.ID + "." + waitStates[st] }

// ParseWait reads a cockpit.HostState.SimWait: the simulator that runs on
// that host and why it is not connected. ok is false for "" and for a value
// a newer fshub sent.
func ParseWait(code string) (s fs.Simulator, st fs.SimState, ok bool) {
	id, why, _ := strings.Cut(code, ".")
	for _, s := range Simulators {
		for st, name := range waitStates {
			if s.ID == id && name == why {
				return s, st, true
			}
		}
	}
	return fs.Simulator{}, fs.SimNotRunning, false
}

// RealSimRunning reports whether a simulator on this host can be connected.
// It opens no lasting connection.
func RealSimRunning() bool {
	for _, s := range Simulators {
		if s.State(context.Background()) == fs.SimReady {
			return true
		}
	}
	return false
}
