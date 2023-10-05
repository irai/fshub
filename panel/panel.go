// Package panel implements a simple protocol to communicate with a flight simulator panel. The protocol is focused on handling
// panel inputs such as switches, pots and rotaries.
// The protocol is based on a simple CSV message format and each message is terminated with a new line character.
// The first field in a message is always the message identifier.
package panel

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"log/slog"

	"github.com/irai/fshub/fs"
	"go.bug.st/serial/enumerator"
)

const ON = 0
const OFF = 1

var (
	ErrInvPanel     = errors.New("invalid panel identifier")
	ErrPinNotMapped = errors.New("pin not mapped")
)

type Switch struct {
	Name  string
	Pin   int
	Value int
	On    func() error
	Off   func() error
}

func (h *Switch) Change(value int) error {
	slog.Debug("switch value", slog.String("name", h.Name), slog.Int("pin", h.Pin), slog.Int("value", value))
	if value == ON {
		return h.On()
	}
	return h.Off()
}

type Rotary struct {
	Name      string
	Pin       int
	Value     int
	Increment func() error
	Decrement func() error
}

func (h *Rotary) Change(value int) error {
	slog.Debug("rotary value", slog.String("name", h.Name), slog.Int("pin", h.Pin), slog.Int("value", value))
	if value > 0 {
		return h.Increment()
	}
	return h.Decrement()
}

type Panel struct {
	Name     string
	Flags    byte
	fs       fs.FlightSimulatorInterface
	Comm     *Serial
	Switches []Switch
	Pots     []Potentiometer
	Rotaries []Rotary
}

type port struct {
	name  string
	comm  *Serial
	retry time.Time
	panel *Panel
}

var serialPorts map[string]port = make(map[string]port)

func Accept(fs2020Handler fs.FlightSimulatorInterface) (*Panel, error) {
	for {
		ports, err := enumerator.GetDetailedPortsList()
		if err != nil {
			return nil, err
		}

		for _, p := range ports {
			if e, found := serialPorts[p.Name]; found && e.retry.After(time.Now()) {
				continue
			}

			if !p.IsUSB {
				continue
			}

			slog.Debug("opening serial port", slog.String("port", p.Name), slog.Any("detais", p))
			comm, err := OpenSerialPort(p.Name)
			if err != nil {
				slog.Error("fail to open serial interface", slog.String("port", p.Name), slog.String("error", err.Error()))
				serialPorts[p.Name] = port{name: p.Name, retry: time.Now().Add(time.Second * 30), panel: nil}
				continue
			}
			slog.Debug("identifying serial port", slog.String("port", p.Name))
			panel, err := identify(fs2020Handler, comm)
			if err != nil {
				slog.Error("fail to get panel identifier", "port", p.Name, "error", err)
				comm.Close()
				serialPorts[p.Name] = port{name: p.Name, retry: time.Now().Add(time.Second * 30), panel: nil}
				continue
			}

			// update comm
			serialPorts[panel.Comm.Name] = port{name: comm.Name, comm: comm, retry: time.Now().Add(time.Hour * 24 * 365), panel: panel}
			return panel, nil
		}
		time.Sleep(time.Second * 5)
	}
}

func Shutdown() {
	for _, p := range serialPorts {
		if p.panel != nil {
			p.panel.Close()
		}
	}
}

func (h *Panel) Close() error {
	delete(serialPorts, h.Comm.Name)
	h.Comm.Close()
	return nil
}

// GetPinValue returns pin and value from a message if the msg is a valid switch, pot or rotary message
func (panel *Panel) GetPinValue(msg []string) (pin int, value int, err error) {
	if len(msg) != 4 || (msg[0] != "rotary" && msg[0] != "switch" && msg[0] != "pot") {
		return 0, 0, ErrMsgInvalid
	}
	if pin, err = strconv.Atoi(msg[1]); err != nil {
		return 0, 0, err
	}
	if value, err = strconv.Atoi(msg[2]); err != nil {
		return 0, 0, err
	}
	return pin, value, nil
}

