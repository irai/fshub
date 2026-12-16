package xplane

import (
	"errors"
	"testing"

	"github.com/irai/fshub/fs"
)

func TestAudioValue(t *testing.T) {
	h := &XPlane12{com1Radio: xplaneRadio{Name: "COM1"}, com2Radio: xplaneRadio{Name: "COM2"}}
	h.ActiveRadio = h.com1Radio
	if _, ok := h.Audio(); ok {
		t.Fatal("an audio panel before anything was read")
	}
	if h.audioValue(varOnGround.id, 1) {
		t.Fatal("the on-ground dataref was taken as an audio one")
	}
	for _, v := range []struct {
		ref   dataRef
		value float32
	}{{varAudioCom, xpAudioCom2}, {varMarkerSens, 0}, {varMarkerMid, 1}, {varListen[0].ref, 1}, {varListen[1].ref, 0}, {varListen[7].ref, 1}} {
		if !h.audioValue(v.ref.id, v.value) {
			t.Fatalf("%s not taken", v.ref.name)
		}
	}
	a, ok := h.Audio()
	want := fs.AudioState{Transmitter: 2, Listen: fs.AudioCOM1 | fs.AudioMarker, Known: fs.AudioCOM1 | fs.AudioCOM2 | fs.AudioMarker,
		SensKnown: true, SensHigh: true, Middle: true}
	if !ok || a != want {
		t.Fatalf("got %+v, %v; want %+v", a, ok, want)
	}
	// the radio named in COM_NAV, and the one index 0 tunes, is the one
	// X-Plane transmits on
	if h.GetRadio().ComName != "COM2" || xplaneSelectComRadio(h, 0).Name != "COM2" {
		t.Fatalf("ComName %q, index 0 is %q; want COM2", h.GetRadio().ComName, xplaneSelectComRadio(h, 0).Name)
	}
	if err := h.SetTransmitter(1); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("set with no connection: %v", err)
	}
}

func TestAudioDemandGroup(t *testing.T) {
	for n := range audioRefs {
		if g := groupOf(n); g != fs.GroupAudio {
			t.Errorf("%s is in group %q", n, g)
		}
	}
}
