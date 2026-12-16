package instructor

import (
	"strings"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels/instructor/coach"
)

// maxBehind is how many lines may wait to be spoken: older ones are no
// longer true.
const maxBehind = 4

// speak says the new lines of the instructor's feed. The student's own
// calls are not read out: they are the student's to make. The caller holds
// mu.
func (p *Panel) speak() { p.speakNew(p.coach.Snapshot()) }

func (p *Panel) speakNew(v coach.View) {
	n := v.Seq - p.spoken
	p.spoken = v.Seq
	if n <= 0 || !p.voice {
		return
	}
	var feed []coach.Event
	for _, e := range v.Feed[len(v.Feed)-min(n, len(v.Feed)):] {
		if e.Who != coach.WhoYou && e.Text != coach.AskPlan { // the screen asks for the plan
			feed = append(feed, e)
		}
	}
	for _, e := range feed[max(0, len(feed)-maxBehind):] {
		text := spoken(e.Text)
		p.soundNo++
		p.sounds = append(p.sounds, bus.Sound{Seq: p.soundNo, Text: text})
	}
	if n := len(p.sounds) - 20; n > 0 {
		p.sounds = append([]bus.Sound{}, p.sounds[n:]...)
	}
}

// spoken is a line as it is said: units in words.
func spoken(t string) string {
	return strings.NewReplacer(" ft/min", " feet per minute", " ft", " feet", " kt", " knots", " NM", " miles", "°", " degrees", "±", "plus or minus ").Replace(t)
}

// toggleVoice turns the voice on or off and keeps the choice. The caller
// holds mu.
func (p *Panel) toggleVoice() {
	p.voice = !p.voice
	v := "1"
	if !p.voice {
		v = "0"
		p.sounds = nil // and what waits to be said
	}
	if p.store != nil {
		p.store.Set(voiceKey, v)
	}
}

// Sounds implements bus.Speaker: the lines after `after`, for the window or
// the browser page that shows the panel to speak.
func (p *Panel) Sounds(after int) (int, []bus.Sound) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []bus.Sound
	for _, s := range p.sounds {
		if s.Seq > after {
			out = append(out, s)
		}
	}
	return p.soundNo, out
}
