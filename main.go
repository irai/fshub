package main

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/irai/fshub/comms"
	"github.com/irai/fshub/fs"
)

func reader(h *fs.FlightSimulator, dev string) error {
	for {
		comm, err := comms.OpenSerialPort(dev)
		if err != nil {
			time.Sleep(time.Second * 10)
			continue
		}
		fmt.Println("success opening serial", dev)

		panel, err := getPanelID(h, comm)
		if err != nil {
			fmt.Println("invalid panel id", err)
			comm.Close()
			continue
		}

		if panel.IsKeyboard() {
			fmt.Println("got keyboard", dev)
			h.AttachKeyboard(comm)
		}

		msg := make([]byte, 128)
		for {
			// Read returns a single msg
			n, err := comm.Read(msg[:])
			if err != nil {
				if errors.Is(err, io.EOF) { // usb disconnected
					fmt.Println("usb disconnected")
					err = nil
					break
				}
				if errors.Is(err, comms.ErrMsgInvalid) {
					continue
				}
				fmt.Println("error reading serial port", err)
				break
			}

			if err := processMsg(panel, msg[:n]); err != nil {
				fmt.Println("error processing msg", err)
			}
		}

		comm.Close()
	}
}

func getPanelID(h *fs.FlightSimulator, comm *comms.Serial) (panel fs.Panel, err error) {
	var msg [128]byte
	for i := 0; i < 128; i++ {
		comm.Write([]byte{0x05})
		n, err := comm.Read(msg[:])
		if err != nil {
			return panel, err
		}
		msg := comms.Panel(msg[:n])
		if err := msg.IsValid(); err != nil {
			fmt.Println("panel id invalid", err)
			continue
		}
		fmt.Println("got panel ", msg.Name())

		switch msg.Name() {
		case "G1000Panel":
			p := fs.NewG1000(h)
			p.Flags = msg.Flags()
			return p, nil

		case "FlapsPanel":
			p := fs.NewFlapsPanel(h)
			p.Flags = msg.Flags()
			return p, nil

		case "LightsPanel":
			p := fs.NewLightsPanel(h)
			p.Flags = msg.Flags()
			return p, nil

		case "TestPanel":
			p := fs.NewTestPanel(h)
			p.Flags = msg.Flags()
			return p, nil

		case "KeyboardPanel":
			p := fs.NewDummyPanel(h)
			p.Flags = msg.Flags()
			return p, nil

		default:
			return panel, fs.ErrInvPanel
		}
	}
	// os.Exit(1)
	return panel, fs.ErrInvPanel
}

func processMsg(panel fs.Panel, buf []byte) error {
	switch comms.MsgType(buf[0]) {
	case comms.CONFIG:

	case comms.BUTTON:
		msg := comms.Button(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return panel.ProcessButton(msg.ID(), msg.Value())

	case comms.SWITCH:
		msg := comms.Switch(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return panel.ProcessSwitch(msg.ID(), msg.Value())

	case comms.POT:
		msg := comms.Pot(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return panel.ProcessPot(msg.ID(), msg.Value())

	case comms.ROTARY:
		msg := comms.Rotary(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return panel.ProcessRotary(msg.ID(), msg.Value())

	case comms.PANEL:
		msg := comms.Panel(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		panel.SetName(msg.Name())
		fmt.Printf("received panel name=%v\n", panel.Name())
		return nil

	case comms.SYNC:
		msg := comms.Sync(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		fmt.Printf("ignore sync msg=%v\n", buf)
	default:
		fmt.Printf("ignore msg=%v\n", buf)
	}

	return nil
}

var readerChannel chan error

func main() {
	// readerChannel := make(chan reader)

	h, _ := fs.NewFlightSimulator()

	go reader(h, "/dev/ttyACM0")
	go reader(h, "/dev/ttyACM1")
	go reader(h, "/dev/ttyACM2")
	go reader(h, "/dev/ttyACM4")
	go reader(h, "/dev/ttyS0")
	go reader(h, "/dev/ttyAMA0")
	go reader(h, "/dev/ttyACM4")

	time.Sleep(time.Hour * 24)

}
