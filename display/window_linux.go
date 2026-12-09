//go:build linux

package display

import "os"

// Window is a desktop window on Linux: an X11 window (x11window.go), on an
// X desktop or a Wayland desktop through XWayland. Without a desktop, the
// framebuffer shows the panel instead (fb_linux.go).
type Window = xWindow

// WindowsAvailable reports whether this host can open desktop windows: a
// desktop session, which sets DISPLAY.
func WindowsAvailable() bool { return os.Getenv("DISPLAY") != "" }

// OpenWindow opens a window on the desktop in DISPLAY and returns once it
// is on the screen.
func OpenWindow(o WindowOptions) (*Window, error) {
	s := os.Getenv("DISPLAY")
	if s == "" {
		return nil, errNoDisplay
	}
	d, err := parseDisplay(s)
	if err != nil {
		return nil, err
	}
	c, err := dialX(d)
	if err != nil {
		return nil, err
	}
	name, data := xauth(d)
	x, err := newXConn(c, name, data, d.screen)
	if err != nil {
		c.Close()
		return nil, err
	}
	return openXWindow(x, o)
}
