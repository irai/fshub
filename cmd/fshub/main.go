package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/irai/fshub/comms"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/fs2020"
	"github.com/irai/fshub/lan"
	"golang.org/x/exp/slog"
)

type port struct {
	name string
	comm *comms.Serial
}

var serialPorts map[string]port = make(map[string]port)

func accept(dev string) error {
	for {
		comm, err := comms.OpenSerialPort(dev)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				slog.Error("failed to open serial", slog.String("port", dev), slog.String("error", err.Error()))
			}
			time.Sleep(time.Second * 10)
			continue
		}

		panel, err := fs.NewPanel(fs2020Handler, comm)
		if err != nil {
			slog.Error("fail to get panel identifier", "error", dev, err)
			comm.Close()
			continue
		}
		slog.Info("open panel", "name", panel.Name, "dev", comm.Name)

		serialPorts[dev] = port{name: dev, comm: comm}
		if err := panel.ListenAndServe(); err != nil {
			slog.Error("error panel ListenAndServe", "error", err)
		}
		delete(serialPorts, dev)
		comm.Close()
	}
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
			slog.Error("fail to get panel identifier", "error", dev, err)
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

var programLevel = new(slog.LevelVar) // Info by default

var defaultHandler *fs2020.FlightSimulatorKeyboard
var fs2020Handler fs.FlightSimulatorInterface

func main() {
	log := slog.HandlerOptions{Level: programLevel}.NewTextHandler(os.Stderr)
	slog.SetDefault(slog.New(log))
	programLevel.Set(slog.LevelDebug)

	defaultHandler, _ = fs2020.NewFlightSimulatorKeyboard()
	go openKeyboard(defaultHandler, "/dev/ttyS0")
	fs2020Handler = defaultHandler

	go accept("/dev/ttyACM0")
	go accept("/dev/ttyACM1")
	go accept("/dev/ttyACM2")
	go accept("/dev/ttyACM4")
	// go reader(h, "/dev/ttyAMA0")

	go lanHandler()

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
