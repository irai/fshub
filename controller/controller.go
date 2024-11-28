package controller

import (
	"errors"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panel"
)

var (
	ErrNoFlightSimulator       = errors.New("no flight simulator found")
	ErrPanelContext            = errors.New("error creating panel context")
	ErrMsgInvalid        error = errors.New("message invalid")
)

type Controller struct {
	fsHandler fs.FlightSimulatorInterface
	panelCtxt *panel.PanelCtxt
	shutdown  bool
	wakeup    chan bool
}

func NewController() (*Controller, error) {
	var err error

	h := &Controller{wakeup: make(chan bool, 3)} // 3 is the max number of goroutines to wait for
	h.fsHandler, err = fs.NewFS2020()
	if err != nil {
		slog.Debug("FS2020 is not running")

		if h.fsHandler, err = fs.NewXplane12Handler(); err != nil {
			slog.Debug("Xplane is not running")
			h.fsHandler = fs.NewEmptyHandler()
			return nil, ErrNoFlightSimulator
		}
	}

	h.panelCtxt, err = panel.NewCtxt()
	if err != nil {
		return nil, ErrPanelContext
	}

	return h, nil
}

func (hh *Controller) Name() string {
	return hh.fsHandler.Name()
}

func (hh *Controller) broadcastPlanePos() {
	var lastPos fs.CoreInstruments
	h, err := fs.NewXplane12Client() // emulate xplane
	if err != nil {
		slog.Error("error creating xplane handler", "error", err)
		return
	}
	defer h.Close()
	for {
		if hh.shutdown {
			return
		}
		if hh.fsHandler.IsFlying() {
			pos := hh.fsHandler.GetCoreInstruments()
			flight := hh.fsHandler.GetFlight()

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

func (hh *Controller) handleCoreInstrumentsNotification(pnl *panel.Panel) func() error {
	return func() error {
		pos := hh.fsHandler.GetCoreInstruments()
		msg := pos.ToMsg()
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing position", "error", err)
			return err
		}
		return nil
	}
}

func (hh *Controller) handleLandingGearNotification(pnl *panel.Panel) func() error {
	return func() error {
		slog.Debug("landing gear notification")
		lg := hh.fsHandler.GetLandingGear()
		msg := lg.ToMsg()
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing landing gear", "error", err)
			return err
		}
		return nil
	}
}

func (hh *Controller) handleEngineNotification(pnl *panel.Panel) func() error {
	return func() error {
		lg := hh.fsHandler.GetEngines()
		msg := ToMsgEngines(1, lg)
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing landing gear", "error", err)
			return err
		}
		return nil
	}
}

func (hh *Controller) handleAutopilotNotification(pnl *panel.Panel) func() error {
	return func() error {
		a := hh.fsHandler.GetAutopilot()
		msg := a.ToMsg()
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing autopilot", "error", err)
			return err
		}
		return nil
	}
}

func (hh *Controller) handleRadioNotification(pnl *panel.Panel) func() error {
	return func() error {
		a := hh.fsHandler.GetRadio()
		msg := a.ToMsg()
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing autopilot", "error", err)
			return err
		}
		return nil
	}
}

func (hh *Controller) handleWeatherNotification(pnl *panel.Panel) func() error {
	return func() error {
		a := hh.fsHandler.GetWeather()
		msg := a.ToMsg()
		if err := pnl.WriteMsg(msg); err != nil {
			slog.Error("error writing weather", "error", err)
			return err
		}
		return nil
	}
}

