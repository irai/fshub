package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	"log/slog"

	"github.com/irai/fshub/comms"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/fs2020"
	"github.com/irai/fshub/lan"
	"go.bug.st/serial/enumerator"
)

type port struct {
	name string
	comm *comms.Serial
}

var serialPorts map[string]port = make(map[string]port)

func accept(dev string) error {
	comm, err := comms.OpenSerialPort(dev)
	if err != nil {
		slog.Error("failed to open serial", slog.String("port", dev), slog.String("error", err.Error()))
		return err
	}
	defer comm.Close()

	panel, err := fs.NewPanel(fs2020Handler, comm)
	if err != nil {
		slog.Error("fail to get panel identifier", "dev", dev, "error", err)
		return err
	}
	slog.Info("open panel", "name", panel.Name, "dev", comm.Name)

	// update comm
	serialPorts[dev] = port{name: dev, comm: comm}
	if err := panel.ListenAndServe(); err != nil {
		slog.Error("error panel ListenAndServe", "error", err)
		return err
	}
	return nil
}

func openKeyboard(h *fs2020.FlightSimulatorKeyboard, dev string) error {
	for {
		comm, err := comms.OpenSerialPort(dev)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				slog.Error("failed to open serial", slog.String("port", dev), slog.String("error", err.Error()))
			}
			time.Sleep(time.Second * 10)
			continue
		}

		panel, err := fs.NewPanel(h, comm)
		if err != nil {
			slog.Error("fail to get panel identifier", "dev", dev, "error", err)
			comm.Close()
			continue
		}
		slog.Info("open panel", "name", panel.Name, "dev", comm.Name)

		if panel.IsKeyboard() {
			h.AttachKeyboard(comm)
		}

		if err := panel.ListenAndServe(); err != nil {
			slog.Error("error panel ListenAndServe", "error", err)
		}
		comm.Close()
	}
}

func broadcastPlanePos() {
	var lastPos fs.PlanePosition
	h, err := lan.NewXplane()
	if err != nil {
		panic(err)
	}
	for {
		pos := fs2020Handler.GetPlanePosition()
		pos.Heading = float64(int(pos.Heading))   // truncate heading
		pos.Altitude = float64(int(pos.Altitude)) // truncate altitude
		pos.Latitude = float64(int(pos.Latitude*1000000)) / 1000000
		pos.Longitude = float64(int(pos.Longitude*1000000)) / 1000000
		if pos != lastPos {
			h.SendDataPacket20(float32(pos.Latitude), float32(pos.Longitude), float32(pos.Altitude), float32(pos.Altitude))
			slog.Debug("sending position", "pos", pos)
			lastPos = pos
		}
		time.Sleep(time.Second * 1)
	}
}

var programLevel = new(slog.LevelVar) // Info by default

var defaultHandler *fs2020.FlightSimulatorKeyboard
var fs2020Handler fs.FlightSimulatorInterface

func listenSerial() {
	for {
		ports, err := enumerator.GetDetailedPortsList()
		if err != nil {
			slog.Error("getDetailedPortList failed", err.Error())
			time.Sleep(time.Second * 10)
			continue
		}

		for _, p := range ports {
			if _, ok := serialPorts[p.Name]; !ok {
				fmt.Printf("Found port: %s\n", p.Name)
				if p.IsUSB {
					fmt.Printf("   USB ID     %s:%s\n", p.VID, p.PID)
					fmt.Printf("   USB serial %s\n", p.SerialNumber)
				}
				serialPorts[p.Name] = port{name: p.Name}
				go func(name string) {
					accept(name)
					delete(serialPorts, name)
				}(p.Name)
			}
		}

		time.Sleep(time.Second * 5)
	}
}

func main() {
	// log := slog.HandlerOptions{Level: programLevel}.NewTextHandler(os.Stderr)
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: programLevel}))
	slog.SetDefault(log)
	programLevel.Set(slog.LevelDebug)

	if false {
		defaultHandler, _ = fs2020.NewFlightSimulatorKeyboard()
		go openKeyboard(defaultHandler, "/dev/ttyS0")
		fs2020Handler = defaultHandler
	}

	simconnect, err := fs2020.NewFlightSimulatorSimconnect()
	if err != nil {
		slog.Error("failed to connect to simconnect", "error", err)
		os.Exit(-1)
	}
	fs2020Handler = simconnect

	slog.Info("starting fshub")
	// port1 := "dev/ttyACM0"
	// port2 := "dev/ttyACM1"
	// port3 := "dev/ttyACM2"
	// port4 := "dev/ttyACM4"

	// if false { // windows
	// 	port1 = "COM3"
	// 	port2 = "COM4"
	// 	port3 = "COM5"
	// 	port4 = "COM6"
	// }

	go listenSerial()
	// go accept(port1)
	// go accept(port2)
	// go accept(port3)
	// go accept(port4)
	// go reader(h, "/dev/ttyAMA0")

	// go lanHandler()
	go simconnect.ListenAndServe()

	go broadcastPlanePos()

	time.Sleep(time.Hour * 24 * 365)

}

func changeFS2020Interface(handler fs.FlightSimulatorInterface) {
	fs2020Handler = handler

	// stop all panels
	for _, p := range serialPorts {
		p.comm.Close()
	}
}

func lanHandler() error {
	ln, err := lan.Listen(":8080")
	if err != nil {
		return err
	}
	for {
		conn, err := ln.Accept()
		if err != nil {
			slog.Error("error accepting connection", "error", err)
			continue
		}
		slog.Info("got connection", "remote", conn.Conn.RemoteAddr())

		fsProxy := lan.NewFlightSimulatorProxy(conn)
		changeFS2020Interface(fsProxy)

		go func(h *lan.TCPMessenger) {
			for {
				fields, err := h.Receive()
				if err != nil {
					slog.Error("error receiving message", "error", err)
					changeFS2020Interface(defaultHandler)
					return
				}
				fmt.Println("got message", fields)
				fsProxy.FSDecHeadingBug()
			}
		}(conn)
	}
}
