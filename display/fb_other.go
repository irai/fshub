//go:build !linux

package display

import "image"

// Framebuffer is only available on Linux.
type Framebuffer struct{}

// OpenFramebuffer fails off Linux: use the browser instead.
func OpenFramebuffer(dev, touch string) (*Framebuffer, error) { return nil, ErrUnsupported }

func (*Framebuffer) Size() (int, int)       { return 0, 0 }
func (*Framebuffer) Show(*image.RGBA) error { return ErrUnsupported }
func (*Framebuffer) Touches() <-chan Touch  { return nil }
func (*Framebuffer) Close() error           { return nil }

// Available reports whether this host has a framebuffer to drive.
func Available() bool { return false }
