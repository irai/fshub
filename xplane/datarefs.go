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
	varAircraftTitle            = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/view/acf_ui_name"}                           // 250 bytes
	varAircraftFlapsPos         = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/controls/acf_flap_detents"}                  // 250 bytes
	varAircraftRadioCom1        = dataRef{id: newDataRefID(), freq: 1, name: "sim/cockpit2/radios/actuators/com1_frequency_hz"}         // XPlane 12 dataref for Cessna 172
	varAircraftRadioCom2        = dataRef{id: newDataRefID(), freq: 1, name: "sim/cockpit2/radios/actuators/com2_frequency_hz"}         // XPlane 12 dataref for Cessna 172
	varAircraftRadioNav1        = dataRef{id: newDataRefID(), freq: 1, name: "sim/cockpit2/radios/actuators/nav1_frequency_hz"}         // XPlane 12 dataref for Cessna 172
	varAircraftRadioNav2        = dataRef{id: newDataRefID(), freq: 1, name: "sim/cockpit2/radios/actuators/nav2_frequency_hz"}         // XPlane 12 dataref for Cessna 172
	varAircraftRadioCom1Standby = dataRef{id: newDataRefID(), freq: 1, name: "sim/cockpit2/radios/actuators/com1_standby_frequency_hz"} // XPlane 12 dataref for Cessna 172
	varAircraftRadioCom2Standby = dataRef{id: newDataRefID(), freq: 1, name: "sim/cockpit2/radios/actuators/com2_standby_frequency_hz"} // XPlane 12 dataref for Cessna 172
	varAircraftRadioNav1Standby = dataRef{id: newDataRefID(), freq: 1, name: "sim/cockpit2/radios/actuators/nav1_standby_frequency_hz"} // XPlane 12 dataref for Cessna 172
	varAircraftRadioNav2Standby = dataRef{id: newDataRefID(), freq: 1, name: "sim/cockpit2/radios/actuators/nav2_standby_frequency_hz"} // XPlane 12 dataref for Cessna 172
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
}
