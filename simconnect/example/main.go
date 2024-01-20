package main

import (
	"log/slog"
	"time"

	"github.com/irai/fshub/simconnect"
)

func main() {
	h, err := simconnect.Open("test", simconnect.DefaultAddr)

	if err != nil {
		panic(err)
	}
	defer h.Close()

	// Demonstrate variable request at every 8 visual frames
	groupID := h.NewDefineID()
	h.AddToDataDefinition(groupID, "Plane Latitude", "degrees", simconnect.FLOAT64, 0.01, simconnect.SIMCONNECT_UNUSED)  // send when change by 0.01 degrees
	h.AddToDataDefinition(groupID, "Plane Longitude", "degrees", simconnect.FLOAT64, 0.01, simconnect.SIMCONNECT_UNUSED) // send when change by 0.01 degrees
	h.AddToDataDefinition(groupID, "AIRSPEED INDICATED", "knot", simconnect.FLOAT64, 5, simconnect.SIMCONNECT_UNUSED)    // send when change by 5 knots
	h.AddToDataDefinition(groupID, "INDICATED ALTITUDE", "feet", simconnect.FLOAT64, 100, simconnect.SIMCONNECT_UNUSED)  // send when change by 100 feet
	rid := h.NewRequestID()
	h.RequestDataOnSimObject(rid, groupID, simconnect.OBJECT_ID_USER, simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, simconnect.DATA_REQUEST_FLAG_CHANGED, 0, 8, 0)

	// Demonstrate event setting by flicking landing lights on and off every 10 seconds
	// in a parallel goroutine
	go func() {
		eventLandingLightOn := h.NewEventID()
		h.MapClientEventToSimEvent(eventLandingLightOn, "LANDING_LIGHTS_ON")
		eventLandingLightOff := h.NewEventID()
		h.MapClientEventToSimEvent(eventLandingLightOff, "LANDING_LIGHTS_OFF")
		for {
			time.Sleep(time.Second * 5)
			h.TransmitClientEvent(simconnect.OBJECT_ID_USER, eventLandingLightOn, 0, simconnect.GROUP_PRIORITY_HIGHEST, simconnect.EVENT_FLAG_GROUPID_IS_PRIORITY)
			time.Sleep(time.Second * 5)
			h.TransmitClientEvent(simconnect.OBJECT_ID_USER, eventLandingLightOff, 0, simconnect.GROUP_PRIORITY_HIGHEST, simconnect.EVENT_FLAG_GROUPID_IS_PRIORITY)
		}
	}()

	// loop reading messages from flight connect
	b := make([]byte, 1024*10)
	for {
		msg, err := h.GetNextDispatch(b)
		if err != nil {
			slog.Error("GetNextDispatch error", "error", err)
			return
		}

		switch msg.Type() {
		case simconnect.RECV_OPEN:
			slog.Debug("Flight Simulator connected")

		case simconnect.RECV_QUIT:
			slog.Info("Flight Simulator terminated")
			return

		case simconnect.RECV_EXCEPTION:
			excp := msg.ToRecvException()
			slog.Error("GetNextDispatch exception", "exception", excp)

		case simconnect.RECV_SYSTEM_STATE:
			slog.Info("received system state")

		case simconnect.RECV_EVENT:
			event, data := msg.ToRecvEvent()
			slog.Info("received event", "event", event, "data", data)

		case simconnect.RECV_SIMOBJECT_DATA_BYTYPE:
			obj, data := msg.ToRecvSimObjectData()
			slog.Info("received data by type", "obj", obj, "data", data)

		case simconnect.RECV_SIMOBJECT_DATA:
			obj, data := msg.ToRecvSimObjectData()
			if obj.DefineID != groupID {
				slog.Info("received unknown data", "obj", obj, "data", data)
			}
			// get the 4 values we requested
			latitude := simconnect.ToFloat64(data[0:8])
			longitude := simconnect.ToFloat64(data[8:16])
			airspeed := simconnect.ToFloat64(data[16:24])
			altitude := simconnect.ToFloat64(data[24:32])
			slog.Info("received data", "latitude", latitude, "longitude", longitude, "airspeed", airspeed, "altitude", altitude)

		default:
			slog.Error("GetNextDispatch unexpected msg", "msg", msg.Type(), "msg", msg)
		}
	}
}
