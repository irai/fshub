package main

import (
	"os"
	"os/signal"
	"syscall"
	"time"

	"log/slog"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/lan"
	"github.com/irai/fshub/panel"
)

var SingleThrottleQuadrantPanel panel.Panel = panel.Panel{
	Pots: []panel.Potentiometer{
		{Pin: 26, Name: "throttle", Max: fs.FSSetThrottleFull, Min: fs.FSSetThrottleCut, Set: fs.FSSetThrotle, Step: panel.PotStandardResolution},
		{Pin: 27, Name: "mixture", Max: fs.FSSetMixtureRich, Min: fs.FSSetMixtureLean, Set: fs.FSSetMixture, Step: panel.PotStandardResolution},
		{Pin: 28, Name: "propeller", Max: fs.FSSetPropellerPitchMax, Min: fs.FSSetPropellerPitchMin, Set: fs.FSSetPropellerPitch, Step: panel.PotStandardResolution},
	},
	Switches: []panel.Switch{},

	Rotaries: []panel.Rotary{
		{Pin: 2, Name: "elevator trim", Value: 0, Increment: fs.FSElevatorTrimUp, Decrement: fs.ElevatorTrimDown},
	},
}

var G1000Panel panel.Panel = panel.Panel{
	Switches: []panel.Switch{
		{Pin: 1, Name: "com 1/2 toggle", Value: 0, On: fs.FSCom1Com2Toggle, Off: fs.NoAction},
		{Pin: 11, Name: "heading bug", Value: 0, On: fs.FSSetHeadingBug, Off: fs.FSSetHeadingBug},
		{Pin: 26, Name: "com swap", Value: 0, On: fs.FSComRadioSwap, Off: fs.NoAction},
		{Pin: 40, Name: "auto pilot on/off", Value: 0, On: fs.FSAutoPilotOn, Off: fs.NoAction},
		{Pin: 41, Name: "ap heading hold toggle", Value: 0, On: fs.FSAPHeadingHoldOn, Off: fs.NoAction},
		{Pin: 42, Name: "com swap", Value: 0, On: fs.FSAPNavHoldOn, Off: fs.NoAction},
		{Pin: 43, Name: "com swap", Value: 0, On: fs.FSAPApproachHoldOn, Off: fs.NoAction},
		{Pin: 44, Name: "vertical speed", Value: 0, On: fs.FSVerticalSpeedHoldOn, Off: fs.NoAction},
		{Pin: 45, Name: "com swap", Value: 0, On: fs.FSComRadioSwap, Off: fs.NoAction},
		{Pin: 20, Name: "flight director", Value: 0, On: fs.FSFlightDirectorOn, Off: fs.NoAction},
		{Pin: 21, Name: "ap altitude hold toggle", Value: 0, On: fs.FSAPAltitudeHoldOn, Off: fs.NoAction},
		{Pin: 22, Name: "com swap", Value: 0, On: fs.FSComRadioSwap, Off: fs.NoAction},
		{Pin: 23, Name: "com swap", Value: 0, On: fs.FSComRadioSwap, Off: fs.NoAction},
		{Pin: 24, Name: "com swap", Value: 0, On: fs.FSVerticalSpeedInc, Off: fs.NoAction},
		{Pin: 25, Name: "com swap", Value: 0, On: fs.FSVerticalSpeedDec, Off: fs.NoAction},
	},
	Rotaries: []panel.Rotary{
		{Pin: 7, Name: "com radio fraction increment", Value: 0, Increment: fs.FSComRadioFractInc, Decrement: fs.FSComRadioFractDec},
		{Pin: 27, Name: "com radio whole increment", Value: 0, Increment: fs.FSComRadioWholeInc, Decrement: fs.FSComRadioWholeDec},
		{Pin: 9, Name: "heading bug", Value: 0, Increment: fs.FSIncHeadingBug, Decrement: fs.FSDecHeadingBug},
		{Pin: 12, Name: "increase altitude", Value: 0, Increment: fs.FSIncAltitude, Decrement: fs.FSDecAltitude},
		{Pin: 14, Name: "increase altitude", Value: 0, Increment: fs.NoAction, Decrement: fs.NoAction},
	},
}

