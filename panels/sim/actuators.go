package sim

import (
	"context"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/fsconv"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/avsys"
)

// Actuators set the aircraft's radios, transponder, audio panel and
// autopilot from the panels' command labels (COM_CMD, NAV_CMD, XPDR_CMD,
// AUDIO_CMD, AP_CMD). Like the
// servos and the coupler, each actuator multiplexes: every unit of a system
// sends what it wants, and the actuator takes the system's primary only
// (panels/avsys; the first unit in). The units of a system share their
// state, so a change made on any of them arrives in the primary's label.
//
// An actuator writes on a change, never continuously (rule 3 of the
// shared-state rules, panels/avsys shared.go). When the primary's version
// moves, it writes the fields that version changed, and of those only the
// ones the simulator does not already have. So a change made in the
// simulator's own cockpit is never fought: the units follow the read-back.
// A gateway that has just started compares the first version it sees with
// the simulator itself, so a change made while there was no gateway still
// arrives, and one the simulator already has is not written again.
type Actuators struct{}

// actuatorRate is how often the actuators look at the primaries' labels.
const actuatorRate = 100 * time.Millisecond

// Describe implements Extension.
func (Actuators) Describe(d *bus.Descriptor) {
	d.Subscribes = append(d.Subscribes, labels.ComCmd, labels.NavCmd, labels.XpdrCmd, labels.APCmd, labels.AudioCmd)
	d.Caps = append(d.Caps, "actuators")
}

// Run implements Extension.
func (Actuators) Run(ctx context.Context, p *Panel, port bus.Port) {
	port.Subscribe(labels.ComCmd, labels.NavCmd, labels.XpdrCmd, labels.APCmd, labels.AudioCmd)
	systems := aircraftSystems(p.Sim)
	radios := map[string]*avsys.Follower[avsys.Radio]{}
	xpdrs := map[string]*avsys.Follower[avsys.Xpdr]{}
	apcs := map[string]*avsys.Follower[avsys.APCtl]{}
	audio := &audioActuator{panel: p, system: 1}
	var lastErr time.Time
	report := func(err error) {
		if err != nil && time.Since(lastErr) > 10*time.Second {
			lastErr = time.Now()
			slog.Error("sim: actuators", "error", err)
		}
	}
	tk := time.NewTicker(actuatorRate)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			if h, ok := p.Sim.(fs.AudioPanel); ok {
				audio.unmute(h)
			}
			return
		case now := <-tk.C:
			for _, s := range systems {
				key := avsys.Key(s.Fn, s.N)
				switch s.Fn {
				case avsys.COM, avsys.NAV:
					f := radios[key]
					if f == nil {
						f = &avsys.Follower[avsys.Radio]{}
						radios[key] = f
					}
					sim, swap, set := simCom(p.Sim.GetRadio(), s.N), fs.ComRadioStandbySwap, fs.ComRadioStandbySet
					if s.Fn == avsys.NAV {
						sim, swap, set = simNav(p.Sim.GetRadio(), s.N), fs.NavRadioStandbySwap, fs.NavRadioStandbySet
					}
					if old, cur, ok := f.Next(port, s.Fn, s.N, now, avsys.DecodeRadio, sim); ok {
						report(setRadio(p.Sim, uint32(s.N), old, cur, sim, swap, set))
					}
				case avsys.XPDR:
					f := xpdrs[key]
					if f == nil {
						f = &avsys.Follower[avsys.Xpdr]{}
						xpdrs[key] = f
					}
					sim := simXpdr(p.Sim.GetRadio())
					// the simulator does not report the ident count: the
					// first version seen is compared with itself there
					if !f.Seen() {
						if src, ok := avsys.ActiveUnit(port, s.Fn, s.N); ok {
							if sig, ok := port.Latest(labels.XpdrCmd, src); ok {
								st, _ := avsys.DecodeXpdr(sig.Rec)
								sim.Ident = st.Ident
							}
						}
					}
					if old, cur, ok := f.Next(port, s.Fn, s.N, now, avsys.DecodeXpdr, sim); ok {
						report(setXpdr(p.Sim, uint32(s.N), old, cur, sim))
					}
				case avsys.APC:
					f := apcs[key]
					if f == nil {
						f = &avsys.Follower[avsys.APCtl]{}
						apcs[key] = f
					}
					sim := simAPC(p.Sim.GetAutopilot())
					if old, cur, ok := f.Next(port, s.Fn, s.N, now, avsys.DecodeAPCtl, sim); ok {
						// while a flight control system flies AP n, the
						// mode keys are its own (it takes them from the
						// same label): the aircraft's autopilot stays off
						_, afcs := avsys.ActiveAFCS(port, s.N)
						report(setAPC(p.Sim, old, cur, sim, !afcs))
					}
				case avsys.AUDIO:
					if h, ok := p.Sim.(fs.AudioPanel); ok {
						report(audio.step(h, port, now))
					}
				}
			}
		}
	}
}

// simCom is COM n as the simulator has it.
func simCom(r fs.Radio, n int) avsys.Radio {
	if n == 2 {
		return avsys.Radio{Active: avsys.ParseKHz(r.Com2ActiveFreq), Standby: avsys.ParseKHz(r.Com2StandbyFreq)}
	}
	return avsys.Radio{Active: avsys.ParseKHz(r.Com1ActiveFreq), Standby: avsys.ParseKHz(r.Com1StandbyFreq)}
}

