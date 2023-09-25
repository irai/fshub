package fs2020

import (
	"fmt"

	"log/slog"

	"github.com/irai/fshub/comms"
	"github.com/irai/fshub/fs"
)

const maxPotValue = 1023 // 10 bits

type comRadioEvent struct {
	Radio    string
	swap     *KeySequence
	wholeInc *KeySequence
	wholeDec *KeySequence
	fractInc *KeySequence
	fractDec *KeySequence
}

var (
	com1Active = comRadioEvent{Radio: "com1", swap: &com1RadioSwap, wholeInc: &com1RadioWholeInc, wholeDec: &com1RadioWholeDec, fractInc: &com1RadioFractInc, fractDec: &com1RadioFractDec}
	com2Active = comRadioEvent{Radio: "com2", swap: &com2RadioSwap, wholeInc: &com2RadioWholeInc, wholeDec: &com2RadioWholeDec, fractInc: &com2RadioFractInc, fractDec: &com2RadioFractDec}
)

var _ fs.FlightSimulatorInterface = &FlightSimulatorKeyboard{}

type FlightSimulatorKeyboard struct {
	Keyboard            *Keyboard
	activeCom           *comRadioEvent
	headingBugDirection int
	autoPilotOn         bool
	apHeadingOn         bool
	apAltitudeOn        bool
	// apApproachOn        bool
	// apFlightDirector    bool
}

func NewFlightSimulatorKeyboard() (*FlightSimulatorKeyboard, error) {
	h := &FlightSimulatorKeyboard{activeCom: &com1Active}
	h.Keyboard = h.AttachKeyboard(comms.DebugSerialPort())
	return h, nil
}

func (h *FlightSimulatorKeyboard) Close() error {
	return nil
}

func (h *FlightSimulatorKeyboard) GetPlanePosition() fs.PlanePosition {
	return fs.PlanePosition{}
}

func (h *FlightSimulatorKeyboard) AttachKeyboard(comm *comms.Serial) *Keyboard {
	slog.Info("attaching keyboard", "dev", comm.Name)
	h.Keyboard = NewKeyboard(comm)
	go func() {
		if err := h.Keyboard.ServeKeys(); err != nil {
			fmt.Println("keyboard serve keys died ", err)
			h.Keyboard = NewKeyboard(comms.DebugSerialPort())
		}
	}()
	return h.Keyboard
}

func (h *FlightSimulatorKeyboard) FSCom1Com2Toggle() error {
	if h.activeCom == &com1Active {
		h.activeCom = &com2Active
		return nil
	}
	h.activeCom = &com1Active
	return nil
}

func (h *FlightSimulatorKeyboard) FSComRadioSwap() error {
	return h.Keyboard.Push(h.activeCom.swap)
}

func (h *FlightSimulatorKeyboard) FSComRadioWholeDec() error {
	return h.Keyboard.Push(h.activeCom.wholeDec)
}

func (h *FlightSimulatorKeyboard) FSComRadioWholeInc() error {
	return h.Keyboard.Push(h.activeCom.wholeInc)
}

func (h *FlightSimulatorKeyboard) FSComRadioFractDec() error {
	return h.Keyboard.Push(h.activeCom.fractDec)
}

func (h *FlightSimulatorKeyboard) FSComRadioFractInc() error {
	return h.Keyboard.Push(h.activeCom.fractInc)
}
func (h *FlightSimulatorKeyboard) FSMasterOn() error {
	return h.Keyboard.Push(&masterOnKeys)
}

func (h *FlightSimulatorKeyboard) FSMasterOff() error {
	return h.Keyboard.Push(&masterOffKeys)
}

func (h *FlightSimulatorKeyboard) FSAlternatorOn() error {
	return h.Keyboard.Push(&alternatorOnKeys)
}

func (h *FlightSimulatorKeyboard) FSAlternatorOff() error {
	return h.Keyboard.Push(&alternatorOffKeys)
}

func (h *FlightSimulatorKeyboard) FSSetHeadingBug() error {
	// return k.Send(keys)
	return nil
}

func (h *FlightSimulatorKeyboard) FSIncHeadingBug() error {
	if h.headingBugDirection == -1 {
		h.Keyboard.Delete(DecHeadingBugKeys.Name)
		h.Keyboard.Push(&resetKeyboardKeys) // force keyboard buffer reset so the needle stop
	}
	h.headingBugDirection = 1 // going up
	return h.Keyboard.Push(&IncHeadingBugKeys)
}

func (h *FlightSimulatorKeyboard) FSDecHeadingBug() error {
	if h.headingBugDirection == 1 {
		h.Keyboard.Delete(IncHeadingBugKeys.Name)
		h.Keyboard.Push(&resetKeyboardKeys) // force keyboard buffer reset so the needle stop
	}
	h.headingBugDirection = -1 // going down
	return h.Keyboard.Push(&DecHeadingBugKeys)
}

func (h *FlightSimulatorKeyboard) FSDecAltitude() error {
	return h.Keyboard.Push(&decreaseAltKeys)
}

