package fshub

import (
	"errors"
	"fmt"
	"io"
	"time"
)

var ErrMsgTooShort error = errors.New("message too short")
var ErrMsgTooLong error = errors.New("message too long")
var ErrMsgInvalid error = errors.New("message invalid")

func main() {
	for {
		comm, err := OpenSerialPort("/dev/ttyACM0")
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
			if err := ProcessMsg(msg[:n]); err != nil {
				fmt.Println(err)
				break
			}
		}

		comm.Close()
	}
}
