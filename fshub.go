package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/irai/fshub/comms"
	"github.com/irai/fshub/fs"
)

func processG1000Msg(buf []byte, g *fs.G1000) error {
	switch comms.MsgType(buf[0]) {
	case comms.CONFIG:

	case comms.BUTTON:
		msg := comms.Button(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return g.ProcessButton(msg.ID(), msg.Value())

	case comms.SWITCH:
		msg := comms.Switch(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return g.ProcessSwitch(msg.ID(), msg.Value())

	case comms.POT:
		msg := comms.Pot(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return g.ProcessPot(msg.ID(), msg.Value())

	case comms.ROTARY:
		msg := comms.Rotary(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return g.ProcessRotary(msg.ID(), msg.Value())

	case comms.SYNC:
		msg := comms.Sync(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
	default:
		fmt.Printf("ignore msg=%v\n", buf)
	}

	return nil
}

type FlightSimulator struct {
	keyboard *fs.Keyboard
	g1000    *fs.G1000
}

func main() {
	h := FlightSimulator{}
	h.keyboard = fs.NewKeyboard(bytes.NewBuffer(nil))
	h.g1000 = fs.NewG1000(h.keyboard)

	for {
		comm, err := comms.OpenSerialPort("/dev/ttyACM0")
		if err != nil {
			fmt.Println(err)
			time.Sleep(time.Second * 10)
			continue
		}

		msg := [32]byte{}
		for {
			n, err := comm.Read(msg[:])
			if err != nil {
				if errors.Is(err, io.EOF) { // usb disconnected
					fmt.Println("usb disconnected")
					break
				}
				fmt.Println(err)
				break
			}
			if err := processG1000Msg(msg[:n], h.g1000); err != nil {
				fmt.Println(err)
				break
			}
		}

		comm.Close()
	}
}
