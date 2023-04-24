package fs

import (
	"fmt"

	"github.com/irai/fshub/comms"
	"golang.org/x/exp/slog"
)

type FlightSimulator struct {
	Keyboard *Keyboard
	// Simconnect *SimConnect
	activeCom           *comRadioEvent
	headingBugDirection int
	autoPilotOn         bool
	apHeadingOn         bool
	apAltitudeOn        bool
	apApproachOn        bool
	apFlightDirector    bool
}

func NewFlightSimulator() (*FlightSimulator, error) {
	h := &FlightSimulator{activeCom: &com1Active}
	h.Keyboard = h.AttachKeyboard(comms.DebugSerialPort())
	return h, nil
}

func (h *FlightSimulator) AttachKeyboard(comm *comms.Serial) *Keyboard {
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

func (h *FlightSimulator) FSCom1Com2Toggle() error {
	if h.activeCom == &com1Active {
		h.activeCom = &com2Active
		return nil
	}
	h.activeCom = &com1Active
	return nil
}

func (h *FlightSimulator) FSComRadioSwap() error {
	return h.Keyboard.Push(h.activeCom.swap)
}

func (h *FlightSimulator) FSComRadioWholeDec() error {
	return h.Keyboard.Push(h.activeCom.wholeDec)
}

func (h *FlightSimulator) FSComRadioWholeInc() error {
	return h.Keyboard.Push(h.activeCom.wholeInc)
}

func (h *FlightSimulator) FSComRadioFractDec() error {
	return h.Keyboard.Push(h.activeCom.fractDec)
}

func (h *FlightSimulator) FSComRadioFractInc() error {
	return h.Keyboard.Push(h.activeCom.fractInc)
}
func (h *FlightSimulator) FSMasterOn() error {
	return h.Keyboard.Push(&masterOnKeys)
}

func (h *FlightSimulator) FSMasterOff() error {
	return h.Keyboard.Push(&masterOffKeys)
}

func (h *FlightSimulator) FSAlternatorOn() error {
	return h.Keyboard.Push(&alternatorOnKeys)
}

func (h *FlightSimulator) FSAlternatorOff() error {
	return h.Keyboard.Push(&alternatorOffKeys)
}

func (h *FlightSimulator) FSSetHeadingBug() error {
	// return k.Send(keys)
	return nil
}

func (h *FlightSimulator) FSIncHeadingBug() error {
	if h.headingBugDirection == -1 {
		h.Keyboard.Delete(decHeadingBugKeys.Name)
		h.Keyboard.Push(&resetKeyboardKeys) // force keyboard buffer reset so the needle stop
	}
	h.headingBugDirection = 1 // going up
	return h.Keyboard.Push(&incHeadingBugKeys)
}

func (h *FlightSimulator) FSDecHeadingBug() error {
	if h.headingBugDirection == 1 {
		h.Keyboard.Delete(incHeadingBugKeys.Name)
		h.Keyboard.Push(&resetKeyboardKeys) // force keyboard buffer reset so the needle stop
	}
	h.headingBugDirection = -1 // going down
	return h.Keyboard.Push(&decHeadingBugKeys)
}

func (h *FlightSimulator) FSDecAltitude() error {
	return h.Keyboard.Push(&decreaseAltKeys)
}

func (h *FlightSimulator) FSIncAltitude() error {
	return h.Keyboard.Push(&increaseAltKeys)
}

func (h *FlightSimulator) FSFlapsFull() error {
	return h.Keyboard.Push(&flapsFullKeys)
}

func (h *FlightSimulator) FSFlaps10() error {
	return h.Keyboard.Push(&flaps10Keys)
}

func (h *FlightSimulator) FSFlaps20() error {
	return h.Keyboard.Push(&flaps20Keys)
}

func (h *FlightSimulator) FSFlapsRetract() error {
	return h.Keyboard.Push(&flapsRetractKeys)
}

func (h *FlightSimulator) FSMagsOff() error {
	return h.Keyboard.Push(&magnetoOffKeys)
}

func (h *FlightSimulator) FSRightMagON() error {
	return h.Keyboard.Push(&magnetoRightKeys)
}
func (h *FlightSimulator) FSLeftMagON() error {
	return h.Keyboard.Push(&magnetoLeftKeys)
}
func (h *FlightSimulator) FSBothMags() error {
	return h.Keyboard.Push(&magnetoBothKeys)
}
func (h *FlightSimulator) FSEngineStart() error {
	return h.Keyboard.Push(&magnetoStartKeys)
}
func (h *FlightSimulator) FSParkBrakeToggle() error {
	return h.Keyboard.Push(&parkingBreakKeys)
}
func (h *FlightSimulator) FSFuelBothTanks() error {
	return nil
}

func (h *FlightSimulator) FSFuelOff() error {
	return h.Keyboard.Push(&fuelTankOffToggle)
}

func (h *FlightSimulator) FSFuelOn() error {
	return h.Keyboard.Push(&fuelTankOffToggle)
}

func (h *FlightSimulator) FSFuelLeftTank() error {
	return h.Keyboard.Push(&fuelTankLeft)
}
func (h *FlightSimulator) FSFuelRightTank() error {
	return h.Keyboard.Push(&fuelTankRight)
}

func (h *FlightSimulator) FSStrobeLightOn() error {
	return h.Keyboard.Push(&strobeLightOnKeys)
}
func (h *FlightSimulator) FSStrobeLightOff() error {
	return h.Keyboard.Push(&strobeLightOffKeys)
}
func (h *FlightSimulator) FSNavLightOn() error {
	return h.Keyboard.Push(&navLightOnKeys)
}
func (h *FlightSimulator) FSNavLightOff() error {
	return h.Keyboard.Push(&navLightOffKeys)
}
func (h *FlightSimulator) FSTaxiLightOn() error {
	return h.Keyboard.Push(&taxiLightOnKeys)
}
func (h *FlightSimulator) FSTaxiLightOff() error {
	return h.Keyboard.Push(&taxiLightOffKeys)
}
func (h *FlightSimulator) FSLandingLightOn() error {
	return h.Keyboard.Push(&landingLightOnKeys)
}
func (h *FlightSimulator) FSLandingLightOff() error {
	return h.Keyboard.Push(&landingLightOffKeys)
}
func (h *FlightSimulator) FSBeaconLightOn() error {
	return h.Keyboard.Push(&beaconLightOnKeys)
}
func (h *FlightSimulator) FSBeaconLightOff() error {
	return h.Keyboard.Push(&beaconLightOffKeys)
}
func (h *FlightSimulator) FSPitotHeatOn() error {
	return h.Keyboard.Push(&pitotHeatOnKeys)
}
func (h *FlightSimulator) FSPitotHeatOff() error {
	return h.Keyboard.Push(&pitotHeatOffKeys)
}
func (h *FlightSimulator) FSFuelPumpOn() error {
	return h.Keyboard.Push(&fuelPumpOnKeys)
}
func (h *FlightSimulator) FSFuelPumpOff() error {
	return h.Keyboard.Push(&fuelPumpOffKeys)
}
func (h *FlightSimulator) MasterBatteryOn() error {
	return h.Keyboard.Push(&masterOnKeys)
}
func (h *FlightSimulator) MasterBatteryOff() error {
	return h.Keyboard.Push(&masterOffKeys)
}
func (h *FlightSimulator) FSAvionicsOn() error {
	return h.Keyboard.Push(&avionics)
}
func (h *FlightSimulator) FSAvionicsOff() error {
	return h.Keyboard.Push(&avionics)
}
func (h *FlightSimulator) FSGearUp() error {
	return h.Keyboard.Push(&gearUpKeys)
}
func (h *FlightSimulator) FSGearDown() error {
	return h.Keyboard.Push(&gearDownKeys)
}
func (h *FlightSimulator) FSCarbyHeatOn() error {
	return h.Keyboard.Push(&carbHeatOnKeys)
}
func (h *FlightSimulator) FSCarbyHeatOff() error {
	return h.Keyboard.Push(&carbHeatOffKeys)
}
func (h *FlightSimulator) FSAtcOn() error {
	return h.Keyboard.Push(&atcToggleKeys)
}
func (h *FlightSimulator) FSAtcOff() error {
	return h.Keyboard.Push(&atcToggleKeys)
}

func (h *FlightSimulator) FSSetThrotleMax() error {
	return h.Keyboard.throttle.sendKeys(h.Keyboard, MaxPotValue)
}

func (h *FlightSimulator) FSSetThrotleMin() error {
	return h.Keyboard.throttle.sendKeys(h.Keyboard, 0)
}

func (h *FlightSimulator) FSSetThrotle(value int) (err error) {
	return h.Keyboard.throttle.sendKeys(h.Keyboard, value)
}

func (h *FlightSimulator) FSSetMixtureMax() error {
	return h.Keyboard.mixture.sendKeys(h.Keyboard, MaxPotValue)
}

func (h *FlightSimulator) FSSetMixtureMin() error {
	return h.Keyboard.mixture.sendKeys(h.Keyboard, 0)
}

func (h *FlightSimulator) FSSetMixture(value int) error {
	return h.Keyboard.mixture.sendKeys(h.Keyboard, value)
}

func (h *FlightSimulator) FSSetPropellerPitchMax() error {
	return h.Keyboard.propeller.sendKeys(h.Keyboard, MaxPotValue)
}

func (h *FlightSimulator) FSSetPropellerPitchMin() error {
	return h.Keyboard.propeller.sendKeys(h.Keyboard, 0)
}

func (h *FlightSimulator) FSSetPropellerPitch(value int) error {
	return h.Keyboard.propeller.sendKeys(h.Keyboard, value)
}

func (h *FlightSimulator) FSElevatorTrimUp() error {
	return h.Keyboard.Push(&trimUp)
}
func (h *FlightSimulator) ElevatorTrimDown() error {
	return h.Keyboard.Push(&trimDown)
}
func (h *FlightSimulator) FSAutoPilotToggle() error {
	if h.autoPilotOn {
		h.autoPilotOn = false
		return h.Keyboard.Push(&autoPilotOffKeys)
	}
	h.autoPilotOn = true
	return h.Keyboard.Push(&autoPilotOnKeys)
}
func (h *FlightSimulator) FSAPHeadingHoldToggle() error {
	if h.apHeadingOn {
		h.apHeadingOn = false
		return h.Keyboard.Push(&autoPilotHdgOffKeys)
	}
	h.apHeadingOn = true
	return h.Keyboard.Push(&autoPilotHdgOnKeys)
}
func (h *FlightSimulator) FSAPAltitudeHoldToggle() error {
	if h.apAltitudeOn {
		h.apAltitudeOn = false
		return h.Keyboard.Push(&autoPilotAltOffKeys)
	}
	h.apAltitudeOn = true
	return h.Keyboard.Push(&autoPilotAltOnKeys)
}
