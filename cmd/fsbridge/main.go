//go:build windows

package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/irai/fshub/fs2020"
	"github.com/irai/fshub/lan"
)

func fshubReadWriter(conn *lan.TCPMessenger, fs2020Proxy *fs2020.FlightSimulatorSimconnect) {
	for {
		msg, err := conn.Receive()
		if err != nil {
			panic(err)
		}

		fmt.Println("Received:", msg)
		switch msg["type"] {
		case "HEADING_BUG_DEC":
			fs2020Proxy.FSDecHeadingBug()
		case "HEADING_BUG_INC":
			fs2020Proxy.FSIncHeadingBug()
		default:
			fmt.Println("Unknown message type:", msg["type"])
		}
	}
}

func main() {
	fs2020Proxy, err := fs2020.NewFlightSimulatorSimconnect()
	if err != nil {
		panic(err)
	}
	defer fs2020Proxy.Close()

	conn, err := lan.Connect("172.21.14.184:8080")
	if err != nil {
		panic(err)
	}
	defer conn.Close()

	go fshubReadWriter(conn, fs2020Proxy)
	go fs2020Proxy.ListenAndServe()

	// wait for Control-C
	sigterm := make(chan os.Signal, 1)
	defer close(sigterm)
	signal.Notify(sigterm, os.Interrupt, syscall.SIGTERM)
	for {
		select {
		case <-sigterm:
			return
		}
	}
}