// simNav is NAV n as the simulator has it.
func simNav(r fs.Radio, n int) avsys.Radio {
	if n == 2 {
		return avsys.Radio{Active: avsys.ParseKHz(r.Nav2ActiveFreq), Standby: avsys.ParseKHz(r.Nav2StandbyFreq)}
	}
	return avsys.Radio{Active: avsys.ParseKHz(r.Nav1ActiveFreq), Standby: avsys.ParseKHz(r.Nav1StandbyFreq)}
}

// simXpdr is the transponder as the simulator has it. An unreadable code
// is -1, which no panel asks for.
func simXpdr(r fs.Radio) avsys.Xpdr {
	code, err := strconv.Atoi(strings.TrimSpace(r.Transponder))
	if err != nil {
		code = -1
	}
	return avsys.Xpdr{Code: code, Mode: r.TransponderState}
}

// setXpdr makes the transponder follow a change from old to cur: the code
// and the mode when the change moved them and the simulator differs, and
// one ident for a change of the ident count.
func setXpdr(h fs.FlightSimulatorInterface, n uint32, old, cur, sim avsys.Xpdr) error {
	if cur.Code != old.Code && cur.Code != sim.Code {
		if err := h.FSSet(fs.Transponder, n, float32(cur.Code)); err != nil {
			return err
		}
	}
	if cur.Mode != old.Mode && cur.Mode != "" && cur.Mode != sim.Mode {
		if err := h.FSSetString(fs.TransponderState, n, cur.Mode); err != nil {
			return err
		}
	}
	if cur.Ident != old.Ident {
		return h.FSSet(fs.TransponderIdent, n, 1)
	}
	return nil
}

// simAPC is the aircraft's own autopilot as control state.
func simAPC(a fs.Autopilot) avsys.APCtl {
	r := fsconv.ToAPState(a)
	return avsys.APCtl{Modes: avsys.APStateModes(r), Heading: int(r.HeadingLock) % 360, Altitude: int(r.AltitudeTarget),
		VS: int(r.VerticalHoldLock), IAS: int(math.Round(float64(r.AirspeedTarget)))}
}

// apModeVars are the simulator variables of the autopilot's mode keys, the
// master first.
var apModeVars = []struct {
	bit uint16
	v   fs.Variable
}{
	{labels.APModeMaster, fs.AutopilotMaster}, {labels.APModeFD, fs.AutopilotFlightDir}, {labels.APModeHDG, fs.AutopilotHeadingHold},
	{labels.APModeNAV, fs.AutopilotNavHold}, {labels.APModeAPR, fs.AutopilotApproachHold}, {labels.APModeALT, fs.AutopilotAltitudeHold},
	{labels.APModeVS, fs.AutopilotVerticalSpeedHold}, {labels.APModeFLC, fs.AutopilotFLC},
}

// setAPC makes the aircraft follow a change of its autopilot controls from
// old to cur. A mode the change moved is written when the aircraft's
// autopilot (sim) does not already have it: the simulators' mode events are
// key presses, which toggle, so writing a mode the aircraft has would turn
// it off. With modes false only the references are written: the heading
// bug, the selected altitude, vertical speed and airspeed are the
// aircraft's whoever flies it.
func setAPC(h fs.FlightSimulatorInterface, old, cur, sim avsys.APCtl, modes bool) error {
	if modes {
		for _, m := range apModeVars {
			if (old.Modes^cur.Modes)&m.bit == 0 || (cur.Modes^sim.Modes)&m.bit == 0 {
				continue
			}
			v := float32(0)
			if cur.Modes&m.bit != 0 {
				v = 1
			}
			if err := h.FSSet(m.v, 0, v); err != nil {
				return err
			}
		}
	}
	for _, r := range []struct {
		old, cur, sim int
		v             fs.Variable
	}{
		{old.Heading, cur.Heading, sim.Heading, fs.InstrumentHeadingBug}, {old.Altitude, cur.Altitude, sim.Altitude, fs.AutopilotAltitude},
		{old.VS, cur.VS, sim.VS, fs.AutopilotVerticalSpeed}, {old.IAS, cur.IAS, sim.IAS, fs.AutopilotAirspeed},
	} {
		if r.cur == r.old || r.cur == r.sim {
			continue
		}
		if err := h.FSSet(r.v, 0, float32(r.cur)); err != nil {
			return err
		}
	}
	return nil
}

// sameKHz reports whether two frequencies are the same channel: the
// simulators round 8.33 kHz channels differently.
func sameKHz(a, b int) bool { return a-b < 5 && b-a < 5 }

// setRadio makes radio n in the simulator follow a change from old to cur:
// only the fields the change moved, and of those only what the simulator
// (sim) does not already have. The simulators set a standby frequency and
// swap, so a new active frequency goes in by way of the standby.
func setRadio(h fs.FlightSimulatorInterface, n uint32, old, cur, sim avsys.Radio, swap, set fs.Variable) error {
	standby := sim.Standby
	wantS := cur.Standby != old.Standby
	if cur.Active != old.Active && cur.Active != 0 && !sameKHz(cur.Active, sim.Active) {
		if !sameKHz(cur.Active, sim.Standby) {
			if err := h.FSSet(set, n, float32(cur.Active)); err != nil {
				return err
			}
		}
		if err := h.FSSet(swap, n, 1); err != nil {
			return err
		}
		standby, wantS = sim.Active, true
	}
	if wantS && cur.Standby != 0 && !sameKHz(cur.Standby, standby) {
		return h.FSSet(set, n, float32(cur.Standby))
	}
	return nil
}
