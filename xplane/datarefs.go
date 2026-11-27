package xplane

import (
	"fmt"
	"math/rand/v2"
	"sync/atomic"
)

// nextDataRef starts each run at its own RREF id range. X-Plane keeps
// sending a subscription until it is stopped, and a run that exits without
// stopping them (a crash, a killed process) leaves them running to the same
// port. With ids shared between runs, the new run read those values as its
// own (found 2026-11-27: a light's 1 landed in the aircraft title).
var nextDataRef = (1 + rand.Int32N(1000)) << 20

func newDataRefID() int32 {
	return atomic.AddInt32(&nextDataRef, 1)
}

type dataRef struct {
	id   int32
	freq int32
	name string
}

var (
	varNumEngines       = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/engine/acf_num_engines"}
	varAircraftFlapsPos = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/controls/acf_flap_detents"}
	// COM frequencies in kHz (the _833 datarefs keep 8.33 kHz channels)
	varAircraftRadioCom1        = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/com1_frequency_hz_833"}
	varAircraftRadioCom2        = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/com2_frequency_hz_833"}
	varAircraftRadioNav1        = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/nav1_frequency_hz"}
	varAircraftRadioNav2        = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/nav2_frequency_hz"}
	varAircraftRadioCom1Standby = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/com1_standby_frequency_hz_833"}
	varAircraftRadioCom2Standby = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/com2_standby_frequency_hz_833"}
	varAircraftRadioNav1Standby = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/nav1_standby_frequency_hz"}
	varAircraftRadioNav2Standby = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/nav2_standby_frequency_hz"}
	varVVI                      = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/gauges/indicators/vvi_fpm_pilot"}
	varSlipDeg                  = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/gauges/indicators/slip_deg"}
	varTurnRateDeg              = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/gauges/indicators/turn_rate_heading_deg_pilot"}
	varBaroInHg                 = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/gauges/actuators/barometer_setting_in_hg_pilot"}
	varGroundTrack              = dataRef{id: newDataRefID(), freq: 5, name: "sim/flightmodel/position/hpath"}
	varGroundSpeed              = dataRef{id: newDataRefID(), freq: 5, name: "sim/flightmodel/position/groundspeed"} // m/s
	varOnGround                 = dataRef{id: newDataRefID(), freq: 1, name: "sim/flightmodel/failures/onground_any"}
	varZuluTime                 = dataRef{id: newDataRefID(), freq: 2, name: "sim/time/zulu_time_sec"}
	varOAT                      = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/temperature/outside_air_temp_degc"}
	varWindSpeedKts             = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/gauges/indicators/wind_speed_kts"}
	varWindDirDeg               = dataRef{id: newDataRefID(), freq: 2, name: "sim/weather/aircraft/wind_direction_degt[0]"}
	varEngineRPM                = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/engine/indicators/prop_speed_rpm[0]"}
	varEngineOilPress           = dataRef{id: newDataRefID(), freq: 5, name: "sim/flightmodel/engine/ENGN_oil_press[0]"}
	varEngineOilTemp            = dataRef{id: newDataRefID(), freq: 5, name: "sim/flightmodel/engine/ENGN_oil_temp[0]"}
	varEngineFuelFlow           = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/engine/indicators/fuel_flow_kg_sec[0]"}
	varEngineEGT                = dataRef{id: newDataRefID(), freq: 5, name: "sim/flightmodel/engine/ENGN_EGT[0]"}
	varEngineVacuum             = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit/misc/vacuum"}
	varAPMode                   = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit/autopilot/autopilot_mode"}
	varAPHeadingMode            = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/autopilot/heading_mode"}
	varAPAltitudeMode           = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/autopilot/altitude_mode"}
	varAPHeadingHoldStatus      = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/autopilot/heading_hold_status"}
	varAPAltHoldStatus          = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/autopilot/altitude_hold_status"}
	varAPHeadingDial            = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/autopilot/heading_dial_deg_mag_pilot"}
	varAPAltitudeDial           = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/autopilot/altitude_dial_ft"}
	varAPAltitudeHoldFt         = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/autopilot/altitude_hold_ft"}
	varAPAltHoldIsAltSel        = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/autopilot/alt_hold_is_alt_sel_any"}
	varAPVVIDial                = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/autopilot/vvi_dial_fpm"}
	varAPApproachStatus         = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/autopilot/approach_status"}
	varHSISelector              = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit/switches/HSI_selector"}
	varHSIHdefDots              = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/hsi_hdef_dots_pilot"}
	varGPSHdefDots              = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/gps_hdef_dots_pilot"}
	varNav1HdefDots             = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/nav1_hdef_dots_pilot"}
	varNav2HdefDots             = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/nav2_hdef_dots_pilot"}
	varNav1Course               = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/nav1_course_deg_mag_pilot"}
	varNav2Course               = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/nav2_course_deg_mag_pilot"}
	varGPSCourse                = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit/radios/gps_course_degtm"}
	varGPSRelativeHeading       = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/gps_relative_heading_AHARS_deg_pilot"}
	varGPSSequencing            = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit/radios/gps_sequencing"}
	varGPSBearing               = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/gps_bearing_deg_mag"}
	varGPSDistance              = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit/radios/gps_dme_dist_m"}
	varGPSXtk                   = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/gps_xtk"}
	varDestinationIndex         = dataRef{id: newDataRefID(), freq: 1, name: "sim/cockpit/gps/destination_index"}
	varTransponderCode          = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/radios/actuators/transponder_code"}
	varTransponderMode          = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/radios/actuators/transponder_mode"}
	varGPSVdefDots              = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit/radios/gps_vdef_dot"} // gps_vdef_dots_pilot is not an X-Plane dataref
	varNav1VdefDots             = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/nav1_vdef_dots_pilot"}
	varNav1ToFrom               = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/nav1_flag_from_to_pilot"}
	varNav2ToFrom               = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/nav2_flag_from_to_pilot"}
	varNav2VdefDots             = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/nav2_vdef_dots_pilot"}
	varNav1Bearing              = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/nav1_bearing_deg_mag"}
	varNav2Bearing              = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/nav2_bearing_deg_mag"}
	varNav1DMEDistance          = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/radios/indicators/nav1_dme_distance_nm"}
	varNav2DMEDistance          = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/radios/indicators/nav2_dme_distance_nm"}
	varNav1HasDME               = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/radios/indicators/nav1_has_dme"}
	varNav2HasDME               = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/radios/indicators/nav2_has_dme"}
	varNav1Horizontal           = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/nav1_display_horizontal"}
	varNav2Horizontal           = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/nav2_display_horizontal"}
	varNav1Vertical             = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/nav1_display_vertical"}
	varNav2Vertical             = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/nav2_display_vertical"}
)

