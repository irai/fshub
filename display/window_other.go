//go:build !windows && !linux

package display

import "image"

// Window is a desktop window; it exists on Windows and Linux only.
type Window struct{}

// WindowsAvailable reports whether this host can open desktop windows.
func WindowsAvailable() bool { return false }

// OpenWindow fails here: use the browser.
func OpenWindow(WindowOptions) (*Window, error) { return nil, ErrNoWindows }

func (*Window) Size() (int, int)        { return 0, 0 }
func (*Window) DPI() int                { return 96 }
func (*Window) Show(*image.RGBA) error  { return ErrNoWindows }
func (*Window) Touches() <-chan Touch   { return nil }
func (*Window) Close() error            { return nil }
func (*Window) Closed() <-chan struct{} { return nil }
func (*Window) UserClosed() bool        { return false }
func (*Window) Raise()                  {}
func (*Window) Keys() <-chan string     { return nil }
func (*Window) Check(int, bool)         {}
func (*Window) SetClientSize(int, int)  {}
func (*Window) SetOnTop(bool)           {}
