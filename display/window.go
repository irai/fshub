package display

import "errors"

// ErrNoWindows: no desktop windows on this platform.
var ErrNoWindows = errors.New("display: desktop windows are Windows only")

// Placement is where a window sits on the desktop, in screen pixels: its
// outer rectangle when not full screen, and whether it is full screen.
// The zero value lets the system place it.
type Placement struct {
	X, Y, W, H int
	Full       bool
}

// WindowOptions configure OpenWindow.
type WindowOptions struct {
	Title string
	// W, H are the client area's size at 100% scaling, normally the
	// panel's own screen size. The window grows with the desktop's
	// scaling. Zero means 800 x 600.
	W, H int
	// At is where the window was before; it is used only if it is still
	// on a monitor.
	At Placement
	// OnPlace is called, on its own goroutine, after the user moves,
	// resizes or toggles full screen.
	OnPlace func(Placement)
}
