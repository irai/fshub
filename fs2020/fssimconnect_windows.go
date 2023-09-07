package fs2020

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/grumpypixel/msfs2020-simconnect-go/simconnect"
	"github.com/irai/fshub/fs"
)

type FlightSimulatorSimconnect struct {
	handler *SimConnectHandler
}

var _ fs.FlightSimulatorInterface = &FlightSimulatorSimconnect{}

func NewFlightSimulatorSimconnect() (*FlightSimulatorSimconnect, error) {
	h := &FlightSimulatorSimconnect{}
	var err error
	if h.handler, err = NewSimConnectHandler(); err != nil {
		return nil, err
	}

	return h, nil
}

func (fs *FlightSimulatorSimconnect) Close() error {
	if fs.handler == nil {
		return nil
	}
	return fs.handler.Close()
}

func processVars(vars []SimVar) error {
	type PlanePosition struct {
		ICAO24    string
		CallSign  string
		Latitude  float64
		Longitude float64
		Heading   int
		Altitude  int
		IAS       int
	}
	pos := PlanePosition{}
	for _, data := range vars {
		switch data.Name {
		case "PLANE LONGITUDE":
			pos.Longitude = data.Value
		case "PLANE LATITUDE":
			pos.Latitude = data.Value
		case "HEADING INDICATOR":
			pos.Heading = int(data.Value)
		case "INDICATED ALTITUDE":
			pos.Altitude = int(data.Value)
		case "AIRSPEED INDICATED":
			pos.IAS = int(data.Value)
		}
		// slog.Info("sending message", "pos", pos)
	}
	return nil
}

func (fs *FlightSimulatorSimconnect) ListenAndServe() {
	requestDataInterval := time.Millisecond * 2000
	reqDataTicker := time.NewTicker(requestDataInterval)
	defer reqDataTicker.Stop()

	// msg receive polling interval
	// It is important to call GetNextDispatch sufficiently frequently
	// that the queue of information received from the server is processed.
	receiveDataInterval := time.Millisecond * 50
	recvDataTicker := time.NewTicker(receiveDataInterval)
	defer recvDataTicker.Stop()

	for {
		select {
		case <-reqDataTicker.C:
			fs.handler.RequestDataOnSimObjectType()

		case <-recvDataTicker.C:
			vars, err := fs.handler.GetNextDispatch()
			if err != nil {
				slog.Error("GetNextDispatch error", "error", err)
				return
			}
			processVars(vars)
		}
	}
}

