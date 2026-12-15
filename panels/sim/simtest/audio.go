package simtest

import (
	"fmt"

	"github.com/irai/fshub/fs"
)

// Audio implements fs.AudioPanel: the Aud field.
func (f *FakeSim) Audio() (fs.AudioState, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.Aud, true
}

// SetTransmitter implements fs.AudioPanel. Unlike the simulator variables,
// the fake takes audio panel changes, and records them ("audio mic 2").
func (f *FakeSim) SetTransmitter(com int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Aud.Transmitter = com
	f.Rad.ComName = fmt.Sprintf("COM%d", com)
	f.Sets = append(f.Sets, fmt.Sprintf("audio mic %d", com))
	return nil
}

var audioNames = map[fs.AudioSource]string{fs.AudioCOM1: "COM1", fs.AudioCOM2: "COM2", fs.AudioCOM3: "COM3", fs.AudioNAV1: "NAV1",
	fs.AudioNAV2: "NAV2", fs.AudioDME: "DME", fs.AudioADF1: "ADF1", fs.AudioADF2: "ADF2", fs.AudioMarker: "MKR"}

// SetListen implements fs.AudioPanel ("audio listen COM2 true").
func (f *FakeSim) SetListen(src fs.AudioSource, on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Aud.Listen &^= src
	if on {
		f.Aud.Listen |= src
	}
	f.Sets = append(f.Sets, fmt.Sprintf("audio listen %s %v", audioNames[src], on))
	return nil
}

// SetMarkerSens implements fs.AudioPanel ("audio sens true").
func (f *FakeSim) SetMarkerSens(high bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Aud.SensHigh = high
	f.Sets = append(f.Sets, fmt.Sprintf("audio sens %v", high))
	return nil
}
