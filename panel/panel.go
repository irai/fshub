// Package panel implements a simple panel protocol to communicate with a flight simulator panel. The protocol is focused on handling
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
	"net"
	"strconv"
	"strings"
	"time"

	"log/slog"

	"github.com/irai/fshub/fs"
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
	PortName string
	Comm     Transport
	Switches []Switch
	Pots     []Potentiometer
	Rotaries []Rotary
	err      error
}

type port struct {
	name  string
	panel *Panel
	retry time.Time
}

var serialPorts map[string]port = make(map[string]port)

var ln net.Listener

func Accept(fs2020Handler fs.FlightSimulatorInterface) (*Panel, error) {

	// defer ln.Close()

	c := make(chan *Panel, 16)
	go func() {
		panel, err := AcceptSerial(fs2020Handler)
		if err != nil {
			slog.Error("fail to accept serial", "error", err)
			c <- nil
			return
		}
		c <- panel
	}()

	go func() {
		if ln == nil {
			var err error
			ln, err = net.Listen("tcp", ":8080")
			if err != nil {
				slog.Info("fail to listen TCP port", "error", err)
				return // terminate go routine
			}
		}

		panel, err := AcceptTCP(fs2020Handler, ln)
		if err != nil {
			slog.Error("fail to accept serial", "error", err)
			c <- nil
			return
		}
		c <- panel
	}()

	panel := <-c
	if panel == nil {
		return nil, fmt.Errorf("fail to accept serial: %w", ErrInvPanel)
	}

	serialPorts[panel.PortName] = port{name: panel.PortName, retry: time.Now().Add(time.Hour * 24 * 365), panel: panel}
	return panel, nil
}

func Shutdown() {
	for _, p := range serialPorts {
		if p.panel != nil {
			p.panel.Close()
		}
	}
}

func (h *Panel) Close() error {
	delete(serialPorts, h.PortName)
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

func identify(h fs.FlightSimulatorInterface, comm Transport) (panel *Panel, err error) {
	var buffer [1024]byte
	for i := 0; i < 32; i++ {
		comm.Write([]byte("panel"))
		comm.SetReadtimeout(time.Second * 1)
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
			slog.Error("panel id invalid identifier")
			continue
		}
		comm.SetReadtimeout(-1)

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
			slog.Info("usb disconnected", slog.String("panel", panel.Name), slog.String("port", panel.PortName))
			return nil, err
		}
		return nil, err
	}

	reader := csv.NewReader(strings.NewReader(string(msg[:n])))
	if fields, err = reader.Read(); err != nil {
		return nil, err
	}

	// validate checksum for serial connections
	// TODO: move this to SerialTransport
	if _, ok := panel.Comm.(*SerialTransport); ok {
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
