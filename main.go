package main

import (
	"flag"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"log/slog"

	"errors"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panel"
)

var (
	version     = "0.10.1"
	date        = "Aug 2024"
	downloadURL = "https://github.com/irai/fshub-bin"
)

func broadcastPlanePos() {
	var lastPos fs.CoreInstruments
	h, err := fs.NewXplane12Client() // emulate xplane
	if err != nil {
		slog.Error("error creating xplane handler", "error", err)
		return
	}
	defer h.Close()
	for {
		if shutdown {
			return
		}
		if fsHandler.IsFlying() {
			pos := fsHandler.GetCoreInstruments()
			flight := fsHandler.GetFlight()

			if pos != lastPos {
				hostname, _ := os.Hostname()
				h.SendPacketBECN(hostname)
				h.SendDataPacket20(float32(pos.Latitude), float32(pos.Longitude),
					float32(pos.IndicatedAltitute), float32(pos.IndicatedAltitute),
					float32(flight.OriginLatitude), float32(flight.OriginLongitude))
				// h.SendDataPacket17(0, 0, float32(pos.HeadingIndicator), float32(pos.HeadingIndicator))
				// slog.Info("sending position", "pos", pos)
				lastPos = pos
			}
		}
		time.Sleep(time.Millisecond * 100)
	}
}

func handleCoreInstrumentsNotification(pnl *panel.Panel) func() error {
	return func() error {
		pos := fsHandler.GetCoreInstruments()
		msg := pnl.ToMsgCoreInstruments(pos)
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing position", "error", err)
			return err
		}
		return nil
	}
}

func handleLandingGearNotification(pnl *panel.Panel) func() error {
	return func() error {
		slog.Debug("landing gear notification")
		lg := fsHandler.GetLandingGear()
		msg := pnl.ToMsgLandingGear(lg)
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing landing gear", "error", err)
			return err
		}
		return nil
	}
}

func handleEngineNotification(pnl *panel.Panel) func() error {
	return func() error {
		lg := fsHandler.GetEngines()
		msg := pnl.ToMsgEngines(1, lg)
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing landing gear", "error", err)
			return err
		}
		return nil
	}
}

func handleAutopilotNotification(pnl *panel.Panel) func() error {
	return func() error {
		a := fsHandler.GetAutopilot()
		msg := pnl.ToMsgAutopilot(a)
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing autopilot", "error", err)
			return err
		}
		return nil
	}
}

func handleRadioNotification(pnl *panel.Panel) func() error {
	return func() error {
		a := fsHandler.GetRadio()
		msg := pnl.ToMsgRadio(a)
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing autopilot", "error", err)
			return err
		}
		return nil
	}
}

func handleWeatherNotification(pnl *panel.Panel) func() error {
	return func() error {
		a := fsHandler.GetWeather()
		msg := pnl.ToMsgWeather(a)
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing weather", "error", err)
			return err
		}
		return nil
	}
}

