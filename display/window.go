package display

import "errors"

// ErrNoWindows: no desktop windows on this platform.
var ErrNoWindows = errors.New("display: desktop windows are Windows and Linux only")

// Placement is where a window sits on the desktop, in screen pixels, when
// not full screen, and whether it is full screen. On Windows it is the
// outer rectangle; on X11 it is the panel's own area, as X places a window
// by that. The zero value lets the system place it.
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
	// Fixed: the window can't be resized, and only its place is taken from
	// At, not its size. It can still go full screen.
	Fixed bool
	// OnTop keeps the window above the other programs' windows, in use or
	// not. Window.SetOnTop changes it later.
	OnTop bool
	// OnPlace is called, on its own goroutine, after the user moves,
	// resizes or toggles full screen.
	OnPlace func(Placement)
	// Items are ticks added to the window's menu (the title bar icon, and
	// a right-click anywhere in the window), after a "Full screen" tick
	// that every window has. Clicking one flips its tick and calls OnItem,
	// on its own goroutine, with the new state.
	Items  []MenuItem
	OnItem func(id int, on bool)
}

// MenuItem is a tick in a window's menu. ID is from 1 up.
type MenuItem struct {
	ID      int
	Text    string
	Checked bool
}
