package xplane

import "sync/atomic"

var nextDataRef int32

func newDataRefID() int32 {
	return atomic.AddInt32(&nextDataRef, 1)
}

type dataRef struct {
	id   int32
	freq int32
	name string
}

var (
	varNumEngines               = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/engine/acf_num_engines"}
	varAircraftTitle            = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/view/acf_ui_name"}
	varAircraftFlapsPos         = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/controls/acf_flap_detents"}
	varAircraftRadioCom1        = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/com1_frequency_hz"}
	varAircraftRadioCom2        = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/com2_frequency_hz"}
	varAircraftRadioNav1        = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/nav1_frequency_hz"}
	varAircraftRadioNav2        = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/nav2_frequency_hz"}
	varAircraftRadioCom1Standby = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/com1_standby_frequency_hz"}
	varAircraftRadioCom2Standby = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/com2_standby_frequency_hz"}
	varAircraftRadioNav1Standby = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/nav1_standby_frequency_hz"}
	varAircraftRadioNav2Standby = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/actuators/nav2_standby_frequency_hz"}
	varVVI                      = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/gauges/indicators/vvi_fpm_pilot"}
	varSlipDeg                  = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/gauges/indicators/slip_deg"}
	varTurnRateDeg              = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/gauges/indicators/turn_rate_heading_deg_pilot"}
	varBaroInHg                 = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/gauges/actuators/barometer_setting_in_hg_pilot"}
	varGroundTrack              = dataRef{id: newDataRefID(), freq: 5, name: "sim/flightmodel/position/hpath"}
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
	varGPSVdefDots              = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/gps_vdef_dots_pilot"}
	varNav1VdefDots             = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/nav1_vdef_dots_pilot"}
	varGPSApproachPhase         = dataRef{id: newDataRefID(), freq: 2, name: "sim/cockpit2/radios/indicators/gps_approach_phase_pilot"}
	varNav1ToFrom               = dataRef{id: newDataRefID(), freq: 5, name: "sim/cockpit2/radios/indicators/nav1_to_from_pilot"}
)

var aircraftDataRefs = []dataRef{
	varNumEngines,
	varAircraftTitle,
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
	varGPSApproachPhase,
	varNav1ToFrom,
}
