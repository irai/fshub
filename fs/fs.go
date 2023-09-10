package fs

type PlanePosition struct {
	Latitude  float64
	Longitude float64
	Altitude  float64
	Heading   float64
}
type FuelInterface interface {
	FSFuelBothTanks() error
	FSFuelOff() error
	FSFuelOn() error
	FSFuelLeftTank() error
	FSFuelRightTank() error
}

type FlightSimulatorInterface interface {
	Close() error
	GetPlanePosition() PlanePosition
	FuelInterface
	FSCom1Com2Toggle() error
	FSComRadioSwap() error
	FSComRadioWholeDec() error
	FSComRadioWholeInc() error
	FSComRadioFractDec() error
	FSComRadioFractInc() error
	FSMasterOn() error
	FSMasterOff() error
	FSAlternatorOn() error
	FSAlternatorOff() error
	FSSetHeadingBug() error
	FSIncHeadingBug() error
	FSDecHeadingBug() error
	FSDecAltitude() error
	FSIncAltitude() error
	FSFlapsFull() error
	FSFlaps10() error
	FSFlaps20() error
	FSFlapsRetract() error
	FSMagsOff() error
	FSRightMagON() error
	FSLeftMagON() error
	FSBothMags() error
	FSEngineStart() error
	FSParkBrakeOn() error
	FSParkBrakeOff() error
	FSStrobeLightOn() error
	FSStrobeLightOff() error
	FSNavLightOn() error
	FSNavLightOff() error
	FSTaxiLightOn() error
	FSTaxiLightOff() error
	FSLandingLightOn() error
	FSLandingLightOff() error
	FSBeaconLightOn() error
	FSBeaconLightOff() error
	FSPitotHeatOn() error
	FSPitotHeatOff() error
	FSFuelPumpOn() error
	FSFuelPumpOff() error
	MasterBatteryOn() error
	MasterBatteryOff() error
	FSAvionicsOn() error
	FSAvionicsOff() error
	FSGearUp() error
	FSGearDown() error
	FSCarbyHeatOn() error
	FSCarbyHeatOff() error
	FSAtcOn() error
	FSAtcOff() error
	FSSetThrottleFull() error
	FSSetThrottleCut() error
	FSSetThrotle(value int) error
	FSSetMixtureRich() error
	FSSetMixtureLean() error
	FSSetMixture(value int) error
	FSSetPropellerPitchMax() error
	FSSetPropellerPitchMin() error
	FSSetPropellerPitch(value int) error
	FSElevatorTrimUp() error
	ElevatorTrimDown() error
	FSAutoPilotOn() error
	FSAutoPilotOff() error
	FSAPHeadingHoldOn() error
	FSAPHeadingHoldOff() error
	FSAPAltitudeHoldOn() error
	FSAPAltitudeHoldOff() error
}
