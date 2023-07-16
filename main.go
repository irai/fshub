package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/irai/fshub/comms"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/lan"
	"golang.org/x/exp/slog"
)

func accept(h *fs.FlightSimulatorKeyboard, dev string) error {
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

func main() {
	log := slog.HandlerOptions{Level: programLevel}.NewTextHandler(os.Stderr)
	slog.SetDefault(slog.New(log))
	programLevel.Set(slog.LevelDebug)

	h, _ := fs.NewFlightSimulator()

	go accept(h, "/dev/ttyACM0")
	go accept(h, "/dev/ttyACM1")
	go accept(h, "/dev/ttyACM2")
	go accept(h, "/dev/ttyACM4")
	go accept(h, "/dev/ttyS0")
	// go reader(h, "/dev/ttyAMA0")

	if false { // disabled for now
		go tcpHandler(h)
	}

	time.Sleep(time.Hour * 24 * 365)

}

func tcpHandler(h *fs.FlightSimulatorKeyboard) error {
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

		go func(h *lan.TCPMessenger) {
			b := make([]byte, 1024)
			n, err := conn.Read(b)
			if err != nil {
				slog.Error("error reading message", "error", err)
				return
			}
			fmt.Println("got message", b[:n])
		}(conn)
	}
}
