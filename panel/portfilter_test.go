package panel

import (
	"bufio"
	"errors"
	"io"
	"testing"

	"go.bug.st/serial/enumerator"
)

// Only Picos are opened: other USB serial devices (RealSimGear, a GPS)
// belong to other programs and reset when opened.
func TestIsPanelPort(t *testing.T) {
	tests := []struct {
		name string
		p    enumerator.PortDetails
		want bool
	}{
		{"pico", enumerator.PortDetails{Name: "COM5", IsUSB: true, VID: "2E8A", PID: "000A"}, true},
		{"pico lower case", enumerator.PortDetails{Name: "COM6", IsUSB: true, VID: "2e8a", PID: "0005"}, true},
		{"arduino", enumerator.PortDetails{Name: "COM4", IsUSB: true, VID: "2341", PID: "8036"}, false},
		{"ftdi", enumerator.PortDetails{Name: "COM7", IsUSB: true, VID: "0403", PID: "6001"}, false},
		{"not usb", enumerator.PortDetails{Name: "COM1"}, false},
	}
	for _, tt := range tests {
		if got := isPanelPort(&tt.p); got != tt.want {
			t.Errorf("%s: isPanelPort = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// silentPort behaves like a serial port with a read timeout and no data.
type silentPort struct{ reads int }

func (s *silentPort) Read(b []byte) (int, error)  { s.reads++; return 0, nil }
func (s *silentPort) Write(b []byte) (int, error) { return len(b), nil }
func (s *silentPort) Close() error                { return nil }

// A read timeout ends the read at once instead of bufio retrying it 100
// times, so identify lets go of a silent port quickly.
func TestTimeoutReader(t *testing.T) {
	s := &silentPort{}
	r := bufio.NewReader(timeoutReader{s})
	_, err := r.ReadString('\n')
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if s.reads != 1 {
		t.Fatalf("%d reads, want 1", s.reads)
	}
	var _ io.ReadWriteCloser = timeoutReader{s}
}
