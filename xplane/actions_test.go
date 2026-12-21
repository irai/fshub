package xplane

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/fs"
)

// commandsOf runs f with a handler whose X-Plane is a socket on this
// computer, and returns the commands it received.
func commandsOf(t *testing.T, f func(h *XPlane12) error) ([]string, error) {
	t.Helper()
	open := func() *net.UDPConn {
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	sim := open()
	h := newTestHandler()
	h.conn = open()
	h.xp.Store(sim.LocalAddr().(*net.UDPAddr))
	err := f(h)
	h.sendCMND("end")
	var got []string
	b := make([]byte, 600)
	for {
		sim.SetReadDeadline(time.Now().Add(5 * time.Second))
		n, rerr := sim.Read(b)
		if rerr != nil {
			t.Fatal(rerr)
		}
		cmd := strings.TrimRight(string(b[5:n]), "\x00")
		if cmd == "end" {
			return got, err
		}
		got = append(got, cmd)
	}
}

func TestSwitchCommands(t *testing.T) {
	for _, tt := range []struct {
		v     fs.Variable
		index uint32
		value float32
		want  string
	}{
		{fs.EngineMagnetoBoth, 1, 1, "[sim/magnetos/magnetos_both_1]"},
		{fs.EngineMagnetoLeft, 2, 1, "[sim/magnetos/magnetos_left_2]"},
		{fs.EngineMagnetoRight, 1, 1, "[sim/magnetos/magnetos_right_1]"},
		{fs.EngineMagnetoRight, 1, 0, "[sim/magnetos/magnetos_off_1]"},
		{fs.EngineMagnetoBoth, 0, 1, "[sim/magnetos/magnetos_both_1 sim/magnetos/magnetos_both_2 sim/magnetos/magnetos_both_3 sim/magnetos/magnetos_both_4]"},
		{fs.ElectricalMasterBattery, 0, 1, "[sim/electrical/battery_1_on]"},
		{fs.ElectricalMasterBattery, 2, 0, "[sim/electrical/battery_2_off]"},
		{fs.ElectricalAlternator, 2, 1, "[sim/electrical/generator_2_on]"},
	} {
		got, err := commandsOf(t, func(h *XPlane12) error { return h.FSSet(tt.v, tt.index, tt.value) })
		if err != nil || fmt.Sprint(got) != tt.want {
			t.Errorf("%s %d = %v: sent %v (%v), want %s", tt.v.Name, tt.index, tt.value, got, err, tt.want)
		}
	}
}

// A control X-Plane has no command for says so, and sends nothing.
func TestUnsupportedControls(t *testing.T) {
	for name, f := range map[string]func(h *XPlane12) error{
		"set an armed mode":    func(h *XPlane12) error { return h.FSSet(fs.AutopilotNavArm, 0, 1) },
		"step the lights":      func(h *XPlane12) error { return h.FSInc(fs.LightsNavLights, 0, 1) },
		"set text on a number": func(h *XPlane12) error { return h.FSSetString(fs.EngineThrottle, 1, "full") },
		"battery 3":            func(h *XPlane12) error { return h.FSSet(fs.ElectricalMasterBattery, 3, 1) },
		"magneto of engine 5":  func(h *XPlane12) error { return h.FSSet(fs.EngineMagnetoBoth, 5, 1) },
	} {
		got, err := commandsOf(t, f)
		if !errors.Is(err, fs.ErrUnsupported) || len(got) != 0 {
			t.Errorf("%s: %v, sent %v; want ErrUnsupported and nothing", name, err, got)
		}
	}
}

// The suction dataref is in inHg, whatever its name says.
func TestVacuum(t *testing.T) {
	h := newTestHandler()
	h.processRREF(rrefPacket(map[dataRef]float32{varEngineVacuum: 5}))
	if v := h.engines[0].Vacuum * 8; !near(v, 5) {
		t.Errorf("vacuum %.2f inHg, want 5", v)
	}
}
