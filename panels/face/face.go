// Package face draws a panel's front, the bezel around its screen with its
// keys and knobs, in Go, for a screen fshub drives itself (a desktop window
// or a Pi's framebuffer). Clicks, the mouse wheel and keyboard keys on it
// become the panel's own Key, Knob, Touch and Drag calls, with the same
// names the panel's browser page sends.
//
// A face is a description (Face), not artwork: the shared renderer draws
// it at the size it is shown, so it stays sharp at any size and a pressed
// key shows. Each panel type with a bezel registers its face from its own
// package (Register); panels that draw their whole front themselves (the
// radios, the GDU) need none.
//
// The layouts follow each panel's browser bezel and use its units, so the
// two stay easy to compare. The artwork is our own: no manufacturer logos
// or fonts (gns/README.md, clean-room rules).
package face

import (
	"image"
	"image/color"
	"sync"
)

// Face describes a panel's front in its own units.
type Face struct {
	W, H   int             // size
	Screen image.Rectangle // where the panel's screen is shown
	// Frame is the dark surround of the screen; empty means a thin one.
	Frame  image.Rectangle
	Radius int // corner radius of the body
	// Body colours, top and bottom; zero means the default grey.
	BodyTop, BodyBottom color.RGBA
	Keys                []Key
	Knobs               []Knob
	Text                []Text
	Deco                []Deco
	// Keyboard maps a key name from the window ("Left", "Enter", "H", see
	// display.Keyboard) to what it does.
	Keyboard map[string]Action
}

// Key is a bezel key.
type Key struct {
	R     image.Rectangle
	Label string
	Icon  Icon
	Size  int    // gfx text size; 0 means gfx.BoldBody
	Name  string // Input.Key name
	// HoldMs > 0: a press held this long sends Key(Name, true) (the long
	// press action) instead of a press when released.
	HoldMs int
}

// Knob is a single or dual concentric knob, optionally with a push.
type Knob struct {
	C     image.Point
	R     int // outer radius
	Inner int // inner knob radius; 0 for a single knob
	Push  int // push area radius at the centre; 0 for none
	// Input.Knob names of the rings, "" for a ring that does nothing (a
	// decorative knob has none).
	Outer, InnerName string
	PushName         string // Input.Key name of the push
	PushHoldMs       int    // as Key.HoldMs, for the push
	// WheelUp is the steps for one wheel notch away from you: -1 (the
	// default, 0) when turning the wheel towards you turns clockwise.
	WheelUp int
	Repeat  bool // a click held on a ring repeats, as the browser does
	Label   string
}

// Text is lettering on the bezel. Y is the top of the text.
type Text struct {
	X, Y  int
	S     string
	Size  int // gfx text size; 0 means gfx.BoldLabel
	Align int // -1 left, 0 centre, 1 right
	Col   color.RGBA
}

// Deco is a decorative shape: a light sensor, a card slot, a screw.
type Deco struct {
	R      image.Rectangle
	Circle bool
	Fill   color.RGBA
	Line   color.RGBA
}

// RGB is an opaque colour, for faces' lettering and decoration.
func RGB(r, g, b uint8) color.RGBA { return color.RGBA{r, g, b, 0xff} }

// Icon is a symbol drawn on a key.
type Icon int

// Key icons.
const (
	IconNone   Icon = iota
	IconDirect      // Direct-To: a D with an arrow through it
	IconHome        // a house outline
	IconFlip        // up and down arrows (flip-flop), beside the label
	IconUp          // a triangle up, beside the label
	IconDown        // a triangle down
)

// Action is what a keyboard key does: a key press (Hold: its long press)
// or knob steps.
type Action struct {
	Key  string
	Hold bool
	Knob string
	N    int
}

var (
	mu  sync.Mutex
	reg = map[string]func() Face{}
)

// Register gives a panel type its face. It is called from the panel
// package's init.
func Register(typ string, f func() Face) {
	mu.Lock()
	defer mu.Unlock()
	reg[typ] = f
}

// For returns the face of a panel type, if it has one.
func For(typ string) (Face, bool) {
	mu.Lock()
	f, ok := reg[typ]
	mu.Unlock()
	if !ok {
		return Face{}, false
	}
	return f(), true
}

// Has reports whether a panel type has a face.
func Has(typ string) bool {
	mu.Lock()
	defer mu.Unlock()
	_, ok := reg[typ]
	return ok
}
