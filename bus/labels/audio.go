package labels

import "github.com/irai/fshub/bus/codec"

// Audio panel records: what an audio panel wants selected (AUDIO_CMD) and
// what the simulator has selected (AUDIO).

// Audio sources a pilot can listen to, as bits of AudioCmdRec.Listen and
// AudioRec.Listen. Never reuse a bit.
const (
	ListenCOM1 uint16 = 1 << 0
	ListenCOM2 uint16 = 1 << 1
	ListenCOM3 uint16 = 1 << 2
	ListenNAV1 uint16 = 1 << 3
	ListenNAV2 uint16 = 1 << 4
	ListenDME  uint16 = 1 << 5
	ListenADF1 uint16 = 1 << 6
	ListenADF2 uint16 = 1 << 7
	ListenMKR  uint16 = 1 << 8 // marker beacon tones
)

// Switches of an audio panel, as bits of AudioCmdRec.Switches. Never reuse
// a bit.
const (
	AudioOff      uint8 = 1 << 0 // the unit is switched off: the pilot is wired to COM 1
	AudioSensHigh uint8 = 1 << 1 // marker receiver at high sensitivity
	AudioSplit    uint8 = 1 << 2 // split COM: pilot on COM 1, copilot on COM 2
	AudioSpeaker  uint8 = 1 << 3 // cabin speaker
	AudioPA       uint8 = 1 << 4 // passenger address
)

// Intercom isolation modes (AudioCmdRec.ICS).
const (
	ICSAll   uint8 = 0
	ICSPilot uint8 = 1
	ICSCrew  uint8 = 2
)

// AudioCmdRec is AUDIO_CMD. Mic is the COM radio the pilot talks on (1 to
// 3, 0 not known). Listen is what was selected with the audio keys; the MIC
// radio is always heard and need not be in it. Mutes counts the presses
// that mute a marker tone, so a repeated or lost frame never mutes twice.
type AudioCmdRec struct {
	Mic      uint8
	Listen   uint16
	Mutes    uint8
	ICS      uint8
	Switches uint8
	Ver      SysVersion
	Flags    uint8
}

func (v AudioCmdRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U8(v.Mic)
	w.U16(v.Listen)
	w.U8(v.Mutes)
	w.U8(v.ICS)
	w.U8(v.Switches)
	v.Ver.append(&w, v.Flags)
	return w.B
}

func DecodeAudioCmd(b []byte) (v AudioCmdRec) {
	r := codec.NewReader(b)
	v.Mic = r.U8()
	v.Listen = r.U16()
	v.Mutes, v.ICS, v.Switches = r.U8(), r.U8(), r.U8()
	v.Ver, v.Flags = readSysVersion(&r)
	return v
}

// States of the simulator's audio panel and marker receiver, as bits of
// AudioRec.State. Never reuse a bit.
const (
	AudioStateSensKnown    uint8 = 1 << 0 // the simulator reports the sensitivity
	AudioStateSensHigh     uint8 = 1 << 1
	AudioStateOuter        uint8 = 1 << 2 // over the outer marker
	AudioStateMiddle       uint8 = 1 << 3
	AudioStateInner        uint8 = 1 << 4 // inner or airway marker
	AudioStateMuted        uint8 = 1 << 5 // the marker tone is muted until the signal ends
	AudioStateTransmitting uint8 = 1 << 6 // the pilot's microphone is keyed
)

// AudioRec is AUDIO: what the simulator has. Mic is 0 when the simulator
// does not say. Known says which Listen bits the simulator reports; a
// panel keeps its own setting for the others.
type AudioRec struct {
	Mic    uint8
	Listen uint16
	Known  uint16
	State  uint8
}

func (v AudioRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U8(v.Mic)
	w.U16(v.Listen)
	w.U16(v.Known)
	w.U8(v.State)
	return w.B
}

func DecodeAudio(b []byte) (v AudioRec) {
	r := codec.NewReader(b)
	v.Mic = r.U8()
	v.Listen, v.Known = r.U16(), r.U16()
	v.State = r.U8()
	return v
}
