package fs

// AudioSource is a set of receivers a pilot can listen to.
type AudioSource uint16

// Audio sources. The bits are those of the bus label (bus/labels Listen*).
const (
	AudioCOM1 AudioSource = 1 << iota
	AudioCOM2
	AudioCOM3
	AudioNAV1
	AudioNAV2
	AudioDME
	AudioADF1
	AudioADF2
	AudioMarker // marker beacon tones
)

// AudioState is what the simulator's audio panel has selected and what its
// marker receiver hears.
type AudioState struct {
	Transmitter int         // the COM radio the pilot talks on: 1, 2, 3; 0 for none or not known
	Listen      AudioSource // what the pilot hears
	Known       AudioSource // the sources the simulator reports
	SensKnown   bool        // the simulator reports the marker sensitivity
	SensHigh    bool
	Outer       bool // over the outer marker
	Middle      bool
	Inner       bool // inner or airway marker
	// Transmitting: the pilot's microphone is keyed. False where the
	// simulator does not report it.
	Transmitting bool
}

// MarkerSignal reports whether any marker beacon is received.
func (a AudioState) MarkerSignal() bool { return a.Outer || a.Middle || a.Inner }

// AudioPanel is implemented by simulator handlers that can set the
// simulator's audio panel: which radio the pilot talks on and which
// receivers are heard. The simulator makes the sound.
type AudioPanel interface {
	// Audio returns the simulator's audio panel; ok is false until it has
	// been read.
	Audio() (a AudioState, ok bool)
	// SetTransmitter selects the COM radio to talk on, 1 or 2.
	SetTransmitter(com int) error
	// SetListen turns one source on or off.
	SetListen(src AudioSource, on bool) error
	// SetMarkerSens sets the marker receiver's sensitivity.
	SetMarkerSens(high bool) error
}
