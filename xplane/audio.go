package xplane

import (
	"sync"

	"github.com/irai/fshub/fs"
)

// The audio panel (fs.AudioPanel), through the datarefs of X-Plane's own
// audio panel. X-Plane has two COM radios. It has no dataref for the
// microphone key, so Transmitting is never set.
//
// None of this has been tried against a running simulator yet. To check:
// whether audio_selection_com_auto keeps a COM radio on after
// audio_selection_com1 or _com2 is set to 0. DME is the stand-alone DME
// receiver (audio_dme_enabled), not the DME part of a NAV receiver.

var _ fs.AudioPanel = &XPlane12{}

// audio_com_selection values.
const (
	xpAudioCom1 = 6
	xpAudioCom2 = 7
)

var (
	varAudioCom    = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/audio_com_selection"}
	varMarkerSens  = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/radios/actuators/marker_sens"} // 0 = high, 1 = low
	varMarkerOuter = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/over_outer_marker"}
	varMarkerMid   = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/over_middle_marker"}
	varMarkerInner = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/over_inner_marker"}

	// varListen are the sources' on/off datarefs.
	varListen = []struct {
		src fs.AudioSource
		ref dataRef
	}{
		{fs.AudioCOM1, dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/audio_selection_com1"}},
		{fs.AudioCOM2, dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/audio_selection_com2"}},
		{fs.AudioNAV1, dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/audio_selection_nav1"}},
		{fs.AudioNAV2, dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/audio_selection_nav2"}},
		{fs.AudioDME, dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/audio_dme_enabled"}},
		{fs.AudioADF1, dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/audio_selection_adf1"}},
		{fs.AudioADF2, dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/audio_selection_adf2"}},
		{fs.AudioMarker, dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/audio_marker_enabled"}},
	}

	// audioRefs are all the audio panel's datarefs (groupOf).
	audioRefs = map[string]bool{}
)

func init() {
	refs := []dataRef{varAudioCom, varMarkerSens, varMarkerOuter, varMarkerMid, varMarkerInner}
	for _, l := range varListen {
		refs = append(refs, l.ref)
	}
	for _, r := range refs {
		audioRefs[r.name] = true
	}
	aircraftDataRefs = append(aircraftDataRefs, refs...)
}

// xpAudio is the audio panel as read from X-Plane.
type xpAudio struct {
	mu    sync.Mutex
	state fs.AudioState
	ok    bool // the transmitter has been read
}

// audioValue stores an audio panel dataref; false if id is not one. The COM
// radio the pilot talks on is also the radio a tuning command without an
// index means.
func (h *XPlane12) audioValue(id int32, value float32) bool {
	a := &h.audio
	a.mu.Lock()
	defer a.mu.Unlock()
	on := value != 0
	switch id {
	case varAudioCom.id:
		switch int(value) {
		case xpAudioCom1:
			a.state.Transmitter, a.ok = 1, true
			h.SetComRadio("COM1")
		case xpAudioCom2:
			a.state.Transmitter, a.ok = 2, true
			h.SetComRadio("COM2")
		}
	case varMarkerSens.id:
		a.state.SensKnown, a.state.SensHigh = true, !on
	case varMarkerOuter.id:
		a.state.Outer = on
	case varMarkerMid.id:
		a.state.Middle = on
	case varMarkerInner.id:
		a.state.Inner = on
	default:
		for _, l := range varListen {
			if l.ref.id == id {
				a.state.Known |= l.src
				a.listen(l.src, on)
				return true
			}
		}
		return false
	}
	return true
}

func (a *xpAudio) listen(src fs.AudioSource, on bool) {
	a.state.Listen &^= src
	if on {
		a.state.Listen |= src
	}
}

// Audio implements fs.AudioPanel.
func (h *XPlane12) Audio() (fs.AudioState, bool) {
	h.audio.mu.Lock()
	defer h.audio.mu.Unlock()
	return h.audio.state, h.audio.ok
}

// setAudio writes a dataref and shows the change at once; the next RREF
// confirms it, or takes it back.
func (h *XPlane12) setAudio(ref dataRef, value float32) error {
	if h.conn == nil {
		return ErrNotRunning
	}
	if err := h.sendDREF(ref.name, value); err != nil {
		return err
	}
	h.audioValue(ref.id, value)
	return nil
}

// SetTransmitter implements fs.AudioPanel.
func (h *XPlane12) SetTransmitter(com int) error {
	switch com {
	case 1:
		return h.setAudio(varAudioCom, xpAudioCom1)
	case 2:
		return h.setAudio(varAudioCom, xpAudioCom2)
	}
	return nil
}

// SetListen implements fs.AudioPanel. X-Plane has no COM 3: it is ignored.
func (h *XPlane12) SetListen(src fs.AudioSource, on bool) error {
	for _, l := range varListen {
		if l.src == src {
			v := float32(0)
			if on {
				v = 1
			}
			return h.setAudio(l.ref, v)
		}
	}
	return nil
}

// SetMarkerSens implements fs.AudioPanel.
func (h *XPlane12) SetMarkerSens(high bool) error {
	v := float32(1)
	if high {
		v = 0
	}
	return h.setAudio(varMarkerSens, v)
}