func (fs *FlightSimulatorSimconnect) FSCom1Com2Toggle() error {
	fmt.Println("FSCom1Com2Toggle called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSComRadioSwap() error {
	fmt.Println("FSComRadioSwap called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSComRadioWholeDec() error {
	fmt.Println("FSComRadioWholeDec called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSComRadioWholeInc() error {
	fmt.Println("FSComRadioWholeInc called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSComRadioFractDec() error {
	fmt.Println("FSComRadioFractDec called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSComRadioFractInc() error {
	fmt.Println("FSComRadioFractInc called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSMasterOn() error {
	fmt.Println("FSMasterOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSMasterOff() error {
	fmt.Println("FSMasterOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSAlternatorOn() error {
	fmt.Println("FSAlternatorOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSAlternatorOff() error {
	fmt.Println("FSAlternatorOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSSetHeadingBug() error {
	fmt.Println("FSSetHeadingBug called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSIncHeadingBug() error {
	fmt.Println("FSIncHeadingBug new called", fs.handler.simEvents[3].DefineID)
	err := fs.handler.simConnect.TransmitClientEvent(uint32(simconnect.ObjectIDUser), uint32(fs.handler.simEvents[3].DefineID), 0, simconnect.GroupPriorityHighest, simconnect.EventFlagGroupIDIsPriority)
	if err != nil {
		slog.Error("error in heading bug", "error", err)
	}
	return err
}

func (fs *FlightSimulatorSimconnect) FSDecHeadingBug() error {
	fmt.Println("FSDecHeadingBug new called", fs.handler.simEvents[3].DefineID)

	err := fs.handler.simConnect.TransmitClientEvent(uint32(simconnect.ObjectIDUser), uint32(fs.handler.simEvents[4].DefineID), 1, simconnect.GroupPriorityHighest, simconnect.EventFlagGroupIDIsPriority)
	if err != nil {
		slog.Error("error in heading bug", "error", err)
	}
	return nil
}

func (fs *FlightSimulatorSimconnect) FSDecAltitude() error {
	fmt.Println("FSDecAltitude called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSIncAltitude() error {
	fmt.Println("FSIncAltitude called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSFlapsFull() error {
	fmt.Println("FSFlapsFull called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSFlaps10() error {
	fmt.Println("FSFlaps10 called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSFlaps20() error {
	fmt.Println("FSFlaps20 called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSFlapsRetract() error {
	fmt.Println("FSFlapsRetract called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSMagsOff() error {
	fmt.Println("FSMagsOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSRightMagON() error {
	fmt.Println("FSRightMagON called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSLeftMagON() error {
	fmt.Println("FSLeftMagON called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSBothMags() error {
	fmt.Println("FSBothMags called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSEngineStart() error {
	fmt.Println("FSEngineStart called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSParkBrakeToggle() error {
	fmt.Println("FSParkBrakeToggle called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSFuelBothTanks() error {
	fmt.Println("FSFuelBothTanks called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSFuelOff() error {
	fmt.Println("FSFuelOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSFuelOn() error {
	fmt.Println("FSFuelOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSFuelLeftTank() error {
	fmt.Println("FSFuelLeftTank called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSFuelRightTank() error {
	fmt.Println("FSFuelRightTank called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSStrobeLightOn() error {
	fmt.Println("FSStrobeLightOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSStrobeLightOff() error {
	fmt.Println("FSStrobeLightOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSNavLightOn() error {
	fmt.Println("FSNavLightOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSNavLightOff() error {
	fmt.Println("FSNavLightOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSTaxiLightOn() error {
	fmt.Println("FSTaxiLightOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSTaxiLightOff() error {
	fmt.Println("FSTaxiLightOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSLandingLightOn() error {
	fmt.Println("FSLandingLightOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSLandingLightOff() error {
	fmt.Println("FSLandingLightOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSBeaconLightOn() error {
	fmt.Println("FSBeaconLightOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSBeaconLightOff() error {
	fmt.Println("FSBeaconLightOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSPitotHeatOn() error {
	fmt.Println("FSPitotHeatOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSPitotHeatOff() error {
	fmt.Println("FSPitotHeatOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSFuelPumpOn() error {
	fmt.Println("FSFuelPumpOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSFuelPumpOff() error {
	fmt.Println("FSFuelPumpOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) MasterBatteryOn() error {
	fmt.Println("MasterBatteryOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) MasterBatteryOff() error {
	fmt.Println("MasterBatteryOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSAvionicsOn() error {
	fmt.Println("FSAvionicsOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSAvionicsOff() error {
	fmt.Println("FSAvionicsOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSGearUp() error {
	fmt.Println("FSGearUp called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSGearDown() error {
	fmt.Println("FSGearDown called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSCarbyHeatOn() error {
	fmt.Println("FSCarbyHeatOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSCarbyHeatOff() error {
	fmt.Println("FSCarbyHeatOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSAtcOn() error {
	fmt.Println("FSAtcOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSAtcOff() error {
	fmt.Println("FSAtcOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSSetThrotleMax() error {
	fmt.Println("FSSetThrotleMax called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSSetThrotleMin() error {
	fmt.Println("FSSetThrotleMin called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSSetThrotle(value int) error {
	fmt.Println("FSSetThrotle called with value: ", value)
	return nil
}

func (fs *FlightSimulatorSimconnect) FSSetMixtureMax() error {
	fmt.Println("FSSetMixtureMax called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSSetMixtureMin() error {
	fmt.Println("FSSetMixtureMin called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSSetMixture(value int) error {
	fmt.Println("FSSetMixture called with value: ", value)
	return nil
}

func (fs *FlightSimulatorSimconnect) FSSetPropellerPitchMax() error {
	fmt.Println("FSSetPropellerPitchMax called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSSetPropellerPitchMin() error {
	fmt.Println("FSSetPropellerPitchMin called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSSetPropellerPitch(value int) error {
	fmt.Println("FSSetPropellerPitch called with value: ", value)
	return nil
}

func (fs *FlightSimulatorSimconnect) FSElevatorTrimUp() error {
	fmt.Println("FSElevatorTrimUp called")
	return nil
}

func (fs *FlightSimulatorSimconnect) ElevatorTrimDown() error {
	fmt.Println("ElevatorTrimDown called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSAutoPilotToggle() error {
	fmt.Println("FSAutoPilotToggle called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSAPHeadingHoldToggle() error {
	fmt.Println("FSAPHeadingHoldToggle called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSAPAltitudeHoldToggle() error {
	fmt.Println("FSAPAltitudeHoldToggle called")
	return nil
}
