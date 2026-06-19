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
	ErrNoFlightSimulator = errors.New("no flight simulator found")
	ErrPanelContext      = errors.New("error creating panel context")
	ErrMsgInvalid        = errors.New("message invalid")
)

type Controller struct {
	fsHandler fs.FlightSimulatorInterface
	panelCtxt *panel.PanelCtxt
	shutdown  bool
	wakeup    chan error
}

// notificationHandlers maps a notification name to the function that builds a
// notification handler for a given panel.
var notificationHandlers = map[string]func(h *Controller, pnl *panel.Panel) func() error{
	fs.NotificationCoreInstruments: (*Controller).handleCoreInstrumentsNotification,
	fs.NotificationLandingGear:     (*Controller).handleLandingGearNotification,
	fs.NotificationEngine:          (*Controller).handleEngineNotification,
	fs.NotificationAutoPilot:       (*Controller).handleAutopilotNotification,
	fs.NotificationRadio:           (*Controller).handleRadioNotification,
	fs.NotificationWeather:         (*Controller).handleWeatherNotification,
	fs.NotificationNavigation:      (*Controller).handleNavigationNotification,
	fs.NotificationFlightPlan:      (*Controller).handleFlightPlanNotification,
}

func NewController() (*Controller, error) {
	var err error

	h := &Controller{wakeup: make(chan error, 3)} // 3 is the max number of goroutines to wait for
	h.fsHandler, err = msfs.NewFS2020()
	if err != nil {
		slog.Debug("FS2020 is not running")

		if h.fsHandler, err = xplane.NewXplane12Handler(); err != nil {
			slog.Debug("Xplane is not running")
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
	xp, err := xplane.NewXplane12Client() // broadcast FS position to xplane clients
	if err != nil {
		slog.Error("error creating xplane handler", "error", err)
		return
	}
	defer xp.Close()
	hostname, _ := os.Hostname()
	for {
		if h.shutdown {
			return
		}
		if h.fsHandler.IsFlying() {
			pos := h.fsHandler.GetCoreInstruments()
			flight := h.fsHandler.GetFlight()

			if pos != lastPos {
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

// parseIndex parses a control index from msg[2]. The index must be in [0, 4].
func parseIndex(s string) (uint32, error) {
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("%w: invalid index [%s]: %v", ErrMsgInvalid, s, err)
	}
	if v < 0 || v > 4 {
		return 0, fmt.Errorf("%w: index out of range [%d]", ErrMsgInvalid, v)
	}
	return uint32(v), nil
}

// processSetIndexAction processes a set msg.
func (h *Controller) processSetIndexAction(pnl *panel.Panel, msg []string) error {
	var index uint32
	var value float64

	switch strings.ToUpper(msg[0]) {
	case "SET_N":
		// SET_N messages contain 4 fields:
		// msg[0] = "set_n"
		// msg[1] = flight simulator variable
		// msg[2] = index to indicate which control to set (for example, which engine to set throttle)
		// msg[3] = value
		if len(msg) != 4 {
			return ErrMsgInvalid
		}
		idx, err := parseIndex(msg[2])
		if err != nil {
			return err
		}
		index = idx
		value, err = strconv.ParseFloat(msg[3], 64)
		if err != nil {
			return fmt.Errorf("%w: invalid value [%s]: %v", ErrMsgInvalid, msg[3], err)
		}
	case "SET":
		// SET messages contain 3 fields:
		// msg[0] = "set"
		// msg[1] = flight simulator variable
		// msg[2] = value
		if len(msg) != 3 {
			return ErrMsgInvalid
		}
		var err error
		value, err = strconv.ParseFloat(msg[2], 64)
		if err != nil {
			return fmt.Errorf("%w: invalid value [%s]: %v", ErrMsgInvalid, msg[2], err)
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

// processIncIndexAction processes an inc msg.
func (h *Controller) processIncIndexAction(pnl *panel.Panel, msg []string) error {
	var index uint32
	var value float64

	switch strings.ToUpper(msg[0]) {
	case "INC_N":
		// INC_N messages contain 4 fields:
		// msg[0] = "inc_n"
		// msg[1] = flight simulator variable
		// msg[2] = index to indicate which control to set (for example, which engine to set throttle)
		// msg[3] = value
		if len(msg) != 4 {
			return ErrMsgInvalid
		}
		idx, err := parseIndex(msg[2])
		if err != nil {
			return err
		}
		index = idx
		value, err = strconv.ParseFloat(msg[3], 64)
		if err != nil {
			return fmt.Errorf("%w: invalid value [%s]: %v", ErrMsgInvalid, msg[3], err)
		}
	case "INC":
		// INC messages contain 3 fields:
		// msg[0] = "inc"
		// msg[1] = flight simulator variable
		// msg[2] = value
		if len(msg) != 3 {
			return ErrMsgInvalid
		}
		var err error
		value, err = strconv.ParseFloat(msg[2], 64)
		if err != nil {
			return fmt.Errorf("%w: invalid value [%s]: %v", ErrMsgInvalid, msg[2], err)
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

func (h *Controller) processSetStringAction(pnl *panel.Panel, msg []string) error {
	var index uint32
	var value string

	switch strings.ToUpper(msg[0]) {
	case "SET_S":
		// SET_S messages contain 4 fields:
		// msg[0] = "set_s"
		// msg[1] = flight simulator variable
		// msg[2] = index to indicate which control to set (for example, which engine to set throttle)
		// msg[3] = string value
		if len(msg) != 4 {
			return ErrMsgInvalid
		}
		idx, err := parseIndex(msg[2])
		if err != nil {
			return err
		}
		index = idx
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

func (h *Controller) processPanels() error {
	for {
		p, err := h.panelCtxt.Accept()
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
					if err := h.processSetIndexAction(pnl, msg); err != nil {
						slog.Error("action failed", "panel", pnl.Name, "action", msg[0], "error", err, "msg", msg)
					}

				case "INC", "INC_N":
					if err := h.processIncIndexAction(pnl, msg); err != nil {
						slog.Error("action failed", "panel", pnl.Name, "action", msg[0], "error", err, "msg", msg)
					}

				case "SET_S":
					if err := h.processSetStringAction(pnl, msg); err != nil {
						slog.Error("action failed", "panel", pnl.Name, "action", msg[0], "error", err, "msg", msg)
					}

				case "PANEL":
					if len(msg) < 4 {
						slog.Error("invalid panel request", slog.String("panel", pnl.Name), slog.String("port", pnl.PortName), slog.Any("msg", msg))
						continue
					}
					slog.Info("panel connected", slog.String("id", pnl.Id), slog.String("protocol", pnl.Protocol), slog.String("version", pnl.Version))

				case "NOTIFICATION": // panel want to be notified of events
					if len(msg) < 2 {
						slog.Error("invalid notification request", slog.String("panel", pnl.Name), slog.String("port", pnl.PortName), slog.Any("msg", msg))
						continue
					}

					name := strings.ToLower(msg[1])
					handlerFn, ok := notificationHandlers[name]
					if !ok {
						slog.Error("unknown notification request", slog.String("panel", pnl.Id), slog.String("port", pnl.PortName), slog.String("notification", name), slog.Any("msg", msg))
						continue
					}
					h.fsHandler.RegisterNotification(pnl.Id, name, handlerFn(h, pnl))
					defer h.fsHandler.RegisterNotification(pnl.Id, name, nil) // clear handler on exit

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
	go func(h *Controller) {
		err := h.fsHandler.ListenAndServe()
		if err != nil {
			slog.Error("fs connection closed", "error", err.Error())
		}
		slog.Debug("fs listen and serve terminated")
		h.wakeup <- err
	}(h)

	go func(panelCtxt *panel.PanelCtxt, fsHandler fs.FlightSimulatorInterface) {
		err := h.processPanels()
		if err != nil {
			slog.Error("error processing panels", "error", err)
		}
		slog.Debug("process panel terminated")
		h.wakeup <- err
	}(h.panelCtxt, h.fsHandler)

	if h.fsHandler.Name() == "FS2020" || h.fsHandler.Name() == "FS2024" {
		go h.broadcastPlanePos()
	}

	return <-h.wakeup
}

func (h *Controller) Shutdown() {
	if !h.shutdown { // avoid multiple shutdowns
		h.shutdown = true
		h.panelCtxt.Shutdown()
		h.fsHandler.Close()
		h.wakeup <- nil
		time.Sleep(time.Second * 1)
	}
}
