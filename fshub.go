package main

import (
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
	}

	return nil
}

func processButton(p comms.Button) error {
	fmt.Println("got button ", p)
	return nil
}
func processPOT(p comms.Pot) error {
	fmt.Println("got pot ", p)
	return nil
}
func processSwitch(p comms.Switch) error {
	fmt.Println("got switch ", p)
	return nil
}
func processRotary(p comms.Rotary) error {
	fmt.Println("got rotary ", p)
	return nil
}

var keyboard *fs.Keyboard
var g1000Handler *fs.G1000

func main() {
	keyboard = fs.NewKeyboard()
	g1000Handler = &fs.G1000{}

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
			if err := processG1000Msg(msg[:n], g1000Handler); err != nil {
				fmt.Println(err)
				break
			}
		}

		comm.Close()
	}
}
