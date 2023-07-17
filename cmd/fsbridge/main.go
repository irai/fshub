package main

import (
	"fmt"
	"time"

	"github.com/irai/fshub/lan"
)

func main() {
	conn, err := lan.Connect("172.21.14.184:8080")
	if err != nil {
		panic(err)
	}
	defer conn.Close()

	fsProxy := lan.NewFlightSimulatorProxy(conn)
	for {
		// send something
		fsProxy.FSCom1Com2Toggle()

		msg, err := conn.Receive()
		if err != nil {
			panic(err)
		}

		fmt.Println("Received:", msg)
		time.Sleep(time.Second)
	}
}
