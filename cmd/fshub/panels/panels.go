package panels

import (
	"github.com/irai/fshub/fs"
)

var SingleThrottleQuadrantPanel fs.Panel = fs.Panel{
	Pots: []fs.Potentiometer{
		{Pin: 26, Name: "throttle", Max: fs.FSSetThrottleFull, Min: fs.FSSetThrottleCut, Set: fs.FSSetThrotle, Step: fs.PotStandardResolution},
		{Pin: 27, Name: "mixture", Max: fs.FSSetMixtureRich, Min: fs.FSSetMixtureLean, Set: fs.FSSetMixture, Step: fs.PotStandardResolution},
		{Pin: 28, Name: "propeller", Max: fs.FSSetPropellerPitchMax, Min: fs.FSSetPropellerPitchMin, Set: fs.FSSetPropellerPitch, Step: fs.PotStandardResolution},
	},
	Switches: []fs.Switch{},

	Rotaries: []fs.Rotary{
		{Pin: 2, Name: "elevator trim", Value: 0, Increment: fs.FSElevatorTrimUp, Decrement: fs.ElevatorTrimDown},
	},
}

var G1000Panel fs.Panel = fs.Panel{
	Switches: []fs.Switch{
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
	Rotaries: []fs.Rotary{
		{Pin: 7, Name: "com radio fraction increment", Value: 0, Increment: fs.FSComRadioFractInc, Decrement: fs.FSComRadioFractDec},
		{Pin: 27, Name: "com radio whole increment", Value: 0, Increment: fs.FSComRadioWholeInc, Decrement: fs.FSComRadioWholeDec},
		{Pin: 9, Name: "heading bug", Value: 0, Increment: fs.FSIncHeadingBug, Decrement: fs.FSDecHeadingBug},
		{Pin: 12, Name: "increase altitude", Value: 0, Increment: fs.FSIncAltitude, Decrement: fs.FSDecAltitude},
		{Pin: 14, Name: "increase altitude", Value: 0, Increment: fs.NoAction, Decrement: fs.NoAction},
	},
}

var FlapsPanel = fs.Panel{
	Pots: []fs.Potentiometer{},
	Switches: []fs.Switch{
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

var LightsPanel = fs.Panel{
	Pots: []fs.Potentiometer{
		{Pin: 57, Name: "throttle", Max: fs.FSSetThrottleFull, Min: fs.FSSetThrottleCut, Set: fs.FSSetThrotle, Step: 1},
		{Pin: 58, Name: "mixture", Max: fs.FSSetMixtureRich, Min: fs.FSSetMixtureLean, Set: fs.FSSetMixture, Step: 1},
		{Pin: 59, Name: "propeller", Max: fs.FSSetPropellerPitchMax, Min: fs.FSSetPropellerPitchMin, Set: fs.FSSetPropellerPitch, Step: fs.PotStandardResolution},
	},
	// this is my first box and the on / off switches are reverse :-)
	Switches: []fs.Switch{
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
	Rotaries: []fs.Rotary{
		{Pin: 6, Name: "elevator trim", Value: 0, Decrement: fs.FSElevatorTrimUp, Increment: fs.ElevatorTrimDown}, // wired the wrong way around?
	},
}
