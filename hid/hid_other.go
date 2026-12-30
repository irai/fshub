//go:build !windows

package hid

// Device is an open device.
type Device struct{}

// List returns no devices: only Windows is implemented.
func List(vid, pid uint16) ([]string, error) { return nil, nil }

// Describe fails with ErrUnsupported.
func Describe(path string) (Info, error) { return Info{}, ErrUnsupported }

// Open fails with ErrUnsupported.
func Open(path string) (*Device, error) { return nil, ErrUnsupported }

// Read implements io.Reader.
func (d *Device) Read(b []byte) (int, error) { return 0, ErrUnsupported }

// SetFeature fails with ErrUnsupported.
func (d *Device) SetFeature(report []byte) error { return ErrUnsupported }

// Close implements io.Closer.
func (d *Device) Close() error { return nil }