func (hh *Controller) processPanels() error {
	for {
		p, err := hh.panelCtxt.Accept()
		if err != nil {
			if err == panel.ErrPanelShutdown {
				return nil
			}
			return err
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
					if err := processSetIndexAction(hh.fsHandler, pnl, msg); err != nil {
						slog.Error("action failed", "panel", pnl.Name, "action", msg[0], "error", err, "msg", msg)
					}

				case "INC", "INC_N":
					if err := processIncIndexAction(hh.fsHandler, pnl, msg); err != nil {
						slog.Error("action failed", "panel", pnl.Name, "action", msg[0], "error", err, "msg", msg)
					}

				case "PANEL":
					if len(msg) < 4 {
						slog.Error("invalid panel request", slog.String("panel", pnl.Name), slog.String("port", pnl.PortName), slog.Any("msg", msg))
					}
					slog.Info("panel connected", slog.String("id", pnl.Id), slog.String("protocol", pnl.Protocol), slog.String("version", pnl.Version))

				case "NOTIFICATION": // panel want to be notified of events
					if len(msg) < 2 {
						slog.Error("invalid notification request", slog.String("panel", pnl.Name), slog.String("port", pnl.PortName), slog.Any("msg", msg))
						continue
					}

					slog.Debug("notification request", slog.String("panel", pnl.Name), slog.String("port", pnl.PortName), slog.Any("msg", msg))
					switch strings.ToUpper(msg[1]) {
					case "CORE_INSTRUMENTS":
						hh.fsHandler.RegisterNotification(pnl.Id, "CORE_INSTRUMENTS", hh.handleCoreInstrumentsNotification(pnl))
						defer hh.fsHandler.RegisterNotification(pnl.Id, "CORE_INSTRUMENTS", nil) // clear handler on exit

					case "LANDING_GEAR":
						hh.fsHandler.RegisterNotification(pnl.Id, "LANDING_GEAR", hh.handleLandingGearNotification(pnl))
						defer hh.fsHandler.RegisterNotification(pnl.Id, "LANDING_GEAR", nil) // clear handler on exit

					case "ENGINES":
						hh.fsHandler.RegisterNotification(pnl.Id, "ENGINES", hh.handleEngineNotification(pnl))
						defer hh.fsHandler.RegisterNotification(pnl.Id, "ENGINES", nil) // clear handler on exit

					case "AUTOPILOT":
						hh.fsHandler.RegisterNotification(pnl.Id, "AUTOPILOT", hh.handleAutopilotNotification(pnl))
						defer hh.fsHandler.RegisterNotification(pnl.Id, "AUTOPILOT", nil) // clear handler on exit

					case "RADIO":
						hh.fsHandler.RegisterNotification(pnl.Id, "RADIO", hh.handleRadioNotification(pnl))
						defer hh.fsHandler.RegisterNotification(pnl.Id, "RADIO", nil) // clear handler on exit

					case "WEATHER":
						hh.fsHandler.RegisterNotification(pnl.Id, "WEATHER", hh.handleWeatherNotification(pnl))
						defer hh.fsHandler.RegisterNotification(pnl.Id, "WEATHER", nil) // clear handler on exit

					default:
						slog.Error("unknown notification request", slog.String("panel", pnl.Id), slog.String("port", pnl.PortName), slog.Any("msg", msg))
					}

				default:
					slog.Error("invalid action", slog.String("action", msg[0]), slog.Any("msg", msg))
				}
			}
		}(p)
	}
}

func (h *Controller) ListenAndServe() error {
	var err error
	go func(h *Controller) {
		if err = h.fsHandler.ListenAndServe(); err != nil {
			slog.Error("fs connection closed", "error", err.Error())
		}
		slog.Debug("fs listen and serve terminated")
		h.wakeup <- true
	}(h)

	go func(panelCtxt *panel.PanelCtxt, fsHandler fs.FlightSimulatorInterface) {
		if err = h.processPanels(); err != nil {
			slog.Error("error processing panels", "error", err)
		}
		slog.Debug("process panel terminated")
		h.wakeup <- true
	}(h.panelCtxt, h.fsHandler)

	if h.fsHandler.Name() == "FS2020" || h.fsHandler.Name() == "FS2024" {
		go h.broadcastPlanePos()
	}

	<-h.wakeup
	return err
}

func (h *Controller) Shutdown() {
	if !h.shutdown { // avoid multiple shutdowns
		h.shutdown = true
		h.panelCtxt.Shutdown()
		h.fsHandler.Close()
		h.wakeup <- true
		time.Sleep(time.Second * 1)
	}
}
