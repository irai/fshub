package msfs

import (
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/simconnect"
)

// The audio panel (fs.AudioPanel), through the SDK's radio navigation
// events and variables.
//
// The variables are a data group of their own, so that a name this version
// of MSFS does not know can't shift the fields of another group. The block
// then comes short and is not used.
//
// None of this has been tried against a running simulator yet. Points to
// check: MARKER_SOUND_TOGGLE is used because the SDK lists MARKER_SOUND_SET
// as unused; MARKER_BEACON_SENSITIVITY_HIGH has no description, and may set
// or toggle, so it is sent only when the sensitivity must change; no
// variable for DME sound was found, so DME is not read back.

var _ fs.AudioPanel = &FS2020{}

// audioVars are the audio panel's variables, all INT32 (varsToAudio).
var audioVars = []*simVar{
	{Name: "PILOT TRANSMITTER TYPE", Unit: "number", DataType: simconnect.INT32}, // 0 = COM1, 1 = COM2, 2 = COM3, 3 = telephone, 4 = none
	{Name: "COM RECEIVE:1", Unit: "bool", DataType: simconnect.INT32},
	{Name: "COM RECEIVE:2", Unit: "bool", DataType: simconnect.INT32},
	{Name: "NAV SOUND:1", Unit: "bool", DataType: simconnect.INT32},
	{Name: "NAV SOUND:2", Unit: "bool", DataType: simconnect.INT32},
	{Name: "ADF SOUND:1", Unit: "bool", DataType: simconnect.INT32},
	{Name: "MARKER SOUND", Unit: "bool", DataType: simconnect.INT32},
	{Name: "MARKER BEACON STATE", Unit: "number", DataType: simconnect.INT32}, // 0 = none, 1 = outer, 2 = middle, 3 = inner
	{Name: "MARKER BEACON SENSITIVITY HIGH", Unit: "bool", DataType: simconnect.INT32},
	{Name: "PILOT TRANSMITTING", Unit: "bool", DataType: simconnect.INT32},
}

// audioKnown are the sources audioVars reports.
const audioKnown = fs.AudioCOM1 | fs.AudioCOM2 | fs.AudioNAV1 | fs.AudioNAV2 | fs.AudioADF1 | fs.AudioMarker

// audioState is the handler's audio panel state.
type audioState struct {
	varsID   uint32
	state    atomic.Value // fs.AudioState
	badBlock sync.Once

	mu       sync.Mutex
	marker   bool // the marker sound last asked for
	markerAt time.Time
}

// setupAudio defines the audio data group.
func (s *FS2020) setupAudio() {
	s.audio.varsID = s.simConnect.NewDefineID()
	for _, e := range audioVars {
		s.simConnect.AddToDataDefinition(s.audio.varsID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
		s.sent("simvar " + e.Name)
	}
}

// varsToAudio reads the block audioVars describes; false when it is not
// that block.
func varsToAudio(b []byte) (a fs.AudioState, ok bool) {
	if len(b) < 4*len(audioVars) {
		return a, false
	}
	v := func(i int) uint32 { return simconnect.ToUint32(b[4*i:]) }
	if t := v(0); t <= 2 {
		a.Transmitter = int(t) + 1
	}
	a.Known = audioKnown
	for i, src := range []fs.AudioSource{fs.AudioCOM1, fs.AudioCOM2, fs.AudioNAV1, fs.AudioNAV2, fs.AudioADF1, fs.AudioMarker} {
		if v(1+i) != 0 {
			a.Listen |= src
		}
	}
	m := v(7)
	a.Outer, a.Middle, a.Inner = m == 1, m == 2, m == 3
	a.SensKnown, a.SensHigh, a.Transmitting = true, v(8) != 0, v(9) != 0
	return a, true
}

// audioData stores an update of the audio group. The COM radio the pilot
// talks on is also the radio a tuning command without an index means.
func (s *FS2020) audioData(b []byte) {
	a, ok := varsToAudio(b)
	if !ok {
		s.audio.badBlock.Do(func() {
			slog.Error("msfs: audio panel not available: a variable is missing", "bytes", len(b), "want", 4*len(audioVars))
		})
		return
	}
	s.audio.state.Store(a)
	switch a.Transmitter {
	case 1:
		s.SetComRadio("COM1")
	case 2:
		s.SetComRadio("COM2")
	default:
		return
	}
	s.aircraftRadio.ComName = s.radioComSelected.Name
}

// Audio implements fs.AudioPanel.
func (s *FS2020) Audio() (fs.AudioState, bool) {
	a, ok := s.audio.state.Load().(fs.AudioState)
	return a, ok
}

// SetTransmitter implements fs.AudioPanel.
func (s *FS2020) SetTransmitter(com int) error {
	if com != 1 && com != 2 {
		return nil
	}
	return s.instructorEvent("PILOT_TRANSMITTER_SET", uint32(com-1))
}

// listenEvents set a source on (1) or off (0). The marker has only a
// toggle.
var listenEvents = map[fs.AudioSource]string{
	fs.AudioCOM1: "COM1_RECEIVE_SELECT", fs.AudioCOM2: "COM2_RECEIVE_SELECT",
	fs.AudioNAV1: "RADIO_VOR1_IDENT_SET", fs.AudioNAV2: "RADIO_VOR2_IDENT_SET",
	fs.AudioDME: "RADIO_DME1_IDENT_SET", fs.AudioADF1: "RADIO_ADF_IDENT_SET",
}

// markerLag is how long the read-back of the marker sound may still show
// what it was before a toggle.
const markerLag = time.Second

// SetListen implements fs.AudioPanel. A source MSFS has no event for (COM 3,
// ADF 2) is ignored.
func (s *FS2020) SetListen(src fs.AudioSource, on bool) error {
	if src == fs.AudioMarker {
		a, ok := s.Audio()
		if !ok {
			return nil // a toggle from a state not known could do the opposite
		}
		return s.setMarkerSound(a.Listen&fs.AudioMarker != 0, on, time.Now())
	}
	name := listenEvents[src]
	if name == "" {
		return nil
	}
	v := uint32(0)
	if on {
		v = 1
	}
	return s.instructorEvent(name, v)
}

func (s *FS2020) setMarkerSound(now, want bool, at time.Time) error {
	if !s.audio.toggleMarker(now, want, at) {
		return nil
	}
	return s.instructorEvent("MARKER_SOUND_TOGGLE", 0)
}

// toggleMarker reports whether the marker sound must be toggled to have it
// as want, and notes that it was. now is the read-back.
func (a *audioState) toggleMarker(now, want bool, at time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if at.Sub(a.markerAt) < markerLag {
		now = a.marker
	}
	if now == want {
		return false
	}
	a.marker, a.markerAt = want, at
	return true
}

// SetMarkerSens implements fs.AudioPanel.
func (s *FS2020) SetMarkerSens(high bool) error {
	if a, ok := s.Audio(); ok && a.SensHigh == high {
		return nil
	}
	v := uint32(0)
	if high {
		v = 1
	}
	return s.instructorEvent("MARKER_BEACON_SENSITIVITY_HIGH", v)
}
