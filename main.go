package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/irai/fshub/comms"
	"github.com/irai/fshub/fs"
	"golang.org/x/exp/slog"
)

func reader(h *fs.FlightSimulator, dev string) error {
	for {
		comm, err := comms.OpenSerialPort(dev)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				slog.Error("failed to open serial", slog.String("port", dev), slog.String("error", err.Error()))
			}
			time.Sleep(time.Second * 10)
			continue
		}

		panel, err := getPanelID(h, comm)
		if err != nil {
			slog.Error("fail to get panel identifier", "error", err)
			comm.Close()
			continue
		}
		slog.Info("open panel", "name", panel.Name(), "dev", comm.Name)

		if panel.IsKeyboard() {
			h.AttachKeyboard(comm)
		}

		count := 0
		msg := make([]byte, 128)
		for {
			// Read returns a single msg
			n, err := comm.Read(msg[:])
			if err != nil {
				if errors.Is(err, io.EOF) { // usb disconnected
					slog.Info("usb disconnected", slog.String("panel", panel.Name()), slog.String("port", dev))
					err = nil
					break
				}
				if errors.Is(err, comms.ErrMsgInvalid) {
					continue
				}
				slog.Error("error reading serial port", "error", err)
				break
			}

			if err := processMsg(panel, msg[:n]); err != nil {
				slog.Error("error processing msg", "panel", panel.Name(), "error", err)
			}
			count++
			if count > 5 {
				comm.Write([]byte{comms.PANEL})
				count = 0
			}
		}

		comm.Close()
	}
}

func getPanelID(h *fs.FlightSimulator, comm *comms.Serial) (panel fs.Panel, err error) {
	var buffer [128]byte
	for i := 0; i < 128; i++ {
		comm.Write([]byte{comms.PANEL})
		n, err := comm.Read(buffer[:])
		if err != nil {
			return panel, err
		}
		msg := comms.Panel(buffer[:n])
		if err := msg.IsValid(); err != nil {
			fmt.Println("panel id invalid", err)
			continue
		}

		switch msg.Name() {
		case "G1000Panel":
			p := fs.NewG1000(h)
			p.Flags = msg.Flags()
			comm.TxLogDebug(1)
			return p, nil

		case "FlapsPanel":
			p := fs.NewFlapsPanel(h)
			p.Flags = msg.Flags()
			comm.TxLogDebug(0)
			return p, nil

		case "LightsPanel":
			p := fs.NewLightsPanel(h)
			p.Flags = msg.Flags()
			comm.TxLogDebug(0)
			return p, nil

		case "TestPanel":
			p := fs.NewTestPanel(h)
			p.Flags = msg.Flags()
			comm.TxLogDebug(0)
			return p, nil

		case "KeyboardPanel":
			p := fs.NewTestPanel(h)
			p.Flags = msg.Flags()
			comm.TxLogDebug(0)
			return p, nil

		default:
			return panel, fs.ErrInvPanel
		}
	}
	// os.Exit(1)
	return panel, fs.ErrInvPanel
}

func processMsg(panel fs.Panel, buf []byte) error {
	switch buf[0] {

	case comms.SWITCH:
		msg := comms.Switch(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}

		slog.Debug("process switch", slog.String("panel", panel.Name()), slog.Int("pin", msg.Pin()), slog.Int("value", msg.Value()))

		if err := panel.ProcessSwitch(msg.Pin(), msg.Value()); err != nil {
			return fmt.Errorf("switch pin=%d value=%d : %w", msg.Pin(), msg.Value(), err)
		}
		return nil

	case comms.POT:
		msg := comms.Pot(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}

		slog.Debug("process pot", slog.String("panel", panel.Name()), slog.Int("pin", msg.Pin()), slog.Int("value", msg.Value()))

		if err := panel.ProcessPot(msg.Pin(), msg.Value()); err != nil {
			return fmt.Errorf("pot pin=%d value=%d : %w", msg.Pin(), msg.Value(), err)
		}
		return nil

	case comms.ROTARY:
		msg := comms.Rotary(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}

		slog.Debug("process rotary", slog.String("panel", panel.Name()), slog.Int("pin", msg.Pin()), slog.Int("value", msg.Value()))

		if err := panel.ProcessRotary(msg.Pin(), msg.Value()); err != nil {
			return fmt.Errorf("rotary pin=%d value=%d : %w", msg.Pin(), msg.Value(), err)
		}
		return nil

	case comms.PANEL:
		msg := comms.Panel(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		slog.Info("panel statistics", slog.String("panel", panel.Name()),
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

var programLevel = new(slog.LevelVar) // Info by default

func main() {
	log := slog.HandlerOptions{Level: programLevel}.NewTextHandler(os.Stderr)
	slog.SetDefault(slog.New(log))
	programLevel.Set(slog.LevelDebug)

	h, _ := fs.NewFlightSimulator()

	go reader(h, "/dev/ttyACM0")
	go reader(h, "/dev/ttyACM1")
	go reader(h, "/dev/ttyACM2")
	go reader(h, "/dev/ttyACM4")
	go reader(h, "/dev/ttyS0")
	// go reader(h, "/dev/ttyAMA0")

	time.Sleep(time.Hour * 24 * 365)

}
