package demo

import "github.com/irai/fshub/fs"

// The demo aircraft's audio panel, in memory: it makes no sound. It starts
// on COM 1. There are no marker beacons on its route; SetMarkers puts the
// aircraft over one, for tests.

var _ fs.AudioPanel = (*Sim)(nil)

// demoAudio is the audio panel at the start. It has no COM 3.
var demoAudio = fs.AudioState{Transmitter: 1, Listen: fs.AudioCOM1, SensKnown: true,
	Known: fs.AudioCOM1 | fs.AudioCOM2 | fs.AudioNAV1 | fs.AudioNAV2 | fs.AudioDME | fs.AudioADF1 | fs.AudioADF2 | fs.AudioMarker}

// Audio implements fs.AudioPanel.
func (s *Sim) Audio() (fs.AudioState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.audio, true
}

// SetTransmitter implements fs.AudioPanel.
func (s *Sim) SetTransmitter(com int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if com == 1 || com == 2 {
		s.audio.Transmitter = com
	}
	return nil
}

// SetListen implements fs.AudioPanel.
func (s *Sim) SetListen(src fs.AudioSource, on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audio.Listen &^= src
	if on {
		s.audio.Listen |= src & s.audio.Known
	}
	return nil
}

// SetMarkerSens implements fs.AudioPanel.
func (s *Sim) SetMarkerSens(high bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audio.SensHigh = high
	return nil
}

// SetMarkers sets which marker beacons the aircraft is over.
func (s *Sim) SetMarkers(outer, middle, inner bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audio.Outer, s.audio.Middle, s.audio.Inner = outer, middle, inner
}

// comAt is the COM radio of a simulator variable's index; 0 is the radio
// the pilot talks on.
func (s *Sim) comAt(index uint32) *demoRadio {
	if index == 0 {
		index = uint32(s.audio.Transmitter)
	}
	return radioAt(&s.com, index)
}
