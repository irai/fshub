package avsys

import (
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
)

// Audio is the state of the audio panel: the radio the pilot talks on and
// the receivers the pilot hears. What the pilot hears is Listen plus the MIC
// radio, which is always heard (Heard). The two are kept apart so that a
// radio added with its audio key stays on when the MIC moves to it and away
// again (GMA 340 PG 4).
//
// The intercom, speaker, passenger address and split settings have no
// counterpart in the simulators. They are in the state so that two audio
// panels show the same lights.
type Audio struct {
	Mic      int    // COM radio to talk on, 1 to 3; 0 not known yet
	Listen   uint16 // labels.Listen* bits selected with the audio keys
	Mutes    uint8  // presses that mute a marker tone; never read back
	ICS      uint8  // labels.ICS*
	Off      bool   // switched off: the pilot is wired to COM 1 (PG 4)
	SensHigh bool   // marker receiver sensitivity
	Split    bool
	Speaker  bool
	PA       bool

	// of a read-back only: what the simulator reports (Merge)
	known     uint16
	sensKnown bool
}

// Audio fields: the low 16 bits are the Listen bits themselves.
const (
	AudioMic uint32 = 1 << (16 + iota)
	AudioMutes
	AudioICS
	AudioPower
	AudioSens
	AudioSplit
	AudioSpeaker
	AudioPA
)

// listenCOM are the COM radios' Listen bits.
const listenCOM = labels.ListenCOM1 | labels.ListenCOM2 | labels.ListenCOM3

// ComBit is COM n's Listen bit, 0 for no such radio.
func ComBit(n int) uint16 {
	switch n {
	case 1:
		return labels.ListenCOM1
	case 2:
		return labels.ListenCOM2
	case 3:
		return labels.ListenCOM3
	}
	return 0
}

// Transmitter is the COM radio the pilot talks on: COM 1 when the unit is
// off, or before anything is known.
func (a Audio) Transmitter() int {
	if a.Off || a.Mic == 0 {
		return 1
	}
	return a.Mic
}

// Heard is what the pilot hears: the selected receivers and the MIC radio,
// or COM 1 alone when the unit is off.
func (a Audio) Heard() uint16 {
	if a.Off {
		return labels.ListenCOM1
	}
	return a.Listen | ComBit(a.Transmitter())
}

// SelectMic moves the MIC to COM n. That ends split COM, which has the
// pilot on COM 1 and the copilot on COM 2.
func (a Audio) SelectMic(n int) Audio {
	a.Mic, a.Split = n, false
	return a
}

// Diff implements State. A change that moves others in the simulator holds
// those too: a new MIC radio changes which COM radios are heard, and power
// changes everything.
func (a Audio) Diff(o Audio) (m uint32) {
	if a.Off != o.Off {
		return ^uint32(0)
	}
	m = uint32(a.Listen ^ o.Listen)
	if a.Mic != o.Mic {
		m |= AudioMic | uint32(listenCOM)
	}
	if a.Mutes != o.Mutes {
		m |= AudioMutes
	}
	if a.ICS != o.ICS {
		m |= AudioICS
	}
	if a.SensHigh != o.SensHigh {
		m |= AudioSens
	}
	if a.Split != o.Split {
		m |= AudioSplit
	}
	if a.Speaker != o.Speaker {
		m |= AudioSpeaker
	}
	if a.PA != o.PA {
		m |= AudioPA
	}
	return m
}

// Merge implements State.
//
//   - While the unit is off the simulator has COM 1 alone, which is not what
//     the pilot had selected: nothing is taken.
//   - The simulator hears its MIC radio whether or not its audio key was
//     pressed, so that radio's Listen bit says nothing and is not taken.
//     Neither is that of this unit's own MIC radio.
//   - COM 3 is no radio of the simulators (the actuator leaves them on the
//     radio they had), so a MIC on COM 3 stays.
func (a Audio) Merge(rb Audio, hold uint32) Audio {
	if a.Off {
		return a
	}
	skip := uint16(hold) | ComBit(a.Mic) | ComBit(rb.Mic) | ^rb.known
	a.Listen = a.Listen&skip | rb.Listen&^skip
	if hold&AudioMic == 0 && rb.Mic != 0 && rb.Mic != a.Mic && a.Mic != 3 {
		a = a.SelectMic(rb.Mic)
	}
	if hold&AudioSens == 0 && rb.sensKnown {
		a.SensHigh = rb.SensHigh
	}
	return a
}

func encodeAudio(a Audio, v Version, primary bool) []byte {
	r := labels.AudioCmdRec{Mic: uint8(a.Mic), Listen: a.Listen, Mutes: a.Mutes, ICS: a.ICS, Ver: sysVersion(v), Flags: flags(primary)}
	for _, s := range []struct {
		on  bool
		bit uint8
	}{{a.Off, labels.AudioOff}, {a.SensHigh, labels.AudioSensHigh}, {a.Split, labels.AudioSplit}, {a.Speaker, labels.AudioSpeaker}, {a.PA, labels.AudioPA}} {
		if s.on {
			r.Switches |= s.bit
		}
	}
	return r.Append(nil)
}

// DecodeAudio reads AUDIO_CMD.
func DecodeAudio(b []byte) (Audio, Version) {
	r := labels.DecodeAudioCmd(b)
	on := func(bit uint8) bool { return r.Switches&bit != 0 }
	return Audio{Mic: int(r.Mic), Listen: r.Listen, Mutes: r.Mutes, ICS: r.ICS, Off: on(labels.AudioOff), SensHigh: on(labels.AudioSensHigh),
		Split: on(labels.AudioSplit), Speaker: on(labels.AudioSpeaker), PA: on(labels.AudioPA)}, versionOf(r.Ver)
}

// AudioReadback is the simulator's audio panel (AUDIO). The simulators have
// one.
func AudioReadback(port bus.Port, n int) (Audio, bool) {
	rec, ok := readback(port, labels.Audio)
	if !ok || n != 1 {
		return Audio{}, false
	}
	r := labels.DecodeAudio(rec)
	return Audio{Mic: int(r.Mic), Listen: r.Listen, SensHigh: r.State&labels.AudioStateSensHigh != 0,
		known: r.Known, sensKnown: r.State&labels.AudioStateSensKnown != 0}, true
}

// NewAudioUnit makes a unit of the audio panel's system.
func NewAudioUnit() *Unit[Audio] {
	return &Unit[Audio]{fn: AUDIO, encode: encodeAudio, decode: DecodeAudio, readback: AudioReadback}
}

// Audio returns the audio panel as the panel's system has it. ok is false
// when the panel has no audio unit. Unlike the radios, the state is this
// unit's own even when the gateway runs no audio system: the panel then
// still works its lights, and shares them.
func (c *Controls) Audio() (Audio, bool) {
	if c.audio == nil {
		return Audio{}, false
	}
	return c.audio.State(), true
}

// EditAudio makes a pilot's change to the audio panel. It reports whether
// the state changed.
func (c *Controls) EditAudio(f func(Audio) Audio) bool {
	return c.audio != nil && c.audio.Edit(f)
}
