// Package gma340 is a GMA 340-style audio panel (GMA#n): the COM radio the
// pilot talks on, and which radios, idents and marker tones the pilot hears.
//
// The simulator makes the sound. The panel is a unit of AUDIO 1
// (panels/avsys): it sends what it wants in AUDIO_CMD, the gateway sets the
// simulator's audio panel from the primary's, and the panel follows what the
// simulator reports in AUDIO.
//
// Behaviour follows the GMA 340 Pilot's Manual (2001), cited as "PG" with
// its page number; see README.md for what is done and checks/ for what was
// checked.
package gma340

import (
	"context"
	"image"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/navbus"
)

// Type is the panel type name.
const Type = "garmin.gma340"

func init() {
	panels.Register(panels.Info{Type: Type, Title: "GMA 340 audio panel", Group: panels.GroupRadios, Screen: true, User: true,
		New: func(panels.Config) (bus.Panel, error) { return New(), nil }})
}

const (
	// testTime is how long TEST keeps the lights on. The unit lights them
	// while the key is held; a touch screen or a KEY command reports only
	// the press.
	testTime = 2 * time.Second
	// readMaxAge is how old the simulator's AUDIO may be.
	readMaxAge = 3 * time.Second
	// maxVolume is a volume knob's range in clicks.
	maxVolume = 20
	// dragStep is the pixels of a drag that turn a knob one click.
	dragStep = 6
)

// Panel is the GMA 340. Its methods are safe for concurrent use.
type Panel struct {
	ctl *avsys.Controls

	mu      sync.Mutex
	port    bus.Port
	testEnd time.Time
	// The intercom knobs. The simulators have no intercom, so they are
	// drawn only, and each panel has its own.
	knobs    map[string]int
	passKnob bool // the right small knob is pulled out: passenger volume (PG 6)
	// the drag in progress: its knob, where it has got to, and the pixels
	// not yet turned into clicks
	dragKnob string
	dragAt   image.Point
	dragPx   int
	tapped   bool // the last touch pulled or pushed the right knob
}

// New returns a GMA 340.
func New() *Panel {
	return &Panel{ctl: avsys.NewControls("gma340", avsys.AUDIO),
		knobs: map[string]int{KnobPilotVol: maxVolume / 2, KnobPilotSq: maxVolume / 2, KnobCopilotVol: maxVolume / 2, KnobCopilotSq: maxVolume / 2, knobPassVol: maxVolume / 2}}
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSoftware)
	d.Impl = "fshub GMA 340"
	d.Subscribes = []labels.Label{labels.Audio}
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch, labels.CmdDrag}
	d.Caps = []string{"screen." + strconv.Itoa(W) + "x" + strconv.Itoa(H)}
	p.ctl.Describe(&d)
	return d
}

// Run implements bus.Panel. It writes nothing when it ends: the simulator
// keeps the last selection.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	p.mu.Lock()
	p.port = port
	p.mu.Unlock()
	port.Subscribe(labels.Audio)
	navbus.ServeInput(port, p)
	p.ctl.Start(ctx, port)
	<-ctx.Done()
	return nil
}

// simAudio is what the simulator's audio panel and marker receiver report
// now; zero when nothing does.
func (p *Panel) simAudio() labels.AudioRec {
	p.mu.Lock()
	port := p.port
	p.mu.Unlock()
	if port == nil {
		return labels.AudioRec{}
	}
	s, ok := port.Latest(labels.Audio, 0)
	if !ok || s.Status != bus.Normal || time.Since(s.At) > readMaxAge {
		return labels.AudioRec{}
	}
	return labels.DecodeAudio(s.Rec)
}

// Key names. COMn selects a radio's audio, COMnMIC the radio to talk on.
const (
	KeyMKR   = "MKR"
	KeySENS  = "SENS"
	KeySplit = "COM12"
	KeyNAV1  = "NAV1"
	KeyNAV2  = "NAV2"
	KeyDME   = "DME"
	KeyADF   = "ADF"
	KeySPKR  = "SPKR"
	KeyPA    = "PA"
	KeyPILOT = "PILOT"
	KeyCREW  = "CREW"
	KeyTEST  = "TEST"
)

// listenKeys are the keys that only turn one receiver on and off (PG 5).
var listenKeys = map[string]uint16{KeyNAV1: labels.ListenNAV1, KeyNAV2: labels.ListenNAV2, KeyDME: labels.ListenDME, KeyADF: labels.ListenADF1}

// Key implements bus.Input.
func (p *Panel) Key(name string, hold bool) {
	if s, _ := p.ctl.Audio(); s.Off {
		return // no power: only the power knob works
	}
	name = strings.ToUpper(name)
	if name == KeyTEST {
		p.mu.Lock()
		p.testEnd = time.Now().Add(testTime)
		p.mu.Unlock()
		return
	}
	signal := p.simAudio().State&(labels.AudioStateOuter|labels.AudioStateMiddle|labels.AudioStateInner) != 0
	p.ctl.EditAudio(func(a avsys.Audio) avsys.Audio { return press(a, name, signal) })
}

