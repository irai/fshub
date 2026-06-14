package controller

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/msfs"
	"github.com/irai/fshub/panel"
	"github.com/irai/fshub/xplane"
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
	h.fsHandler, err = msfs.NewFS2020()
	if err != nil {
		slog.Debug("FS2020 is not running")

		if h.fsHandler, err = xplane.NewXplane12Handler(); err != nil {
			slog.Debug("Xplane is not running")
			h.fsHandler = fs.NewEmptyHandler()
			return nil, ErrNoFlightSimulator
		}
	}

	h.panelCtxt, err = panel.NewCtxt()
	if err != nil {
		return nil, err
	}

	return h, nil
}

func (h *Controller) Name() string {
	return h.fsHandler.Name()
}

func (h *Controller) broadcastPlanePos() {
	var lastPos fs.CoreInstruments
	xp, err := xplane.NewXplane12Client() // emulate xplane
	if err != nil {
		slog.Error("error creating xplane handler", "error", err)
		return
	}
	defer xp.Close()
	for {
		if h.shutdown {
			return
		}
		if h.fsHandler.IsFlying() {
			pos := h.fsHandler.GetCoreInstruments()
			flight := h.fsHandler.GetFlight()

			if pos != lastPos {
				hostname, _ := os.Hostname()
				xp.SendPacketBECN(hostname)
				xp.SendDataPacket20(float32(pos.Latitude), float32(pos.Longitude),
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

// processSetIndexAction processes a set msg.
func (h *Controller) processSetIndexAction(pnl *panel.Panel, msg []string) (err error) {
	index := uint32(0)
	value := float64(0)

	switch strings.ToUpper(msg[0]) {
	case "SET_N":
		//set_n messages contain at 4 fields
		// msg[0] = "set_n"
		// msg[1] = flight simulator variable
		// msg[2] = index to indicate which control to set (for example, which engine to set throttle)
		// msg[3] = value
		if len(msg) != 4 {
			return ErrMsgInvalid
		}
		if v, err := strconv.Atoi(msg[2]); err == nil {
			index = uint32(v)
		}
		if index > 4 {
			index = 0
		}
		value, err = strconv.ParseFloat(msg[3], 32)
		if err != nil {
			return err
		}
	case "SET":
		// set messages contain 3 fields
		// msg[0] = "set"
		// msg[1] = flight simulator variable
		// msg[2] = value
		if len(msg) != 3 {
			return ErrMsgInvalid
		}
		value, err = strconv.ParseFloat(msg[2], 32)
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("%w: invalid action [%s]", ErrMsgInvalid, msg[0])
	}

	variable := fs.FindVariable(msg[1])
	if variable == fs.InvalidVariable {
		return fmt.Errorf("%w: invalid variable name [%s]", ErrMsgInvalid, msg[1])
	}
	slog.Debug("set", "panel", pnl.Name, "variable", variable.Name, "index", index, "value", value)
	return h.fsHandler.FSSet(variable, index, float32(value))
}

// processIncIndexAction processes a inc msg.
func (h *Controller) processIncIndexAction(pnl *panel.Panel, msg []string) (err error) {
	index := uint32(0)
	value := float64(0)
	switch strings.ToUpper(msg[0]) {
	case "INC_N":
		//set_n messages contain at 4 fields
		// msg[0] = "inc_n"
		// msg[1] = flight simulator variable
		// msg[2] = index to indicate which control to set (for example, which engine to set throttle)
		// msg[3] = value
		if len(msg) != 4 {
			return ErrMsgInvalid
		}
		if v, err := strconv.Atoi(msg[2]); err == nil {
			index = uint32(v)
		}
		if index > 4 {
			index = 0
		}
		value, err = strconv.ParseFloat(msg[3], 32)
		if err != nil {
			return err
		}
	case "INC":
		// set messages contain 3 fields
		// msg[0] = "inc"
		// msg[1] = flight simulator variable
		// msg[2] = value
		if len(msg) != 3 {
			return ErrMsgInvalid
		}
		value, err = strconv.ParseFloat(msg[2], 32)
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("%w: invalid action [%s]", ErrMsgInvalid, msg[0])
	}

	variable := fs.FindVariable(msg[1])
	if variable == fs.InvalidVariable {
		return fmt.Errorf("%w: invalid variable name [%s]", ErrMsgInvalid, msg[1])
	}
	slog.Debug("increase", "panel", pnl.Name, "variable", variable.Name, "index", index, "value", value)

	return h.fsHandler.FSInc(variable, index, float32(value))
}

func (h *Controller) processSetStringAction(pnl *panel.Panel, msg []string) (err error) {
	index := uint32(0)
	value := ""
	switch strings.ToUpper(msg[0]) {
	case "SET_S":
		//set_n messages contain at 4 fields
		// msg[0] = "set_s"
		// msg[1] = flight simulator variable
		// msg[2] = index to indicate which control to set (for example, which engine to set throttle)
		// msg[3] = string value
		if len(msg) != 4 {
			return ErrMsgInvalid
		}
		if v, err := strconv.Atoi(msg[2]); err == nil {
			index = uint32(v)
		}
		if index > 4 {
			index = 0
		}
		value = msg[3]
	default:
		return fmt.Errorf("%w: invalid action [%s]", ErrMsgInvalid, msg[0])
	}

	variable := fs.FindVariable(msg[1])
	if variable == fs.InvalidVariable {
		return fmt.Errorf("%w: invalid variable name [%s]", ErrMsgInvalid, msg[1])
	}
	slog.Debug("set string", "panel", pnl.Name, "variable", variable.Name, "index", index, "value", value)

	return h.fsHandler.FSSetString(variable, index, value)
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
					if err := hh.processSetIndexAction(pnl, msg); err != nil {
						slog.Error("action failed", "panel", pnl.Name, "action", msg[0], "error", err, "msg", msg)
					}

				case "INC", "INC_N":
					if err := hh.processIncIndexAction(pnl, msg); err != nil {
						slog.Error("action failed", "panel", pnl.Name, "action", msg[0], "error", err, "msg", msg)
					}

				case "SET_S":
					if err := hh.processSetStringAction(pnl, msg); err != nil {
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

					switch strings.ToLower(msg[1]) {
					case fs.NotificationCoreInstruments:
						hh.fsHandler.RegisterNotification(pnl.Id, fs.NotificationCoreInstruments, hh.handleCoreInstrumentsNotification(pnl))
						defer hh.fsHandler.RegisterNotification(pnl.Id, fs.NotificationCoreInstruments, nil) // clear handler on exit

					case fs.NotificationLandingGear:
						hh.fsHandler.RegisterNotification(pnl.Id, fs.NotificationLandingGear, hh.handleLandingGearNotification(pnl))
						defer hh.fsHandler.RegisterNotification(pnl.Id, fs.NotificationLandingGear, nil) // clear handler on exit

					case fs.NotificationEngine:
						hh.fsHandler.RegisterNotification(pnl.Id, fs.NotificationEngine, hh.handleEngineNotification(pnl))
						defer hh.fsHandler.RegisterNotification(pnl.Id, fs.NotificationEngine, nil) // clear handler on exit

					case fs.NotificationAutoPilot:
						hh.fsHandler.RegisterNotification(pnl.Id, fs.NotificationAutoPilot, hh.handleAutopilotNotification(pnl))
						defer hh.fsHandler.RegisterNotification(pnl.Id, fs.NotificationAutoPilot, nil) // clear handler on exit

					case fs.NotificationRadio:
						hh.fsHandler.RegisterNotification(pnl.Id, fs.NotificationRadio, hh.handleRadioNotification(pnl))
						defer hh.fsHandler.RegisterNotification(pnl.Id, fs.NotificationRadio, nil) // clear handler on exit

					case fs.NotificationWeather:
						hh.fsHandler.RegisterNotification(pnl.Id, fs.NotificationWeather, hh.handleWeatherNotification(pnl))
						defer hh.fsHandler.RegisterNotification(pnl.Id, fs.NotificationWeather, nil) // clear handler on exit

					case fs.NotificationNavigation:
						hh.fsHandler.RegisterNotification(pnl.Id, fs.NotificationNavigation, hh.handleNavigationNotification(pnl))
						defer hh.fsHandler.RegisterNotification(pnl.Id, fs.NotificationNavigation, nil) // clear handler on exit

					case fs.NotificationFlightPlan:
						hh.fsHandler.RegisterNotification(pnl.Id, fs.NotificationFlightPlan, hh.handleFlightPlanNotification(pnl))
						defer hh.fsHandler.RegisterNotification(pnl.Id, fs.NotificationFlightPlan, nil) // clear handler on exit

					default:
						slog.Error("unknown notification request", slog.String("panel", pnl.Id), slog.String("port", pnl.PortName), slog.String("notification", msg[1]), slog.Any("msg", msg))
					}

				case "ERROR":
					switch {
					case len(msg) > 3:
						slog.Error("panel error", slog.String("panel", pnl.Name), slog.String("port", pnl.PortName), slog.String("msg", msg[1]), slog.String("error", msg[2]))
					case len(msg) > 2:
						slog.Error("panel error", slog.String("panel", pnl.Name), slog.String("port", pnl.PortName), slog.String("msg", msg[1]))
					default:
						slog.Error("panel error", slog.String("panel", pnl.Name), slog.String("port", pnl.PortName))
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
