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
	varAircraftTitle            = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/view/acf_ui_name"}          // 250 bytes
	varAircraftFlapsPos         = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/controls/acf_flap_detents"} // 250 bytes
	varAircraftRadioCom1        = dataRef{id: newDataRefID(), freq: 4, name: "sim/cockpit/radios/com1_freq_hz"}        // 250 bytes
	varAircraftRadioCom2        = dataRef{id: newDataRefID(), freq: 4, name: "sim/cockpit/radios/com2_freq_hz"}        // 250 bytes
	varAircraftRadioNav1        = dataRef{id: newDataRefID(), freq: 4, name: "sim/cockpit/radios/nav1_freq_hz"}        // 250 bytes
	varAircraftRadioNav2        = dataRef{id: newDataRefID(), freq: 4, name: "sim/cockpit/radios/nav2_freq_hz"}        // 250 bytes
	varAircraftRadioCom1Standby = dataRef{id: newDataRefID(), freq: 16, name: "sim/cockpit/radios/com1_stdby_freq_hz"} // 250 bytes
	varAircraftRadioCom2Standby = dataRef{id: newDataRefID(), freq: 16, name: "sim/cockpit/radios/com2_stdby_freq_hz"} // 250 bytes
	varAircraftRadioNav1Standby = dataRef{id: newDataRefID(), freq: 16, name: "sim/cockpit/radios/nav1_stdby_freq_hz"} // 250 bytes
	varAircraftRadioNav2Standby = dataRef{id: newDataRefID(), freq: 16, name: "sim/cockpit/radios/nav2_stdby_freq_hz"} // 250 bytes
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
