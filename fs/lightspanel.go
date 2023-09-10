package fs

func NewLightsPanel(fs FlightSimulatorInterface) *Panel {
	h := &Panel{Name: "LightsPanel", fs: fs}
	h.pots = []Potentiometer{
		{Pin: 57, Name: "throttle", Max: fs.FSSetThrottleFull, Min: fs.FSSetThrottleCut, Set: fs.FSSetThrotle, value: 0, Step: PotStandardResolution},
		{Pin: 58, Name: "mixture", Max: fs.FSSetMixtureRich, Min: fs.FSSetMixtureLean, Set: fs.FSSetMixture, value: 0, Step: PotStandardResolution},
		{Pin: 59, Name: "propeller", Max: fs.FSSetPropellerPitchMax, Min: fs.FSSetPropellerPitchMin, Set: fs.FSSetPropellerPitch, value: 0, Step: PotStandardResolution},
	}
	// this is my first box and the on / off switches are reverse :-)
	h.switches = []Switch{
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
		{Pin: 53, Name: "atc", Value: 0, Off: fs.FSAtcOn, On: NoAction},
	}

	h.rotaries = []Rotary{
		{Pin: 6, Name: "elevator trim", Value: 0, Decrement: fs.FSElevatorTrimUp, Increment: fs.ElevatorTrimDown}, // wired the wrong way around?
	}
	return h
}