var FlapsPanel = panel.Panel{
	Pots: []panel.Potentiometer{},
	Switches: []panel.Switch{
		{Pin: 2, Name: "mags off", Value: 0, On: fs.FSMagsOff, Off: fs.NoAction},
		{Pin: 3, Name: "right mag", Value: 0, On: fs.FSRightMagON, Off: fs.NoAction},
		{Pin: 4, Name: "left mag", Value: 0, On: fs.FSLeftMagON, Off: fs.NoAction},
		{Pin: 5, Name: "both mags", Value: 0, On: fs.FSBothMags, Off: fs.NoAction},
		{Pin: 6, Name: "start engine", Value: 0, On: fs.FSEngineStart, Off: fs.NoAction},
		{Pin: 7, Name: "flaps retract", Value: 0, On: fs.FSFlapsRetract, Off: fs.NoAction},
		{Pin: 8, Name: "flaps 10%", Value: 0, On: fs.FSFlaps10, Off: fs.NoAction},
		{Pin: 9, Name: "flaps 20%", Value: 0, On: fs.FSFlaps20, Off: fs.NoAction},
		{Pin: 10, Name: "flaps full", Value: 0, On: fs.FSFlapsFull, Off: fs.NoAction},
		{Pin: 11, Name: "park brake toggle", Value: 0, On: fs.FSParkBrakeOff, Off: fs.FSParkBrakeOn},
		{Pin: 12, Name: "carby heat", Value: 0, Off: fs.FSCarbyHeatOff, On: fs.FSCarbyHeatOn},
		{Pin: 13, Name: "gear", Value: 0, Off: fs.FSGearUp, On: fs.FSGearDown},
		{Pin: 19, Name: "fuel off/on", Value: 0, On: fs.FSFuelOff, Off: fs.NoAction},
		{Pin: 20, Name: "fuel left tank", Value: 0, On: fs.FSFuelLeftTank, Off: fs.NoAction},
		{Pin: 21, Name: "fuel right tank", Value: 0, On: fs.FSFuelRightTank, Off: fs.NoAction},
	},
}

var LightsPanel = panel.Panel{
	Pots: []panel.Potentiometer{
		{Pin: 57, Name: "throttle", Max: fs.FSSetThrottleFull, Min: fs.FSSetThrottleCut, Set: fs.FSSetThrotle, Step: 1},
		{Pin: 58, Name: "mixture", Max: fs.FSSetMixtureRich, Min: fs.FSSetMixtureLean, Set: fs.FSSetMixture, Step: 1},
		{Pin: 59, Name: "propeller", Max: fs.FSSetPropellerPitchMax, Min: fs.FSSetPropellerPitchMin, Set: fs.FSSetPropellerPitch, Step: panel.PotStandardResolution},
	},
	// this is my first box and the on / off switches are reversed :-)
	Switches: []panel.Switch{
		{Pin: 32, Name: "strobe light", Value: 0, Off: fs.FSStrobeLightOn, On: fs.FSStrobeLightOff},
		{Pin: 34, Name: "nav light", Value: 0, Off: fs.FSNavLightOn, On: fs.FSNavLightOff},
		{Pin: 36, Name: "taxi light", Value: 0, Off: fs.FSTaxiLightOn, On: fs.FSTaxiLightOff},
		{Pin: 38, Name: "landing light", Value: 0, Off: fs.FSLandingLightOn, On: fs.FSLandingLightOff},
		{Pin: 39, Name: "carby heat", Value: 0, Off: fs.FSCarbyHeatOff, On: fs.FSCarbyHeatOn},
		{Pin: 40, Name: "beacon light", Value: 0, Off: fs.FSBeaconLightOn, On: fs.FSBeaconLightOff},
		{Pin: 41, Name: "gear", Value: 0, Off: fs.FSGearUp, On: fs.FSGearDown},
		{Pin: 42, Name: "pitot heat", Value: 0, Off: fs.FSPitotHeatOn, On: fs.FSPitotHeatOff},
		{Pin: 43, Name: "avionics", Value: 0, Off: fs.FSAvionicsOn, On: fs.FSAvionicsOff},
		{Pin: 44, Name: "fuel pump", Value: 0, Off: fs.FSFuelPumpOn, On: fs.FSFuelPumpOff},
		{Pin: 45, Name: "master battery", Value: 0, Off: fs.MasterBatteryOn, On: fs.MasterBatteryOff},
		{Pin: 53, Name: "atc", Value: 0, Off: fs.FSAtcOn, On: fs.NoAction},
	},
	Rotaries: []panel.Rotary{
		{Pin: 6, Name: "elevator trim", Value: 0, Decrement: fs.FSElevatorTrimUp, Increment: fs.ElevatorTrimDown}, // wired the wrong way around?
	},
}

