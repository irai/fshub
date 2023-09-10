package fs

import (
	"errors"
	"fmt"
	"io"
	"time"

	"log/slog"

	"github.com/irai/fshub/comms"
	"go.bug.st/serial/enumerator"
)

const ON = comms.LOW
const OFF = comms.HIGH

var (
	ErrInvPanel     = errors.New("invalid panel identifier")
	ErrPinNotMapped = errors.New("pin not mapped")
	ErrDisconnected = errors.New("usb disconnected")
)

func NoAction() error { return nil }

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
	fs       FlightSimulatorInterface
	Comm     *comms.Serial
	switches []Switch
	pots     []Potentiometer
	rotaries []Rotary
}

type port struct {
	name  string
	comm  *comms.Serial
	retry time.Time
}

var serialPorts map[string]port = make(map[string]port)

func Accept(fs2020Handler FlightSimulatorInterface) (*Panel, error) {
	for {
		ports, err := enumerator.GetDetailedPortsList()
		if err != nil {
			return nil, err
		}

		for _, p := range ports {
			if e, found := serialPorts[p.Name]; found && e.retry.After(time.Now()) {
				continue
			}

			// if p.IsUSB {
			// 	fmt.Printf("   USB ID     %s:%s\n", p.VID, p.PID)
			// 	fmt.Printf("   USB serial %s\n", p.SerialNumber)
			// }

			comm, err := comms.OpenSerialPort(p.Name)
			if err != nil {
				slog.Debug("fail to open serial", slog.String("port", p.Name), slog.String("error", err.Error()))
				serialPorts[p.Name] = port{name: p.Name, retry: time.Now().Add(time.Second * 30)}
				continue
			}
			panel, err := NewPanel(fs2020Handler, comm)
			if err != nil {
				slog.Error("fail to get panel identifier", "port", p.Name, "error", err)
				comm.Close()
				serialPorts[p.Name] = port{name: p.Name, retry: time.Now().Add(time.Second * 30)}
				continue
			}

			// update comm
			serialPorts[panel.Comm.Name] = port{name: comm.Name, comm: comm, retry: time.Now().Add(time.Hour * 24 * 365)}
			return panel, nil
		}
		time.Sleep(time.Second * 5)
	}
}

func (h *Panel) Close() error {
	delete(serialPorts, h.Comm.Name)
	h.Comm.Close()
	return nil
}

func (h *Panel) IsKeyboard() bool { return (h.Flags & 0x80) == 0x80 }

func (h *Panel) ProcessSwitch(pin int, value int) error {
	for i := 0; i < len(h.switches); i++ {
		if pin == h.switches[i].Pin {
			return h.switches[i].Change(value)
		}
	}
	return ErrPinNotMapped
}

func (h *Panel) ProcessPot(pin int, value int) (err error) {
	for i := 0; i < len(h.pots); i++ {
		if pin == h.pots[i].Pin {
			return h.pots[i].Change(value)
		}
	}
	return ErrPinNotMapped
}

func (h *Panel) ProcessRotary(pin int, value int) error {
	for i := 0; i < len(h.rotaries); i++ {
		if pin == h.rotaries[i].Pin {
			return h.rotaries[i].Change(value)
		}
	}
	return ErrPinNotMapped
}

func NewPanel(h FlightSimulatorInterface, comm *comms.Serial) (panel *Panel, err error) {
	var buffer [128]byte
	for i := 0; i < 128; i++ {
		comm.Write([]byte{comms.PANEL})
		comm.P.SetReadTimeout(time.Second * 1)
		n, err := comm.Read(buffer[:])
		if err != nil {
			return panel, err
		}
		msg := comms.Panel(buffer[:n])
		if err := msg.IsValid(); err != nil {
			slog.Error("panel id invalid", "port", comm.Name, "error", err)
			continue
		}

		comm.P.SetReadTimeout(-1)
		switch msg.Name() {
		case "G1000Panel":
			p := NewG1000(h)
			p.Comm = comm
			p.Flags = msg.Flags()
			comm.TxLogDebug(0)
			return p, nil

		case "FlapsPanel":
			p := NewFlapsPanel(h)
			p.Comm = comm
			p.Flags = msg.Flags()
			comm.TxLogDebug(0)
			return p, nil

		case "LightsPanel":
			p := NewLightsPanel(h)
			p.Comm = comm
			p.Flags = msg.Flags()
			comm.TxLogDebug(0)
			return p, nil

		case "TestPanel":
			p := NewTestPanel(h)
			p.Comm = comm
			p.Flags = msg.Flags()
			comm.TxLogDebug(0)
			return p, nil

		case "KeyboardPanel":
			p := NewKeyboardPanel(h)
			p.Comm = comm
			p.Flags = msg.Flags()
			comm.TxLogDebug(0)
			comm.TxLogKeyboard(0)
			return p, nil

		default:
			return panel, ErrInvPanel
		}
	}
	return panel, ErrInvPanel
}

func (panel *Panel) processMsg(buf []byte) error {
	switch buf[0] {

	case comms.SWITCH:
		msg := comms.Switch(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}

		if err := panel.ProcessSwitch(msg.Pin(), msg.Value()); err != nil {
			return fmt.Errorf("switch pin=%d value=%d : %w", msg.Pin(), msg.Value(), err)
		}
		return nil

	case comms.POT:
		msg := comms.Pot(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}

		if err := panel.ProcessPot(msg.Pin(), msg.Value()); err != nil {
			return fmt.Errorf("pot pin=%d value=%d : %w", msg.Pin(), msg.Value(), err)
		}
		return nil

	case comms.ROTARY:
		msg := comms.Rotary(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}

		if err := panel.ProcessRotary(msg.Pin(), msg.Value()); err != nil {
			return fmt.Errorf("rotary pin=%d value=%d : %w", msg.Pin(), msg.Value(), err)
		}
		return nil

	case comms.PANEL:
		msg := comms.Panel(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		slog.Debug("panel statistics", slog.String("panel", panel.Name),
			slog.Any("rxcount", msg.StatsRxCount()),
			slog.Any("txcount", msg.StatsTxCount()),
			slog.Any("rxerrors", msg.StatsRxErrors()),
			slog.Any("txerrors", msg.StatsTxErrors()),
			slog.Any("timeout", msg.StatsTimeoutErrors()),
		)
		return nil

	default:
		slog.Error("unexpected msg type", slog.Any("buffer", buf))
	}

	return nil
}

func (panel *Panel) ListenAndServe() error {
	count := 0
	msg := make([]byte, 128)
	for {
		// Read returns a single msg
		n, err := panel.Comm.Read(msg[:])
		if err != nil {
			if errors.Is(err, io.EOF) { // usb disconnected
				slog.Info("usb disconnected", slog.String("panel", panel.Name), slog.String("port", panel.Comm.Name))
				return nil
			}
			if errors.Is(err, comms.ErrMsgInvalid) {
				continue
			}
			return err
		}

		if err := panel.processMsg(msg[:n]); err != nil {
			slog.Error("failed to process msg", "panel", panel.Name, "error", err)
		}
		count++
		if count > 100 {
			panel.Comm.Write([]byte{comms.PANEL})
			count = 0
		}
	}
}
