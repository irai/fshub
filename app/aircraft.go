package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/msfs"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/sim"
)

// inputEventLister is the simulator connection that can list the user
// aircraft's input events (MSFS 2024).
type inputEventLister interface {
	InputEvents(timeout time.Duration) ([]msfs.InputEvent, error)
}

// gatewaySim returns the simulator connection of this instance's sim panel,
// if this instance is the gateway.
func (a *App) gatewaySim() (fs.FlightSimulatorInterface, bool) {
	p, _, ok := a.Instance.Panel(bus.SimPanelKey)
	if !ok {
		return nil, false
	}
	sp, ok := p.(*sim.Panel)
	if !ok || sp.Sim == nil {
		return nil, false
	}
	return sp.Sim, true
}

func aircraftTitle(s fs.FlightSimulatorInterface) string {
	if t, ok := s.(fs.AircraftTitler); ok {
		return t.AircraftTitle()
	}
	return ""
}

// profileInUse is the aircraft profile the sim panel publishes in SYS_STATE.
func (a *App) profileInUse() string {
	if s, ok := a.Instance.Latest(labels.SysState, 0); ok {
		return labels.DecodeSysState(s.Rec).Profile
	}
	return ""
}

// aircraftSettings names the aircraft and its profile on the gateway, and
// saves the list of its input events, which is what someone writing a
// profile for it needs. Panels never see these names: they use neutral
// system names, and the profile maps them (panels/sim/aircraft).
func (a *App) aircraftSettings() []cockpit.Section {
	s, ok := a.gatewaySim()
	if !ok {
		return nil
	}
	sec := cockpit.Section{Title: "Aircraft profile",
		Note: "Panels switch lights, pumps and other systems by neutral name, and the aircraft profile says how this aircraft does it."}
	if t := aircraftTitle(s); t != "" {
		sec.Items = append(sec.Items, cockpit.Setting{Title: "Aircraft", Value: t})
	}
	if p := a.profileInUse(); p != "" {
		sec.Items = append(sec.Items, cockpit.Setting{Title: "Profile", Value: p})
	}
	sec.Items = append(sec.Items, cockpit.Setting{Title: "Profile files", Value: aircraftDir()})
	if _, ok := s.(inputEventLister); ok {
		sec.Items = append(sec.Items, cockpit.Setting{ID: setInputEvents, Kind: cockpit.KindAction, Title: "Write your own profile",
			Note: "Saves a guide with this aircraft's input events next to the profile files.", Button: "Save the guide"})
	}
	return []cockpit.Section{sec}
}

// aircraftDir is the folder of the user's aircraft profiles.
func aircraftDir() string { return filepath.Join(ConfigDir(), "aircraft") }

// inputEventsTimeout is less than cmdTimeout, so another host hears the
// answer.
const inputEventsTimeout = 3 * time.Second

// saveInputEvents writes the guide to writing a profile for the loaded
// aircraft, with its input events, and says where it is.
func (a *App) saveInputEvents() (string, error) {
	s, ok := a.gatewaySim()
	if !ok {
		return "", errors.New("this host is not connected to a simulator")
	}
	l, ok := s.(inputEventLister)
	if !ok {
		return "", errors.New(s.Name() + " has no input events")
	}
	events, err := l.InputEvents(inputEventsTimeout)
	if err != nil {
		return "", fmt.Errorf("the simulator did not list the input events (they need MSFS 2024 and an aircraft loaded): %w", err)
	}
	if err := os.MkdirAll(aircraftDir(), 0o755); err != nil {
		return "", fmt.Errorf("fshub: aircraft guide: %w", err)
	}
	file := filepath.Join(aircraftDir(), "input-events.txt")
	if err := os.WriteFile(file, []byte(profileGuide(aircraftTitle(s), events)), 0o644); err != nil {
		return "", fmt.Errorf("fshub: aircraft guide: %w", err)
	}
	return "Saved " + file, nil
}

// profileGuide is how to write an aircraft profile, with the aircraft's
// input events (B: events) and the neutral system names.
func profileGuide(title string, events []msfs.InputEvent) string {
	var b strings.Builder
	fmt.Fprintf(&b, `Writing an aircraft profile for fshub
=====================================

Aircraft: %s

A profile is a JSON file in this folder. Its entries replace the built-in
Generic profile's for the aircraft whose title contains a word of "match".
Bind each system by its neutral name (below). In "write", {v} is the value
asked for. Check each binding in the simulator before relying on it: a name
the aircraft does not have does nothing and reports no error.

{
  "name": "my aircraft",
  "match": ["%s"],
  "systems": {
    "LIGHT_LANDING": {"msfs": {
      "read": "(B:LIGHTING_LANDING_LIGHTS)",
      "write": "{v} (>B:LIGHTING_LANDING_LIGHTS_Set)"}}
  }
}

Input event code: (B:NAME) reads, {v} (>B:NAME_Set) sets, and
(>B:NAME_Toggle), (>B:NAME_Inc) and (>B:NAME_Dec) act. Sim variables (A:),
key events (K:), local variables (L:) and panel events (H:) work too.

Neutral systems
---------------
`, title, firstWord(title))
	for _, n := range labels.SysNames {
		fmt.Fprintln(&b, n.Name)
	}
	fmt.Fprintf(&b, "\nInput events (%d)\n-----------------\n", len(events))
	for _, e := range events {
		kind := "number"
		if e.String {
			kind = "string"
		}
		fmt.Fprintln(&b, strings.TrimSpace(e.Name+"  "+kind+"  "+e.Params))
	}
	return b.String()
}

// firstWord is the first word of an aircraft title, for the example match.
func firstWord(title string) string {
	for i, c := range title {
		if c == ' ' {
			return title[:i]
		}
	}
	if title == "" {
		return "Dakota"
	}
	return title
}