func (h *FlightSimulatorKeyboard) FSIncAltitude() error {
	return h.Keyboard.Push(&increaseAltKeys)
}

func (h *FlightSimulatorKeyboard) FSFlapsFull() error {
	return h.Keyboard.Push(&flapsFullKeys)
}

func (h *FlightSimulatorKeyboard) FSFlaps10() error {
	return h.Keyboard.Push(&flaps10Keys)
}

func (h *FlightSimulatorKeyboard) FSFlaps20() error {
	return h.Keyboard.Push(&flaps20Keys)
}

func (h *FlightSimulatorKeyboard) FSFlapsRetract() error {
	return h.Keyboard.Push(&flapsRetractKeys)
}

func (h *FlightSimulatorKeyboard) FSMagsOff() error {
	return h.Keyboard.Push(&magnetoOffKeys)
}

func (h *FlightSimulatorKeyboard) FSRightMagON() error {
	return h.Keyboard.Push(&magnetoRightKeys)
}
func (h *FlightSimulatorKeyboard) FSLeftMagON() error {
	return h.Keyboard.Push(&magnetoLeftKeys)
}
func (h *FlightSimulatorKeyboard) FSBothMags() error {
	return h.Keyboard.Push(&magnetoBothKeys)
}
func (h *FlightSimulatorKeyboard) FSEngineStart() error {
	return h.Keyboard.Push(&magnetoStartKeys)
}
func (h *FlightSimulatorKeyboard) FSParkBrakeOn() error {
	return h.Keyboard.Push(&parkingBreakKeys)
}
func (h *FlightSimulatorKeyboard) FSParkBrakeOff() error {
	return h.Keyboard.Push(&parkingBreakKeys)
}
func (h *FlightSimulatorKeyboard) FSFuelBothTanks() error {
	return nil
}

func (h *FlightSimulatorKeyboard) FSFuelOff() error {
	return h.Keyboard.Push(&fuelTankOffToggle)
}

func (h *FlightSimulatorKeyboard) FSFuelOn() error {
	return h.Keyboard.Push(&fuelTankOffToggle)
}

func (h *FlightSimulatorKeyboard) FSFuelLeftTank() error {
	return h.Keyboard.Push(&fuelTankLeft)
}
func (h *FlightSimulatorKeyboard) FSFuelRightTank() error {
	return h.Keyboard.Push(&fuelTankRight)
}

func (h *FlightSimulatorKeyboard) FSStrobeLightOn() error {
	return h.Keyboard.Push(&strobeLightOnKeys)
}
func (h *FlightSimulatorKeyboard) FSStrobeLightOff() error {
	return h.Keyboard.Push(&strobeLightOffKeys)
}
func (h *FlightSimulatorKeyboard) FSNavLightOn() error {
	return h.Keyboard.Push(&navLightOnKeys)
}
func (h *FlightSimulatorKeyboard) FSNavLightOff() error {
	return h.Keyboard.Push(&navLightOffKeys)
}
func (h *FlightSimulatorKeyboard) FSTaxiLightOn() error {
	return h.Keyboard.Push(&taxiLightOnKeys)
}
func (h *FlightSimulatorKeyboard) FSTaxiLightOff() error {
	return h.Keyboard.Push(&taxiLightOffKeys)
}
func (h *FlightSimulatorKeyboard) FSLandingLightOn() error {
	return h.Keyboard.Push(&landingLightOnKeys)
}
func (h *FlightSimulatorKeyboard) FSLandingLightOff() error {
	return h.Keyboard.Push(&landingLightOffKeys)
}
func (h *FlightSimulatorKeyboard) FSBeaconLightOn() error {
	return h.Keyboard.Push(&beaconLightOnKeys)
}
func (h *FlightSimulatorKeyboard) FSBeaconLightOff() error {
	return h.Keyboard.Push(&beaconLightOffKeys)
}
func (h *FlightSimulatorKeyboard) FSPitotHeatOn() error {
	return h.Keyboard.Push(&pitotHeatOnKeys)
}
func (h *FlightSimulatorKeyboard) FSPitotHeatOff() error {
	return h.Keyboard.Push(&pitotHeatOffKeys)
}
func (h *FlightSimulatorKeyboard) FSFuelPumpOn() error {
	return h.Keyboard.Push(&fuelPumpOnKeys)
}
func (h *FlightSimulatorKeyboard) FSFuelPumpOff() error {
	return h.Keyboard.Push(&fuelPumpOffKeys)
}
func (h *FlightSimulatorKeyboard) MasterBatteryOn() error {
	return h.Keyboard.Push(&masterOnKeys)
}
func (h *FlightSimulatorKeyboard) MasterBatteryOff() error {
	return h.Keyboard.Push(&masterOffKeys)
}
func (h *FlightSimulatorKeyboard) FSAvionicsOn() error {
	return h.Keyboard.Push(&avionics)
}
func (h *FlightSimulatorKeyboard) FSAvionicsOff() error {
	return h.Keyboard.Push(&avionics)
}
func (h *FlightSimulatorKeyboard) FSGearUp() error {
	return h.Keyboard.Push(&gearUpKeys)
}
func (h *FlightSimulatorKeyboard) FSGearDown() error {
	return h.Keyboard.Push(&gearDownKeys)
}
func (h *FlightSimulatorKeyboard) FSCarbyHeatOn() error {
	return h.Keyboard.Push(&carbHeatOnKeys)
}
func (h *FlightSimulatorKeyboard) FSCarbyHeatOff() error {
	return h.Keyboard.Push(&carbHeatOffKeys)
}
func (h *FlightSimulatorKeyboard) FSAtcOn() error {
	return h.Keyboard.Push(&atcToggleKeys)
}
func (h *FlightSimulatorKeyboard) FSAtcOff() error {
	return h.Keyboard.Push(&atcToggleKeys)
}

