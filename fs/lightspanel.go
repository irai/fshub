package fs

func NewLightsPanel(fs *FlightSimulator) *Panel {
	h := &Panel{Name: "LightsPanel", fs: fs}
	h.pots = []Potentiometer{
		{Pin: 57, Name: "throttle", Max: fs.Keyboard.FSSetThrotleMax, Min: fs.Keyboard.FSSetThrotleMin, Set: fs.Keyboard.FSSetThrotle, value: 0, Step: PotStandardResolution},
		{Pin: 58, Name: "mixture", Max: fs.Keyboard.FSSetMixtureMax, Min: fs.Keyboard.FSSetMixtureMin, Set: fs.Keyboard.FSSetMixture, value: 0, Step: PotStandardResolution},
		{Pin: 59, Name: "propeller", Max: fs.Keyboard.FSSetPropellerPitchMax, Min: fs.Keyboard.FSSetPropellerPitchMin, Set: fs.Keyboard.FSSetPropellerPitch, value: 0, Step: PotStandardResolution},
	}
	h.switches = []Switch{
		{Pin: 32, Name: "strobe light", Value: 0, On: fs.Keyboard.FSStrobeLightOn, Off: fs.Keyboard.FSStrobeLightOff},
		{Pin: 34, Name: "nav light", Value: 0, On: fs.Keyboard.FSNavLightOn, Off: fs.Keyboard.FSNavLightOff},
		{Pin: 36, Name: "taxi light", Value: 0, On: fs.Keyboard.FSTaxiLightOn, Off: fs.Keyboard.FSTaxiLightOff},
		{Pin: 38, Name: "landing light", Value: 0, On: fs.Keyboard.FSLandingLightOn, Off: fs.Keyboard.FSLandingLightOff},
		{Pin: 39, Name: "carby heat", Value: 0, On: fs.Keyboard.FSCarbyHeatOn, Off: fs.Keyboard.FSCarbyHeatOff},
		{Pin: 40, Name: "beacon light", Value: 0, On: fs.Keyboard.FSBeaconLightOn, Off: fs.Keyboard.FSBeaconLightOff},
		{Pin: 41, Name: "gear", Value: 0, On: fs.Keyboard.FSGearUp, Off: fs.Keyboard.FSGearDown},
		{Pin: 42, Name: "pitot heat", Value: 0, On: fs.Keyboard.FSPitotHeatOn, Off: fs.Keyboard.FSPitotHeatOff},
		{Pin: 43, Name: "avionics", Value: 0, On: fs.Keyboard.FSAvionicsOn, Off: fs.Keyboard.FSAvionicsOff},
		{Pin: 44, Name: "fuel pump", Value: 0, On: fs.Keyboard.FSFuelPumpOn, Off: fs.Keyboard.FSFuelPumpOff},
		{Pin: 45, Name: "master battery", Value: 0, On: fs.Keyboard.MasterBatteryOn, Off: fs.Keyboard.MasterBatteryOff},
		{Pin: 53, Name: "atc", Value: 0, On: fs.Keyboard.FSAtcOn, Off: NoAction},
	}
	h.rotaries = []Rotary{
		{Pin: 6, Name: "com radio fraction increment", Value: 0, Increment: fs.Keyboard.FSElevatorTrimUp, Decrement: fs.Keyboard.ElevatorTrimDown},
	}
	return h
}
