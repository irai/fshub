//go:build windows

package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/lan"
	"github.com/irai/fshub/simconnect"
	"golang.org/x/exp/slog"
)

func fshubReadWriter(conn *lan.TCPMessenger, fs2020Proxy *simconnect.FlightSimulator) {
	for {
		msg, err := conn.Receive()
		if err != nil {
			panic(err)
		}

		fmt.Println("Received:", msg)
		switch msg["type"] {
		case fs.DecHeadingBugKeys.Name:
			fs2020Proxy.FSDecHeadingBug()
		case fs.IncHeadingBugKeys.Name:
			fs2020Proxy.FSIncHeadingBug()
		default:
			fmt.Println("Unknown message type:", msg["type"])
		}
	}
}

func processVars(vars []simconnect.SimVar, fshub *lan.TCPMessenger) error {
	type PlanePosition struct {
		ICAO24    string
		CallSign  string
		Latitude  float64
		Longitude float64
		Heading   int
		Altitude  int
		IAS       int
	}
	pos := PlanePosition{}
	for _, data := range vars {
		switch data.Name {
		case "PLANE LONGITUDE":
			pos.Longitude = data.Value
		case "PLANE LATITUDE":
			pos.Latitude = data.Value
		case "HEADING INDICATOR":
			pos.Heading = int(data.Value)
		case "INDICATED ALTITUDE":
			pos.Altitude = int(data.Value)
		case "AIRSPEED INDICATED":
			pos.IAS = int(data.Value)
		}
		slog.Info("sending message", "pos", pos)
	}
	return nil
}

func fs2020ReadWriter(handler *simconnect.SimConnectHandler, conn *lan.TCPMessenger) {
	requestDataInterval := time.Millisecond * 2000
	reqDataTicker := time.NewTicker(requestDataInterval)
	defer reqDataTicker.Stop()

	// msg receive polling interval
	// It is important to call GetNextDispatch sufficiently frequently
	// that the queue of information received from the server is processed.
	receiveDataInterval := time.Millisecond * 50
	recvDataTicker := time.NewTicker(receiveDataInterval)
	defer recvDataTicker.Stop()

	for {
		select {
		case <-reqDataTicker.C:
			handler.RequestDataOnSimObjectType()

		case <-recvDataTicker.C:
			vars, err := handler.GetNextDispatch()
			if err != nil {
				slog.Error("GetNextDispatch error", "error", err)
				return
			}
			processVars(vars, conn)
		}
	}
}

func main() {
	handler, err := simconnect.NewSimConnectHandler()
	if err != nil {
		panic(err)
	}
	defer handler.Close()
	fs2020Proxy := simconnect.NewFlightSimulatorProxy(handler)

	conn, err := lan.Connect("172.21.14.184:8080")
	if err != nil {
		panic(err)
	}
	defer conn.Close()

	go fshubReadWriter(conn, fs2020Proxy)
	go fs2020ReadWriter(handler, conn)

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
