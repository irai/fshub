package gdu1210

import (
	"math"
	"time"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// Traffic and terrain alerting.
//
// The real unit takes traffic advisories from its traffic system (PG
// section 7) and terrain alerts from its terrain function (PG section 8).
// The simulators have neither, so the display works them out itself:
//
//   - traffic: a TA when a target is close (inside the protected range and
//     height) or will be within about 30 seconds horizontally and
//     vertically, as a TCAS I or TAS does; proximate within 6 NM and
//     ±1200 ft (PG 7-x symbols);
//   - terrain: forward-looking terrain alerting (FLTA, PG 8-22): the path
//     projected along the track at the present ground speed and vertical
//     speed for 60 seconds. A caution when it comes within 300 ft of the
//     terrain, a warning when it reaches the terrain within 30 seconds.
//     Inhibited on the ground and within 3 NM of an airport (the real
//     unit reduces its clearances near the destination runway instead).

type threat int

const (
	threatOther threat = iota
	threatProximate
	threatTA
)

// Traffic advisory thresholds.
const (
	taTauSec         = 30.0  // time to closest approach, horizontally and vertically
	taDmodNM         = 0.55  // protected range: a TA however slow the closure
	taZthrFt         = 800.0 // protected height
	taMaxFt          = 1200.0
	proxNM           = 6.0 // proximate: filled white diamond
	proxFt           = 1200.0
	trafficVSArrowFt = 500.0 // a climb or descent arrow beyond this rate
)

// own is what the alerting needs of the aircraft.
type own struct {
	pos      geo.LatLon
	altFt    float64
	vsFPM    float64
	gsKt     float64
	trkTrue  float64
	airborne bool
}

func ownshipOf(st state) (own, bool) {
	if !st.gpsOK || !st.airOK {
		return own{}, false
	}
	return own{
		pos: geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}, altFt: float64(st.air.AltIndFt), vsFPM: float64(st.air.VSFPM),
		gsKt: float64(st.gps.GSKt), trkTrue: float64(st.gps.TrackTrue), airborne: float64(st.air.IAS) > 40,
	}, true
}

// classify rates one target.
func classify(o own, t labels.TrafficRec) threat {
	if t.OnGround {
		return threatOther
	}
	// flat earth around the aircraft, NM and NM/s
	cos := math.Cos(o.pos.Lat * math.Pi / 180)
	rx, ry := (t.Lon-o.pos.Lon)*60*cos, (t.Lat-o.pos.Lat)*60
	r := math.Hypot(rx, ry)
	h := float64(t.AltFt) - o.altFt
	vel := func(kt, trk float64) (float64, float64) {
		a := trk * math.Pi / 180
		return kt / 3600 * math.Sin(a), kt / 3600 * math.Cos(a)
	}
	ox, oy := vel(o.gsKt, o.trkTrue)
	tx, ty := vel(float64(t.GSKt), float64(t.TrackTrue))
	vx, vy := tx-ox, ty-oy
	closure := 0.0 // NM/s, positive closing
	if r > 0 {
		closure = -(rx*vx + ry*vy) / r
	}
	hdot := (float64(t.VSFpm) - o.vsFPM) / 60 // ft/s, of the height difference
	horiz := r <= taDmodNM || (closure > 0 && r/closure <= taTauSec)
	vert := math.Abs(h) <= taZthrFt ||
		(math.Abs(h) <= taMaxFt && h*hdot < 0 && math.Abs(h/hdot) <= taTauSec)
	switch {
	case o.airborne && horiz && vert:
		return threatTA
	case r <= proxNM && math.Abs(h) <= proxFt:
		return threatProximate
	}
	return threatOther
}

// taCount is the number of traffic advisories.
func taCount(st state) int {
	o, ok := ownshipOf(st)
	if !ok || !st.trafficOK {
		return 0
	}
	n := 0
	for _, t := range st.traffic {
		if classify(o, t) == threatTA {
			n++
		}
	}
	return n
}

// Terrain alert levels.
const (
	terrainNone = iota
	terrainCaution
	terrainWarning
)