func broadcastPlanePos() {
	var lastPos fs.PlanePosition
	var lastLandingGear fs.LandingGear
	h, err := lan.NewXplane()
	if err != nil {
		panic(err)
	}
	for {
		if !shutdown && fsHandler.IsFlying() {
			pos := fsHandler.GetPlanePosition()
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

			lg := fsHandler.GetLandingGear()
			if lg.Nose != lastLandingGear.Nose || lg.Left != lastLandingGear.Left || lg.Right != lastLandingGear.Right {
				slog.Info("landing gear", "gear", lg)
				lastLandingGear = lg
			}
		}
		time.Sleep(time.Second * 1)
	}
}

func processPanels() {
	for {
		p, err := panel.Accept(fsHandler)
		if err != nil {
			slog.Error("error accepting panel", "error", err)
			panic(err) // this should never happen
		}

		if shutdown {
			return
		}

		// create a goroutine to process the panel
		go func(panel *panel.Panel) {
			defer panel.Close()

			slog.Info("panel connected", "name", panel.Name, "port", panel.Comm.Name)

			switch panel.Name {
			case "G1000Panel":
				panel.Pots = G1000Panel.Pots
				panel.Rotaries = G1000Panel.Rotaries
				panel.Switches = G1000Panel.Switches

			case "FlapsPanel":
				panel.Switches = FlapsPanel.Switches
				panel.Rotaries = FlapsPanel.Rotaries
				panel.Pots = FlapsPanel.Pots

			case "single.throttle.quadrant":
				panel.Pots = SingleThrottleQuadrantPanel.Pots
				panel.Rotaries = SingleThrottleQuadrantPanel.Rotaries
				panel.Switches = SingleThrottleQuadrantPanel.Switches

			case "LightsPanel":
				panel.Switches = LightsPanel.Switches
				panel.Rotaries = LightsPanel.Rotaries
				panel.Pots = FlapsPanel.Pots

			default:
				slog.Info("invalid panel", "panel", panel.Name, "port", panel.Comm.Name)
				return
			}

			for {
				msg, err := panel.ReadMsg()
				if err != nil {
					slog.Error("error panel Read", "error", err)
					break
				}
				switch msg[0] {
				case "switch":
					if err := panel.ProcessSwitch(msg); err != nil {
						slog.Error("error processing switch", "error", err, "msg", msg)
						break
					}

				case "pot":
					if err := panel.ProcessPot(msg); err != nil {
						slog.Error("error processing pot", "error", err, "msg", msg)
						break
					}

				case "rotary":
					if err := panel.ProcessRotary(msg); err != nil {
						slog.Error("error processing rotary", "error", err, "msg", msg)
						break
					}

				case "panel":
					slog.Info("panel statistics", slog.String("panel", panel.Name), slog.String("port", panel.Comm.Name), slog.Any("msg", msg))

					// slog.Debug("panel statistics", slog.String("panel", panel.Name),
					// 	slog.Any("rxcount", msg.StatsRxCount()),
					// 	slog.Any("txcount", msg.StatsTxCount()),
					// 	slog.Any("rxerrors", msg.StatsRxErrors()),
					// 	slog.Any("txerrors", msg.StatsTxErrors()),
					// 	slog.Any("timeout", msg.StatsTimeoutErrors()),
					// )

				default:
					slog.Error("unexpected msg type", slog.Any("msg", msg))
				}
			}
			slog.Info("panel disconnected", "name", panel.Name, "port", panel.Comm.Name)
		}(p)
	}
}

var programLevel = new(slog.LevelVar) // Info by default
var fsHandler *fs.FS2020
var shutdown bool

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: programLevel}))
	slog.SetDefault(log)
	programLevel.Set(slog.LevelInfo)
	var err error

	sigterm := make(chan os.Signal, 1)
	defer close(sigterm)
	signal.Notify(sigterm, os.Interrupt, syscall.SIGTERM)

	slog.Info("starting fshub")
	fsHandler, err = fs.NewFS2020()
	if err != nil {
		slog.Error("failed to connect to simconnect", "error", err)
		os.Exit(-1)
	}

	go func() {
		defer fsHandler.Close()
		fsHandler.ListenAndServe()
		slog.Info("simconnect closed")
		shutdown = true
		sigterm <- syscall.SIGTERM
	}()

	go processPanels()
	defer panel.Shutdown()

	go broadcastPlanePos()

	// wait for Control-C
	<-sigterm
	slog.Info("shutting down fshub")
	shutdown = true
}