// navIDLen is how many characters of the NAV1/NAV2 station ident are read:
// the byte-array datarefs come over RREF one element per request.
const navIDLen = 5

// varNavID are the station ident characters, [radio][char]
// (sim/cockpit2/radios/indicators/navN_nav_id[i]).
var varNavID = func() (v [2][navIDLen]dataRef) {
	for r := range v {
		for i := range v[r] {
			v[r][i] = dataRef{id: newDataRefID(), freq: 1, name: fmt.Sprintf("sim/cockpit2/radios/indicators/nav%d_nav_id[%d]", r+1, i)}
		}
	}
	return v
}()

// titleLen is how many characters of the aircraft's UI name are read.
const titleLen = 40

// varTitle are the characters of sim/aircraft/view/acf_ui_name. RREF
// returns one float per request, so a byte-array dataref is read one
// element at a time; requested whole it gives only the first byte.
var varTitle = func() (v [titleLen]dataRef) {
	for i := range v {
		v[i] = dataRef{id: newDataRefID(), freq: 1, name: fmt.Sprintf("sim/aircraft/view/acf_ui_name[%d]", i)}
	}
	return v
}()

// titleChar returns the character index of an aircraft title dataref id.
func titleChar(id int32) (int, bool) {
	if id < varTitle[0].id || id > varTitle[titleLen-1].id {
		return 0, false
	}
	return int(id - varTitle[0].id), true
}

// navIDChar returns the radio (0/1) and character index of a nav ident
// dataref id.
func navIDChar(id int32) (radio, char int, ok bool) {
	for r := range varNavID {
		for i := range varNavID[r] {
			if varNavID[r][i].id == id {
				return r, i, true
			}
		}
	}
	return 0, 0, false
}

var aircraftDataRefs = []dataRef{
	varNumEngines,
	varAircraftFlapsPos,
	varAircraftRadioCom1,
	varAircraftRadioCom2,
	varAircraftRadioNav1,
	varAircraftRadioNav2,
	varAircraftRadioCom1Standby,
	varAircraftRadioCom2Standby,
	varAircraftRadioNav1Standby,
	varAircraftRadioNav2Standby,
	varVVI,
	varSlipDeg,
	varTurnRateDeg,
	varBaroInHg,
	varGroundTrack,
	varGroundSpeed,
	varOnGround,
	varZuluTime,
	varOAT,
	varWindSpeedKts,
	varWindDirDeg,
	varEngineRPM,
	varEngineOilPress,
	varEngineOilTemp,
	varEngineFuelFlow,
	varEngineEGT,
	varEngineVacuum,
	varAPMode,
	varAPHeadingMode,
	varAPAltitudeMode,
	varAPHeadingHoldStatus,
	varAPAltHoldStatus,
	varAPHeadingDial,
	varAPAltitudeDial,
	varAPAltitudeHoldFt,
	varAPAltHoldIsAltSel,
	varAPVVIDial,
	varAPApproachStatus,
	varHSISelector,
	varHSIHdefDots,
	varGPSHdefDots,
	varNav1HdefDots,
	varNav2HdefDots,
	varNav1Course,
	varNav2Course,
	varGPSCourse,
	varGPSRelativeHeading,
	varGPSSequencing,
	varGPSBearing,
	varGPSDistance,
	varGPSXtk,
	varDestinationIndex,
	varTransponderCode,
	varTransponderMode,
	varGPSVdefDots,
	varNav1VdefDots,
	varNav1ToFrom,
	varNav2ToFrom,
	varNav2VdefDots,
	varNav1Bearing,
	varNav2Bearing,
	varNav1DMEDistance,
	varNav2DMEDistance,
	varNav1HasDME,
	varNav2HasDME,
	varNav1Horizontal,
	varNav2Horizontal,
	varNav1Vertical,
	varNav2Vertical,
}

func init() {
	for r := range varNavID {
		aircraftDataRefs = append(aircraftDataRefs, varNavID[r][:]...)
	}
	aircraftDataRefs = append(aircraftDataRefs, varTitle[:]...)
}