func (h *FlightSimulatorKeyboard) FSSetThrottleFull() error {
	return h.Keyboard.throttle.sendKeys(h.Keyboard, maxPotValue)
}

func (h *FlightSimulatorKeyboard) FSSetThrottleCut() error {
	return h.Keyboard.throttle.sendKeys(h.Keyboard, 0)
}

func (h *FlightSimulatorKeyboard) FSSetThrotle(value int) (err error) {
	return h.Keyboard.throttle.sendKeys(h.Keyboard, value)
}

func (h *FlightSimulatorKeyboard) FSSetMixtureRich() error {
	return h.Keyboard.mixture.sendKeys(h.Keyboard, maxPotValue)
}

func (h *FlightSimulatorKeyboard) FSSetMixtureLean() error {
	return h.Keyboard.mixture.sendKeys(h.Keyboard, 0)
}

func (h *FlightSimulatorKeyboard) FSSetMixture(value int) error {
	return h.Keyboard.mixture.sendKeys(h.Keyboard, value)
}

func (h *FlightSimulatorKeyboard) FSSetPropellerPitchMax() error {
	return h.Keyboard.propeller.sendKeys(h.Keyboard, maxPotValue)
}

func (h *FlightSimulatorKeyboard) FSSetPropellerPitchMin() error {
	return h.Keyboard.propeller.sendKeys(h.Keyboard, 0)
}

func (h *FlightSimulatorKeyboard) FSSetPropellerPitch(value int) error {
	return h.Keyboard.propeller.sendKeys(h.Keyboard, value)
}

func (h *FlightSimulatorKeyboard) FSElevatorTrimUp() error {
	return h.Keyboard.Push(&trimUp)
}
func (h *FlightSimulatorKeyboard) ElevatorTrimDown() error {
	return h.Keyboard.Push(&trimDown)
}
func (h *FlightSimulatorKeyboard) FSAutoPilotOn() error {
	if h.autoPilotOn {
		h.autoPilotOn = false
		return h.Keyboard.Push(&autoPilotOffKeys)
	}
	h.autoPilotOn = true
	return h.Keyboard.Push(&autoPilotOnKeys)
}
func (h *FlightSimulatorKeyboard) FSAutoPilotOff() error {
	return h.FSAutoPilotOn()
}

func (h *FlightSimulatorKeyboard) FSAPHeadingHoldOn() error {
	if h.apHeadingOn {
		h.apHeadingOn = false
		return h.Keyboard.Push(&autoPilotHdgOffKeys)
	}
	h.apHeadingOn = true
	return h.Keyboard.Push(&autoPilotHdgOnKeys)
}
func (h *FlightSimulatorKeyboard) FSAPHeadingHoldOff() error {
	return h.FSAPHeadingHoldOn()
}
func (h *FlightSimulatorKeyboard) FSAPAltitudeHoldOn() error {
	if h.apAltitudeOn {
		h.apAltitudeOn = false
		return h.Keyboard.Push(&autoPilotAltOffKeys)
	}
	h.apAltitudeOn = true
	return h.Keyboard.Push(&autoPilotAltOnKeys)
}
func (h *FlightSimulatorKeyboard) FSAPAltitudeHoldOff() error {
	return h.FSAPAltitudeHoldOn()
}

func (h *FlightSimulatorKeyboard) FSAPNavHoldOn() error {
	return nil
}

func (h *FlightSimulatorKeyboard) FSAPNavHoldOff() error {
	return nil
}

func (h *FlightSimulatorKeyboard) FSAPApproachHoldOn() error {
	return nil
}

func (h *FlightSimulatorKeyboard) FSAPApproachHoldOff() error {
	return nil
}

func (h *FlightSimulatorKeyboard) FSFlightDirectorOn() error {
	return nil
}

func (h *FlightSimulatorKeyboard) FSFlightDirectorOff() error {
	return nil
}

func (h *FlightSimulatorKeyboard) FSVerticalSpeedHoldOn() error {
	return nil
}

func (h *FlightSimulatorKeyboard) FSVerticalSpeedHoldOff() error {
	return nil
}

func (h *FlightSimulatorKeyboard) FSVerticalSpeedInc() error {
	return nil
}

func (h *FlightSimulatorKeyboard) FSVerticalSpeedDec() error {
	return nil
}

func (h *FlightSimulatorKeyboard) FSHeadingHoldOn() error {
	return nil
}