func (h *Panel) ProcessSwitch(msg []string) error {
	pin, value, err := h.GetPinValue(msg)
	if err != nil {
		return err
	}
	for i := 0; i < len(h.Switches); i++ {
		if pin == h.Switches[i].Pin {
			return h.Switches[i].Change(value)
		}
	}
	return ErrPinNotMapped
}

func (h *Panel) ProcessPot(msg []string) (err error) {
	pin, value, err := h.GetPinValue(msg)
	if err != nil {
		return err
	}
	for i := 0; i < len(h.Pots); i++ {
		if pin == h.Pots[i].Pin {
			return h.Pots[i].Change(value)
		}
	}
	return ErrPinNotMapped
}

func (h *Panel) ProcessRotary(msg []string) error {
	pin, value, err := h.GetPinValue(msg)
	if err != nil {
		return err
	}
	for i := 0; i < len(h.Rotaries); i++ {
		if pin == h.Rotaries[i].Pin {
			return h.Rotaries[i].Change(value)
		}
	}
	return ErrPinNotMapped
}

func identify(h fs.FlightSimulatorInterface, comm *Serial) (panel *Panel, err error) {
	var buffer [1024]byte
	for i := 0; i < 32; i++ {
		comm.Write([]byte("panel"))
		comm.P.SetReadTimeout(time.Second * 1)
		n, err := comm.Read(buffer[:])
		if err != nil {
			return panel, err
		}
		reader := csv.NewReader(strings.NewReader(string(buffer[:n])))

		records, err := reader.Read()
		if err != nil {
			return nil, err
		}
		if len(records) <= 1 {
			slog.Debug("invalid msg", "msg", string(buffer[:n]))
			return nil, ErrMsgInvalid
		}
		if records[0] != "panel" {
			slog.Error("panel id invalid", "port", comm.Name, "error", err)
			continue
		}
		comm.P.SetReadTimeout(-1)

		panel = &Panel{Name: records[1], Comm: comm, fs: h}

		return panel, nil
	}
	return nil, ErrInvPanel
}

var crc8Table = MakeTable(0x07)

func (panel *Panel) ReadMsg() (fields []string, err error) {
	msg := make([]byte, 1024)
	n, err := panel.Comm.Read(msg[:])
	if err != nil {
		if errors.Is(err, io.EOF) { // usb disconnected
			slog.Info("usb disconnected", slog.String("panel", panel.Name), slog.String("port", panel.Comm.Name))
			return nil, err
		}
		return nil, err
	}

	reader := csv.NewReader(strings.NewReader(string(msg[:n])))
	if fields, err = reader.Read(); err != nil {
		return nil, err
	}
	if len(fields) <= 2 { // must have id and checksum
		slog.Debug("usb msg", "msg", string(msg[:n]))
		return nil, fmt.Errorf("invalid msg [%s]: %w", string(msg[:n]), ErrMsgInvalid)
	}
	cs1, _ := strconv.Atoi(fields[len(fields)-1]) // checksum
	tmp := msg[:n-len(fields[len(fields)-1])]
	cs2 := Checksum(tmp, crc8Table) // check checksum
	if uint8(cs1) != cs2 {
		slog.Info("buffer", slog.String("msg", string(tmp)))
		slog.Error("invalid checksum", slog.String("msg", string(msg[:n])), slog.Int("got", cs1), slog.Int("want", int(cs2)))
		return nil, fmt.Errorf("invalid checksum: %w", ErrMsgInvalid)
	}
	return fields, nil
}

func (panel *Panel) WriteMsg(msg []string) error {
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	writer.UseCRLF = false

	if err := writer.Write(msg); err != nil {
		return err
	}
	writer.Flush()

	_, err := panel.Comm.Write(buffer.Bytes())
	return err
}
