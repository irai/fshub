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
)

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
			hostname, _ := os.Hostname()
			h.SendPacketBECN(hostname)
			h.SendDataPacket20(float32(pos.Latitude), float32(pos.Longitude), float32(pos.Altitude), float32(pos.Altitude))
			h.SendDataPacket17(0, 0, float32(pos.Heading), float32(pos.Heading))
			slog.Debug("sending position", "pos", pos)
			lastPos = pos
		}
		time.Sleep(time.Second * 1)
	}
}

func processPanels() {
	for {
		panel, err := fs.Accept(fs2020Handler)
		if err != nil {
			slog.Error("error accepting panel", "error", err)
			panic(err) // this should never happen
		}

		slog.Info("panel connected", "name", panel.Name, "port", panel.Comm.Name)

		go func(panel *fs.Panel) {
			if err := panel.ListenAndServe(); err != nil {
				slog.Error("error panel ListenAndServe", "error", err)
			}
			panel.Close()
			slog.Info("panel disconnected", "name", panel.Name, "port", panel.Comm.Name)
		}(panel)
	}
}

var programLevel = new(slog.LevelVar) // Info by default
var defaultHandler *fs2020.FlightSimulatorKeyboard
var fs2020Handler fs.FlightSimulatorInterface

func main() {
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

	go processPanels()

	go simconnect.ListenAndServe()

	go broadcastPlanePos()

	time.Sleep(time.Hour * 24 * 365)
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
		fs2020Handler = fsProxy

		go func(h *lan.TCPMessenger) {
			for {
				fields, err := h.Receive()
				if err != nil {
					slog.Error("error receiving message", "error", err)
					fs2020Handler = defaultHandler
					return
				}
				fmt.Println("got message", fields)
				fsProxy.FSDecHeadingBug()
			}
		}(conn)
	}
}
