//go:build !windows

package display

import "image"

// Window is a desktop window; it exists on Windows only.
type Window struct{}

// WindowsAvailable reports whether this host can open desktop windows.
func WindowsAvailable() bool { return false }

// OpenWindow fails off Windows: use the framebuffer or the browser.
func OpenWindow(WindowOptions) (*Window, error) { return nil, ErrNoWindows }

func (*Window) Size() (int, int)        { return 0, 0 }
func (*Window) Show(*image.RGBA) error  { return ErrNoWindows }
func (*Window) Touches() <-chan Touch   { return nil }
func (*Window) Close() error            { return nil }
func (*Window) Closed() <-chan struct{} { return nil }
func (*Window) UserClosed() bool        { return false }
func (*Window) Raise()                  {}
func (*Window) Keys() <-chan string     { return nil }
func (*Window) Check(int, bool)         {}
func (*Window) SetClientSize(int, int)  {}