// FLTA parameters.
const (
	fltaLookSec     = 60.0
	fltaWarnSec     = 30.0
	fltaCautionFt   = 300.0
	fltaStepSec     = 5.0
	fltaInhibitNM   = 3.0
	fltaMinGroundKt = 40.0
)

// terrainAlert projects the flight path and compares it with the terrain.
// TAWS Inhibit (TAWS-B / SVT menu) stops it.
func terrainAlert(st state) int {
	o, ok := ownshipOf(st)
	if st.tawsInh || !ok || st.terrain == nil || !o.airborne || o.gsKt < fltaMinGroundKt {
		return terrainNone
	}
	if st.db != nil && len(st.db.Nearest(o.pos, navdb.Airport, 1, fltaInhibitNM, nil)) > 0 {
		return terrainNone
	}
	level := terrainNone
	for s := 0.0; s <= fltaLookSec; s += fltaStepSec {
		p := geo.Destination(o.pos, o.trkTrue, o.gsKt*s/3600)
		ground, ok := st.terrain(p)
		if !ok {
			continue
		}
		clear := o.altFt + o.vsFPM*s/60 - ground
		switch {
		case clear <= 0 && s <= fltaWarnSec:
			return terrainWarning
		case clear < fltaCautionFt:
			level = terrainCaution
		}
	}
	return level
}

// aural is one voice message or tone for the browser page to play.
type aural struct {
	Seq  int    `json:"seq"`
	Text string `json:"text,omitempty"` // spoken
	Tone bool   `json:"tone,omitempty"` // the altitude alert tone
}

// auralState follows the alert conditions and queues a message when one
// starts (PG 2-47: some alerts come with a voice message).
type auralState struct {
	seq     int
	queue   []aural // newest last, at most auralKeep
	alt     int     // last selected altitude alert seen
	aboveMn bool    // above minimums at the last look
	mnKnown bool
	tas     int
	terrain int
	terrAt  time.Time // last terrain message, for repeats
}

const (
	auralKeep          = 16
	terrainRepeatEvery = 6 * time.Second
)

func (a *auralState) say(text string, tone bool) {
	a.seq++
	a.queue = append(a.queue, aural{Seq: a.seq, Text: text, Tone: tone})
	if len(a.queue) > auralKeep {
		a.queue = a.queue[len(a.queue)-auralKeep:]
	}
}

// observe compares this frame with the last and queues what started:
//
//   - the selected altitude alert tone at 1000 ft, 200 ft and on a
//     deviation (PG 3-40, "aural tone");
//   - "Minimums, minimums" on reaching the minimums altitude (PG 3-44);
//   - "Traffic" when the number of traffic advisories goes up (PG 7-x);
//   - "Caution, Terrain, Terrain" and "Warning, Terrain, Terrain" (PG 8-22),
//     repeated while the condition lasts.
func (a *auralState) observe(st state, tas, terrain int) {
	if st.altAlert != a.alt {
		if st.altAlert != alertNone {
			a.say("", true)
		}
		a.alt = st.altAlert
	}
	if st.minsOn && st.airOK {
		above := float64(st.air.AltIndFt) > st.minsFt
		if a.mnKnown && a.aboveMn && !above && st.air.VSFPM < 0 {
			a.say("Minimums, minimums", false)
		}
		a.aboveMn, a.mnKnown = above, true
	} else {
		a.mnKnown = false
	}
	if tas > a.tas {
		a.say("Traffic", false)
	}
	a.tas = tas
	if terrain != terrainNone && (terrain > a.terrain || st.now.Sub(a.terrAt) >= terrainRepeatEvery) {
		msg := "Caution, Terrain, Terrain"
		if terrain == terrainWarning {
			msg = "Warning, Terrain, Terrain"
		}
		a.say(msg, false)
		a.terrAt = st.now
	}
	a.terrain = terrain
}

// since returns the messages after seq.
func (a *auralState) since(seq int) []aural {
	var out []aural
	for _, m := range a.queue {
		if m.Seq > seq {
			out = append(out, m)
		}
	}
	return out
}
