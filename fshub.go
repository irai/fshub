package main

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/irai/fshub/comms"
	"github.com/irai/fshub/fs"
)

func main() {
	h, _ := fs.NewFlightSimulator()

	for {
		comm, err := comms.OpenSerialPort("/dev/ttyACM0")
		if err != nil {
			fmt.Println(err)
			time.Sleep(time.Second * 10)
			continue
		}

		h.Keyboard = fs.NewKeyboard(comm)

		comm.Write([]byte{0x05})
		comm.Port.Write([]byte{0xAA, 0x1, 0x05, 0xAA, 0x00, 0xAA, 0xAA})

		// request panel id
		comm.Write([]byte{comms.PANEL})

		msg := [32]byte{}
		for {
			n, err := comm.Read(msg[:])
			if err != nil {
				if errors.Is(err, io.EOF) { // usb disconnected
					fmt.Println("usb disconnected")
					break
				}
				if errors.Is(err, comms.ErrMsgInvalid) {
					continue
				}
				fmt.Println("error reading serial port", err)
				break
			}
			if err := h.TestPanel.ProcessMsg(msg[:n]); err != nil {
				fmt.Println("error processing msg", err)
			}
			// if err := h.G1000.ProcessMsg(msg[:n]); err != nil {
			// fmt.Println(err)
			// }
		}

		fmt.Println("closing comm")
		comm.Close()
	}
}
