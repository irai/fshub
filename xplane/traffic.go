package xplane

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/fs"
)

// Traffic: X-Plane's TCAS targets (sim/cockpit2/tcas/..., X-Plane 11.50 and
// later), which X-Plane fills with its AI aircraft and multiplayer plugins
// fill with theirs. Index 0 is the user's aircraft. RREF sends one array
// element per request, so only the first xpTrafficMax targets are read:
// position, elevation, velocity (OpenGL axes: x east, y up, z south, m/s)
// and the first characters of the flight ID.

const (
	xpTrafficMax   = 15 // targets read, indices 1..15
	xpTrafficIDLen = 7  // flight ID characters read (8 per target in X-Plane)
	xpTrafficStale = 5 * time.Second
)

// target fields
const (
	tfLat = iota
	tfLon
	tfEle
	tfVX
	tfVY
	tfVZ
	tfCount
)

var tfNames = [tfCount]string{"lat", "lon", "ele", "vx", "vy", "vz"}

var (
	varTCASNum = dataRef{id: newDataRefID(), freq: 1, name: "sim/cockpit2/tcas/indicators/tcas_num_acf"}
	// varTCAS[j][f] is field f of target j (1-based; [0] unused)
	varTCAS = func() (v [xpTrafficMax + 1][tfCount]dataRef) {
		for j := 1; j <= xpTrafficMax; j++ {
			for f := 0; f < tfCount; f++ {
				v[j][f] = dataRef{id: newDataRefID(), freq: 2, name: fmt.Sprintf("sim/cockpit2/tcas/targets/position/%s[%d]", tfNames[f], j)}
			}
		}
		return v
	}()
	// varTCASID[j][c] is character c of target j's flight ID
	varTCASID = func() (v [xpTrafficMax + 1][xpTrafficIDLen]dataRef) {
		for j := 1; j <= xpTrafficMax; j++ {
			for c := 0; c < xpTrafficIDLen; c++ {
				v[j][c] = dataRef{id: newDataRefID(), freq: 1, name: fmt.Sprintf("sim/cockpit2/tcas/targets/flight_id[%d]", j*8+c)}
			}
		}
		return v
	}()
)

// trafficRef locates a traffic dataref id: the target, the field (or -1 for
// an ID character) and the character.
type trafficRef struct{ target, field, char int }

var trafficRefs = map[int32]trafficRef{}

func init() {
	aircraftDataRefs = append(aircraftDataRefs, varTCASNum)
	for j := 1; j <= xpTrafficMax; j++ {
		for f := 0; f < tfCount; f++ {
			aircraftDataRefs = append(aircraftDataRefs, varTCAS[j][f])
			trafficRefs[varTCAS[j][f].id] = trafficRef{target: j, field: f}
		}
		for c := 0; c < xpTrafficIDLen; c++ {
			aircraftDataRefs = append(aircraftDataRefs, varTCASID[j][c])
			trafficRefs[varTCASID[j][c].id] = trafficRef{target: j, field: -1, char: c}
		}
	}
}

// xpTraffic holds the TCAS values as they arrive.
type xpTraffic struct {
	mu  sync.Mutex
	num int // tcas_num_acf, including the user's aircraft
	tg  [xpTrafficMax + 1]struct {
		f  [tfCount]float32
		id [xpTrafficIDLen]byte
	}
	at time.Time // last traffic value
}

// trafficRREF takes one RREF value; false if id is not a traffic dataref.
func (h *XPlane12) trafficRREF(id int32, value float32) bool {
	t := &h.traffic
	if id == varTCASNum.id {
		t.mu.Lock()
		t.num, t.at = int(value), time.Now()
		t.mu.Unlock()
		return true
	}
	r, ok := trafficRefs[id]
	if !ok {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if r.field < 0 {
		t.tg[r.target].id[r.char] = byte(value)
	} else {
		t.tg[r.target].f[r.field] = value
	}
	t.at = time.Now()
	return true
}

// Traffic implements fs.TrafficReporter.
func (h *XPlane12) Traffic() ([]fs.TrafficTarget, bool) {
	t := &h.traffic
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.at.IsZero() || time.Since(t.at) > xpTrafficStale {
		return nil, false
	}
	n := min(t.num-1, xpTrafficMax)
	out := make([]fs.TrafficTarget, 0, max(n, 0))
	for j := 1; j <= n; j++ {
		if tg, ok := xpTarget(j, t.tg[j].f, t.tg[j].id); ok {
			out = append(out, tg)
		}
	}
	return out, true
}

// xpTarget converts one target's values.
func xpTarget(j int, f [tfCount]float32, id [xpTrafficIDLen]byte) (fs.TrafficTarget, bool) {
	lat, lon := float64(f[tfLat]), float64(f[tfLon])
	if lat == 0 && lon == 0 {
		return fs.TrafficTarget{}, false
	}
	vx, vy, vz := float64(f[tfVX]), float64(f[tfVY]), float64(f[tfVZ])
	name := strings.TrimSpace(strings.TrimRight(string(id[:]), "\x00"))
	if name == "" {
		name = fmt.Sprintf("AI %d", j)
	}
	gs := math.Hypot(vx, vz) * 1.943844 // m/s to knots
	return fs.TrafficTarget{
		ID:        name,
		Lat:       lat,
		Lon:       lon,
		AltFt:     float64(f[tfEle]) * 3.28084,
		TrackTrue: math.Mod(math.Atan2(vx, -vz)*180/math.Pi+360, 360), // -z is north
		GSKt:      gs,
		VSFpm:     vy * 196.8504, // m/s to ft/min
		OnGround:  false,
	}, true
}
