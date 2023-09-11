package fs

type PlanePosition struct {
	Latitude  float64
	Longitude float64
	Altitude  float64
	Heading   float64
}
type FuelSystem interface {
	FSFuelBothTanks() error
	FSFuelOff() error
	FSFuelOn() error
	FSFuelLeftTank() error
	FSFuelRightTank() error
	FSFuelPumpOn() error
	FSFuelPumpOff() error
}

type LightSystem interface {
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
}
type RadioSystem interface {
	FSCom1Com2Toggle() error
	FSComRadioSwap() error
	FSComRadioWholeDec() error
	FSComRadioWholeInc() error
	FSComRadioFractDec() error
	FSComRadioFractInc() error
	FSAtcOn() error
	FSAtcOff() error
}

type InstrumentSystem interface {
	FSSetHeadingBug() error
	FSIncHeadingBug() error
	FSDecHeadingBug() error
}

type AutopilotSystem interface {
	FSAutoPilotOn() error
	FSAutoPilotOff() error
	FSAPHeadingHoldOn() error
	FSAPHeadingHoldOff() error
	FSAPAltitudeHoldOn() error
	FSAPAltitudeHoldOff() error

	FSAPNavHoldOn() error
	FSAPNavHoldOff() error
	FSAPApproachHoldOn() error
	FSAPApproachHoldOff() error
	FSFlightDirectorOn() error
	FSFlightDirectorOff() error
	FSVerticalSpeedHoldOn() error
	FSVerticalSpeedHoldOff() error
	FSVerticalSpeedInc() error
	FSVerticalSpeedDec() error
}

type FlightControlSystem interface {
	FSElevatorTrimUp() error
	ElevatorTrimDown() error
	FSGearUp() error
	FSGearDown() error
	FSFlapsFull() error
	FSFlaps10() error
	FSFlaps20() error
	FSFlapsRetract() error
	FSDecAltitude() error
	FSIncAltitude() error
	FSPitotHeatOn() error
	FSPitotHeatOff() error
	FSParkBrakeOn() error
	FSParkBrakeOff() error
}

type ElectricalSystem interface {
	FSMasterOn() error
	FSMasterOff() error
	FSAlternatorOn() error
	FSAlternatorOff() error
	MasterBatteryOn() error
	MasterBatteryOff() error
	FSAvionicsOn() error
	FSAvionicsOff() error
}

type EngineSystem interface {
	FSEngineStart() error
	FSMagsOff() error
	FSRightMagON() error
	FSLeftMagON() error
	FSBothMags() error
	FSSetThrottleFull() error
	FSSetThrottleCut() error
	FSSetThrotle(value int) error
	FSSetMixtureRich() error
	FSSetMixtureLean() error
	FSSetMixture(value int) error
	FSSetPropellerPitchMax() error
	FSSetPropellerPitchMin() error
	FSSetPropellerPitch(value int) error
	FSCarbyHeatOn() error
	FSCarbyHeatOff() error
}

type FlightSimulatorInterface interface {
	Close() error
	GetPlanePosition() PlanePosition
	FuelSystem
	LightSystem
	RadioSystem
	InstrumentSystem
	AutopilotSystem
	FlightControlSystem
	ElectricalSystem
	EngineSystem
}
