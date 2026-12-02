package gdu1210

import (
	"time"

	"github.com/irai/fshub/panels/garmin/efis"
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

// The rules are the shared ones (panels/garmin/efis, alerts.go).

const (
	threatOther     = efis.ThreatOther
	threatProximate = efis.ThreatProximate
	threatTA        = efis.ThreatTA
)

var classify = efis.Classify

func ownshipOf(st state) (efis.Own, bool) {
	if !st.gpsOK || !st.airOK {
		return efis.Own{}, false
	}
	return efis.OwnFrom(st.gps, st.air), true
}

// taCount is the number of traffic advisories.
func taCount(st state) int {
	o, ok := ownshipOf(st)
	if !ok || !st.trafficOK {
		return 0
	}
	return efis.TACount(o, st.traffic)
}

// Terrain alert levels.
const (
	terrainNone    = efis.TerrainNone
	terrainCaution = efis.TerrainCaution
	terrainWarning = efis.TerrainWarning
)

// terrainAlert is forward-looking terrain alerting (PG 8-22). TAWS Inhibit
// (TAWS-B / SVT menu) stops it.
func terrainAlert(st state) int {
	o, ok := ownshipOf(st)
	if st.tawsInh || !ok {
		return terrainNone
	}
	return efis.TerrainAlert(o, st.terrain, st.db)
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
