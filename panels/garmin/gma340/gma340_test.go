package gma340

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/avsys"
)

func TestPress(t *testing.T) {
	const com1, com2, mkr = labels.ListenCOM1, labels.ListenCOM2, labels.ListenMKR
	tests := []struct {
		name   string
		from   avsys.Audio
		keys   []string
		signal bool
		want   avsys.Audio
	}{
		{"MIC selects the radio", avsys.Audio{Mic: 1}, []string{"COM2MIC"}, false, avsys.Audio{Mic: 2}},
		{"an added radio stays on through a MIC change", avsys.Audio{Mic: 1}, []string{"COM2", "COM2MIC", "COM1MIC"}, false, avsys.Audio{Mic: 1, Listen: com2}},
		{"the MIC radio can't be turned off", avsys.Audio{Mic: 2, Listen: com1}, []string{"COM2"}, false, avsys.Audio{Mic: 2, Listen: com1}},
		{"an audio key toggles", avsys.Audio{Mic: 1}, []string{KeyNAV1, KeyDME, KeyNAV1}, false, avsys.Audio{Mic: 1, Listen: labels.ListenDME}},
		{"MKR with no signal deselects", avsys.Audio{Mic: 1, Listen: mkr}, []string{KeyMKR}, false, avsys.Audio{Mic: 1}},
		{"MKR with a signal mutes", avsys.Audio{Mic: 1, Listen: mkr}, []string{KeyMKR}, true, avsys.Audio{Mic: 1, Listen: mkr, Mutes: 1}},
		{"MKR with a signal selects first", avsys.Audio{Mic: 1}, []string{KeyMKR}, true, avsys.Audio{Mic: 1, Listen: mkr}},
		{"SENS toggles", avsys.Audio{Mic: 1}, []string{KeySENS}, false, avsys.Audio{Mic: 1, SensHigh: true}},
		{"split COM puts the pilot on COM 1", avsys.Audio{Mic: 2}, []string{KeySplit}, false, avsys.Audio{Mic: 1, Split: true}},
		{"a second press ends split COM", avsys.Audio{Mic: 1, Split: true}, []string{KeySplit}, false, avsys.Audio{Mic: 1}},
		{"PILOT to CREW switches directly", avsys.Audio{Mic: 1}, []string{KeyPILOT, KeyCREW}, false, avsys.Audio{Mic: 1, ICS: labels.ICSCrew}},
		{"CREW again is ALL", avsys.Audio{Mic: 1, ICS: labels.ICSCrew}, []string{KeyCREW}, false, avsys.Audio{Mic: 1}},
		{"an unknown key does nothing", avsys.Audio{Mic: 1}, []string{"NOSUCH"}, false, avsys.Audio{Mic: 1}},
	}
	for _, tt := range tests {
		a := tt.from
		for _, k := range tt.keys {
			a = press(a, k, tt.signal)
		}
		if a != tt.want {
			t.Errorf("%s: got %+v, want %+v", tt.name, a, tt.want)
		}
	}
}

func TestLights(t *testing.T) {
	a := avsys.Audio{Mic: 2, Listen: labels.ListenMKR, ICS: labels.ICSPilot}
	rec := labels.AudioRec{State: labels.AudioStateMiddle | labels.AudioStateMuted}
	l := lookOf(a, rec, false, false)
	for k, want := range map[string]bool{"COM1": false, "COM2": true, "COM1MIC": false, "COM2MIC": true, KeyMKR: true, "HI": false, "LO": true, KeyPILOT: true, KeyCREW: false} {
		if l.lights[k] != want {
			t.Errorf("light %s is %v, want %v", k, l.lights[k], want)
		}
	}
	if l.lamps&labels.AudioStateMiddle == 0 {
		t.Error("the middle marker lamp is out")
	}
	// the marker lamps do not depend on the marker audio (PG 8)
	if l := lookOf(avsys.Audio{Mic: 1}, rec, false, false); l.lamps&labels.AudioStateMiddle == 0 {
		t.Error("the marker lamp went out with the marker audio off")
	}
	// the MIC light blinks while transmitting (PG 4)
	rec.State |= labels.AudioStateTransmitting
	if lookOf(a, rec, false, false).lights["COM2MIC"] || !lookOf(a, rec, false, true).lights["COM2MIC"] {
		t.Error("the MIC light does not blink while transmitting")
	}
	// off: no lights, not even with TEST
	a.Off = true
	if l := lookOf(a, rec, true, true); len(l.lights) != 0 || l.lamps != 0 {
		t.Errorf("lights with the power off: %+v", l)
	}
	if l := lookOf(avsys.Audio{Mic: 1}, labels.AudioRec{}, true, false); !l.lights["COM3MIC"] || !l.lights["HI"] || !l.lights["LO"] || l.lamps == 0 {
		t.Error("TEST does not light everything")
	}
}

