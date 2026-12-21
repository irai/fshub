package msfs

import (
	"fmt"
	"log/slog"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/simconnect"
)

// Traffic: the AI and multiplayer aircraft near the user's, for the
// navigators' ADS-B traffic display. Every trafficPeriod the handler asks
// SimConnect for the aircraft and helicopters within trafficRadiusM
// (RequestDataOnSimObjectType). Each object comes back in its own message,
// numbered EntryNumber of OutOf; the list is complete when the last arrives.

const (
	trafficPeriod  = time.Second
	trafficRadiusM = 74080 // 40 NM
	trafficStale   = 5 * time.Second
)

var trafficVars = []*simVar{
	{Name: "ATC ID", Unit: "", DataType: simconnect.STRING32},
	{Name: "PLANE LATITUDE", Unit: "degrees", DataType: simconnect.FLOAT64},
	{Name: "PLANE LONGITUDE", Unit: "degrees", DataType: simconnect.FLOAT64},
	{Name: "PLANE ALTITUDE", Unit: "feet", DataType: simconnect.FLOAT64},
	{Name: "PLANE HEADING DEGREES TRUE", Unit: "degrees", DataType: simconnect.FLOAT64},
	{Name: "GROUND VELOCITY", Unit: "knots", DataType: simconnect.FLOAT64},
	{Name: "VERTICAL SPEED", Unit: "feet per minute", DataType: simconnect.FLOAT64},
	{Name: "SIM ON GROUND", Unit: "bool", DataType: simconnect.INT32},
}

// trafficLen is the size of one object's data.
const trafficLen = 32 + 6*8 + 4

// trafficState collects the by-type replies.
type trafficState struct {
	defineID uint32

	mu      sync.Mutex
	reqs    map[uint32]bool               // request IDs of the current round
	partial map[uint32][]fs.TrafficTarget // per request, until its last entry
	done    map[uint32][]fs.TrafficTarget // last complete list per object type
	at      time.Time                     // last complete list
	types   map[uint32]uint32             // request ID -> object type
	off     atomic.Bool                   // nobody shows traffic: don't ask (SetDemand)
}

func (s *FS2020) setupTraffic() {
	t := &s.traffic
	t.defineID = s.simConnect.NewDefineID()
	for _, e := range trafficVars {
		s.simConnect.AddToDataDefinition(t.defineID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
	}
	t.reqs = map[uint32]bool{}
	t.partial = map[uint32][]fs.TrafficTarget{}
	t.done = map[uint32][]fs.TrafficTarget{}
	t.types = map[uint32]uint32{}
}

// requestTraffic asks for the aircraft and helicopters in range, once a
// trafficPeriod, until the handler shuts down.
func (s *FS2020) requestTraffic(stop <-chan struct{}) {
	tk := time.NewTicker(trafficPeriod)
	defer tk.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tk.C:
		}
		if s.shutdown {
			return
		}
		if s.traffic.off.Load() {
			continue
		}
		for _, typ := range []uint32{simconnect.SIMOBJECT_TYPE_AIRCRAFT, simconnect.SIMOBJECT_TYPE_HELICOPTER} {
			id := s.simConnect.NewRequestID()
			s.traffic.mu.Lock()
			s.traffic.reqs[id] = true
			s.traffic.types[id] = typ
			s.traffic.mu.Unlock()
			if err := s.simConnect.RequestDataOnSimObjectType(id, s.traffic.defineID, trafficRadiusM, typ); err != nil {
				slog.Debug("msfs: traffic request", "error", err)
			}
		}
	}
}

// trafficData takes one by-type reply. user is the user's position, to
// leave the user's own aircraft out.
func (s *FS2020) trafficData(obj simconnect.RecvSimObjectData, data []byte, user fs.CoreInstruments) {
	t := &s.traffic
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.reqs[obj.RequestID] {
		return // an old round
	}
	typ := t.types[obj.RequestID]
	finish := func() {
		t.done[typ] = t.partial[obj.RequestID]
		delete(t.partial, obj.RequestID)
		delete(t.reqs, obj.RequestID)
		delete(t.types, obj.RequestID)
		t.at = time.Now()
	}
	if obj.OutOf == 0 || len(data) < trafficLen {
		finish() // nothing in range
		return
	}
	tg, ok := varsToTraffic(data, obj.ObjectID)
	if ok && !isUser(tg, user) {
		t.partial[obj.RequestID] = append(t.partial[obj.RequestID], tg)
	}
	if obj.EntryNumber >= obj.OutOf {
		finish()
	}
}

func varsToTraffic(b []byte, objectID uint32) (fs.TrafficTarget, bool) {
	tg := fs.TrafficTarget{
		ID:        simconnect.ToString(b[0:32]),
		Lat:       simconnect.ToFloat64(b[32:40]),
		Lon:       simconnect.ToFloat64(b[40:48]),
		AltFt:     simconnect.ToFloat64(b[48:56]),
		TrackTrue: simconnect.ToFloat64(b[56:64]),
		GSKt:      simconnect.ToFloat64(b[64:72]),
		VSFpm:     simconnect.ToFloat64(b[72:80]),
		OnGround:  simconnect.ToUint32(b[80:84]) != 0,
	}
	if tg.ID == "" {
		tg.ID = fmt.Sprintf("AI %d", objectID)
	}
	if math.IsNaN(tg.Lat) || math.IsNaN(tg.Lon) || (tg.Lat == 0 && tg.Lon == 0) {
		return tg, false
	}
	return tg, true
}

// isUser reports whether tg is the user's aircraft, which the by-type
// request includes: the same position (within about 50 m) and altitude
// (within 500 ft: the two come in different messages).
func isUser(tg fs.TrafficTarget, user fs.CoreInstruments) bool {
	dLat := (tg.Lat - user.Latitude) * 60 * 1852
	dLon := (tg.Lon - user.Longitude) * 60 * 1852 * math.Cos(user.Latitude*math.Pi/180)
	return math.Hypot(dLat, dLon) < 50 && math.Abs(tg.AltFt-user.GPSAltitude) < 500
}

// Traffic implements fs.TrafficReporter.
func (s *FS2020) Traffic() ([]fs.TrafficTarget, bool) {
	t := &s.traffic
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.at.IsZero() || time.Since(t.at) > trafficStale {
		return nil, false
	}
	var out []fs.TrafficTarget
	for _, l := range t.done {
		out = append(out, l...)
	}
	return out, true
}