func processPanels(h *panel.PanelCtxt, fsHandler fs.FlightSimulatorInterface) {
	for {
		p, err := h.Accept()
		if err != nil {
			if err != panel.ErrPanelShutdown {
				slog.Error("error accepting panel", "error", err)
			}
			return
		}

		// create a goroutine to process the panel
		go func(pnl *panel.Panel) {
			defer pnl.Close()

			// slog.Info("panel connected", "name", pnl.Name, "port", pnl.PortName)

			pnl.WriteMsg([]string{"panel"})
			for {
				msg, err := pnl.ReadMsg()
				if err != nil {
					if errors.Is(err, panel.ErrMsgInvalid) {
						continue
					}
					if !errors.Is(err, panel.ErrPortClosed) {
						slog.Error("error panel Read", "error", err)
					}
					break
				}
				switch strings.ToUpper(msg[0]) {
				case "SET", "SET_N":
					if err := panel.ProcessSetIndexAction(fsHandler, pnl, msg); err != nil {
						slog.Error("action failed", "panel", pnl.Name, "action", msg[0], "error", err, "msg", msg)
					}

				case "INC", "INC_N":
					if err := panel.ProcessIncIndexAction(fsHandler, pnl, msg); err != nil {
						slog.Error("action failed", "panel", pnl.Name, "action", msg[0], "error", err, "msg", msg)
					}

				case "PANEL":
					if len(msg) < 4 {
						slog.Error("invalid panel request", slog.String("panel", pnl.Name), slog.String("port", pnl.PortName), slog.Any("msg", msg))
					}
					slog.Info("panel connected", slog.String("port", pnl.PortName), slog.String("panel", pnl.Name),
						slog.String("protocol", msg[2]),
						slog.String("version", msg[3]))

				case "NOTIFICATION": // panel want to be notified of events
					if len(msg) < 2 {
						slog.Error("invalid notification request", slog.String("panel", pnl.Name), slog.String("port", pnl.PortName), slog.Any("msg", msg))
						continue
					}

					slog.Debug("notification request", slog.String("panel", pnl.Name), slog.String("port", pnl.PortName), slog.Any("msg", msg))
					switch strings.ToUpper(msg[1]) {
					case "CORE_INSTRUMENTS":
						fsHandler.RegisterNotification(pnl.Name, "CORE_INSTRUMENTS", handleCoreInstrumentsNotification(pnl))
						defer fsHandler.RegisterNotification(pnl.Name, "CORE_INSTRUMENTS", nil) // clear handler on exit

					case "LANDING_GEAR":
						fsHandler.RegisterNotification(pnl.Name, "LANDING_GEAR", handleLandingGearNotification(pnl))
						defer fsHandler.RegisterNotification(pnl.Name, "LANDING_GEAR", nil) // clear handler on exit

					case "ENGINES":
						fsHandler.RegisterNotification(pnl.Name, "ENGINES", handleEngineNotification(pnl))
						defer fsHandler.RegisterNotification(pnl.Name, "ENGINES", nil) // clear handler on exit

					case "AUTOPILOT":
						fsHandler.RegisterNotification(pnl.Name, "AUTOPILOT", handleAutopilotNotification(pnl))
						defer fsHandler.RegisterNotification(pnl.Name, "AUTOPILOT", nil) // clear handler on exit

					case "RADIO":
						fsHandler.RegisterNotification(pnl.Name, "RADIO", handleRadioNotification(pnl))
						defer fsHandler.RegisterNotification(pnl.Name, "RADIO", nil) // clear handler on exit

					case "WEATHER":
						fsHandler.RegisterNotification(pnl.Name, "WEATHER", handleWeatherNotification(pnl))
						defer fsHandler.RegisterNotification(pnl.Name, "WEATHER", nil) // clear handler on exit

					default:
						slog.Error("unknown notification request", slog.String("panel", pnl.Name), slog.String("port", pnl.PortName), slog.Any("msg", msg))
					}

				default:
					slog.Error("invalid action", slog.String("action", msg[0]), slog.Any("msg", msg))
				}
			}
		}(p)
	}
}

var programLevel = new(slog.LevelVar) // Info by default
var shutdown bool
var fsHandler fs.FlightSimulatorInterface

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: programLevel}))
	slog.SetDefault(logger)
	var logLevel string
	flag.StringVar(&logLevel, "l", "info", "set log level to error, info, debug")
	flag.Parse()
	switch logLevel {
	case "debug":
		programLevel.Set(slog.LevelDebug)
	case "info":
		programLevel.Set(slog.LevelInfo)
	default:
		programLevel.Set(slog.LevelError)
	}

	var err error

	sigterm := make(chan os.Signal, 1)
	defer close(sigterm)
	signal.Notify(sigterm, os.Interrupt, syscall.SIGTERM)

	slog.Info("fshub: flight simulator hub", "version", version, "date", date, "url", downloadURL)
	for {
		// slog.Info("starting fshub")
		wakeup := make(chan bool, 1)
		fsHandler, err = fs.NewFS2020()
		if err != nil {
			slog.Info("FS2020 is not running")

			if fsHandler, err = fs.NewXplane12Handler(); err != nil {
				slog.Info("Xplane is not running")
				fsHandler = fs.NewEmptyHandler()
			}
		}

		go func(fsHandler fs.FlightSimulatorInterface) {
			if err := fsHandler.ListenAndServe(); err != nil {
				slog.Error("simconnect closed", "error", err.Error())
			}
			slog.Debug("simconnect listen and serve terminated")
			wakeup <- true
		}(fsHandler)

		panelCtxt, err := panel.NewCtxt()
		if err != nil {
			slog.Error("error creating panel context", "error", err)
			os.Exit(1)
		}

		slog.Info("fshub connected", "name", fsHandler.Name())

		go func(panelCtxt *panel.PanelCtxt, fsHandler fs.FlightSimulatorInterface) {
			processPanels(panelCtxt, fsHandler)
			slog.Debug("process panel terminated")
			wakeup <- true
		}(panelCtxt, fsHandler)

		if fsHandler.Name() == "FS2020" {
			go broadcastPlanePos()
		}

		// wait for Control-C
		select {
		case <-sigterm:
			shutdown = true
			slog.Info("shutting down fshub")
			panelCtxt.Shutdown()
			fsHandler.Close()
			time.Sleep(time.Second * 1)
			os.Exit(0)

		case <-wakeup:
			slog.Info("fshub attempting to reconnect...")
			shutdown = true
			panelCtxt.Shutdown()
			fsHandler.Close()
			time.Sleep(time.Second * 3)
			shutdown = false
		}
	}
}
