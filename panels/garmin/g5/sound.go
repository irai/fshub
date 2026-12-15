package g5

import (
	"github.com/irai/fshub/panels/garmin/efis"
	"github.com/irai/fshub/panels/webscreen"
)

// aural is the altitude alert tone: the G5 gives a visual alert and,
// depending on the installation, a tone when approaching the selected
// altitude (PG 2.1.3.2). The browser page plays it (Sounds).
type aural struct {
	seq   int
	queue []webscreen.Sound // newest last, at most auralKeep
	alt   int               // the last selected altitude alert seen
}

const auralKeep = 8

// observe queues a tone when a selected altitude alert starts: within
// 1000 ft, within 200 ft, and a deviation after reaching it. p.mu is held.
func (a *aural) observe(state int) {
	if state != a.alt && state != efis.AlertNone {
		a.seq++
		a.queue = append(a.queue, webscreen.Sound{Seq: a.seq, Tone: true})
		if len(a.queue) > auralKeep {
			a.queue = a.queue[len(a.queue)-auralKeep:]
		}
	}
	a.alt = state
}

// Sounds implements webscreen.Speaker: the tones after seq, and the last
// one's number.
func (p *Panel) Sounds(after int) (int, []webscreen.Sound) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []webscreen.Sound
	for _, s := range p.aural.queue {
		if s.Seq > after {
			out = append(out, s)
		}
	}
	return p.aural.seq, out
}
