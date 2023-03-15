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
				fmt.Println(err)
				break
			}
			if err := h.TestPanel.ProcessMsg(msg[:n]); err != nil {
				fmt.Println(err)
			}
			// if err := h.G1000.ProcessMsg(msg[:n]); err != nil {
			// fmt.Println(err)
			// }
		}

		fmt.Println("closing comm")
		comm.Close()
	}
}
