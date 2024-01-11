package main

import (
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

var SingleThrottleQuadrantPanel panel.Mapping = panel.Mapping{
	Name: "single.throttle.quadrant",
	Pots: []panel.Potentiometer{
		{Pin: 26, Name: "throttle", ID: fs.ThrottleID},
		{Pin: 27, Name: "mixture", ID: fs.MixtureID},
		{Pin: 28, Name: "propeller", ID: fs.PropellerPitchID},
	},
	Switches: []panel.Switch{},

	Rotaries: []panel.Rotary{
		{Pin: 2, Name: "elevator trim", Value: 0, Increment: actionInc(fs.ElevatorTrimID, 1), Decrement: actionInc(fs.ElevatorTrimID, -1)},
	},
}

func actionInc(variable int, value float32) func() error {
	return func() error {
		variable := variable
		value := value
		return fsHandler.FSInc(variable, value)
	}
}

func actionSet(variable int, value float32) func() error {
	return func() error {
		variable := variable
		value := value
		return fsHandler.FSSet(variable, value)
	}
}

func actionSetN(variable int, index uint32, value float32) func() error {
	return func() error {
		index := index
		value := value
		return fsHandler.FSSetN(variable, index, value)
	}
}

var LandingGearPanel panel.Mapping = panel.Mapping{
	Name: "landing.gear.panel",
	Pots: []panel.Potentiometer{},
	Switches: []panel.Switch{
		{Pin: 8, Name: "landing gear", Value: 0, On: actionSet(fs.LandingGearID, 1), Off: actionSet(fs.LandingGearID, 0)},
	},
	Rotaries: []panel.Rotary{},
}

var G1000Panel panel.Mapping = panel.Mapping{
	Name: "G1000Panel",
	Switches: []panel.Switch{
		{Pin: 1, Name: "com 1/2 toggle", Value: 0, On: fs.FSCom1Com2Toggle, Off: fs.NoAction},
		{Pin: 11, Name: "heading bug", Value: 0, On: actionSet(fs.HeadingBugID, 0), Off: actionSet(fs.HeadingBugID, 0)},
		{Pin: 26, Name: "com swap", Value: 0, On: fs.FSComRadioSwap, Off: fs.NoAction},
		{Pin: 40, Name: "auto pilot on/off", Value: 0, On: actionSet(fs.AutopiloMasterID, 1), Off: fs.NoAction},
		{Pin: 41, Name: "ap heading hold toggle", Value: 0, On: actionSet(fs.AutopilotHeadingHoldID, 1), Off: fs.NoAction},
		{Pin: 21, Name: "ap altitude hold toggle", Value: 0, On: actionSet(fs.AutopilotAltitudeHoldID, 1), Off: fs.NoAction},
		{Pin: 42, Name: "nav hold", Value: 0, On: actionSet(fs.AutopilotNavHoldID, 1), Off: fs.NoAction},
		{Pin: 43, Name: "approach hold", Value: 0, On: actionSet(fs.AutopilotApproachHoldID, 1), Off: fs.NoAction},
		{Pin: 44, Name: "vertical speed", Value: 0, On: actionSet(fs.AutopilotVerticalSpeedHoldID, 1), Off: fs.NoAction},
		{Pin: 45, Name: "com swap", Value: 0, On: fs.FSComRadioSwap, Off: fs.NoAction},
		{Pin: 20, Name: "flight director", Value: 0, On: actionSet(fs.AutopilotFlightDirHoldID, 1), Off: fs.NoAction},
		{Pin: 22, Name: "com swap", Value: 0, On: fs.FSComRadioSwap, Off: fs.NoAction},
		{Pin: 23, Name: "com swap", Value: 0, On: fs.FSComRadioSwap, Off: fs.NoAction},
		{Pin: 24, Name: "vertical speed in", Value: 0, On: actionInc(fs.AutopilotVerticalSpeedID, 1), Off: fs.NoAction},
		{Pin: 25, Name: "vertical speed dec", Value: 0, On: actionInc(fs.AutopilotVerticalSpeedID, -1), Off: fs.NoAction},
	},
	Rotaries: []panel.Rotary{
		{Pin: 7, Name: "com radio fraction increment", Value: 0, Increment: fs.FSComRadioFractInc, Decrement: fs.FSComRadioFractDec},
		{Pin: 27, Name: "com radio whole increment", Value: 0, Increment: fs.FSComRadioWholeInc, Decrement: fs.FSComRadioWholeDec},
		{Pin: 9, Name: "heading bug", Value: 0, Increment: actionInc(fs.HeadingBugID, 1), Decrement: actionInc(fs.HeadingBugID, -1)},
		{Pin: 12, Name: "increase altitude", Value: 0, Increment: actionInc(fs.AltitudeID, 1), Decrement: actionInc(fs.AltitudeID, -1)},
		{Pin: 14, Name: "increase altitude", Value: 0, Increment: fs.NoAction, Decrement: fs.NoAction},
	},
}

var FlapsPanel = panel.Mapping{
	Name: "FlapsPanel",
	Pots: []panel.Potentiometer{},
	Switches: []panel.Switch{
		{Pin: 2, Name: "both mag", Value: 0, On: actionSet(fs.MagnetoBothID, 0), Off: fs.NoAction},
		{Pin: 3, Name: "right mag", Value: 0, On: actionSet(fs.MagnetoRightID, 1), Off: fs.NoAction},
		{Pin: 4, Name: "left mag", Value: 0, On: actionSet(fs.MagnetoLeftID, 1), Off: fs.NoAction},
		// {Pin: 6, Name: "start engine", Value: 0, On: fs.FSEngineStart, Off: fs.NoAction},
		{Pin: 7, Name: "flaps retract", Value: 0, On: actionSet(fs.FlapsID, 0), Off: fs.NoAction},
		{Pin: 8, Name: "flaps 10%", Value: 0, On: actionSet(fs.FlapsID, 1), Off: fs.NoAction},
		{Pin: 9, Name: "flaps 20%", Value: 0, On: actionSet(fs.FlapsID, 2), Off: fs.NoAction},
		{Pin: 10, Name: "flaps full", Value: 0, On: actionSet(fs.FlapsID, 100), Off: fs.NoAction},
		{Pin: 11, Name: "park brake ", Value: 0, Off: actionSet(fs.ParkingBrakeID, 1), On: actionSet(fs.ParkingBrakeID, 0)}, // reversed on panel
		{Pin: 12, Name: "carby heat", Value: 0, Off: actionSet(fs.CarbyHeatID, 0), On: actionSet(fs.CarbyHeatID, 1)},
		{Pin: 13, Name: "fuel pump", Value: 0, Off: actionSetN(fs.FuelPumpID, 1, 1), On: actionSetN(fs.FuelPumpID, 1, 0)},
		{Pin: 19, Name: "fuel off/on", Value: 0, On: actionSet(fs.FuelTankID, 0), Off: fs.NoAction},
		{Pin: 20, Name: "fuel left tank", Value: 0, On: actionSet(fs.FuelTankID, 1), Off: fs.NoAction},
		{Pin: 21, Name: "fuel right tank", Value: 0, On: actionSet(fs.FuelTankID, 2), Off: fs.NoAction},
	},
}

// var LightsPanel = panel.Mapping{
// 	Name: "LightsPanel",
// 	Pots: []panel.Potentiometer{
// 		{Pin: 57, Name: "throttle", Set: panel.ActionIndex(fs.FSSetThrottle, 0)},
// 		{Pin: 58, Name: "mixture", Set: panel.ActionIndex(fs.FSSetMixture, 0)},
// 		{Pin: 59, Name: "propeller", Set: panel.ActionIndex(fs.FSSetPropellerPitch, 0)},
// 	},
// 	// this is my first box and the on / off switches are reversed :-)
// 	Switches: []panel.Switch{
// 		{Pin: 32, Name: "strobe light", Value: 0, Off: actionSet(fs.StrobeLightsID, 0), On: actionSet(fs.StrobeLightsID, 1)},
// 		{Pin: 34, Name: "nav light", Value: 0, Off: actionSet(fs.NavLightsID, 0), On: actionSet(fs.NavLightsID, 1)},
// 		{Pin: 36, Name: "taxi light", Value: 0, Off: actionSet(fs.TaxiLightsID, 0), On: actionSet(fs.TaxiLightsID, 1)},
// 		{Pin: 38, Name: "landing light", Value: 0, Off: actionSet(fs.LandingLightsID, 0), On: actionSet(fs.LandingLightsID, 1)},
// 		{Pin: 39, Name: "carby heat", Value: 0, Off: panel.ActionValue(fs.FSSetCarbyHeat, 0), On: panel.ActionValue(fs.FSSetCarbyHeat, 1)},
// 		{Pin: 40, Name: "beacon light", Value: 0, Off: actionSet(fs.BeaconLightsID, 0), On: actionSet(fs.BeaconLightsID, 1)},
// 		{Pin: 41, Name: "gear", Value: 0, Off: fs.FSGearUp, On: fs.FSGearDown},
// 		{Pin: 42, Name: "pitot heat", Value: 0, Off: actionSet(fs.PitotHeatID, 0), On: actionSet(fs.PitotHeatID, 1)},
// 		{Pin: 43, Name: "avionics", Value: 0, Off: fs.FSAvionicsOn, On: fs.FSAvionicsOff},
// 		{Pin: 44, Name: "fuel pump", Value: 0, Off: panel.ActionIndexValue(fs.FSSetFuelPump, 1, 1), On: panel.ActionIndexValue(fs.FSSetFuelPump, 1, 0)},
// 		{Pin: 45, Name: "master battery", Value: 0, Off: fs.MasterBatteryOn, On: fs.MasterBatteryOff},
// 		{Pin: 53, Name: "atc", Value: 0, Off: fs.FSAtcOn, On: fs.NoAction},
// 	},
// 	Rotaries: []panel.Rotary{
// 		{Pin: 6, Name: "elevator trim", Value: 0, Decrement: panel.ActionValue(fs.FSSetElevatorTrim, 1), Increment: panel.ActionValue(fs.FSSetElevatorTrim, -1)}, // wired the wrong way around?
// 	},
// }

// var TestPanel = panel.Mapping{
// 	Name: "TestPanel",
// 	Pots: []panel.Potentiometer{
// 		// {Pin: 6, Name: "set trust reverse", Set: fs.FSSetReverseTrust},
// 	},
// 	Switches: []panel.Switch{
// 		// {Pin: 1, Name: "flaps retract", Value: 0, On: fs.FSFlapsRetract, Off: fs.NoAction},
// 		// {Pin: 2, Name: "flaps full", Value: 0, On: fs.FSFlapsFull, Off: fs.NoAction},
// 		// {Pin: 3, Name: "flaps 10%", Value: 0, On: fs.FSFlaps1, Off: fs.NoAction},
// 		// {Pin: 4, Name: "flaps 20%", Value: 0, On: fs.FSFlaps2, Off: fs.NoAction},
// 		// {Pin: 5, Name: "flaps full", Value: 0, On: fs.FSFlapsFull, Off: fs.NoAction},
// 	},
// 	Rotaries: []panel.Rotary{},
// }

var mappings = []panel.Mapping{
	G1000Panel,
	FlapsPanel,
	SingleThrottleQuadrantPanel,
	LandingGearPanel,
	// LightsPanel,
	// TestPanel,
}

func findMapping(name string) *panel.Mapping {
	for _, p := range mappings {
		if p.Name == name {
			return &p
		}
	}
	return nil
}

func broadcastPlanePos() {
	var lastPos fs.CoreInstruments
	h, err := fs.NewXplane12Handler() // emulate xplane
	if err != nil {
		panic(err)
	}
	defer h.Close()
	for {
		if shutdown {
			return
		}
		if fsHandler.IsFlying() {
			pos := fsHandler.GetCoreInstruments()
			flight := fsHandler.GetFlight()
			// pos.HeadingIndicator = float64(int(pos.HeadingIndicator)) // truncate heading
			// pos.PitchDegrees = float64(int(pos.PitchDegrees))         // truncate altitude
			// pos.Latitude = float64(int(pos.Latitude*1000000)) / 1000000
			// pos.Longitude = float64(int(pos.Longitude*1000000)) / 1000000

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
		time.Sleep(time.Millisecond * 500)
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
		slog.Info("landing gear notification")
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
		lg := fsHandler.GetEngine(1)
		msg := pnl.ToMsgEngine(1, lg)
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

func processPanels(h *panel.PanelCtxt, fsHandler fs.FlightSimulatorInterface) {
	for {
		p, err := h.Accept()
		if err != nil {
			if err != panel.ErrPanelShutdown {
				slog.Error("error accepting panel", "error", err)
			}
			return
		}

		m := findMapping(p.Name)
		if m != nil {
			slog.Info("using legacy panel", "panel", p.Name, "port", p.PortName)
		}

		// create a goroutine to process the panel
		go func(pnl *panel.Panel, m *panel.Mapping) {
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
				switch strings.ToLower(msg[0]) {
				case "switch":
					if m == nil {
						slog.Error("switch not supported", "panel", pnl.Name, "port", pnl.PortName, "msg", msg)
						break
					}
					if err := m.ProcessSwitch(msg); err != nil {
						slog.Error("error processing switch", "error", err, "msg", msg)
					}

				case "pot":
					if m == nil {
						slog.Error("pot not supported", "panel", pnl.Name, "port", pnl.PortName, "msg", msg)
						break
					}
					if err := m.ProcessPot(fsHandler, msg); err != nil {
						slog.Error("error processing pot", "error", err, "msg", msg)
					}

				case "rotary":
					if m == nil {
						slog.Error("rotary not supported", "panel", pnl.Name, "port", pnl.PortName, "msg", msg)
						break
					}
					if err := m.ProcessRotary(msg); err != nil {
						slog.Error("error processing rotary", "error", err, "msg", msg)
					}

				case "set":
					if err := panel.ProcessSetAction(fsHandler, pnl, msg); err != nil {
						slog.Error("error processing set action", "error", err, "msg", msg)
					}

				case "set_n":
					if err := panel.ProcessSetActionN(fsHandler, pnl, msg); err != nil {
						slog.Error("error processing set action_n", "error", err, "msg", msg)
					}

				case "inc":
					if err := panel.ProcessIncAction(fsHandler, pnl, msg); err != nil {
						slog.Error("error processing inc action", "error", err, "msg", msg)
					}

				case "panel":
					if len(msg) < 4 {
						slog.Error("invalid panel request", slog.String("panel", pnl.Name), slog.String("port", pnl.PortName), slog.Any("msg", msg))
					}
					slog.Info("panel connected", slog.String("panel", pnl.Name), slog.String("port", pnl.PortName),
						slog.String("protocol", msg[2]),
						slog.String("version", msg[3]))

				case "notification": // panel want to be notified of events
					if len(msg) < 2 {
						slog.Error("invalid notification request", slog.String("panel", pnl.Name), slog.String("port", pnl.PortName), slog.Any("msg", msg))
						continue
					}

					slog.Debug("notification request", slog.String("panel", pnl.Name), slog.String("port", pnl.PortName), slog.Any("msg", msg))
					switch msg[1] {
					case "CORE_INSTRUMENTS":
						fsHandler.RegisterNotification(pnl.Name, "CORE_INSTRUMENTS", handleCoreInstrumentsNotification(pnl))
						defer fsHandler.RegisterNotification(pnl.Name, "CORE_INSTRUMENTS", nil) // clear handler on exit

					case "LANDING_GEAR":
						fsHandler.RegisterNotification(pnl.Name, "LANDING_GEAR", handleLandingGearNotification(pnl))
						defer fsHandler.RegisterNotification(pnl.Name, "LANDING_GEAR", nil) // clear handler on exit

					case "ENGINE":
						fsHandler.RegisterNotification(pnl.Name, "ENGINE1", handleEngineNotification(pnl))
						defer fsHandler.RegisterNotification(pnl.Name, "ENGINE1", nil) // clear handler on exit

					case "AUTOPILOT":
						fsHandler.RegisterNotification(pnl.Name, "AUTOPILOT", handleAutopilotNotification(pnl))
						defer fsHandler.RegisterNotification(pnl.Name, "AUTOPILOT", nil) // clear handler on exit

					case "RADIO":
						fsHandler.RegisterNotification(pnl.Name, "RADIO", handleRadioNotification(pnl))
						defer fsHandler.RegisterNotification(pnl.Name, "RADIO", nil) // clear handler on exit

					default:
						slog.Error("unknown notification request", slog.String("panel", pnl.Name), slog.String("port", pnl.PortName), slog.Any("msg", msg))
					}

				default:
					slog.Error("unexpected msg type", slog.String("msg", msg[0]), slog.Any("fields", msg))
				}
			}
		}(p, m)
	}
}

var programLevel = new(slog.LevelVar) // Info by default
var shutdown bool
var fsHandler fs.FlightSimulatorInterface

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: programLevel}))
	slog.SetDefault(log)
	programLevel.Set(slog.LevelInfo)
	var err error

	sigterm := make(chan os.Signal, 1)
	defer close(sigterm)
	signal.Notify(sigterm, os.Interrupt, syscall.SIGTERM)

	for {
		slog.Info("starting fshub")
		wakeup := make(chan bool, 1)
		fsHandler, err = fs.NewFS2020()
		if err != nil {
			slog.Error("FS2020 is not running", "error", err)

			if fsHandler, err = fs.NewXplane12Handler(); err != nil {
				slog.Info("Xplane is not running. Using dummy connection.")
				fsHandler = fs.NewEmptyHandler()
			}
		}
		fs.SetDefaultHandler(fsHandler)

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
