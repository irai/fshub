package main

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/irai/fshub/comms"
)

func main() {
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
			if err := comms.ProcessMsg(msg[:n]); err != nil {
				fmt.Println(err)
				break
			}
		}

		comm.Close()
	}
}