// press is the state after a key. signal: a marker beacon is being
// received.
func press(a avsys.Audio, name string, signal bool) avsys.Audio {
	if bit, ok := listenKeys[name]; ok {
		a.Listen ^= bit
		return a
	}
	for n := 1; n <= 3; n++ {
		switch name {
		case "COM" + strconv.Itoa(n) + "MIC":
			return a.SelectMic(n)
		case "COM" + strconv.Itoa(n):
			// the MIC radio is always heard (PG 4), so its audio key has
			// nothing to turn off
			if n != a.Transmitter() {
				a.Listen ^= avsys.ComBit(n)
			}
			return a
		}
	}
	isolate := func(mode uint8) avsys.Audio {
		// one key to the other switches directly; the lit one again goes
		// back to ALL (PG 6)
		if a.ICS == mode {
			mode = labels.ICSAll
		}
		a.ICS = mode
		return a
	}
	switch name {
	case KeyMKR:
		// with a signal a second press only mutes the tone until the
		// signal ends; without one it deselects the marker (PG 8)
		if a.Listen&labels.ListenMKR != 0 && signal {
			a.Mutes++
		} else {
			a.Listen ^= labels.ListenMKR
		}
	case KeySENS:
		a.SensHigh = !a.SensHigh
	case KeySplit:
		if a.Split = !a.Split; a.Split {
			a.Mic = 1 // the pilot is on COM 1, the copilot on COM 2 (PG 4)
		}
	case KeySPKR:
		a.Speaker = !a.Speaker
	case KeyPA:
		a.PA = !a.PA
	case KeyPILOT:
		return isolate(labels.ICSPilot)
	case KeyCREW:
		return isolate(labels.ICSCrew)
	}
	return a
}

// Knob names. The left small knob is also the power switch: fully
// counterclockwise is off (PG 4).
const (
	KnobPilotVol   = "PILOT"         // left, small
	KnobPilotSq    = "PILOT_OUTER"   // left, large
	KnobCopilotVol = "COPILOT"       // right, small
	KnobCopilotSq  = "COPILOT_OUTER" // right, large
	knobPassVol    = "pass"          // right, small, pulled out
)

// Knob implements bus.Input: n clicks, clockwise positive.
func (p *Panel) Knob(name string, n int) {
	name = strings.ToUpper(name)
	s, _ := p.ctl.Audio()
	p.mu.Lock()
	v, ok := p.knobs[name]
	if !ok || n == 0 {
		p.mu.Unlock()
		return
	}
	if name == KnobPilotVol && s.Off {
		v = 0 // switched off here, or on another audio panel
	}
	if name == KnobCopilotVol && p.passKnob {
		name = knobPassVol
		v = p.knobs[name]
	}
	v = max(0, min(maxVolume, v+n))
	p.knobs[name] = v
	p.mu.Unlock()
	if name == KnobPilotVol {
		p.ctl.EditAudio(func(a avsys.Audio) avsys.Audio { a.Off = v == 0; return a })
	}
}

// Touch implements bus.Input. A touch on the right small knob pulls it out
// or pushes it in, unless it turns out to be the start of a drag.
func (p *Panel) Touch(x, y int) {
	p.mu.Lock()
	p.dragKnob, p.tapped = "", false
	p.mu.Unlock()
	if k := keyAt(x, y); k != "" {
		p.Key(k, false)
		return
	}
	if knobAt(x, y) == KnobCopilotVol {
		p.mu.Lock()
		p.passKnob, p.tapped = !p.passKnob, true
		p.mu.Unlock()
	}
}

// Drag implements bus.Input: dragging from a knob turns it, up and right
// clockwise. The drag keeps its knob when the pointer leaves it: a full turn
// is longer than the knob is wide.
func (p *Panel) Drag(x, y, dx, dy int) {
	from := image.Pt(x-dx, y-dy)
	p.mu.Lock()
	if p.dragKnob == "" || from != p.dragAt {
		p.dragKnob, p.dragPx = knobAt(from.X, from.Y), 0
	}
	p.dragAt = image.Pt(x, y)
	k := p.dragKnob
	if k == "" {
		p.mu.Unlock()
		return
	}
	if p.tapped {
		p.passKnob, p.tapped = !p.passKnob, false
	}
	p.dragPx += dx - dy
	n := p.dragPx / dragStep
	p.dragPx -= n * dragStep
	p.mu.Unlock()
	p.Knob(k, n)
}

// Wheel turns the knob under the mouse; with shift, its large ring.
func (p *Panel) Wheel(x, y, n int, shift bool) {
	k := knobAt(x, y)
	if shift {
		switch k {
		case KnobPilotVol:
			k = KnobPilotSq
		case KnobCopilotVol:
			k = KnobCopilotSq
		}
	}
	p.Knob(k, n)
}