// Every control is inside the front, none overlaps another, and each key's
// label fits on it.
func TestLayout(t *testing.T) {
	face := image.Rect(0, 0, W, H)
	var rs []image.Rectangle
	for _, m := range lamps {
		rs = append(rs, m.r)
	}
	for _, c := range []image.Point{leftKnob, rightKnob} {
		rs = append(rs, image.Rect(c.X-ringR, c.Y-ringR, c.X+ringR, c.Y+ringR))
	}
	for _, k := range keys {
		rs = append(rs, k.r)
		room := k.r.Dx() - 6
		if k.side {
			room -= 37
		}
		for _, s := range k.lines {
			if w := gfx.TextW(s, gfx.BoldSmall); w > room {
				t.Errorf("%s: %q is %d wide, room for %d", k.name, s, w, room)
			}
		}
		c := k.r.Min.Add(k.r.Size().Div(2))
		if got := keyAt(c.X, c.Y); got != k.name {
			t.Errorf("the centre of %s is %q", k.name, got)
		}
	}
	for i, r := range rs {
		if !r.In(face) {
			t.Errorf("%v is outside the front", r)
		}
		for _, o := range rs[:i] {
			if r.Overlaps(o) {
				t.Errorf("%v overlaps %v", r, o)
			}
		}
	}
	if knobAt(leftKnob.X, leftKnob.Y) != KnobPilotVol || knobAt(rightKnob.X+ringR-5, rightKnob.Y) != KnobCopilotSq || knobAt(480, 10) != "" {
		t.Error("knobAt")
	}
}

// A drag turns the knob it started on, also after the pointer has left it,
// and does not pull the copilot's knob out; a tap there does.
func TestKnobDrag(t *testing.T) {
	p := New()
	x, y := leftKnob.X, leftKnob.Y
	p.Touch(x, y)
	p.Drag(x, y+40, 0, 40) // off the small knob, onto the ring
	p.Drag(x, y+66, 0, 26) // off both
	if got := p.knobs[KnobPilotVol]; got != 0 {
		t.Errorf("volume %d after a drag of 66 px down, want 0 (off)", got)
	}
	if p.knobs[KnobPilotSq] != maxVolume/2 {
		t.Error("the drag turned the ring as well")
	}
	p.Touch(480, 10)
	p.Drag(x, y, x-480, y-10) // started off the knobs: nothing turns
	if p.knobs[KnobPilotVol] != 0 || p.knobs[KnobPilotSq] != maxVolume/2 {
		t.Error("a drag that started elsewhere turned a knob")
	}

	x, y = rightKnob.X, rightKnob.Y
	p.Touch(x, y)
	p.Drag(x, y-12, 0, -12)
	if p.passKnob || p.knobs[KnobCopilotVol] != maxVolume/2+2 {
		t.Errorf("after a drag: pulled %v, volume %d", p.passKnob, p.knobs[KnobCopilotVol])
	}
	p.Touch(x, y)
	p.Knob(KnobCopilotVol, 3)
	if !p.passKnob || p.knobs[knobPassVol] != maxVolume/2+3 {
		t.Errorf("after a tap: pulled %v, passenger volume %d", p.passKnob, p.knobs[knobPassVol])
	}
}

// TestDraw draws the front; with GMA_SCREENSHOTS set it saves the pictures.
func TestDraw(t *testing.T) {
	p := New()
	if b := p.Draw().Bounds(); b.Dx() != W || b.Dy() != H {
		t.Fatalf("drawn %v, want %d x %d", b, W, H)
	}
	dir := os.Getenv("GMA_SCREENSHOTS")
	knobs := map[string]int{KnobPilotVol: 10, KnobPilotSq: 6, KnobCopilotVol: 12, KnobCopilotSq: 10, knobPassVol: 4}
	for name, l := range map[string]look{
		"normal": lookOf(avsys.Audio{Mic: 1, Listen: labels.ListenCOM2 | labels.ListenNAV1 | labels.ListenMKR}, labels.AudioRec{State: labels.AudioStateOuter}, false, true),
		"test":   lookOf(avsys.Audio{Mic: 1}, labels.AudioRec{}, true, true),
		"off":    lookOf(avsys.Audio{Off: true}, labels.AudioRec{}, false, true),
	} {
		l.knobs = knobs
		l.pulled = name == "test"
		c := gfx.NewScaled(W, H, 2)
		draw(c, l)
		if dir == "" {
			continue
		}
		f, err := os.Create(filepath.Join(dir, "gma340-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, c.Img); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}
