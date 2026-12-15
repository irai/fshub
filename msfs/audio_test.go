package msfs

import (
	"encoding/binary"
	"testing"
	"time"

	"github.com/irai/fshub/fs"
)

func audioBlock(v ...uint32) []byte {
	var b []byte
	for _, x := range v {
		b = binary.LittleEndian.AppendUint32(b, x)
	}
	return b
}

func TestVarsToAudio(t *testing.T) {
	a, ok := varsToAudio(audioBlock(1, 1, 1, 0, 1, 0, 1, 2, 1, 1))
	want := fs.AudioState{Transmitter: 2, Listen: fs.AudioCOM1 | fs.AudioCOM2 | fs.AudioNAV2 | fs.AudioMarker, Known: audioKnown,
		SensKnown: true, SensHigh: true, Middle: true, Transmitting: true}
	if !ok || a != want {
		t.Fatalf("got %+v, %v; want %+v", a, ok, want)
	}
	if a, ok := varsToAudio(audioBlock(4, 0, 0, 0, 0, 0, 0, 0, 0, 0)); !ok || a.Transmitter != 0 {
		t.Fatalf("no transmitter selected: %+v, %v", a, ok)
	}
	// a variable MSFS does not know leaves the block short: not used
	if _, ok := varsToAudio(audioBlock(0, 1, 1)); ok {
		t.Fatal("a short block was read")
	}
}

// The radio named in COM_NAV, and the one a command with index 0 tunes, is
// the one the simulator transmits on.
func TestAudioDataSelectsTheComRadio(t *testing.T) {
	s := &FS2020{radioCom1: msfs2020Radio{Name: "COM1"}, radioCom2: msfs2020Radio{Name: "COM2"}}
	s.audioData(audioBlock(1, 0, 1, 0, 0, 0, 0, 0, 0, 0))
	if s.radioComSelected.Name != "COM2" || s.GetRadio().ComName != "COM2" {
		t.Fatalf("selected %q, ComName %q; want COM2", s.radioComSelected.Name, s.GetRadio().ComName)
	}
}

// The marker sound has only a toggle: it is sent when the state must
// change, and not again while the read-back still shows the old state.
func TestToggleMarker(t *testing.T) {
	var a audioState
	t0 := time.Now()
	if a.toggleMarker(false, false, t0) {
		t.Error("toggled with the sound already off")
	}
	if !a.toggleMarker(false, true, t0) {
		t.Error("not toggled on")
	}
	if a.toggleMarker(false, true, t0.Add(100*time.Millisecond)) {
		t.Error("toggled twice while the read-back was late")
	}
	if !a.toggleMarker(false, false, t0.Add(200*time.Millisecond)) {
		t.Error("not toggled off again while the read-back was late")
	}
	if a.toggleMarker(false, false, t0.Add(5*time.Second)) {
		t.Error("toggled with the read-back right")
	}
}
