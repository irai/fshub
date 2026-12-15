package sim

import (
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/avsys"
)

// The audio actuator sets the simulator's audio panel from the primary
// audio panel's AUDIO_CMD, by the rules of the other actuators
// (actuators.go): on a new version, the fields it changed, and of those what
// the simulator does not already have.
//
// Muting a marker tone is the one exception. The simulators have no mute
// that both share, so the actuator turns the marker sound off, and turns it
// on again when the signal ends (GMA 340 PG 8). That second write follows
// the signal, not a version. Meanwhile AUDIO goes on reporting the marker
// audio as selected, with the muted flag.

// markerEnd is how long no marker may be received before the signal has
// ended. markerBack is the longest the actuator waits for the simulator to
// show the marker sound on again.
const (
	markerEnd  = time.Second
	markerBack = 2 * time.Second
)

// actuatedAudio are the sources the actuator sets, COM radios first. COM 3
// is no radio of the simulators.
var actuatedAudio = []uint16{labels.ListenCOM1, labels.ListenCOM2, labels.ListenNAV1, labels.ListenNAV2,
	labels.ListenDME, labels.ListenADF1, labels.ListenADF2, labels.ListenMKR}

// audioActuator follows AUDIO n's primary.
type audioActuator struct {
	f        avsys.Follower[avsys.Audio]
	heard    time.Time // when a marker was last received, while muted
	restored time.Time // when the sound was turned on again, until the simulator shows it
	panel    *Panel
	system   int
}

// simAudio is the simulator's audio panel as a panel's state.
func simAudio(st fs.AudioState) avsys.Audio {
	return avsys.Audio{Mic: st.Transmitter, Listen: uint16(st.Listen), SensHigh: st.SensHigh}
}

// step takes the primary's latest change, and ends a mute when the marker
// signal has gone.
func (a *audioActuator) step(h fs.AudioPanel, port bus.Port, now time.Time) error {
	st, ok := h.Audio()
	if !ok {
		return nil
	}
	muted, on := a.panel.markerMuted.Load(), st.Listen&fs.AudioMarker != 0
	if muted {
		st.Listen |= fs.AudioMarker // selected, and off only until the signal ends
	}
	own := simAudio(st)
	if !a.f.Seen() {
		// the simulator does not report the count of mutes: the first
		// version seen is compared with itself there
		if src, ok := avsys.ActiveUnit(port, avsys.AUDIO, a.system); ok {
			if sig, ok := port.Latest(labels.AudioCmd, src); ok {
				cur, _ := avsys.DecodeAudio(sig.Rec)
				own.Mutes = cur.Mutes
			}
		}
	}
	if old, cur, ok := a.f.Next(port, avsys.AUDIO, a.system, now, avsys.DecodeAudio, own); ok {
		if err := setAudio(h, old, cur, st); err != nil {
			return err
		}
		marker := cur.Heard()&labels.ListenMKR != 0
		switch {
		case muted && !marker:
			a.muted(false) // deselected: setAudio left it off
			return nil
		case !muted && marker && cur.Mutes != old.Mutes && st.MarkerSignal():
			// the flag first, so AUDIO never shows the marker deselected
			a.muted(true)
			a.heard = now
			if err := h.SetListen(fs.AudioMarker, false); err != nil {
				a.muted(false)
				return err
			}
			return nil
		}
	}
	switch {
	case !muted:
	case !a.restored.IsZero():
		// AUDIO says muted until the simulator shows the sound on, or the
		// panels would take the marker as deselected
		if on || now.Sub(a.restored) > markerBack {
			a.muted(false)
		}
	case st.MarkerSignal():
		a.heard = now
	case now.Sub(a.heard) >= markerEnd:
		a.restored = now
		return h.SetListen(fs.AudioMarker, true)
	}
	return nil
}

func (a *audioActuator) muted(on bool) {
	a.restored = time.Time{}
	a.panel.markerMuted.Store(on)
}

// unmute turns a muted marker sound on again when the actuator stops, so a
// gateway that steps down does not leave it off.
func (a *audioActuator) unmute(h fs.AudioPanel) error {
	if !a.panel.markerMuted.Swap(false) {
		return nil
	}
	return h.SetListen(fs.AudioMarker, true)
}

// setAudio makes the simulator's audio panel (st) follow a change from old
// to cur. The transmitter goes first, because a simulator may change which
// COM radios are heard when it moves; after that both COM receivers are
// written, as st no longer says what they are.
func setAudio(h fs.AudioPanel, old, cur avsys.Audio, st fs.AudioState) error {
	mic, moved := cur.Transmitter(), false
	was, want := old.Heard(), cur.Heard()
	if mic == 3 {
		// the simulator keeps the radio it has, and hears it
		want |= avsys.ComBit(st.Transmitter)
	} else if mic != old.Transmitter() && mic != st.Transmitter {
		if err := h.SetTransmitter(mic); err != nil {
			return err
		}
		moved = true
	}
	for _, bit := range actuatedAudio {
		on := want&bit != 0
		write := was&bit != want&bit && (uint16(st.Known)&bit == 0 || uint16(st.Listen)&bit != want&bit)
		if moved && bit&(labels.ListenCOM1|labels.ListenCOM2) != 0 {
			write = true
		}
		if !write {
			continue
		}
		if err := h.SetListen(fs.AudioSource(bit), on); err != nil {
			return err
		}
	}
	if cur.SensHigh != old.SensHigh && (!st.SensKnown || cur.SensHigh != st.SensHigh) {
		return h.SetMarkerSens(cur.SensHigh)
	}
	return nil
}
